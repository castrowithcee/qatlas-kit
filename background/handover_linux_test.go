package background

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
)

// TestGatedHelper is a background process that stops before and after it hardens itself until the test,
// which listens at BACKGROUND_GATE, lets it go on. It hands the handover back there.
func TestGatedHelper(t *testing.T) {
	gate := os.Getenv("BACKGROUND_GATE")
	if gate == "" {
		return
	}
	child, ok := Inherit()
	if !ok {
		os.Exit(2)
	}
	defer child.Close()
	conn, err := net.Dial("unix", gate)
	if err != nil {
		os.Exit(2)
	}
	_ = conn.SetDeadline(time.Now().Add(time.Minute))
	lines := bufio.NewReader(conn)
	stop := func(at string) {
		fmt.Fprintln(conn, at)
		if _, err := lines.ReadString('\n'); err != nil {
			os.Exit(2)
		}
	}
	stop(fmt.Sprint(os.Getpid()))
	if err := localipc.Harden(); err != nil {
		os.Exit(2)
	}
	stop("hardened")
	data, err := child.ReadHandover(helperLimit)
	if err != nil {
		os.Exit(2)
	}
	fmt.Fprintln(conn, string(data))
	child.Ready()
}

// TestHandoverCannotBeOpenedThroughProc plays another program of the same user. A socket refuses the open
// itself, so the result does not depend on ptrace_scope or on the user the test runs as.
func TestHandoverCannotBeOpenedThroughProc(t *testing.T) {
	gate := filepath.Join(testEndpoint(t).FallbackDir, "gate")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: gate, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	started := make(chan error, 1)
	go func() {
		_, err := Start(context.Background(), Command{Args: []string{"-test.run=^TestGatedHelper$"},
			Env: append(os.Environ(), "BACKGROUND_GATE="+gate)}, []byte("payload"), Options{Timeout: time.Minute})
		started <- err
	}()
	_ = l.SetDeadline(time.Now().Add(time.Minute))
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Minute))
	lines := bufio.NewReader(conn)
	next := func() string {
		t.Helper()
		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(line)
	}
	pid := next()
	open := func(when string, refused ...error) {
		t.Helper()
		for _, fd := range []int{handoverFD, reportFD} {
			for _, flag := range []int{os.O_RDONLY, os.O_WRONLY, os.O_RDWR} {
				f, err := os.OpenFile(fmt.Sprintf("/proc/%s/fd/%d", pid, fd), flag|syscall.O_NONBLOCK, 0)
				if err == nil {
					_ = f.Close()
					t.Errorf("%s: opened descriptor %d with flag %d", when, fd, flag)
					continue
				}
				ok := false
				for _, want := range refused {
					ok = ok || errors.Is(err, want)
				}
				if !ok {
					t.Errorf("%s: %v, want one of %v", when, err, refused)
				}
			}
		}
	}
	open("before hardening", syscall.ENXIO)
	fmt.Fprintln(conn)
	if got := next(); got != "hardened" {
		t.Fatalf("process reports %q", got)
	}
	open("after hardening", syscall.ENXIO, syscall.EACCES, syscall.EPERM)
	fmt.Fprintln(conn)
	if got := next(); got != "payload" {
		t.Errorf("handover = %q", got)
	}
	if err := <-started; err != nil {
		t.Errorf("Start() = %v", err)
	}
}
