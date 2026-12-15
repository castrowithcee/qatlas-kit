package winservice

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
)

const (
	sidSystem = "S-1-5-18"
	sidAdmins = "S-1-5-32-544"
	sidUsers  = "S-1-5-32-545"
)

// TestServiceOnHost installs, starts, restarts, stops and removes a real service under its virtual account.
// It changes the host, so it runs only with administrator rights and when SYSSERVICE_INTEGRATION is 1.
func TestServiceOnHost(t *testing.T) {
	if os.Getenv("SYSSERVICE_INTEGRATION") != "1" {
		t.Skip("set SYSSERVICE_INTEGRATION=1 to install a real service")
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("installing a service needs administrator rights")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	service := fmt.Sprintf("kitprobe%d", os.Getpid()%100000)
	p, err := ServicePaths(service, "")
	if err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(p.State, "pid")
	s := Service{Program: service, Args: []string{pidFile}}

	exe := filepath.Join(t.TempDir(), service+".exe")
	build := exec.CommandContext(ctx, "go", "build", "-o", exe, "./testdata/probe")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	t.Cleanup(func() {
		if err := Remove(context.Background(), s); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		for _, dir := range []string{filepath.Dir(p.Program), filepath.Dir(p.Config)} {
			_ = os.RemoveAll(dir)
		}
	})
	if err := Install(ctx, s, exe); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if err := Install(ctx, s, exe); err != nil {
		t.Fatalf("Install again: %v", err)
	}
	sid, _, _, err := windows.LookupSID("", `NT SERVICE\`+service)
	if err != nil {
		t.Fatal(err)
	}
	const full = 0x1f01ff // FILE_ALL_ACCESS
	wantACL(t, filepath.Dir(p.Program), map[string]uint32{sidSystem: full, sidAdmins: full, sidUsers: 0x1200a9})
	for _, dir := range []string{filepath.Dir(p.Config), p.Config, p.State} {
		wantACL(t, dir, map[string]uint32{sidSystem: full, sidAdmins: full, sid.String(): 0x1301bf})
	}

	tamperStartType(t, service, mgr.StartManual)
	if err := Start(ctx, s); err == nil || !strings.Contains(err.Error(), "StartType") {
		t.Fatalf("Start of a changed service: %v", err)
	}
	if err := Remove(ctx, s); err == nil {
		t.Fatal("Remove deleted a changed service")
	}
	if err := Install(ctx, s, exe); err == nil {
		t.Fatal("Install took over a changed service")
	}
	tamperStartType(t, service, mgr.StartAutomatic)

	if err := Start(ctx, s); err != nil {
		t.Fatalf("Start: %v", err)
	}
	pid := waitPID(t, pidFile, 0)
	if owner := ownerOf(t, pidFile); owner != sid.String() {
		t.Fatalf("the service wrote as %s, want %s", owner, sid)
	}

	if err := Restart(ctx, s, selfupdate.Result{}); err != nil {
		t.Fatalf("Restart: %v", err)
	}
	waitGone(t, pid)
	pid = waitPID(t, pidFile, pid)
	if err := Restart(ctx, s, selfupdate.Result{Latest: "v0.0.1", Updated: true}); err != nil {
		t.Fatalf("Restart after an update: %v", err)
	}
	waitGone(t, pid)
	pid = waitPID(t, pidFile, pid)

	if err := Stop(ctx, service); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	waitGone(t, pid)
	if err := Start(ctx, s); err != nil {
		t.Fatalf("Start after Stop: %v", err)
	}
	pid = waitPID(t, pidFile, pid)

	if err := Remove(ctx, s); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	waitGone(t, pid)
	waitDeleted(t, service)
	for _, name := range []string{filepath.Dir(p.Config), p.Config, p.State, pidFile} {
		if _, ok := aces(t, name)[sid.String()]; ok {
			t.Fatalf("%s still grants the service account", name)
		}
	}
	if _, err := os.Stat(p.Program); err != nil {
		t.Fatalf("Remove deleted the program: %v", err)
	}
}

func tamperStartType(t *testing.T, service string, startType uint32) {
	t.Helper()
	m, err := mgr.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(service)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := s.Config()
	if err != nil {
		t.Fatal(err)
	}
	c.StartType = startType
	if err := s.UpdateConfig(c); err != nil {
		t.Fatal(err)
	}
}

// aces returns the access mask of every allowed entry in the access control list of name by SID, and
// fails on any other kind of entry.
func aces(t *testing.T, name string) map[string]uint32 {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(name, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]uint32{}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			t.Fatalf("%s holds an entry of type %d", name, ace.Header.AceType)
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		out[sid.String()] |= uint32(ace.Mask)
	}
	return out
}

func wantACL(t *testing.T, dir string, want map[string]uint32) {
	t.Helper()
	if got := aces(t, dir); !maps.Equal(got, want) {
		t.Fatalf("%s grants %v, want %v", dir, got, want)
	}
	if owner := ownerOf(t, dir); owner != sidAdmins && owner != sidSystem {
		t.Fatalf("%s is owned by %s", dir, owner)
	}
}

func ownerOf(t *testing.T, name string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(name, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	owner, _, err := sd.Owner()
	if err != nil {
		t.Fatal(err)
	}
	return owner.String()
}

// waitPID waits until the service has written a process ID other than old and that process runs.
func waitPID(t *testing.T, name string, old int) int {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		data, err := os.ReadFile(name)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err == nil && pid != old && running(pid) {
			return pid
		}
	}
	t.Fatalf("no new process ID after %d in %s", old, name)
	return 0
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if !running(pid) {
			return
		}
	}
	t.Fatalf("process %d still runs", pid)
}

func running(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	const stillActive = 259
	return windows.GetExitCodeProcess(h, &code) == nil && code == stillActive
}

// waitDeleted waits until the service control manager no longer knows service.
func waitDeleted(t *testing.T, service string) {
	t.Helper()
	m, err := mgr.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer m.Disconnect()
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		s, err := m.OpenService(service)
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return
		}
		if err == nil {
			s.Close()
		}
	}
	t.Fatalf("service %s still exists", service)
}
