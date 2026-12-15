package launchd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
)

const probeSource = `package main

import (
	"os"
	"strconv"
	"time"
)

func main() {
	if err := os.WriteFile(os.Args[1], []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		os.Exit(1)
	}
	for {
		time.Sleep(time.Hour)
	}
}
`

// TestDaemonOnHost installs, starts, restarts, stops and removes a real daemon with its account. It changes
// the host, so it runs only as root and when SYSSERVICE_INTEGRATION is 1.
func TestDaemonOnHost(t *testing.T) {
	if os.Getenv("SYSSERVICE_INTEGRATION") != "1" {
		t.Skip("set SYSSERVICE_INTEGRATION=1 to install a real daemon")
	}
	if os.Geteuid() != 0 {
		t.Skip("installing a daemon needs root")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	service := fmt.Sprintf("kitprobe%d", os.Getpid()%100000)
	d := Daemon{Program: service, Args: []string{"pid"}}
	p := ServicePaths(service, "")
	pidFile := filepath.Join(p.State, "pid")

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(probeSource), 0o644); err != nil {
		t.Fatal(err)
	}
	build := exec.CommandContext(ctx, "go", "build", "-o", filepath.Join(dir, service), filepath.Join(dir, "main.go"))
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	t.Cleanup(func() {
		if err := Remove(context.Background(), service); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		for _, name := range []string{p.Program, p.Config, p.State} {
			_ = os.RemoveAll(name)
		}
	})
	if err := Install(ctx, d, filepath.Join(dir, service)); err != nil {
		t.Fatalf("Install: %v", err)
	}
	id := accountID(ctx, t, service)
	if id < minAccountID || id > maxAccountID {
		t.Fatalf("account %s has ID %d", account(service), id)
	}

	if err := Start(ctx, d); err != nil {
		t.Fatalf("Start: %v", err)
	}
	pid := waitPID(t, pidFile, 0)
	info, err := os.Stat(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	if uid := info.Sys().(*syscall.Stat_t).Uid; int(uid) != id {
		t.Fatalf("daemon runs as user ID %d, want %d", uid, id)
	}

	if err := Restart(ctx, d, selfupdate.Result{}); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	pid = waitPID(t, pidFile, pid)
	written := selfupdate.Result{Latest: "v0.0.1", Companions: []string{Companion(service).Path}}
	if err := Restart(ctx, d, written); err != nil {
		t.Fatalf("Restart with written plist: %v", err)
	}
	pid = waitPID(t, pidFile, pid)

	if err := Stop(ctx, service); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	waitGone(t, pid)
	if err := Start(ctx, d); err != nil {
		t.Fatalf("Start after Stop: %v", err)
	}
	pid = waitPID(t, pidFile, pid)

	if err := Remove(ctx, service); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	waitGone(t, pid)
	if _, err := os.Stat(p.Plist); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("plist after Remove: %v", err)
	}
	users, err := newOptions(nil).records(ctx, "Users", "UniqueID")
	if err != nil {
		t.Fatal(err)
	}
	groups, err := newOptions(nil).records(ctx, "Groups", "PrimaryGroupID")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := users[account(service)]; ok {
		t.Fatal("user left after Remove")
	}
	if _, ok := groups[account(service)]; ok {
		t.Fatal("group left after Remove")
	}
}

func accountID(ctx context.Context, t *testing.T, service string) int {
	t.Helper()
	users, err := newOptions(nil).records(ctx, "Users", "UniqueID")
	if err != nil {
		t.Fatal(err)
	}
	ids := users[account(service)]
	if len(ids) != 1 {
		t.Fatalf("user %s has IDs %v", account(service), ids)
	}
	return ids[0]
}

// waitPID waits until the daemon has written a process ID other than old and that process runs.
func waitPID(t *testing.T, name string, old int) int {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		data, err := os.ReadFile(name)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err == nil && pid != old && syscall.Kill(pid, 0) == nil {
			return pid
		}
	}
	t.Fatalf("no new process ID after %d in %s", old, name)
	return 0
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
	}
	t.Fatalf("process %d still runs", pid)
}
