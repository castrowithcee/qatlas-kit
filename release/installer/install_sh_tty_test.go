//go:build linux

package installer_test

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// openPTY returns the master and the slave of a new pseudo terminal.
func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo terminal: %v", err)
	}
	t.Cleanup(func() { master.Close() })
	var n, unlock uint32
	for _, c := range []struct {
		req uintptr
		arg *uint32
	}{{syscall.TIOCSPTLCK, &unlock}, {syscall.TIOCGPTN, &n}} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), c.req, uintptr(unsafe.Pointer(c.arg))); errno != 0 {
			t.Skipf("pseudo terminal ioctl: %v", errno)
		}
	}
	slave, err = os.OpenFile("/dev/pts/"+strconv.FormatUint(uint64(n), 10), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo terminal: %v", err)
	}
	t.Cleanup(func() { slave.Close() })
	return master, slave
}

// With the script on standard input and a controlling terminal, the step reads from the terminal.
func TestShellPostInstallReadsTerminalFromPipe(t *testing.T) {
	e, log := newStepEnv(t)
	e.publish("v1.0.0", userStepProgram("0"), nil)
	master, slave := openPTY(t)
	if _, err := master.WriteString("typed answer\n"); err != nil {
		t.Fatal(err)
	}
	script, err := os.Open(e.script)
	if err != nil {
		t.Fatal(err)
	}
	defer script.Close()
	cmd := exec.Command("sh", "-s", "--")
	cmd.Stdin = script
	cmd.Stdout, cmd.Stderr = slave, slave
	cmd.Env = []string{"PATH=" + e.path, "HOME=" + e.home, "SHELL=" + e.shell, "TMPDIR=" + t.TempDir(), "STEP_LOG=" + log,
		testEnv + "_INSTALL_BASE_URL=" + e.server.URL, testEnv + "_INSTALL_PREFIX=" + e.prefix}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 1}
	if err := cmd.Run(); err != nil {
		t.Fatalf("install.sh failed: %v", err)
	}
	if got := readFile(t, log); !strings.HasSuffix(got, "stdin=<typed answer>\n") {
		t.Errorf("step log = %q, want the line typed at the terminal", got)
	}
}
