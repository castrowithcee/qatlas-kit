package transition

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var errBoom = errors.New("transition failed")

// laterLog is a log with an entry that only a later release knows.
const laterLog = `{"format":1,"transitions":[{"id":"from-a-later-release","at":"2026-01-01T00:00:00Z","version":"v9"}]}`

func logIDs(t *testing.T, o Options) []string {
	t.Helper()
	path := join(o.Root, o.Log)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := decodeLog(path, data)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, e := range entries {
		ids = append(ids, e.ID)
	}
	return ids
}

func mustRun(t *testing.T, list []Transition, o Options) {
	t.Helper()
	if err := Run(context.Background(), list, o); err != nil {
		t.Fatal(err)
	}
}

func runError(t *testing.T, err error) *RunError {
	t.Helper()
	var re *RunError
	if !errors.As(err, &re) {
		t.Fatalf("got %v, want a *RunError", err)
	}
	return re
}

// markerSteps returns transitions one, two and three; each writes its ID to /srv/<id>, and its Done reports
// whether that file exists. before runs at the start of Apply.
func markerSteps(before func(id string) error) []Transition {
	var list []Transition
	for _, id := range []string{"one", "two", "three"} {
		path := hp("srv", id)
		list = append(list, Transition{
			ID:    id,
			Paths: []string{path},
			Done: func(_ context.Context, h Host) (bool, error) {
				_, err := h.Lstat(path)
				if errors.Is(err, fs.ErrNotExist) {
					return false, nil
				}
				return err == nil, err
			},
			Apply: func(_ context.Context, h Host) error {
				if err := before(id); err != nil {
					return err
				}
				return h.WriteFile(path, []byte(id), 0o644)
			},
		})
	}
	return list
}

func markerOptions(root string) Options {
	return Options{Root: root, Log: hp("state", "transitions.json"), Backups: hp("state", "backups"), Version: "v1.2.3"}
}

func TestSecondRunChangesNothing(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, filepath.Join(root, "srv"))
	o := markerOptions(root)
	applied := 0
	list := markerSteps(func(string) error { applied++; return nil })
	mustRun(t, list, o)
	if applied != 3 {
		t.Fatalf("first run applied %d transitions, want 3", applied)
	}
	log := join(root, o.Log)
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(log)
	if err != nil {
		t.Fatal(err)
	}
	before := treeState(t, root)

	ops := &faultOps{fail: func(op, p string) error {
		switch op {
		case "lstat", "readFile", "readDir", "readlink", "security", "mkdirAll":
			return nil
		}
		t.Errorf("second run calls %s %s", op, p)
		return errInjected
	}}
	o.ops = ops
	for i := range list {
		list[i].Done = func(context.Context, Host) (bool, error) {
			t.Error("second run calls Done")
			return false, nil
		}
	}
	mustRun(t, list, o)
	if applied != 3 {
		t.Fatalf("second run applied %d transitions", applied-3)
	}
	after, err := os.Stat(log)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(log); !bytes.Equal(got, data) || !after.ModTime().Equal(info.ModTime()) || !os.SameFile(info, after) {
		t.Fatal("second run rewrote the log")
	}
	assertSameTree(t, before, treeState(t, root))
}

func TestTransitionTheHostHasIsRecordedWithoutApply(t *testing.T) {
	o := testOptions(t)
	tr := step("present", hp("etc", "app"))
	tr.Done = func(context.Context, Host) (bool, error) { return true, nil }
	tr.Apply = func(context.Context, Host) error {
		t.Error("Apply called for a transition the host has")
		return nil
	}
	mustRun(t, []Transition{tr}, o)
	if ids := logIDs(t, o); !reflect.DeepEqual(ids, []string{"present"}) {
		t.Fatalf("log has %v, want [present]", ids)
	}
	if _, err := os.Lstat(join(o.Root, o.Backups)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a backup was made: %v", err)
	}
}

// failingThird returns three transitions over the tree of backupFixture: the first rewrites a file with
// another mode, the second removes and replaces parts of a directory, the third creates a missing path and
// fails. Each also creates /var/accounts/<id> outside its paths, which only its Undo removes. Undo appends
// the ID to undone.
func failingThird(undone *[]string) []Transition {
	account := func(id string) string { return hp("var", "accounts", id) }
	withUndo := func(tr Transition) Transition {
		apply := tr.Apply
		tr.Apply = func(ctx context.Context, h Host) error {
			if err := h.WriteFile(account(tr.ID), []byte(tr.ID), 0o600); err != nil {
				return err
			}
			return apply(ctx, h)
		}
		tr.Undo = func(_ context.Context, h Host) error {
			*undone = append(*undone, tr.ID)
			return h.RemoveAll(account(tr.ID))
		}
		return tr
	}
	first := step("first", hp("etc", "app.env"))
	first.Apply = func(_ context.Context, h Host) error {
		return h.WriteFile(hp("etc", "app.env"), []byte("MODE=new\n"), 0o644)
	}
	second := step("second", hp("etc", "app"))
	second.Apply = func(_ context.Context, h Host) error {
		if err := h.RemoveAll(hp("etc", "app", "sub")); err != nil {
			return err
		}
		if err := h.MkdirAll(hp("etc", "app", "added"), 0o755); err != nil {
			return err
		}
		return h.WriteFile(hp("etc", "app", "conf"), []byte("changed"), 0o600)
	}
	third := step("third", hp("srv", "new"))
	third.Apply = func(_ context.Context, h Host) error {
		if err := h.MkdirAll(hp("srv", "new", "inside"), 0o755); err != nil {
			return err
		}
		return errBoom
	}
	return []Transition{withUndo(first), withUndo(second), withUndo(third)}
}

func TestFailedRunIsTakenBackCompletely(t *testing.T) {
	for _, withLog := range []bool{true, false} {
		name := "without log"
		if withLog {
			name = "with log"
		}
		t.Run(name, func(t *testing.T) {
			root, _, _ := backupFixture(t)
			mkdirs(t, filepath.Join(root, "var", "accounts"))
			o := markerOptions(root)
			// A run with nothing to do creates the log directory and the lock file, which stay.
			mustRun(t, nil, o)
			if withLog {
				writeRaw(t, o, laterLog)
			}
			backups := join(root, o.Backups)
			before := treeState(t, root, backups)
			var undone []string
			err := Run(context.Background(), failingThird(&undone), o)
			re := runError(t, err)
			if re.ID != "third" || !errors.Is(err, errBoom) || !re.RolledBack || re.RollbackErr != nil || len(re.NotRolledBack) != 0 {
				t.Fatalf("got %#v, want a complete rollback of the failure of third", re)
			}
			if want := []string{"third", "second", "first"}; !reflect.DeepEqual(undone, want) {
				t.Fatalf("Undo ran for %v, want %v", undone, want)
			}
			assertSameTree(t, before, treeState(t, root, backups))
			if _, err := os.Lstat(filepath.Join(backups, "1", "3", manifestName)); err != nil {
				t.Fatalf("backups of the failed run are gone: %v", err)
			}
		})
	}
}

func TestFailedRestoreIsReported(t *testing.T) {
	root, _, _ := backupFixture(t)
	mkdirs(t, filepath.Join(root, "var", "accounts"))
	o := markerOptions(root)
	writeRaw(t, o, laterLog)
	ops := &faultOps{}
	o.ops = ops
	var undone []string
	list := failingThird(&undone)
	apply := list[2].Apply
	list[2].Apply = func(ctx context.Context, h Host) error {
		ops.fail = failAt("removeAll", filepath.Join(root, "etc", "app"))
		return apply(ctx, h)
	}
	err := Run(context.Background(), list, o)
	re := runError(t, err)
	if re.RolledBack || !errors.Is(re.RollbackErr, errInjected) || !errors.Is(err, errBoom) {
		t.Fatalf("got %#v, want a failed rollback", re)
	}
	if want := []string{"first", "second"}; !reflect.DeepEqual(re.NotRolledBack, want) {
		t.Fatalf("not taken back %v, want %v", re.NotRolledBack, want)
	}
	if want := []string{"third"}; !reflect.DeepEqual(undone, want) {
		t.Fatalf("Undo ran for %v, want %v", undone, want)
	}
	// first is still in effect and recorded, second is left for its Done, third is taken back.
	if ids, want := logIDs(t, o), []string{"from-a-later-release", "first"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("log has %v, want %v", ids, want)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "etc", "app.env")); string(data) != "MODE=new\n" {
		t.Fatalf("first was taken back: %q", data)
	}
	if _, err := os.Lstat(filepath.Join(root, "srv", "new")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("third was not taken back: %v", err)
	}
	for _, n := range []string{"1", "2", "3"} {
		if _, err := os.Lstat(filepath.Join(join(root, o.Backups), "1", n, manifestName)); err != nil {
			t.Fatalf("backup %s is gone: %v", n, err)
		}
	}
}

func TestCancelledRunIsTakenBack(t *testing.T) {
	o := testOptions(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first := step("first")
	first.Apply = func(context.Context, Host) error { cancel(); return nil }
	var undoErr error = errors.New("Undo not called")
	first.Undo = func(ctx context.Context, _ Host) error { undoErr = ctx.Err(); return nil }
	second := step("second")
	second.Done = func(context.Context, Host) (bool, error) {
		t.Error("Done called after the cancellation")
		return false, nil
	}
	err := Run(ctx, []Transition{first, second}, o)
	re := runError(t, err)
	if re.ID != "second" || !errors.Is(err, context.Canceled) || !re.RolledBack {
		t.Fatalf("got %#v, want a rollback after the cancellation", re)
	}
	if undoErr != nil {
		t.Fatalf("Undo: %v", undoErr)
	}
	if _, err := os.Lstat(join(o.Root, o.Log)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("log left after the rollback: %v", err)
	}
}

func TestBackupsThatCannotBeRemovedAreAnError(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, filepath.Join(root, "srv"))
	o := markerOptions(root)
	o.ops = &faultOps{fail: failAt("removeAll", filepath.Join(join(root, o.Backups), "1"))}
	err := Run(context.Background(), markerSteps(func(string) error { return nil }), o)
	var re *RunError
	if !errors.Is(err, ErrBackupsKept) || errors.As(err, &re) {
		t.Fatalf("got %v, want ErrBackupsKept", err)
	}
	if ids, want := logIDs(t, o), []string{"one", "two", "three"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("log has %v, want %v", ids, want)
	}
}

const crashRootEnv = "TRANSITION_TEST_CRASH_ROOT"

// TestRunCrashHelper is the process that TestRunContinuesAfterACrash starts: it ends during the Apply of
// two.
func TestRunCrashHelper(t *testing.T) {
	root := os.Getenv(crashRootEnv)
	if root == "" {
		return
	}
	_ = Run(context.Background(), markerSteps(func(id string) error {
		if id == "two" {
			os.Exit(3)
		}
		return nil
	}), markerOptions(root))
	t.Fatal("the run did not end the process")
}

func TestRunContinuesAfterACrash(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, filepath.Join(root, "srv"))
	cmd := exec.Command(os.Args[0], "-test.run=^TestRunCrashHelper$")
	cmd.Env = append(os.Environ(), crashRootEnv+"="+root)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("helper ended with %v, want exit code 3:\n%s", err, out)
	}
	o := markerOptions(root)
	if ids := logIDs(t, o); !reflect.DeepEqual(ids, []string{"one"}) {
		t.Fatalf("log after the crash has %v, want [one]", ids)
	}
	backups := join(root, o.Backups)
	if _, err := os.Lstat(filepath.Join(backups, "1", "2", manifestName)); err != nil {
		t.Fatalf("backup of two is missing after the crash: %v", err)
	}

	var applied []string
	mustRun(t, markerSteps(func(id string) error { applied = append(applied, id); return nil }), o)
	if want := []string{"two", "three"}; !reflect.DeepEqual(applied, want) {
		t.Fatalf("second run applied %v, want %v", applied, want)
	}
	if ids, want := logIDs(t, o), []string{"one", "two", "three"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("log has %v, want %v", ids, want)
	}
	assertEmpty(t, backups)
}

func TestUnknownIDsStayAfterARun(t *testing.T) {
	o := testOptions(t)
	writeRaw(t, o, laterLog)
	mustRun(t, []Transition{step("current")}, o)
	if ids, want := logIDs(t, o), []string{"from-a-later-release", "current"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("log has %v, want %v", ids, want)
	}
}

func TestConcurrentRunsNeverApplyTogether(t *testing.T) {
	o := testOptions(t)
	var inApply, applies, overlaps atomic.Int32
	tr := step("only")
	tr.Apply = func(context.Context, Host) error {
		if inApply.Add(1) > 1 {
			overlaps.Add(1)
		}
		applies.Add(1)
		time.Sleep(100 * time.Millisecond)
		inApply.Add(-1)
		return nil
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() {
			<-start
			errs[i] = Run(context.Background(), []Transition{tr}, o)
		})
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if overlaps.Load() != 0 || applies.Load() != 1 {
		t.Fatalf("%d applies, %d overlapping, want one alone", applies.Load(), overlaps.Load())
	}
}

func TestRunRefusesADuplicateIDBeforeAnyEffect(t *testing.T) {
	o := testOptions(t)
	tr := step("twice", hp("etc", "app"))
	tr.Done = func(context.Context, Host) (bool, error) {
		t.Error("Done called")
		return false, nil
	}
	err := Run(context.Background(), []Transition{tr, tr}, o)
	var re *RunError
	if !errors.Is(err, ErrInvalid) || errors.As(err, &re) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
	assertEmpty(t, o.Root)
}

func TestRunReportsEachTransition(t *testing.T) {
	o := testOptions(t)
	writeRaw(t, o, `{"format":1,"transitions":[{"id":"old","at":"2026-01-01T00:00:00Z","version":"v1"}]}`)
	var out bytes.Buffer
	o.Report = &out
	present := step("present")
	present.Done = func(context.Context, Host) (bool, error) { return true, nil }
	failing := step("failing")
	failing.Apply = func(context.Context, Host) error { return errBoom }
	_ = Run(context.Background(), []Transition{step("old"), present, step("new"), failing}, o)
	want := "transition old: already recorded\n" +
		"transition present: already present, recorded\n" +
		"transition new: applied\n" +
		"transition failing: failed: apply: transition failed\n" +
		"transition failing: taken back\n" +
		"transition new: taken back\n" +
		"transition present: taken back\n"
	if out.String() != want {
		t.Fatalf("report:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestFailedRunRestoresMetadataPathsInPlace(t *testing.T) {
	root, _, _ := backupFixture(t)
	o := markerOptions(root)
	// A run with nothing to do creates the log directory and the lock file, which stay.
	mustRun(t, nil, o)
	var out bytes.Buffer
	o.Report = &out
	app := filepath.Join(root, "etc", "app")
	before := treeState(t, root, join(root, o.Backups))
	tr := withMetadata(step("owners"), hp("etc", "app"), hp("etc", "app.env"), hp("srv", "new"))
	tr.Apply = func(_ context.Context, h Host) error {
		conf, err := h.Path(hp("etc", "app", "conf"))
		if err == nil {
			err = os.Chmod(conf, 0o444)
		}
		if err == nil {
			err = h.MkdirAll(hp("etc", "app", "added", "inner"), 0o755)
		}
		if err == nil {
			err = h.RemoveAll(hp("etc", "app", "sub"))
		}
		if err == nil {
			err = h.RemoveAll(hp("etc", "app.env"))
		}
		if err == nil {
			err = h.MkdirAll(hp("srv", "new"), 0o755)
		}
		if err != nil {
			return err
		}
		return errBoom
	}
	err := Run(context.Background(), []Transition{tr}, o)
	re := runError(t, err)
	if !re.RolledBack || !errors.Is(err, errBoom) {
		t.Fatalf("got %#v, want a complete rollback", re)
	}
	created := []string{hp("etc", "app", "added"), hp("srv", "new")}
	removed := []string{hp("etc", "app", "sub"), hp("etc", "app.env")}
	if !reflect.DeepEqual(re.Created, created) || !reflect.DeepEqual(re.Removed, removed) {
		t.Fatalf("created %v and removed %v, want %v and %v", re.Created, re.Removed, created, removed)
	}
	for _, p := range created {
		if line := "transition owners: created during the run, kept: " + p + "\n"; !strings.Contains(out.String(), line) {
			t.Errorf("report lacks %q:\n%s", line, out.String())
		}
	}
	for _, p := range removed {
		if line := "transition owners: removed during the run, not restored: " + p + "\n"; !strings.Contains(out.String(), line) {
			t.Errorf("report lacks %q:\n%s", line, out.String())
		}
	}
	for _, p := range append(created, removed...) {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("error %q does not name %s", err, p)
		}
	}
	rel := func(p string) string { r, _ := filepath.Rel(root, filepath.Join(app, p)); return r }
	after := treeState(t, root, join(root, o.Backups))
	assertSameTree(t, without(before, rel("sub"), filepath.Join("etc", "app.env")),
		without(after, rel("added"), filepath.Join("srv", "new")))
	names, err := os.ReadDir(filepath.Join(join(root, o.Backups), "1", "1"))
	if err != nil || len(names) != 1 || names[0].Name() != manifestName {
		t.Fatalf("backup holds %v (%v), want only the manifest", names, err)
	}
}
