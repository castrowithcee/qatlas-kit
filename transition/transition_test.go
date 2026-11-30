package transition

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// hp builds an absolute host path that is valid on the test platform.
func hp(parts ...string) string {
	p := string(filepath.Separator) + filepath.Join(parts...)
	if runtime.GOOS == "windows" {
		p = "C:" + p
	}
	return p
}

func testOptions(t *testing.T) Options {
	t.Helper()
	return Options{Root: t.TempDir(), Log: hp("state", "app", "transitions.json"), Backups: hp("state", "app", "backups"),
		Version: "v1.2.3"}
}

func step(id string, paths ...string) Transition {
	return Transition{
		ID:    id,
		Done:  func(context.Context, Host) (bool, error) { return false, nil },
		Apply: func(context.Context, Host) error { return nil },
		Paths: paths,
	}
}

func withMetadata(t Transition, paths ...string) Transition {
	t.MetadataPaths = paths
	return t
}

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("cannot create links here: %v", err)
		}
		t.Fatal(err)
	}
}

func mustOpen(t *testing.T, list []Transition, o Options) *session {
	t.Helper()
	s, err := openSession(list, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.close() })
	return s
}

func TestInvalidRegisterIsRefusedBeforeAnyEffect(t *testing.T) {
	noDone := step("a")
	noDone.Done = nil
	noApply := step("a")
	noApply.Apply = nil
	cases := map[string][]Transition{
		"duplicate id":                {step("move-state"), step("move-state")},
		"empty id":                    {step("")},
		"upper case":                  {step("Move")},
		"underscore":                  {step("move_state")},
		"double separator":            {step("a..b")},
		"leading separator":           {step("-a")},
		"trailing separator":          {step("a.")},
		"too long":                    {step(strings.Repeat("a", 65))},
		"no done":                     {noDone},
		"no apply":                    {noApply},
		"relative path":               {step("a", "etc/app")},
		"unclean path":                {step("a", hp("etc", "app")+string(filepath.Separator))},
		"dot dot path":                {step("a", hp("etc")+string(filepath.Separator)+".."+string(filepath.Separator)+"x")},
		"file system root":            {step("a", hp())},
		"repeated path":               {step("a", hp("etc", "app"), hp("etc", "app"))},
		"nested paths":                {step("a", hp("etc", "app"), hp("etc", "app", "conf"))},
		"path holds the log":          {step("a", hp("state"))},
		"path is the lock":            {step("a", hp("state", "app", "transitions.json.lock"))},
		"path inside backups":         {step("a", hp("state", "app", "backups", "x"))},
		"path in both lists":          {withMetadata(step("a", hp("etc", "app")), hp("etc", "app"))},
		"metadata path inside a path": {withMetadata(step("a", hp("etc")), hp("etc", "app"))},
		"path inside a metadata path": {withMetadata(step("a", hp("etc", "app", "conf")), hp("etc", "app"))},
		"nested metadata paths":       {withMetadata(step("a"), hp("var", "lib"), hp("var", "lib", "app"))},
		"relative metadata path":      {withMetadata(step("a"), "var/lib")},
		"metadata path holds the log": {withMetadata(step("a"), hp("state"))},
	}
	for name, list := range cases {
		t.Run(name, func(t *testing.T) {
			o := testOptions(t)
			_, err := openSession(list, o)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v, want ErrInvalid", err)
			}
			assertEmpty(t, o.Root)
		})
	}
}

func TestInvalidOptionsAreRefusedBeforeAnyEffect(t *testing.T) {
	cases := map[string]func(*Options){
		"no log":           func(o *Options) { o.Log = "" },
		"relative log":     func(o *Options) { o.Log = "transitions.json" },
		"no backups":       func(o *Options) { o.Backups = "" },
		"no version":       func(o *Options) { o.Version = "" },
		"log in backups":   func(o *Options) { o.Backups = hp("state") },
		"backups are log":  func(o *Options) { o.Backups = o.Log },
		"relative root":    func(o *Options) { o.Root = "root" },
		"backups are lock": func(o *Options) { o.Backups = o.Log + lockSuffix },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			o := testOptions(t)
			root := o.Root
			change(&o)
			_, err := openSession([]Transition{step("a")}, o)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v, want ErrInvalid", err)
			}
			assertEmpty(t, root)
		})
	}
}

func TestValidIDsAndPathsAreAccepted(t *testing.T) {
	o := testOptions(t)
	mustOpen(t, []Transition{
		step("v1.4.0-move-state", hp("etc", "app"), hp("etc", "app2")),
		step("2", hp("state", "other")),
		withMetadata(step("3", hp("etc", "app")), hp("var", "lib", "app"), hp("etc", "app2")),
	}, o)
}

func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("%s has %d entries, want none", dir, len(entries))
	}
}

func TestLogRoundTrip(t *testing.T) {
	o := testOptions(t)
	s := mustOpen(t, nil, o)
	if s.entries != nil || s.before != nil {
		t.Fatalf("fresh host has log %v", s.entries)
	}
	at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	want := []logEntry{{ID: "a", At: at, Version: "v1.2.3"}, {ID: "b.c", At: at.Add(time.Second), Version: "v1.2.4"}}
	if err := s.save(want); err != nil {
		t.Fatal(err)
	}
	if err := s.close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(join(o.Root, o.Log))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"format": 1`)) || !bytes.Contains(data, []byte(`"2026-03-04T05:06:07Z"`)) {
		t.Fatalf("log lacks format number or UTC time:\n%s", data)
	}
	s = mustOpen(t, nil, o)
	if len(s.entries) != 2 || s.entries[0] != want[0] || s.entries[1] != want[1] || !s.recorded("b.c") || s.recorded("x") {
		t.Fatalf("read %v, want %v", s.entries, want)
	}
	if !bytes.Equal(s.before, data) {
		t.Fatal("session does not keep the log bytes as read")
	}
}

func writeRaw(t *testing.T, o Options, data string) string {
	t.Helper()
	path := join(o.Root, o.Log)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNewerLogFormatIsRefusedAndKept(t *testing.T) {
	o := testOptions(t)
	const newer = `{"format": 2, "transitions": [], "future": true}`
	path := writeRaw(t, o, newer)
	_, err := openSession([]Transition{step("a")}, o)
	if !errors.Is(err, ErrLogNewer) {
		t.Fatalf("got %v, want ErrLogNewer", err)
	}
	if data, _ := os.ReadFile(path); string(data) != newer {
		t.Fatalf("log changed to %s", data)
	}
}

func TestDamagedLogIsAnError(t *testing.T) {
	cases := map[string]string{
		"empty":           ``,
		"not json":        `format 1`,
		"no format":       `{"transitions": []}`,
		"format zero":     `{"format": 0, "transitions": []}`,
		"unknown field":   `{"format": 1, "transitions": [], "extra": 1}`,
		"trailing data":   `{"format": 1, "transitions": []} {}`,
		"invalid id":      `{"format": 1, "transitions": [{"id": "A", "at": "2026-01-01T00:00:00Z", "version": "v1"}]}`,
		"repeated id":     `{"format": 1, "transitions": [{"id": "a", "at": "2026-01-01T00:00:00Z", "version": "v1"}, {"id": "a", "at": "2026-01-01T00:00:00Z", "version": "v1"}]}`,
		"no time":         `{"format": 1, "transitions": [{"id": "a", "version": "v1"}]}`,
		"local time":      `{"format": 1, "transitions": [{"id": "a", "at": "2026-01-01T00:00:00+02:00", "version": "v1"}]}`,
		"no version":      `{"format": 1, "transitions": [{"id": "a", "at": "2026-01-01T00:00:00Z"}]}`,
		"unknown entries": `{"format": 1, "transitions": [{"id": "a", "at": "2026-01-01T00:00:00Z", "version": "v1", "x": 1}]}`,
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			o := testOptions(t)
			writeRaw(t, o, data)
			if _, err := openSession(nil, o); !errors.Is(err, ErrLogDamaged) {
				t.Fatalf("got %v, want ErrLogDamaged", err)
			}
		})
	}
}

func TestUnknownIDsAreKept(t *testing.T) {
	o := testOptions(t)
	writeRaw(t, o, `{"format": 1, "transitions": [{"id": "from-a-later-release", "at": "2026-01-01T00:00:00Z", "version": "v9"}]}`)
	s := mustOpen(t, []Transition{step("current")}, o)
	if !s.recorded("from-a-later-release") {
		t.Fatalf("unknown entry dropped: %v", s.entries)
	}
	entries := append(s.entries, logEntry{ID: "current", At: time.Now().UTC(), Version: o.Version})
	if err := s.save(entries); err != nil {
		t.Fatal(err)
	}
	_ = s.close()
	s = mustOpen(t, []Transition{step("current")}, o)
	if len(s.entries) != 2 || s.entries[0].ID != "from-a-later-release" || s.entries[1].ID != "current" {
		t.Fatalf("entries after write: %v", s.entries)
	}
}

func TestLinkAtLogIsRefused(t *testing.T) {
	o := testOptions(t)
	elsewhere := filepath.Join(t.TempDir(), "elsewhere.json")
	const content = `{"format": 1, "transitions": []}`
	if err := os.WriteFile(elsewhere, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	path := join(o.Root, o.Log)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, elsewhere, path)
	if _, err := openSession(nil, o); !errors.Is(err, ErrLink) {
		t.Fatalf("got %v, want ErrLink", err)
	}
	h := Host{root: o.Root}
	if err := h.WriteFile(o.Log, []byte("x"), 0o600); !errors.Is(err, ErrLink) {
		t.Fatalf("write through link: got %v, want ErrLink", err)
	}
	if data, _ := os.ReadFile(elsewhere); string(data) != content {
		t.Fatalf("link target changed to %s", data)
	}
}

func TestLinkAtLockFileIsRefused(t *testing.T) {
	o := testOptions(t)
	elsewhere := filepath.Join(t.TempDir(), "elsewhere.lock")
	if err := os.WriteFile(elsewhere, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	lock := join(o.Root, o.Log) + lockSuffix
	if err := os.MkdirAll(filepath.Dir(lock), 0o700); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, elsewhere, lock)
	if _, err := openSession(nil, o); !errors.Is(err, ErrLink) {
		t.Fatalf("got %v, want ErrLink", err)
	}
}

func TestDanglingLinkAtLockFileCreatesNothing(t *testing.T) {
	o := testOptions(t)
	target := filepath.Join(t.TempDir(), "created-through-link")
	lock := join(o.Root, o.Log) + lockSuffix
	if err := os.MkdirAll(filepath.Dir(lock), 0o700); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, target, lock)
	if _, err := openSession(nil, o); !errors.Is(err, ErrLink) {
		t.Fatalf("got %v, want ErrLink", err)
	}
	if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("link target was created: %v", err)
	}
}

func TestLinkedLogDirectoryIsRefused(t *testing.T) {
	o := testOptions(t)
	elsewhere := t.TempDir()
	dir := filepath.Dir(join(o.Root, o.Log))
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, elsewhere, dir)
	if _, err := openSession(nil, o); !errors.Is(err, ErrLink) {
		t.Fatalf("got %v, want ErrLink", err)
	}
	assertEmpty(t, elsewhere)
}

func TestSecondSessionWaitsForTheFirst(t *testing.T) {
	o := testOptions(t)
	first := mustOpen(t, nil, o)
	acquired := make(chan error, 1)
	go func() {
		s, err := openSession(nil, o)
		if err == nil {
			err = s.close()
		}
		acquired <- err
	}()
	select {
	case err := <-acquired:
		t.Fatalf("second session ran while the first held the lock (err %v)", err)
	case <-time.After(200 * time.Millisecond):
	}
	if err := first.close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-acquired:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("second session did not get the lock after the first closed")
	}
}

func TestHostHelpers(t *testing.T) {
	root := t.TempDir()
	h := Host{root: root}
	dir := hp("etc", "app")
	file := hp("etc", "app", "conf")
	if err := h.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := h.WriteFile(file, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := h.WriteFile(file, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if data, err := h.ReadFile(file); err != nil || string(data) != "two" {
		t.Fatalf("read %q, %v", data, err)
	}
	if info, err := h.Lstat(file); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("lstat %v, %v", info, err)
	}
	if p, _ := h.Path(file); p != filepath.Join(root, "etc", "app", "conf") {
		t.Fatalf("path %s is not below the root", p)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, "etc", "app")); len(entries) != 1 {
		t.Fatalf("temporary files left: %v", entries)
	}
	if err := h.WriteFile(dir, []byte("x"), 0o644); err == nil {
		t.Fatal("write over a directory succeeded")
	}
	if err := h.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed directory still there: %v", err)
	}
	for _, bad := range []string{"", "etc/app", hp()} {
		if _, err := h.ReadFile(bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("read %q: got %v, want ErrInvalid", bad, err)
		}
	}
	if h.Report() == nil {
		t.Fatal("zero report is nil")
	}
}

func TestHostHelpersRefuseLinks(t *testing.T) {
	root := t.TempDir()
	h := Host{root: root}
	elsewhere := t.TempDir()
	target := filepath.Join(elsewhere, "file")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, target, filepath.Join(root, "file-link"))
	symlinkOrSkip(t, elsewhere, filepath.Join(root, "dir-link"))
	if _, err := h.ReadFile(hp("file-link")); !errors.Is(err, ErrLink) {
		t.Fatalf("read: got %v, want ErrLink", err)
	}
	if err := h.MkdirAll(hp("dir-link"), 0o700); !errors.Is(err, ErrLink) {
		t.Fatalf("mkdir: got %v, want ErrLink", err)
	}
	if info, err := h.Lstat(hp("file-link")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("lstat followed the link: %v, %v", info, err)
	}
	if err := h.RemoveAll(hp("dir-link")); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(target); string(data) != "keep" {
		t.Fatalf("link target changed to %q", data)
	}
}

func TestConcurrentMkdirAllAcceptsADirectoryCreatedMeanwhile(t *testing.T) {
	root := t.TempDir()
	for i := range 50 {
		dir := filepath.Join(root, strconv.Itoa(i), "state", "app")
		errs := make(chan error, 8)
		for range cap(errs) {
			go func() { errs <- (osOps{}).mkdirAll(dir, dirMode, true) }()
		}
		for range cap(errs) {
			if err := <-errs; err != nil {
				t.Fatal(err)
			}
		}
	}
}
