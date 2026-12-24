package installer_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// holdOpen keeps others from deleting, renaming and writing path until the test ends, as a running program does.
func holdOpen(t *testing.T, path string) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil,
		syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.CloseHandle(handle) })
}

func TestPowerShellLeavesAnOldProgramThatStillRuns(t *testing.T) {
	forEachShell(t, func(t *testing.T, e *psEnv) {
		e.publish("v1.0.0", "program one", nil)
		e.mustRun()
		e.publish("v1.0.1", "program two", nil)
		e.mustRun()
		old := e.exe() + ".old"
		holdOpen(t, old)
		if err := os.Remove(old); err == nil {
			t.Fatal("the test does not hold .old")
		}

		e.publish("v1.0.2", "program three", nil)
		e.mustRun()
		if got := readFile(t, e.exe()); got != "program three" {
			t.Errorf("binary = %q", got)
		}
		if got := readFile(t, old); got != "program one" {
			t.Errorf(".old = %q", got)
		}
		aside, err := filepath.Glob(old + "-*")
		if err != nil || len(aside) != 1 {
			t.Fatalf("the program before = %v, %v", aside, err)
		}
		if got := readFile(t, aside[0]); got != "program two" {
			t.Errorf("the program before = %q", got)
		}
	})
}
