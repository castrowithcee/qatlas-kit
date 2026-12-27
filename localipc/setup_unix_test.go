//go:build linux || darwin

package localipc

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSocketAppearsOnlyWhenReady(t *testing.T) {
	e := testEndpoint(t)
	path := mustPath(t, e)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, dead := range []bool{false, true} {
		if dead {
			l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			l.SetUnlinkOnClose(false)
			if err := errors.Join(os.Chmod(path, socketMode), l.Close()); err != nil {
				t.Fatal(err)
			}
		}
		asked := false
		l, err := listenSocket(socketSpec{path: path, mode: socketMode, gid: os.Getgid(), prepareDir: privateDir,
			verify: func(net.Conn) (int, error) { return 0, nil },
			beforeReady: func() {
				asked = true
				if conn, err := e.Dial(ctx); !errors.Is(err, fs.ErrNotExist) {
					if err == nil {
						_ = conn.Close()
					}
					t.Errorf("dial during the setup = %v; want no socket", err)
				}
			}})
		if err != nil {
			t.Fatal(err)
		}
		if !asked {
			t.Fatal("no client asked during the setup")
		}
		if err := checkSocket(path); err != nil {
			t.Errorf("socket after the setup: %v", err)
		}
		if got := l.Addr().String(); got != path {
			t.Errorf("address = %q; want %q", got, path)
		}
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		wantEmptyDir(t, filepath.Dir(path))
	}
}

func TestListenAfterAnEndDuringTheSetup(t *testing.T) {
	e := testEndpoint(t)
	path := mustPath(t, e)
	setup := setupPath(path)
	if err := privateDir(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	left, err := net.ListenUnix("unix", &net.UnixAddr{Name: setup, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	left.SetUnlinkOnClose(false)
	if err := left.Close(); err != nil {
		t.Fatal(err)
	}
	l, err := e.Listen()
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	wantEmptyDir(t, filepath.Dir(path))

	if err := os.WriteFile(setup, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = e.Listen()
	requireRefusal(t, err, RefusedNotPrivate)
	if _, err := os.Lstat(setup); err != nil {
		t.Fatalf("the refused file was touched: %v", err)
	}
}
