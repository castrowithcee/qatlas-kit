package sftp

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
)

func TestOptions(t *testing.T) {
	host := script{}
	pipe := &stream{stop: func() { t.Error("a refused stream was closed") }}
	for what, o := range map[string]Options{
		"nothing": {}, "both": {Host: host, Stream: pipe}, "a runner beside a host": {Host: host, Runner: host},
		"root beside a host": {Host: host, Root: true}, "a visible prefix": {Stream: pipe, TempPrefix: "seen-"},
		"a prefix with a path": {Host: host, TempPrefix: "./x/"},
	} {
		if _, err := New(o); !errors.Is(err, fsys.ErrInvalid) {
			t.Errorf("%s: error %v", what, err)
		}
	}
}

// given is a stream of an in-process service that greets and then answers nothing. asked closes with its first
// request, and cut ends the service.
func given(t *testing.T) (s io.ReadWriteCloser, asked <-chan struct{}, cut func()) {
	t.Helper()
	got, done := make(chan struct{}), make(chan struct{})
	s, err := script{answer: func(byte, int) (byte, []byte) {
		close(got)
		<-done
		return typeStatus, nil
	}}.Serve(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { close(done) })
	return s, got, func() { _ = s.Close() }
}

func TestStreamEndsDuringACall(t *testing.T) {
	calls := map[string]func(context.Context, *FS) error{
		"stat": func(ctx context.Context, f *FS) error { _, err := f.Stat(ctx, "/x"); return err },
		"list": func(ctx context.Context, f *FS) error { _, err := f.List(ctx, "/x"); return err },
		"create": func(ctx context.Context, f *FS) error {
			return f.Create(ctx, "/x", 0o600, strings.NewReader("content"))
		},
	}
	for what, call := range calls {
		s, asked, cut := given(t)
		f := open(t, Options{Stream: s})
		ctx, cancel := context.WithTimeout(t.Context(), testwait.Scaled(time.Minute))
		got := make(chan error, 1)
		go func() { got <- call(ctx, f) }()
		<-asked
		cut()
		if err := <-got; !errors.Is(err, fsys.ErrDisconnected) {
			t.Errorf("%s in progress: error %v", what, err)
		}
		if err := call(ctx, f); !errors.Is(err, fsys.ErrDisconnected) {
			t.Errorf("%s afterwards: error %v", what, err)
		}
		cancel()
		f.Close()
	}
}

// A call that is given up while the service has not greeted yet leaves the stream alone, and Close closes it.
func TestSilentStream(t *testing.T) {
	answers, out := io.Pipe()
	_, in := io.Pipe()
	closed := make(chan struct{})
	f := open(t, Options{Stream: &stream{Reader: answers, in: in, stop: func() {
		close(closed)
		_ = out.Close()
		_ = in.Close()
	}}})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := f.Stat(ctx, "/x"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error %v", err)
	}
	select {
	case <-closed:
		t.Fatal("giving up a call closed the stream")
	default:
	}
	f.Close()
	<-closed
	if _, err := f.Stat(t.Context(), "/x"); !errors.Is(err, fsys.ErrDisconnected) {
		t.Errorf("after Close: error %v", err)
	}
}

func TestRootRefusesOwnRights(t *testing.T) {
	s, _, _ := given(t)
	f := open(t, Options{Stream: s, Root: true})
	defer f.Close()
	if !f.Root() || f.Can(fsys.CanRoot) || f.Can(fsys.CanRun) {
		t.Errorf("root %v, more rights %v, commands %v", f.Root(), f.Can(fsys.CanRoot), f.Can(fsys.CanRun))
	}
	// Nothing of this reaches the service, which would not answer.
	ctx := fsys.OwnRights(fsys.AsRoot(t.Context()))
	_, stat := f.Stat(ctx, "/x")
	_, home := f.Home(ctx)
	for _, err := range []error{stat, home, f.Remove(ctx, "/x"), f.Rename(ctx, "/x", "/y")} {
		if !errors.Is(err, fsys.ErrUnsupported) {
			t.Errorf("error %v", err)
		}
	}
	if _, err := f.Run(ctx, fsys.Command{Args: []string{"true"}}); !errors.Is(err, fsys.ErrUnsupported) {
		t.Errorf("run: error %v", err)
	}
}
