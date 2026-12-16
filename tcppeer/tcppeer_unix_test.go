//go:build linux || darwin

package tcppeer

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
)

// errAddrInUse is the system's error for a local address that is taken.
const errAddrInUse = syscall.EADDRINUSE

func becomeUser(uid int) error {
	if uid == 0 {
		return nil
	}
	if err := syscall.Setgid(uid); err != nil {
		return err
	}
	return syscall.Setuid(uid)
}

func TestOtherUserOnHost(t *testing.T) {
	requireIntegration(t)
	if os.Geteuid() == 0 {
		t.Fatal("run this test without root: it proves that root is not needed")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, uid := range []string{"0", "1"} {
		for _, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
			t.Run(uid+" "+addr, func(t *testing.T) {
				l := listen(t, "tcp", addr)
				helper := exec.Command("sudo", "-n", exe, "-tcppeer.dial", l.Addr().String(), "-tcppeer.uid", uid)
				helper.Stderr = os.Stderr
				if err := helper.Start(); err != nil {
					t.Fatal(err)
				}
				conn := accept(t, l)
				if uid == strconv.Itoa(os.Getuid()) {
					t.Fatal("the helper runs as this user")
				}
				requireUser(t, conn, uid)
				_ = conn.Close()
				if err := helper.Wait(); err != nil {
					t.Fatal(err)
				}
				requireError(t, conn, ErrUnidentified)
			})
		}
	}
}
