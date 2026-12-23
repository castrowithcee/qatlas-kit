package vaultproc

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// TestRunAsksForTheHandoverHardened plays the starter up to the request for the handover and checks that the
// process is hardened by then: its descriptors no longer belong to its user.
func TestRunAsksForTheHandoverHardened(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root opens the descriptors of a hardened process")
	}
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.SetNonblock(fds[0], true); err != nil { // for the deadline
		t.Fatal(err)
	}
	starter, inherit := os.NewFile(uintptr(fds[0]), "starter"), os.NewFile(uintptr(fds[1]), "handover")
	defer starter.Close()
	command := helperCommand("serve", testEndpoint(t))
	cmd := exec.Command(os.Args[0], command.Args...)
	cmd.Env = command.Env
	cmd.ExtraFiles = []*os.File{inherit, inherit}
	err = cmd.Start()
	_ = inherit.Close()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	_ = starter.SetReadDeadline(time.Now().Add(time.Minute))
	line, err := bufio.NewReader(starter).ReadString('\n')
	if err != nil || line != " handover\n" {
		t.Fatalf("first line = %q, %v; want the request", line, err)
	}
	if _, err := os.ReadDir(fmt.Sprintf("/proc/%d/fd", cmd.Process.Pid)); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("descriptors of the process that asked: %v, want no permission", err)
	}
}
