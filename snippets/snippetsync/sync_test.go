package snippetsync

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

// newRemote returns the path of an empty repository on this device.
func newRemote(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "remote.git")
	git(t, filepath.Dir(dir), "init", "--quiet", "--bare", "-b", "main", dir)
	return dir
}

// item is a file in a commit. An empty mode is an ordinary file, and gone takes it away.
type item struct{ path, content, mode string }

const gone = "gone"

// publish makes a commit on the branch main of the remote as another person does, with any name and mode.
func publish(t *testing.T, remote string, files ...item) {
	t.Helper()
	var in strings.Builder
	in.WriteString("feature done\ncommit refs/heads/main\ncommitter Eve <eve@example.com> 1700000000 +0000\ndata 4\nmore\n")
	if _, err := tryGit(remote, "rev-parse", "--verify", "main"); err == nil {
		in.WriteString("from refs/heads/main^0\n")
	}
	for _, f := range files {
		switch f.mode {
		case gone:
			fmt.Fprintf(&in, "D %s\n", strconv.Quote(f.path))
		case "160000":
			fmt.Fprintf(&in, "M 160000 %s %s\n", f.content, strconv.Quote(f.path))
		default:
			mode := f.mode
			if mode == "" {
				mode = modeFile
			}
			fmt.Fprintf(&in, "M %s inline %s\ndata %d\n%s\n", mode, strconv.Quote(f.path), len(f.content), f.content)
		}
	}
	in.WriteString("done\n")
	// Where the file system takes them for the same, fast-import would too, and drop one of two names.
	cmd := exec.Command("git", "-c", "core.protectNTFS=false", "-c", "core.protectHFS=false", "-c", "core.ignoreCase=false", "fast-import", "--quiet")
	cmd.Dir, cmd.Stdin = remote, strings.NewReader(in.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// device returns a folder with one source at the address.
func device(t *testing.T, e Entry) (*Folder, *snippets.Source) {
	t.Helper()
	f := newFolder(t)
	s, err := f.Source(e.Name)
	if err := errors.Join(err, f.Add(e)); err != nil {
		t.Fatal(err)
	}
	return f, s
}

func syncs(t *testing.T, f *Folder, name string, want error) {
	t.Helper()
	if err := f.Sync(t.Context(), name); !errors.Is(err, want) {
		t.Fatalf("%v, not %v", err, want)
	}
}

func stateOf(t *testing.T, f *Folder, name string) State {
	t.Helper()
	// Another program, or the same after a restart, knows as much.
	f, err := New(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := f.State(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func upToDate(t *testing.T, f *Folder, name string, access Access) {
	t.Helper()
	if st := stateOf(t, f, name); st.Err != nil || st.Pending || st.Transferred.IsZero() || st.Access != access {
		t.Fatalf("%+v", st)
	}
}

// inFolder returns the files of a source but for the repository and the folder for the work.
func inFolder(t *testing.T, s *snippets.Source) []string {
	t.Helper()
	var found []string
	if err := filepath.WalkDir(s.Dir(), func(path string, d fs.DirEntry, err error) error {
		at, _ := filepath.Rel(s.Dir(), path)
		switch at = filepath.ToSlash(at); {
		case err != nil:
			return err
		case at == gitFolder, at == snippets.WorkFolder:
			return fs.SkipDir
		case !d.IsDir():
			found = append(found, at)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return found
}

const snippetText = "name: x\ntext: echo\n"

func TestTwoDevices(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	a, sa := started(t)
	add(t, sa, "one")
	write(t, filepath.Join(sa.Dir(), "README.md"), "mine\r\n")
	write(t, filepath.Join(sa.Dir(), ".gitattributes"), "*.ps1 working-tree-encoding=UTF-16LE eol=crlf\n")
	write(t, filepath.Join(sa.Dir(), "scripts", "a.ps1"), "a\x00\r\x00\n\x00")
	write(t, filepath.Join(sa.Dir(), "scripts", "run"), "x")
	if err := os.Chmod(filepath.Join(sa.Dir(), "scripts", "run"), 0o700); err != nil {
		t.Fatal(err)
	}
	if st := stateOf(t, a, "own"); st.Address != "" || st.Pending || st.Err != nil {
		t.Errorf("%+v", st)
	}
	syncs(t, a, "own", ErrNoRemote)
	if err := a.Connect(t.Context(), "own", remote); err != nil {
		t.Fatal(err)
	}
	upToDate(t, a, "own", Write)
	if err := a.Connect(t.Context(), "own", newRemote(t)); !errors.Is(err, ErrHasRemote) {
		t.Error(err)
	}

	b, sb := device(t, Entry{Name: "mine", Own: true})
	if err := b.Connect(t.Context(), "mine", remote); err != nil {
		t.Fatal(err)
	}
	upToDate(t, b, "mine", Write)
	files := []string{".gitattributes", "README.md", snippets.SourceFile, "scripts/a.ps1", "scripts/run", "snippets/one.yaml"}
	if got := inFolder(t, sb); !slices.Equal(got, files) {
		t.Fatalf("%q", got)
	}
	for _, name := range files {
		if got, want := read(t, filepath.Join(sb.Dir(), name)), read(t, filepath.Join(sa.Dir(), name)); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	if info, err := os.Stat(filepath.Join(sb.Dir(), "scripts", "run")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Error(info.Mode(), err)
	}
	if got := git(t, sb.Dir(), "status", "--porcelain"); got != "" {
		t.Errorf("a person sees %q", got)
	}

	// One device changes, adds and deletes, also with a folder in the place of a file. Another one changes capital letters.
	if err := errors.Join(os.Remove(filepath.Join(sb.Dir(), "snippets", "one.yaml")), os.Remove(filepath.Join(sb.Dir(), "scripts", "run"))); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(sb.Dir(), "scripts", "run", "x"), "x")
	add(t, sb, "two")
	if st := stateOf(t, b, "mine"); !st.Pending || st.Err != nil {
		t.Errorf("%+v", st)
	}
	syncs(t, b, "mine", nil)
	upToDate(t, b, "mine", Write)
	publish(t, remote, item{path: "README.md", mode: gone}, item{path: "ReadMe.md", content: "mine"})
	syncs(t, b, "mine", nil)
	syncs(t, a, "own", nil)
	upToDate(t, a, "own", Write)
	if got, want := inFolder(t, sa), inFolder(t, sb); !slices.Equal(got, want) || !slices.Contains(got, "ReadMe.md") || !slices.Contains(got, "scripts/run/x") {
		t.Errorf("%q instead of %q", got, want)
	}
	if got := git(t, sa.Dir(), "status", "--porcelain"); got != "" {
		t.Errorf("a person sees %q", got)
	}
}

func TestSourceOfOthers(t *testing.T) {
	ran := filepath.ToSlash(filepath.Join(t.TempDir(), "ran"))
	isolate(t, person+fmt.Sprintf("[filter \"evil\"]\n\tsmudge = \"echo >'%s'; cat\"\n\tclean = \"echo >'%s'; cat\"\n\trequired = true\n", ran, ran))
	remote := newRemote(t)
	secret := filepath.ToSlash(filepath.Join(t.TempDir(), "secret"))
	write(t, secret, "secret")
	hostile := []item{
		{path: snippets.SourceFile, content: "name: Team\n"}, {path: "snippets/a.yaml", content: snippetText}, {path: "scripts/run.sh", content: "#!/bin/sh\r\n", mode: modeProgram},
		{path: "snippets/deep/b.yaml", content: snippetText}, {path: "README.md", content: "x"}, {path: "AGENTS.md", content: "x"}, {path: "CLAUDE.md", content: "x"},
		{path: ".github/workflows/x.yml", content: "x"}, {path: ".gitattributes", content: "* text eol=crlf filter=evil working-tree-encoding=UTF-16\n"},
		{path: "scripts/.gitattributes", content: "* filter=evil\n"}, {path: ".gitignore", content: "*\n"}, {path: ".gitmodules", content: "[submodule \"m\"]\n\tpath = scripts/m\n\turl = https://example.com/m\n"},
		{path: "scripts/m", content: strings.Repeat("1", 40), mode: "160000"}, {path: "snippets/out", content: filepath.Dir(secret), mode: modeLink},
		{path: "scripts/secret", content: secret, mode: modeLink}, {path: "snippets/A.yaml", content: "x"}, {path: "snippets/aux.yaml", content: "x"},
		{path: "snippets/c:d.yaml", content: "x"}, {path: "scripts/GIT~1/config", content: "x"}, {path: "scripts/AGENTS.md", content: "x"},
		{path: snippets.WorkFolder + "/moving", content: "x"}, {path: "hooks/post-checkout", content: "#!/bin/sh\necho >'" + ran + "'\n", mode: modeProgram},
		{path: "scripts/large", content: strings.Repeat("x", maxForeignFile+1)},
	}
	publish(t, remote, hostile...)
	f, s := device(t, Entry{Name: "team", Address: remote})
	if st := stateOf(t, f, "team"); !errors.Is(st.Err, ErrNoRepository) || st.Pending {
		t.Errorf("%+v", st)
	}
	syncs(t, f, "team", nil)
	upToDate(t, f, "team", Write)
	want := []string{snippets.SourceFile, "scripts/run.sh", "snippets/A.yaml", "snippets/deep/b.yaml"}
	if got := inFolder(t, s); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := read(t, filepath.Join(s.Dir(), "scripts", "run.sh")); got != "#!/bin/sh\r\n" {
		t.Errorf("%q", got)
	}
	left := []string{"scripts/.gitattributes", "scripts/AGENTS.md", "scripts/GIT~1/config", "scripts/large", "scripts/m", "scripts/secret",
		"snippets/a.yaml", "snippets/aux.yaml", "snippets/c:d.yaml", "snippets/out"}
	if got := stateOf(t, f, "team").LeftOut; !slices.Equal(got, left) {
		t.Errorf("%q", got)
	}
	if runtime.GOOS != "windows" { // Git there reads no such names
		if got := git(t, s.Dir(), "status", "--porcelain"); got != "" {
			t.Errorf("a person sees %q", got)
		}
	}

	// What is changed here goes to the remote, and nothing else does.
	changed := func(want ...string) {
		t.Helper()
		before := git(t, remote, "rev-parse", "main")
		syncs(t, f, "team", nil)
		upToDate(t, f, "team", Write)
		if got := strings.Fields(git(t, remote, "diff-tree", "-r", "--name-status", before, "main")); !slices.Equal(got, want) {
			t.Errorf("%q changed", got)
		}
	}
	add(t, s, "new")
	write(t, filepath.Join(s.Dir(), "README.md"), "by hand")
	write(t, filepath.Join(s.Dir(), "notes"), "by hand")
	write(t, filepath.Join(s.Dir(), "scripts", ".env"), "by hand")
	if err := os.Remove(filepath.Join(s.Dir(), "snippets", "deep", "b.yaml")); err != nil {
		t.Fatal(err)
	}
	changed("D", "snippets/deep/b.yaml", "A", "snippets/new.yaml")
	// Even if the index with its marks is lost, and with a system that does not tell programs from other files.
	git(t, s.Dir(), "config", "core.fileMode", "false")
	if err := os.Remove(filepath.Join(s.Dir(), gitIndex)); err != nil {
		t.Fatal(err)
	}
	add(t, s, "more")
	changed("A", "snippets/more.yaml")
	if got := read(t, filepath.Join(s.Dir(), "README.md")); got != "by hand" {
		t.Errorf("%q", got)
	}

	// The remote goes on, and what stood in the way of another file is gone.
	publish(t, remote, item{path: "README.md", content: "y"}, item{path: "snippets/A.yaml", mode: gone}, item{path: "scripts/run.sh", content: "2"},
		item{path: "scripts/secret", content: "now a file"})
	syncs(t, f, "team", nil)
	want = []string{"README.md", "notes", snippets.SourceFile, "scripts/.env", "scripts/run.sh", "scripts/secret", "snippets/a.yaml", "snippets/more.yaml", "snippets/new.yaml"}
	if got := inFolder(t, s); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := read(t, secret) + read(t, filepath.Join(s.Dir(), "README.md")); got != "secretby hand" {
		t.Errorf("%q", got)
	}
	if _, err := os.Lstat(ran); err == nil {
		t.Error("something of the repository ran")
	}
}

func TestTreeThatNoGitTakes(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	publish(t, remote, item{path: "snippets/a.yaml", content: snippetText})
	f, s := device(t, Entry{Name: "team", Address: remote})
	syncs(t, f, "team", nil)
	blob := git(t, remote, "rev-parse", "main:snippets/a.yaml")
	tree := func(lines string) string {
		cmd := exec.Command("git", "mktree")
		cmd.Dir, cmd.Stdin = remote, strings.NewReader(lines)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	bad := tree("040000 tree " + tree("100644 blob "+blob+"\tconfig\n") + "\t.git\n")
	git(t, remote, "update-ref", "refs/heads/main", git(t, remote, "commit-tree", "-p", "main", "-m", "bad", bad))
	if err := f.Sync(t.Context(), "team"); err == nil || !strings.Contains(err.Error(), ".git/config") {
		t.Error(err)
	}
	if got := inFolder(t, s); !slices.Equal(got, []string{"snippets/a.yaml"}) {
		t.Errorf("%q", got)
	}
	if st := stateOf(t, f, "team"); st.Err == nil || st.Pending {
		t.Errorf("%+v", st)
	}
}

func TestVersionOfTheRemoteThatIsNotWritten(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	publish(t, remote, item{path: "snippets/a.yaml", content: snippetText})
	f, s := device(t, Entry{Name: "team", Address: remote})
	syncs(t, f, "team", nil)
	publish(t, remote, item{path: snippets.SourceFile, content: "version: 99\n"})
	var newer *snippets.NewerError
	if err := f.Sync(t.Context(), "team"); !errors.As(err, &newer) || newer.Found != 99 {
		t.Error(err)
	}
	publish(t, remote, item{path: snippets.SourceFile, content: "version: x\n"})
	var bad *snippets.FormatError
	if err := f.Sync(t.Context(), "team"); !errors.As(err, &bad) {
		t.Error(err)
	}
	if got := inFolder(t, s); !slices.Equal(got, []string{"snippets/a.yaml"}) {
		t.Errorf("%q", got)
	}
	publish(t, remote, item{path: snippets.SourceFile, content: "version: 1\n"})
	syncs(t, f, "team", nil)
	upToDate(t, f, "team", Write)
}

func TestNothingIsOverwritten(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	f, s := started(t)
	write(t, filepath.Join(s.Dir(), ".gitignore"), "private\n")
	write(t, filepath.Join(s.Dir(), "private"), "here only")
	write(t, filepath.Join(s.Dir(), "note"), "1")
	if err := f.Connect(t.Context(), "own", remote); err != nil {
		t.Fatal(err)
	}
	// A file that Git ignores stays, and the one of the remote does too.
	publish(t, remote, item{path: "private", content: "theirs"}, item{path: "private2", content: "theirs"})
	syncs(t, f, "own", nil)
	upToDate(t, f, "own", Write)
	if got := read(t, filepath.Join(s.Dir(), "private")); got != "here only" {
		t.Errorf("%q", got)
	}
	if st := stateOf(t, f, "own"); !slices.Equal(st.LeftOut, []string{"private"}) {
		t.Errorf("%+v", st)
	}
	add(t, s, "one")
	syncs(t, f, "own", nil)
	if got := git(t, remote, "cat-file", "blob", "main:private"); got != "theirs" {
		t.Errorf("%q", got)
	}

	// A change between the commit and the moment the files get their places.
	publish(t, remote, item{path: "a", content: "a"}, item{path: "note", content: "theirs"})
	m, err := f.member(t.Context(), "own")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.locked(t.Context(), func(root *os.Root, r *repo) error {
		tip, err := r.fetch(t.Context(), remote, "refs/heads/main")
		if err != nil {
			return err
		}
		index, err := lockIndex(t.Context(), root)
		if err != nil {
			return err
		}
		defer index.release()
		at, err := r.ready(t.Context(), root)
		if err != nil {
			return err
		}
		write(t, filepath.Join(s.Dir(), "note"), "2")
		return r.forward(t.Context(), root, index, at, tip)
	}); !errors.Is(err, errAgain) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(s.Dir(), "a")); err == nil || read(t, filepath.Join(s.Dir(), "note")) != "2" {
		t.Error("the folder is not as it was")
	}
	syncs(t, f, "own", nil)
	if one, two := read(t, filepath.Join(s.Dir(), "note")), read(t, filepath.Join(s.Dir(), "note-2")); one+two != "2theirs" && one+two != "theirs2" {
		t.Errorf("%q and %q", one, two)
	}
}

// A program that is killed leaves the journal and a part of the files.
func TestInterruptedForward(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	f, s := started(t)
	write(t, filepath.Join(s.Dir(), "change"), "1")
	write(t, filepath.Join(s.Dir(), "remove"), "1")
	write(t, filepath.Join(s.Dir(), "edited"), "1")
	if err := f.Connect(t.Context(), "own", remote); err != nil {
		t.Fatal(err)
	}
	publish(t, remote, item{path: "change", content: "2"}, item{path: "remove", mode: gone}, item{path: "edited", content: "2"}, item{path: "new/file", content: "2"},
		item{path: "x\ny", content: "left out"})
	m, err := f.member(t.Context(), "own")
	if err != nil {
		t.Fatal(err)
	}
	var tip string
	moved := func(finish bool) {
		t.Helper()
		if err := m.locked(t.Context(), func(root *os.Root, r *repo) error {
			var err error
			if tip, err = r.fetch(t.Context(), remote, "refs/heads/main"); err != nil {
				return err
			}
			index, err := lockIndex(t.Context(), root)
			if err != nil {
				return err
			}
			at, err := r.ready(t.Context(), root)
			if err != nil {
				return err
			}
			moves, absent, _, err := r.plan(t.Context(), at.commit, tip, at.index)
			if err != nil {
				return err
			}
			if !finish {
				moves = moves[1:]
			}
			_, err = r.put(t.Context(), root, moves, false)
			if err := errors.Join(err, writeJournal(root, at.commit, tip)); err != nil || !finish {
				return err // the lock of the index stays, as after a kill
			}
			if err := r.nextIndex(t.Context(), index, tip, absent); err != nil {
				return err
			}
			git(t, s.Dir(), "update-ref", "refs/heads/main", tip)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	moved(false)
	write(t, filepath.Join(s.Dir(), "edited"), "3")
	commit(t, f, true)
	if got := git(t, s.Dir(), "show", "--format=", "--name-status", "HEAD"); got != "M\tedited" {
		t.Errorf("%q", got)
	}
	if got := inFolder(t, s); !slices.Equal(got, []string{"change", "edited", "remove"}) {
		t.Errorf("%q", got)
	}
	git(t, s.Dir(), "reset", "--quiet", "--hard", "HEAD~1")
	moved(true)
	commit(t, f, false)
	if got := git(t, s.Dir(), "status", "--porcelain"); got != "" {
		t.Errorf("%q", got)
	}
	syncs(t, f, "own", nil)
	if got := inFolder(t, s); !slices.Equal(got, []string{"change", "edited", "new/file"}) {
		t.Errorf("%q", got)
	}
	if got := git(t, remote, "rev-parse", "main"); got != tip {
		t.Error("the remote changed")
	}
}

func TestRejectedChange(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	publish(t, remote, item{path: "snippets/a.yaml", content: snippetText})
	f, s := device(t, Entry{Name: "team", Address: remote})
	syncs(t, f, "team", nil)
	hook := filepath.Join(remote, "hooks", "pre-receive")
	write(t, hook, "#!/bin/sh\necho 'main is protected, see https://ada:hunter2@example.com/x?token=hunter2'\nexit 1\n")
	if err := os.Chmod(hook, 0o700); err != nil {
		t.Fatal(err)
	}
	add(t, s, "mine")
	syncs(t, f, "team", ErrRejected)
	st := stateOf(t, f, "team")
	if !errors.Is(st.Err, ErrRejected) || !st.Pending || st.Access != Write || !strings.Contains(st.Err.Error(), "main is protected") || strings.Contains(st.Err.Error(), "hunter2") {
		t.Errorf("%+v", st)
	}
	if c, err := s.Load(); err != nil || len(c.Snippets) != 2 {
		t.Error(c, err)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	syncs(t, f, "team", nil)
	upToDate(t, f, "team", Write)
}

func TestTwoFilledSides(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	publish(t, remote, item{path: "snippets/theirs.yaml", content: snippetText}, item{path: "snippets/mine.yaml", content: "name: mine\ntext: other\n"})
	f, s := started(t)
	add(t, s, "mine")
	if err := f.Connect(t.Context(), "own", remote); err != nil {
		t.Fatal(err)
	}
	upToDate(t, f, "own", Write)
	want := []string{snippets.SourceFile, "snippets/mine-2.yaml", "snippets/mine.yaml", "snippets/theirs.yaml"}
	if got := inFolder(t, s); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := strings.Fields(git(t, remote, "ls-tree", "-r", "--name-only", "main")); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	both(t, s, "mine", "echo mine", "other")
}

// both checks that the snippet id and its second version hold the two commands.
func both(t *testing.T, s *snippets.Source, id, one, two string) {
	t.Helper()
	c, err := s.Load()
	if err != nil || len(c.Problems) > 0 {
		t.Fatal(c.Problems, err)
	}
	found := map[string]snippets.Stored{}
	for _, sn := range c.Snippets {
		found[sn.ID] = sn
	}
	first, second := found[id], found[id+"-2"]
	if second.Name != first.Name+" (2)" || !(first.Command == one && second.Command == two || first.Command == two && second.Command == one) {
		t.Errorf("%+v and %+v", first, second)
	}
}

func edit(t *testing.T, s *snippets.Source, id, command string) {
	t.Helper()
	c, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(c.Snippets, func(sn snippets.Stored) bool { return sn.ID == id })
	sn := c.Snippets[at]
	sn.Command = command
	if _, err := s.Change(id, sn.Revision, sn.Snippet); err != nil {
		t.Fatal(err)
	}
}

func TestBothDevicesChangeTheSame(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	a, sa := started(t)
	for _, name := range []string{"changed", "deleted here", "deleted there"} {
		add(t, sa, name)
	}
	write(t, filepath.Join(sa.Dir(), "scripts", "run.sh"), "0")
	if err := a.Connect(t.Context(), "own", remote); err != nil {
		t.Fatal(err)
	}
	b, sb := device(t, Entry{Name: "own", Own: true, Address: remote})
	syncs(t, b, "own", nil)

	for _, d := range []struct {
		s                  *snippets.Source
		mark, gone, change string
	}{{sa, "a", "deleted-here", "deleted-there"}, {sb, "b", "deleted-there", "deleted-here"}} {
		edit(t, d.s, "changed", "echo "+d.mark)
		edit(t, d.s, d.change, "echo "+d.mark)
		if err := os.Remove(filepath.Join(d.s.Dir(), "snippets", d.gone+".yaml")); err != nil {
			t.Fatal(err)
		}
		if _, err := d.s.Add(snippets.Snippet{Name: "new", Command: "{{script:run.sh}} " + d.mark}); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(d.s.Dir(), "scripts", "run.sh"), d.mark)
	}
	syncs(t, a, "own", nil)

	// A program that is killed on the way to the merge leaves the journal and a part of the files.
	m, err := b.member(t.Context(), "own")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.locked(t.Context(), func(root *os.Root, r *repo) error {
		at, _, err := r.commit(t.Context(), root)
		if err != nil {
			return err
		}
		tip, err := r.fetch(t.Context(), remote, "refs/heads/main")
		if err != nil {
			return err
		}
		to, err := r.merge(t.Context(), root, at, tip)
		if err != nil {
			return err
		}
		if at, err = r.ready(t.Context(), root); err != nil {
			return err
		}
		moves, _, _, err := r.plan(t.Context(), at.commit, to, at.index)
		if err != nil || len(moves) < 4 {
			return fmt.Errorf("%d moves, %w", len(moves), err)
		}
		_, err = r.put(t.Context(), root, moves[2:], false)
		return errors.Join(err, writeJournal(root, at.commit, to))
	}); err != nil {
		t.Fatal(err)
	}
	syncs(t, b, "own", nil)
	upToDate(t, b, "own", Write)
	syncs(t, a, "own", nil)
	upToDate(t, a, "own", Write)

	files := []string{snippets.SourceFile, "scripts/run-2.sh", "scripts/run.sh", "snippets/changed-2.yaml", "snippets/changed.yaml",
		"snippets/deleted-here.yaml", "snippets/deleted-there.yaml", "snippets/new-2.yaml", "snippets/new.yaml"}
	for _, s := range []*snippets.Source{sa, sb} {
		if got := inFolder(t, s); !slices.Equal(got, files) {
			t.Fatalf("%q", got)
		}
		both(t, s, "changed", "echo a", "echo b")
	}
	for _, name := range files {
		if got, want := read(t, filepath.Join(sa.Dir(), name)), read(t, filepath.Join(sb.Dir(), name)); got != want {
			t.Errorf("%s: %q and %q", name, got, want)
		}
	}
	if read(t, filepath.Join(sa.Dir(), "scripts", "run.sh")) == "a" {
		both(t, sa, "new", "{{script:run.sh}} a", "{{script:run-2.sh}} b")
	} else {
		both(t, sa, "new", "{{script:run-2.sh}} a", "{{script:run.sh}} b")
	}
	if got := git(t, remote, "log", "-1", "--format=%s, %an, %p", "main"); !strings.HasPrefix(got, "Merge, with both versions of 3 files, Ada Example, ") || len(strings.Fields(got)) != 11 {
		t.Errorf("%q", got)
	}
	// Nothing more comes of it.
	tip := git(t, remote, "rev-parse", "main")
	syncs(t, b, "own", nil)
	if got := git(t, remote, "rev-parse", "main"); got != tip {
		t.Error("there is another commit")
	}
	if got := git(t, sb.Dir(), "status", "--porcelain"); got != "" {
		t.Errorf("a person sees %q", got)
	}
}

func TestMergeKeepsTheRestOfTheRemote(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	publish(t, remote, item{path: "snippets/a.yaml", content: snippetText}, item{path: "README.md", content: "1"}, item{path: "snippets/aux.yaml", content: "1"},
		item{path: "scripts/m", content: strings.Repeat("1", 40), mode: "160000"})
	f, s := device(t, Entry{Name: "team", Address: remote})
	syncs(t, f, "team", nil)
	edit(t, s, "a", "here")
	publish(t, remote, item{path: "snippets/a.yaml", content: "name: x\ntext: there\n"}, item{path: "README.md", content: "2"}, item{path: "AGENTS.md", content: "2"},
		item{path: "snippets/aux.yaml", content: "2"}, item{path: ".gitattributes", content: "* merge=union text eol=crlf\n"})
	before := git(t, remote, "rev-parse", "main")
	syncs(t, f, "team", nil)
	upToDate(t, f, "team", Write)
	both(t, s, "a", "here", "there")
	if got := inFolder(t, s); !slices.Equal(got, []string{"snippets/a-2.yaml", "snippets/a.yaml"}) {
		t.Errorf("%q", got)
	}
	got := strings.Fields(git(t, remote, "diff-tree", "-r", "--name-only", before, "main"))
	if slices.ContainsFunc(got, func(at string) bool { return !strings.HasPrefix(at, "snippets/a") || at == "snippets/aux.yaml" }) {
		t.Errorf("%q changed", got)
	}
}

// Two devices settled the same conflict, each for itself, and one went on.
func TestMergesThatCrossed(t *testing.T) {
	isolate(t, person)
	r := testRepo(t)
	root, err := os.OpenRoot(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := root.Mkdir(snippets.WorkFolder, 0o700); err != nil {
		t.Fatal(err)
	}
	// on makes a commit after another one.
	on := func(from string, files ...item) string {
		t.Helper()
		if from != "" {
			git(t, r.dir, "update-ref", "refs/heads/main", from)
		}
		publish(t, r.dir, files...)
		return git(t, r.dir, "rev-parse", "refs/heads/main")
	}
	merge := func(one, two string) string {
		t.Helper()
		out, err := r.merge(t.Context(), root, head{commit: one}, two)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	const at = "snippets/a.yaml"
	first := on("", item{path: at, content: snippetText}, item{path: "gone", content: "1"})
	x, y := on(first, item{path: at, content: "name: x\ntext: x\n"}), on(first, item{path: at, content: "name: x\ntext: y\n"})
	one, two := merge(x, y), merge(y, x)
	if got := git(t, r.dir, "diff", "--name-only", one, two); got != "" {
		t.Errorf("%q differs", got)
	}
	one = on(one, item{path: at, content: "name: x\ntext: z\n"}, item{path: "gone", mode: gone})
	if got := git(t, r.dir, "diff", "--name-only", one, merge(one, two)); got != "" {
		t.Errorf("%q differs", got)
	}
}

func TestDisconnectAndRemove(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	publish(t, remote, item{path: "snippets/a.yaml", content: snippetText}, item{path: "README.md", content: "x"})
	f, s := device(t, Entry{Name: "team", Address: remote})
	syncs(t, f, "team", nil)
	refuses := func(path string) {
		t.Helper()
		write(t, filepath.Join(s.Dir(), path), "x")
		if err := f.Remove(t.Context(), "team", false); !errors.Is(err, ErrNotTransferred) {
			t.Errorf("%s: %v", path, err)
		}
		if err := os.Remove(filepath.Join(s.Dir(), path)); err != nil {
			t.Error(err)
		}
	}
	refuses("notes")
	refuses("README.md")
	if err := f.Disconnect(t.Context(), "team"); err != nil {
		t.Fatal(err)
	}
	if entries, err := f.Load(); err != nil || entries[0].Address != "" {
		t.Error(entries, err)
	}
	// It stays a source of others, so a commit does not take the rest of the repository for deleted.
	add(t, s, "b")
	if made, err := f.Commit(t.Context(), "team"); err != nil || !made {
		t.Error(made, err)
	}
	if got := git(t, s.Dir(), "ls-tree", "-r", "--name-only", "HEAD"); !strings.HasPrefix(got, "README.md\n") {
		t.Errorf("%q", got)
	}
	if st := stateOf(t, f, "team"); st.Pending || st.Err != nil || st.Address != "" {
		t.Errorf("%+v", st)
	}
	if err := f.Remove(t.Context(), "team", false); !errors.Is(err, ErrNotTransferred) {
		t.Error(err)
	}
	if err := f.Connect(t.Context(), "team", remote); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(f.Add(Entry{Name: "own", Own: true}), f.Add(Entry{Name: "other", Address: "https://example.com/x"})); err != nil {
		t.Fatal(err)
	}
	if err := f.Remove(t.Context(), "own", true); !errors.Is(err, ErrOwn) {
		t.Error(err)
	}
	if err := errors.Join(f.Remove(t.Context(), "team", false), f.Remove(t.Context(), "other", false)); err != nil {
		t.Error(err)
	}
	if entries, err := f.Load(); err != nil || len(entries) != 1 {
		t.Error(entries, err)
	}
	if left, err := os.ReadDir(f.dir); err != nil || slices.ContainsFunc(left, func(e fs.DirEntry) bool { return strings.Contains(e.Name(), "team") }) {
		t.Error(left, err)
	}
	// What was never transferred goes only if the caller says so, also without Git.
	other, _ := f.Source("other")
	if err := f.Add(Entry{Name: "other", Address: "https://example.com/x"}); err != nil {
		t.Fatal(err)
	}
	add(t, other, "x")
	t.Setenv("PATH", t.TempDir())
	if err := f.Remove(t.Context(), "other", false); !errors.Is(err, ErrNotTransferred) || !errors.Is(err, ErrNoGit) {
		t.Error(err)
	}
	if err := f.Remove(t.Context(), "other", true); err != nil {
		t.Error(err)
	}
	if _, err := os.Lstat(other.Dir()); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
}

// Two programs transfer the same source at once, while a third one changes it and asks for the state.
func TestTransfersAtOnce(t *testing.T) {
	isolate(t, person)
	remote := newRemote(t)
	f, s := started(t)
	if err := f.Connect(t.Context(), "own", remote); err != nil {
		t.Fatal(err)
	}
	var running sync.WaitGroup
	for range 2 {
		running.Go(func() {
			if err := f.Sync(t.Context(), "own"); err != nil {
				t.Error(err)
			}
		})
	}
	for i := range 3 {
		add(t, s, fmt.Sprint("n", i))
	}
	running.Wait()
	syncs(t, f, "own", nil)
	if got := len(strings.Fields(git(t, remote, "ls-tree", "-r", "--name-only", "main"))); got != 4 {
		t.Errorf("%d files", got)
	}
	m, err := f.member(t.Context(), "own")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Locked(func(*os.Root) error {
		return m.alone(t.Context(), func() error {
			upToDate(t, f, "own", Write)
			ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			defer cancel()
			if err := f.Sync(ctx, "own"); !errors.Is(err, context.DeadlineExceeded) {
				t.Error(err)
			}
			return nil
		})
	}); err != nil {
		t.Error(err)
	}
	write(t, filepath.Join(s.Dir(), snippets.WorkFolder, lastFile), "{")
	if st := stateOf(t, f, "own"); st.Err == nil {
		t.Errorf("%+v", st)
	}
}

func TestLinksOfThePerson(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links do not come to a folder there")
	}
	isolate(t, person)
	remote := newRemote(t)
	publish(t, remote, item{path: "note", content: "x"}, item{path: "sub/inside", content: "../note", mode: modeLink}, item{path: "outside", content: "/etc/hosts", mode: modeLink},
		item{path: "module", content: strings.Repeat("1", 40), mode: "160000"})
	f, s := device(t, Entry{Name: "own", Own: true, Address: remote})
	syncs(t, f, "own", nil)
	if got := inFolder(t, s); !slices.Equal(got, []string{"note", "sub/inside"}) {
		t.Errorf("%q", got)
	}
	if target, err := os.Readlink(filepath.Join(s.Dir(), "sub", "inside")); err != nil || target != "../note" {
		t.Error(target, err)
	}
	// A folder takes the place of the link, and a link the place of the file.
	publish(t, remote, item{path: "sub/inside", mode: gone}, item{path: "sub/inside/a", content: "x"}, item{path: "note", content: "sub", mode: modeLink})
	add(t, s, "one")
	syncs(t, f, "own", nil)
	if got := inFolder(t, s); !slices.Equal(got, []string{"note", snippets.SourceFile, "snippets/one.yaml", "sub/inside/a"}) {
		t.Errorf("%q", got)
	}
	if err := os.Remove(filepath.Join(s.Dir(), "note")); err != nil {
		t.Fatal(err)
	}
	syncs(t, f, "own", nil)
	if got := git(t, remote, "ls-tree", "-r", "--name-only", "main"); got != strings.Join([]string{"module", "outside", snippets.SourceFile, "snippets/one.yaml", "sub/inside/a"}, "\n") {
		t.Errorf("%q", got)
	}
}

func TestUnsent(t *testing.T) {
	isolate(t, person)
	f, s := device(t, Entry{Name: "team", Address: newRemote(t)})
	syncs(t, f, "team", nil)
	if err := f.Unsent(t.Context(), "team"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(snippets.Snippet{Name: "Say hello", Command: "echo"}); err != nil {
		t.Fatal(err)
	}
	if err := f.Unsent(t.Context(), "team"); !errors.Is(err, ErrNotTransferred) {
		t.Error(err)
	}
}
