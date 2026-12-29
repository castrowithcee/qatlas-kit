package extprogram

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/archive"
	"github.com/castrowithcee/qatlas-kit/filelock"
)

type entry struct {
	name, body, link string
	mode             int64
	kind             byte
}

var tool = entry{name: "bin/tool", body: "invented program", mode: 0o755}

func tarGz(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	w := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: e.mode, Typeflag: e.kind, Linkname: e.link, Size: int64(len(e.body))}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(w.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func zipped(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		mode, body := fs.FileMode(cmp.Or(e.mode, 0o644)), e.body
		if e.kind == tar.TypeSymlink {
			mode, body = fs.ModeSymlink|0o777, e.link
		}
		h.SetMode(mode)
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// serve answers every request with handler and describes a program whose archive has the content of data.
func serve(t *testing.T, data []byte, handler http.HandlerFunc) (Program, Options, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	if handler == nil {
		handler = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(data) }
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	sum := sha256.Sum256(data)
	p := Program{Name: "sample", Version: "1.0.0", Sources: map[Platform]Source{
		{runtime.GOOS, runtime.GOARCH}: {URL: server.URL + "/sample", SHA256: hex.EncodeToString(sum[:]), MaxBytes: 1 << 20, Path: "bin/tool"},
	}}
	return p, Options{HTTPClient: server.Client()}, &requests
}

func change(p Program, edit func(*Source)) Program {
	key := Platform{runtime.GOOS, runtime.GOARCH}
	s := p.Sources[key]
	edit(&s)
	p.Sources = map[Platform]Source{key: s}
	return p
}

// tree are all names below dir.
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(at string, _ fs.DirEntry, err error) error {
		if err == nil && at != dir {
			rel, _ := filepath.Rel(dir, at)
			names = append(names, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// wantNothing fails where more than the folder of the program and its lock is left.
func wantNothing(t *testing.T, dir string) {
	t.Helper()
	if got := tree(t, dir); len(got) > 0 && !slices.Equal(got, []string{"sample", "sample/.lock"}) {
		t.Errorf("left behind: %v", got)
	}
}

func refuse(t *testing.T, p Program, opts Options, want error) {
	t.Helper()
	dir := t.TempDir()
	if _, err := Ensure(t.Context(), dir, p, opts); !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
	wantNothing(t, dir)
}

func TestEnsure(t *testing.T) {
	for name, data := range map[string][]byte{
		"tar.gz": tarGz(t, entry{name: "./", kind: tar.TypeDir, mode: 0o755}, entry{name: "./bin/tool", body: tool.body, mode: 0o755}),
		"zip":    zipped(t, tool),
	} {
		t.Run(name, func(t *testing.T) {
			p, opts, requests := serve(t, data, nil)
			var done, total int64
			opts.Progress = func(d, all int64) { done, total = d, all }
			dir := t.TempDir()
			if _, found, err := Find(dir, p); found || err != nil || len(tree(t, dir)) != 0 {
				t.Fatalf("Find before: %v, %v, %v", found, err, tree(t, dir))
			}
			path, err := Ensure(t.Context(), dir, p, opts)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != tool.body {
				t.Errorf("program = %q, %v", got, err)
			}
			if done != int64(len(data)) || total != done {
				t.Errorf("progress %d of %d, want %d", done, total, len(data))
			}
			again, err := Ensure(t.Context(), dir, p, opts)
			found, ok, ferr := Find(dir, p)
			if err != nil || again != path || ferr != nil || !ok || found != path || requests.Load() != 1 {
				t.Errorf("second call: %q %v, Find %q %v %v, %d requests", again, err, found, ok, ferr, requests.Load())
			}
			if n := len(tree(t, filepath.Join(dir, "sample"))); n != 4 { // .lock, version, bin, tool
				t.Errorf("content: %v", tree(t, dir))
			}
		})
	}
}

func TestDescription(t *testing.T) {
	p, opts, requests := serve(t, []byte("x"), nil)
	edits := map[string]func(*Source){
		"http":     func(s *Source) { s.URL = "http://example.invalid/a" },
		"password": func(s *Source) { s.URL = "https://user:pw@example.invalid/a" },
		"limit":    func(s *Source) { s.MaxBytes = 0 },
		"absolute": func(s *Source) { s.Path = "/bin/tool" },
		"up":       func(s *Source) { s.Path = "../tool" },
		"dot":      func(s *Source) { s.Path = "./tool" },
		"slash":    func(s *Source) { s.Path = `bin\tool` },
		"empty":    func(s *Source) { s.Path = "" },
	}
	bad := map[string]Program{}
	for name, edit := range edits {
		bad[name] = change(p, edit)
	}
	for _, text := range []string{"", ".", "..", "a/b", `a\b`, "a.", "con", "nul.1", "a b", ".lock", strings.Repeat("a", 65)} {
		name, version := p, p
		name.Name, version.Version = text, text
		bad["name "+text], bad["version "+text] = name, version
	}
	for name, program := range bad {
		dir := t.TempDir()
		if _, err := Ensure(t.Context(), dir, program, opts); err == nil || len(tree(t, dir)) != 0 {
			t.Errorf("%s: %v, %v", name, err, tree(t, dir))
		}
	}
	for _, sum := range []string{"", "abc", strings.Repeat("g", 64)} {
		refuse(t, change(p, func(s *Source) { s.SHA256 = sum }), opts, ErrChecksum)
	}
	other := p
	other.Sources = nil
	refuse(t, other, opts, ErrPlatform)
	refuse(t, other, opts, errors.ErrUnsupported)
	if requests.Load() != 0 {
		t.Errorf("%d requests", requests.Load())
	}
}

func TestDownloadRefused(t *testing.T) {
	data := tarGz(t, tool)
	p, opts, _ := serve(t, data, nil)
	refuse(t, change(p, func(s *Source) { s.SHA256 = strings.Repeat("0", 64) }), opts, ErrChecksum)
	refuse(t, change(p, func(s *Source) { s.MaxBytes = int64(len(data)) - 1 }), opts, ErrArchive)

	chunked, copts, _ := serve(t, data, func(w http.ResponseWriter, _ *http.Request) {
		w.(http.Flusher).Flush()
		_, _ = w.Write(data)
	})
	refuse(t, change(chunked, func(s *Source) { s.MaxBytes = 8 }), copts, ErrArchive)

	status, sopts, _ := serve(t, data, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	refuse(t, status, sopts, ErrNetwork)
	refuse(t, change(p, func(s *Source) { s.URL = "https://127.0.0.1:1/a" }), opts, ErrNetwork)
}

func TestRedirect(t *testing.T) {
	data := tarGz(t, tool)
	var target atomic.Value
	p, opts, requests := serve(t, data, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			_, _ = w.Write(data)
			return
		}
		http.Redirect(w, r, target.Load().(string), http.StatusFound)
	})
	follow := func(*http.Request, []*http.Request) error { return nil }
	opts.HTTPClient.CheckRedirect = follow

	target.Store("/moved")
	refuse(t, p, opts, ErrNetwork) // no host is named
	opts.RedirectHosts = []string{"127.0.0.1"}
	for _, to := range []string{"http://127.0.0.1/moved", "https://other.invalid/moved"} {
		target.Store(to)
		before := requests.Load()
		refuse(t, p, opts, ErrNetwork)
		if requests.Load() != before+1 {
			t.Errorf("%s was followed", to)
		}
	}
	target.Store("/moved")
	if _, err := Ensure(t.Context(), t.TempDir(), p, opts); err != nil {
		t.Fatal(err)
	}
	if opts.HTTPClient.CheckRedirect == nil || opts.HTTPClient.CheckRedirect(nil, nil) != nil {
		t.Error("the client was changed")
	}
}

func TestStall(t *testing.T) {
	old := stallTimeout
	stallTimeout = 100 * time.Millisecond
	t.Cleanup(func() { stallTimeout = old })
	p, opts, _ := serve(t, nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("some"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	refuse(t, p, opts, ErrNetwork)
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// endOnAbort brings a few bytes and then, once ctx has ended, a clean end instead of an error.
type endOnAbort struct {
	ctx  context.Context
	sent bool
}

func (b *endOnAbort) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		return copy(p, "some"), nil
	}
	<-b.ctx.Done()
	return 0, io.EOF
}

func (b *endOnAbort) Close() error { return nil }

func TestAbortEndsBody(t *testing.T) {
	p, _, _ := serve(t, nil, nil)
	opts := Options{HTTPClient: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, ContentLength: -1, Body: &endOnAbort{ctx: r.Context()}, Request: r}, nil
	})}}
	t.Run("stall", func(t *testing.T) {
		old := stallTimeout
		stallTimeout = 20 * time.Millisecond
		t.Cleanup(func() { stallTimeout = old })
		refuse(t, p, opts, ErrNetwork)
	})
	stopped := func(t *testing.T, ctx context.Context, opts Options, want error) {
		t.Helper()
		dir := t.TempDir()
		_, err := Ensure(ctx, dir, p, opts)
		if !errors.Is(err, want) || errors.Is(err, ErrNetwork) || errors.Is(err, ErrChecksum) {
			t.Errorf("error = %v, want %v", err, want)
		}
		wantNothing(t, dir)
	}
	t.Run("canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		opts := opts
		opts.Progress = func(int64, int64) { cancel() }
		stopped(t, ctx, opts, context.Canceled)
	})
	t.Run("deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		stopped(t, ctx, opts, context.DeadlineExceeded)
	})
}

func TestArchiveRefused(t *testing.T) {
	link := func(name, to string) entry { return entry{name: name, link: to, kind: tar.TypeSymlink} }
	with := func(more ...entry) []entry { return append([]entry{tool}, more...) }
	cases := map[string][]entry{
		"up":           with(entry{name: "../evil", body: "x"}),
		"inner up":     with(entry{name: "a/../evil", body: "x"}),
		"absolute":     with(entry{name: "/evil", body: "x"}),
		"backslash":    with(entry{name: `a\b`, body: "x"}),
		"double slash": with(entry{name: "a//b", body: "x"}),
		"dot inside":   with(entry{name: "a/./b", body: "x"}),
		"two dots":     with(entry{name: "././b", body: "x"}),
		"duplicate":    with(tool),
		"same name":    with(entry{name: "./bin/tool", body: "x"}),
		"link out":     with(link("out", "../outside")),
		"link away":    with(link("out", "/etc/hosts")),
		"no program":   {{name: "bin/other", body: "x", mode: 0o755}},
		"folder":       {{name: "bin/tool/x", body: "x"}},
	}
	for name, entries := range cases {
		for kind, data := range map[string][]byte{"tar.gz": tarGz(t, entries...), "zip": zipped(t, entries...)} {
			t.Run(name+" "+kind, func(t *testing.T) {
				p, opts, _ := serve(t, data, nil)
				refuse(t, p, opts, ErrArchive)
			})
		}
	}
	plain := tarGz(t, tool)
	gz, err := gzip.NewReader(bytes.NewReader(plain))
	if err != nil {
		t.Fatal(err)
	}
	bare, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	others := map[string][]byte{
		"bare tar":   bare,
		"no archive": []byte("invented text"),
		"cut":        plain[:len(plain)/2],
		"device":     tarGz(t, tool, entry{name: "pipe", kind: tar.TypeFifo}),
	}
	if runtime.GOOS != "windows" {
		others["not executable"] = tarGz(t, entry{name: "bin/tool", body: "x"})
	}
	for name, data := range others {
		t.Run(name, func(t *testing.T) {
			p, opts, _ := serve(t, data, nil)
			refuse(t, p, opts, ErrArchive)
		})
	}
}

func TestRelativeLink(t *testing.T) {
	if err := os.Symlink("x", filepath.Join(t.TempDir(), "link")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	entries := []entry{tool, {name: "lib/cli.js", body: "script"}, {name: "bin/helper", link: "../lib/cli.js", kind: tar.TypeSymlink}}
	for kind, data := range map[string][]byte{"tar.gz": tarGz(t, entries...), "zip": zipped(t, entries...)} {
		p, opts, _ := serve(t, data, nil)
		path, err := Ensure(t.Context(), t.TempDir(), p, opts)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if got, err := os.ReadFile(filepath.Join(filepath.Dir(path), "helper")); err != nil || string(got) != "script" {
			t.Errorf("%s: %q, %v", kind, got, err)
		}
	}
}

func TestStopped(t *testing.T) {
	data := tarGz(t, tool, entry{name: "a", body: "x"}, entry{name: "b", body: "x"})

	t.Run("unpacking", func(t *testing.T) {
		p, opts, _ := serve(t, data, nil)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		unpackProgress = func(archive.Progress) { cancel() }
		t.Cleanup(func() { unpackProgress = nil })
		dir := t.TempDir()
		if _, err := Ensure(ctx, dir, p, opts); !errors.Is(err, context.Canceled) || errors.Is(err, ErrArchive) {
			t.Errorf("error = %v", err)
		}
		wantNothing(t, dir)
	})
	t.Run("downloading", func(t *testing.T) {
		p, opts, _ := serve(t, data, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(data[:4])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		})
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		opts.Progress = func(int64, int64) { cancel(errors.New("invented cause")) }
		dir := t.TempDir()
		if _, err := Ensure(ctx, dir, p, opts); !errors.Is(err, context.Canceled) || errors.Is(err, ErrNetwork) {
			t.Errorf("error = %v", err)
		}
		wantNothing(t, dir)
	})
	t.Run("waiting for the lock", func(t *testing.T) {
		p, opts, requests := serve(t, data, nil)
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "sample"), 0o755); err != nil {
			t.Fatal(err)
		}
		held, err := os.OpenFile(filepath.Join(dir, "sample", lockName), os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = held.Close() }()
		if err := filelock.Lock(held); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		if _, err := Ensure(ctx, dir, p, opts); !errors.Is(err, context.DeadlineExceeded) || requests.Load() != 0 {
			t.Errorf("error = %v, %d requests", err, requests.Load())
		}
		if err := filelock.Unlock(held); err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithTimeout(t.Context(), time.Minute)
		defer stop()
		if _, err := Ensure(ctx, dir, p, opts); err != nil {
			t.Errorf("after the release: %v", err)
		}
	})
}

func TestAtOnce(t *testing.T) {
	data := tarGz(t, tool)
	p, opts, requests := serve(t, data, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(50 * time.Millisecond)
		_, _ = w.Write(data)
	})
	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if _, err := Ensure(t.Context(), dir, p, opts); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if requests.Load() != 1 {
		t.Errorf("%d requests", requests.Load())
	}
}

func TestVersions(t *testing.T) {
	// A folder without write permission must not keep a version from being removed.
	data := tarGz(t, tool, entry{name: "fixed", kind: tar.TypeDir, mode: 0o555}, entry{name: "fixed/a", body: "x"})
	p, opts, _ := serve(t, data, nil)
	dir := t.TempDir()
	older := p
	older.Version = "0.9.0"
	for _, program := range []Program{older, p} {
		if _, err := Ensure(t.Context(), dir, program, opts); err != nil {
			t.Fatal(err)
		}
	}
	home := filepath.Join(dir, "sample")
	if err := errors.Join(
		os.Mkdir(filepath.Join(home, "notes"), 0o755),
		os.Mkdir(filepath.Join(home, tempPrefix+"crashed"), 0o700),
		os.WriteFile(filepath.Join(home, "1.0-0123456789abcdef"), nil, 0o600),
	); err != nil {
		t.Fatal(err)
	}
	if err := RemoveOthers(t.Context(), dir, p); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	kept := "1.0.0-" + p.Sources[Platform{runtime.GOOS, runtime.GOARCH}].SHA256[:16]
	if want := []string{".lock", "1.0-0123456789abcdef", kept, "notes"}; !slices.Equal(names, want) {
		t.Errorf("left: %v, want %v", names, want)
	}
	// Another checksum is another folder.
	if _, found, err := Find(dir, change(p, func(s *Source) { s.SHA256 = strings.Repeat("1", 64) })); found || err != nil {
		t.Errorf("Find with another checksum: %v, %v", found, err)
	}
	// A damaged version is laid down again.
	path, _, _ := Find(dir, p)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := Find(dir, p); found {
		t.Error("a version without its program counts")
	}
	if _, err := Ensure(t.Context(), dir, p, opts); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	if err := RemoveOthers(t.Context(), empty, p); err != nil || len(tree(t, empty)) != 0 {
		t.Errorf("RemoveOthers without anything: %v, %v", err, tree(t, empty))
	}
	// Leave nothing that keeps the cleanup of the test from its work.
	if err := removeTree(home); err != nil {
		t.Fatal(err)
	}
}

func TestErrorKinds(t *testing.T) {
	full := &fs.PathError{Op: "write", Path: "x", Err: syscall.ENOSPC}
	if err := broken(full); !errors.Is(err, ErrStorage) || errors.Is(err, ErrArchive) {
		t.Errorf("full disk: %v", err)
	}
	if err := broken(&fs.PathError{Op: "create", Path: "x", Err: fs.ErrExist}); !errors.Is(err, ErrArchive) {
		t.Errorf("taken name: %v", err)
	}
	// A folder that is a file cannot hold the program.
	p, opts, _ := serve(t, []byte("x"), nil)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Ensure(t.Context(), file, p, opts); !errors.Is(err, ErrStorage) {
		t.Errorf("error = %v", err)
	}
}
