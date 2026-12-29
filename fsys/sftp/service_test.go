//go:build unix

package sftp

import (
	"context"
	"errors"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/fsystest"
	"github.com/castrowithcee/qatlas-kit/sudosftp"
)

func running(t *testing.T, d *device) io.ReadWriteCloser {
	t.Helper()
	s, err := d.Serve(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestContractOverAStream(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for name, commands := range map[string]bool{"with a runner": true, "without commands": false} {
		t.Run(name, func(t *testing.T) {
			fsystest.Run(t, func(t *testing.T) fsystest.Target {
				d := newDevice(t)
				o := Options{Stream: running(t, d)}
				if commands {
					o.Runner = d
				}
				out := target(t, d)
				f := open(t, o)
				t.Cleanup(f.Close)
				out.FS, out.Fill = f, fill
				return out
			})
		})
	}
}

// watched calls look before the first read of the content.
type watched struct {
	io.Reader
	look func()
}

func (w *watched) Read(p []byte) (int, error) {
	if w.look != nil {
		w.look()
		w.look = nil
	}
	return w.Reader.Read(p)
}

func TestTempPrefix(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	f := open(t, Options{Host: newDevice(t), TempPrefix: ".invented-"})
	defer f.Close()
	dir := t.TempDir()
	var seen []string
	content := &watched{Reader: strings.NewReader("x"), look: func() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Error(err)
		}
		for _, e := range entries {
			seen = append(seen, e.Name())
		}
	}}
	if err := f.Create(t.Context(), dir+"/file", 0o600, content); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(seen, func(name string) bool { return strings.HasPrefix(name, ".invented-") }) {
		t.Errorf("while writing the folder holds %q", seen)
	}
}

// starter stands in for the shell and sudo of a host: it says the word of the script and runs the service of this
// device with the rights of the user.
type starter struct{ d *device }

var mark = regexp.MustCompile(`(?m)^m='([A-Z2-7]+)''([A-Z2-7]+)'$`)

func (s starter) Start(ctx context.Context, script string, _ io.Writer) (io.ReadWriteCloser, error) {
	m := mark.FindStringSubmatch(script)
	if m == nil {
		return nil, errors.New("no mark in the script")
	}
	service, err := s.d.Serve(ctx)
	if err != nil {
		return nil, err
	}
	said := io.MultiReader(strings.NewReader("\n"+m[1]+m[2]+" ready\n"), service)
	return &stream{Reader: said, in: service.(*stream), stop: func() { _ = service.Close() }}, nil
}

func TestStreamOfSudo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	d := newDevice(t)
	s, err := sudosftp.Open(t.Context(), sudosftp.Options{
		Starter: starter{d},
		Ask:     func(context.Context, sudosftp.Question) ([]byte, error) { return nil, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	f := open(t, Options{Stream: s, Root: true})
	defer f.Close()
	path := t.TempDir() + "/file"
	if err := f.Create(t.Context(), path, 0o600, strings.NewReader("content")); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); string(got) != "content" {
		t.Errorf("the file holds %q, %v", got, err)
	}
	d.cut()
	if _, err := f.Stat(t.Context(), path); !errors.Is(err, fsys.ErrDisconnected) {
		t.Errorf("error %v", err)
	}
	if d.starts != 1 {
		t.Errorf("%d starts", d.starts)
	}
}
