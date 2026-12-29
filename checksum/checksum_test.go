package checksum

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/local"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// spy is a host without some programs, and notes the files that are read through it.
type spy struct {
	fsys.FS
	lacks []string
	read  *[]string
	// before runs ahead of every program.
	before func(args []string)
}

func (s spy) Run(ctx context.Context, c fsys.Command) (int, error) {
	for _, program := range s.lacks {
		if slices.Contains(c.Args, program) {
			return 0, &fsys.Error{Op: fsys.OpRun, Path: program, Kind: fsys.ErrNotExist}
		}
	}
	if s.before != nil {
		s.before(c.Args)
	}
	return s.FS.Run(ctx, c)
}

func (s spy) Open(ctx context.Context, name string) (fsys.File, error) {
	*s.read = append(*s.read, path.Base(name))
	return s.FS.Open(ctx, name)
}

func sumOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func write(t *testing.T, name, text string) {
	t.Helper()
	if err := os.WriteFile(fsys.Native("", name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// device is the way to this device.
func device(t *testing.T) *local.FS {
	t.Helper()
	files, err := local.New(local.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// awkward are names of files, as hard as this system takes them.
func awkward() []string {
	names := []string{"-c", "größe 1", " space", "empty"}
	if runtime.GOOS != "windows" {
		names = append(names, "back\\slash", "line\nbreak", "return\r", " space ", "*star", "$(id)'\"", "\\n")
	}
	for i := range 40 {
		names = append(names, strings.Repeat("x", i+1))
	}
	return names
}

// TestEveryWaySumsTheSame uses names a program writes in another way, or could take for an option.
func TestEveryWaySumsTheSame(t *testing.T) {
	dir := fsys.ParsePath(t.TempDir())
	names := awkward()
	var paths []string
	for _, name := range names {
		text := "content of " + name
		if name == "empty" {
			text = ""
		}
		write(t, path.Join(dir, name), text)
		paths = append(paths, path.Join(dir, name))
	}
	var read []string
	for way, files := range map[string]fsys.FS{
		"sha256sum": spy{FS: device(t), lacks: []string{"shasum"}, read: &read}, "shasum": spy{FS: device(t), lacks: []string{"sha256sum"}, read: &read},
		"no program": without{device(t)}, "local": device(t),
	} {
		t.Run(way, func(t *testing.T) {
			if _, remote := files.(spy); remote {
				if runtime.GOOS == "windows" {
					t.Skip("these programs are not those of Windows")
				}
				if _, err := exec.LookPath(way); err != nil {
					t.Skip("this device has no " + way)
				}
			}
			p := &jobs.Progress{}
			got, err := Sum(t.Context(), files, way != "local", paths, p)
			if err != nil || p.Failed() || len(read) > 0 {
				t.Fatalf("%v, failed %v, read here %q", err, p.Failed(), read)
			}
			for i, r := range got {
				want := sumOf("content of " + names[i])
				if names[i] == "empty" {
					want = sumOf("")
				}
				if r.Path != paths[i] || r.Sum != want || r.Err != nil {
					t.Errorf("%q gives %+v, want %s", names[i], r, want)
				}
			}
		})
	}
}

// without is a host without any program.
type without struct{ fsys.FS }

func (without) Run(_ context.Context, c fsys.Command) (int, error) {
	return 0, &fsys.Error{Op: fsys.OpRun, Path: c.Args[0], Kind: fsys.ErrNotExist}
}

// TestWhatTheProgramCannotRead is read here, where a way may have more rights.
func TestWhatTheProgramCannotRead(t *testing.T) {
	files := memfs.New()
	for _, name := range []string{"/a", "/b"} {
		if err := files.Create(t.Context(), name, 0o644, strings.NewReader("text of "+name)); err != nil {
			t.Fatal(err)
		}
	}
	files.Command = func(_ context.Context, c fsys.Command) (int, error) {
		if !slices.Contains(c.Args, "xargs") {
			_, err := c.Stdout.Write([]byte(ofNothing + "  /dev/null\n"))
			return 0, err
		}
		_, err := c.Stdout.Write([]byte(sumOf("text of /a") + " */a\nnonsense\n"))
		return 123, err
	}
	var read []string
	got, err := Sum(t.Context(), spy{FS: files, read: &read}, true, []string{"/a", "/b"}, &jobs.Progress{})
	if err != nil || got[0].Sum != sumOf("text of /a") || got[1].Sum != sumOf("text of /b") || !slices.Equal(read, []string{"b"}) {
		t.Errorf("got %+v, %v, read here %q", got, err, read)
	}
}

func TestChangedAndGone(t *testing.T) {
	for _, remote := range []bool{false, true} {
		dir := fsys.ParsePath(t.TempDir())
		name := func(s string) string { return path.Join(dir, s) }
		for _, s := range []string{"same", "grows", "goes"} {
			write(t, name(s), s)
		}
		if err := os.Mkdir(fsys.Native("", name("folder")), 0o755); err != nil {
			t.Fatal(err)
		}
		change := func() {
			write(t, name("grows"), "grows more")
			_ = os.Remove(fsys.Native("", name("goes")))
		}
		files := fsys.FS(changing{device(t), change})
		if remote {
			if files.Can(fsys.WindowsNames) {
				continue
			}
			files = spy{FS: device(t), read: &[]string{}, before: func([]string) { change() }}
		}
		p := &jobs.Progress{}
		got, err := Sum(t.Context(), files, remote, []string{name("same"), name("grows"), name("goes"), name("folder"), name("never")}, p)
		if err != nil || got[0].Sum != sumOf("same") || !p.Failed() {
			t.Fatalf("remote %v: %+v, %v", remote, got, err)
		}
		for i, want := range []error{fsys.ErrChanged, fsys.ErrNotExist, fsys.ErrUnsupported, fsys.ErrNotExist} {
			if r := got[i+1]; r.Sum != "" || !errors.Is(r.Err, want) {
				t.Errorf("remote %v: %+v, want %v", remote, r, want)
			}
		}
	}
}

// changing changes files before one is read.
type changing struct {
	fsys.FS
	change func()
}

func (c changing) Open(ctx context.Context, name string) (fsys.File, error) {
	if path.Base(name) == "same" {
		c.change()
	}
	return c.FS.Open(ctx, name)
}

func TestStopping(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	files := memfs.New()
	if err := files.Create(ctx, "/a", 0o644, strings.NewReader(strings.Repeat("x", 3*blockSize))); err != nil {
		t.Fatal(err)
	}
	files.Before = func(_ context.Context, op fsys.Op, _ string) error {
		if op == fsys.OpRead {
			stop()
		}
		return nil
	}
	if got, err := Sum(ctx, files, false, []string{"/a"}, &jobs.Progress{}); !errors.Is(err, context.Canceled) || got != nil {
		t.Errorf("got %+v, %v", got, err)
	}
}

// summer computes checksums itself, from the text each file should hold.
type summer struct {
	fsys.FS
	answer func(paths []string) ([]fsys.Sum, error)
}

func (s summer) Sums(_ context.Context, paths []string) ([]fsys.Sum, error) { return s.answer(paths) }

// honest answers as a way should.
func honest(paths []string) ([]fsys.Sum, error) {
	var out []fsys.Sum
	for _, name := range slices.Backward(paths) {
		out = append(out, fsys.Sum{Path: name, SHA256: sumOf("text of " + name)})
	}
	return out, nil
}

// filled is a host with some files, which counts what is opened and run.
func filled(t *testing.T, names ...string) (files *memfs.FS, opened, run *atomic.Int64) {
	t.Helper()
	files, opened, run = memfs.New(), &atomic.Int64{}, &atomic.Int64{}
	for _, name := range names {
		if err := files.Create(t.Context(), name, 0o644, strings.NewReader("text of "+name)); err != nil {
			t.Fatal(err)
		}
	}
	files.Before = func(_ context.Context, op fsys.Op, _ string) error {
		if op == fsys.OpOpen {
			opened.Add(1)
		}
		return nil
	}
	files.Command = func(context.Context, fsys.Command) (int, error) {
		run.Add(1)
		return 1, nil
	}
	return files, opened, run
}

func TestSummerReadsNothing(t *testing.T) {
	var names []string
	for i := range 2*perCall + 1 {
		names = append(names, fmt.Sprintf("/f%d", i))
	}
	for _, remote := range []bool{false, true} {
		files, opened, run := filled(t, names...)
		calls := 0
		way := summer{files, func(paths []string) ([]fsys.Sum, error) {
			calls++
			return honest(paths)
		}}
		p := &jobs.Progress{}
		asked := append(slices.Clone(names), names[0])
		got, err := Sum(t.Context(), way, remote, asked, p)
		if err != nil || p.Failed() || opened.Load() != 0 || run.Load() != 0 || calls != 3 {
			t.Fatalf("remote %v: %v, failed %v, %d opened, %d run, %d calls", remote, err, p.Failed(), opened.Load(), run.Load(), calls)
		}
		for i, r := range got {
			if r.Path != asked[i] || r.Sum != sumOf("text of "+asked[i]) || r.Err != nil {
				t.Errorf("remote %v: %+v", remote, r)
			}
		}
		var bytes int64
		for _, name := range asked {
			bytes += int64(len("text of " + name))
		}
		if p.Done() != bytes {
			t.Errorf("done %d of %d", p.Done(), bytes)
		}
	}
}

func TestSummerAnswersAreChecked(t *testing.T) {
	good := sumOf("text of /a")
	one := func(sum string) []fsys.Sum { return []fsys.Sum{{Path: "/a", SHA256: sum}} }
	failure := &fsys.Error{Op: fsys.OpRead, Path: "/a", Kind: fsys.ErrPermission}
	lost := &fsys.Error{Op: fsys.OpRead, Path: "/a", Kind: fsys.ErrDisconnected}
	for name, test := range map[string]struct {
		sums []fsys.Sum
		err  error
		want error
	}{
		"none":         {want: ErrAnswer},
		"empty":        {sums: one(""), want: ErrAnswer},
		"short":        {sums: one(good[1:]), want: ErrAnswer},
		"long":         {sums: one(good + "0"), want: ErrAnswer},
		"not hex":      {sums: one("g" + good[1:]), want: ErrAnswer},
		"upper case":   {sums: one(strings.ToUpper(good)), want: ErrAnswer},
		"other path":   {sums: []fsys.Sum{{Path: "/other", SHA256: good}}, want: ErrAnswer},
		"twice":        {sums: append(one(good), one(good)...), want: ErrAnswer},
		"file failed":  {sums: []fsys.Sum{{Path: "/a", SHA256: good, Err: failure}}, want: fsys.ErrPermission},
		"call failed":  {sums: one(good), err: lost, want: fsys.ErrDisconnected},
		"extra result": {sums: append(one(good), fsys.Sum{Path: "/other", SHA256: good})},
	} {
		t.Run(name, func(t *testing.T) {
			files, opened, run := filled(t, "/a")
			way := summer{files, func([]string) ([]fsys.Sum, error) { return test.sums, test.err }}
			p := &jobs.Progress{}
			got, err := Sum(t.Context(), way, true, []string{"/a"}, p)
			if err != nil || opened.Load() != 0 || run.Load() != 0 {
				t.Fatalf("%v, %d opened, %d run", err, opened.Load(), run.Load())
			}
			sum := good
			if test.want != nil {
				sum = ""
			}
			if r := got[0]; r.Sum != sum || !errors.Is(r.Err, test.want) || p.Failed() != (test.want != nil) {
				t.Errorf("got %+v, want %v", r, test.want)
			}
		})
	}
}

func TestSummerThatCannotAfterAll(t *testing.T) {
	no := &fsys.Error{Op: fsys.OpRead, Path: "/a", Kind: fsys.ErrUnsupported}
	for name, answer := range map[string]func([]string) ([]fsys.Sum, error){
		"call": func([]string) ([]fsys.Sum, error) { return nil, no },
		"file": func([]string) ([]fsys.Sum, error) {
			return []fsys.Sum{{Path: "/a", Err: no}, {Path: "/b", SHA256: sumOf("text of /b")}}, nil
		},
	} {
		for _, remote := range []bool{false, true} {
			files, opened, run := filled(t, "/a", "/b")
			got, err := Sum(t.Context(), summer{files, answer}, remote, []string{"/a", "/b"}, &jobs.Progress{})
			want := int64(1)
			if name == "call" {
				want = 2
			}
			if err != nil || got[0].Sum != sumOf("text of /a") || got[1].Sum != sumOf("text of /b") || opened.Load() != want || (run.Load() > 0) != remote {
				t.Errorf("%s, remote %v: %+v, %v, %d opened, %d run", name, remote, got, err, opened.Load(), run.Load())
			}
		}
	}
}

func TestSummerChangedAndStopped(t *testing.T) {
	files, _, _ := filled(t, "/a")
	way := summer{files, func(paths []string) ([]fsys.Sum, error) {
		if err := files.SetModTime(t.Context(), "/a", time.Unix(1, 0)); err != nil {
			t.Error(err)
		}
		return honest(paths)
	}}
	got, err := Sum(t.Context(), way, false, []string{"/a"}, &jobs.Progress{})
	if err != nil || got[0].Sum != "" || !errors.Is(got[0].Err, fsys.ErrChanged) {
		t.Errorf("changed: %+v, %v", got, err)
	}

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	way.answer = func(paths []string) ([]fsys.Sum, error) {
		stop()
		return honest(paths)
	}
	if got, err := Sum(ctx, way, false, []string{"/a"}, &jobs.Progress{}); !errors.Is(err, context.Canceled) || got != nil {
		t.Errorf("stopped: %+v, %v", got, err)
	}
}

// TestProgramThatNeverEnds holds no more than a line of what a host writes without an end.
func TestProgramThatNeverEnds(t *testing.T) {
	for name, out := range map[string]io.Writer{"lines": &lines{take: func(string) {}}, "one file": &bounded{}} {
		var err error
		for i := 0; i <= maxLine/4096 && err == nil; i++ {
			_, err = out.Write(make([]byte, 4096))
		}
		if !errors.Is(err, io.ErrShortBuffer) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
