//go:build linux || darwin

package background

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-kit/localipc"
)

func testEndpoint(t *testing.T) localipc.Endpoint {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "bg-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	return localipc.Endpoint{RuntimeDirName: "session", SocketBase: "control", FallbackDir: dir, ErrorName: "example"}
}

func processAlive(pid int) bool { return unix.Kill(pid, 0) == nil }

// ownSession reports whether pid leads a session of its own.
func ownSession(pid int) bool {
	sid, err := unix.Getsid(pid)
	return err == nil && sid == pid
}

// passPipes gives cmd the two pipes as a starter of an earlier version did.
func passPipes(cmd *exec.Cmd, handover, report *os.File) {
	cmd.ExtraFiles = []*os.File{handover, report}
}

// earlierChild looks for its descriptors as an earlier version did, which knew only pipes, and reports ready
// if it gets a handover.
func earlierChild() {
	if fileType(handoverFD) == unix.S_IFIFO && fileType(reportFD) == unix.S_IFIFO {
		_, _ = os.NewFile(reportFD, "report").WriteString("ready\n")
	}
}

// An earlier version finds no pipes and ends.
var errEarlierChild = ErrHandoverNotTaken

const earlierTimeout = time.Minute

func TestSocketPairIsCloseOnExec(t *testing.T) {
	conn, inherit, err := socketPair()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	defer inherit.Close()
	check := func(fd uintptr) {
		if flags, err := unix.FcntlInt(fd, unix.F_GETFD, 0); err != nil || flags&unix.FD_CLOEXEC == 0 {
			t.Errorf("descriptor flags = %#x, %v; want close-on-exec", flags, err)
		}
	}
	check(inherit.Fd())
	raw, err := conn.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.Control(check); err != nil {
		t.Fatal(err)
	}
}
