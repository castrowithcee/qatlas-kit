//go:build linux || darwin

package background

import (
	"context"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TestLinkHelper answers on its link as BACKGROUND_LINK says and reports what it finds.
func TestLinkHelper(t *testing.T) {
	mode := os.Getenv("BACKGROUND_LINK")
	if mode == "" {
		return
	}
	child, ok := Inherit()
	if !ok {
		os.Exit(2)
	}
	defer child.Close()
	link, err := child.Link()
	if err != nil {
		child.Fail(err.Error())
		return
	}
	data, err := child.ReadHandover(helperLimit)
	if err != nil || string(data) != "payload" {
		child.Fail("unexpected handover")
		return
	}
	if mode == "none" {
		if link != nil {
			child.Fail("a link nobody asked for")
			return
		}
		child.Ready()
		return
	}
	if link == nil {
		child.Fail("no link")
		return
	}
	if again, err := child.Link(); again != nil || err != nil {
		child.Fail("a second link")
		return
	}
	// A process started from here must not hold the link: the starter would miss the end of this one.
	sleeper := exec.Command("sleep", "60")
	if err := sleeper.Start(); err != nil {
		child.Fail(err.Error())
		return
	}
	child.Ready()
	word := make([]byte, 4)
	if _, err := io.ReadFull(link, word); err != nil {
		os.Exit(2)
	}
	_, _ = link.Write([]byte("pong"))
	_, _ = io.Copy(io.Discard, link) // until the starter is gone or kills this process
	_ = sleeper.Process.Kill()
}

func startLinked(t *testing.T, mode string, opts Options) Result {
	t.Helper()
	opts.Timeout = time.Minute
	result, err := Start(context.Background(), Command{Args: []string{"-test.run=^TestLinkHelper$"},
		Env: append(os.Environ(), "BACKGROUND_LINK="+mode)}, []byte("payload"), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = result.Process.Kill()
		<-result.Process.Done()
	})
	return result
}

func TestLinkConnectsBothProcesses(t *testing.T) {
	result := startLinked(t, "pong", Options{Link: true})
	link := result.Link
	if link == nil {
		t.Fatal("no link")
	}
	defer link.Close()
	raw, err := link.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.Control(func(fd uintptr) {
		if flags, err := unix.FcntlInt(fd, unix.F_GETFD, 0); err != nil || flags&unix.FD_CLOEXEC == 0 {
			t.Errorf("descriptor flags = %#x, %v; want close-on-exec", flags, err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	_ = link.SetDeadline(time.Now().Add(30 * time.Second)) // half as long as the process the other side started
	if _, err := link.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	word := make([]byte, 4)
	if _, err := io.ReadFull(link, word); err != nil || string(word) != "pong" {
		t.Fatalf("the process answers %q, %v", word, err)
	}
	if err := result.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if _, err := link.Read(word); err != io.EOF {
		t.Errorf("after the end of the process the link reads %v, want EOF", err)
	}
}

func TestNoLinkUnlessAskedFor(t *testing.T) {
	if result := startLinked(t, "none", Options{}); result.Link != nil {
		t.Error("a link nobody asked for")
	}
}
