//go:build windows

package tcppeer

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

const systemSID = "S-1-5-18"

// errAddrInUse is the system's error for a local address that is taken.
const errAddrInUse = windows.WSAEADDRINUSE

func becomeUser(int) error { return nil }

// TestOtherUserOnHost lets a scheduled task connect as LocalSystem.
func TestOtherUserOnHost(t *testing.T) {
	requireIntegration(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	enableDebugPrivilege(t)
	for i, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
		t.Run(addr, func(t *testing.T) {
			l := listen(t, "tcp", addr)
			task := fmt.Sprintf("example-tcppeer-%d-%d", os.Getpid(), i)
			schtasks := func(args ...string) {
				t.Helper()
				if out, err := exec.Command("schtasks", args...).CombinedOutput(); err != nil {
					t.Fatalf("schtasks %v: %v\n%s", args, err, out)
				}
			}
			schtasks("/create", "/f", "/tn", task, "/ru", "SYSTEM", "/sc", "once", "/st", "00:00",
				"/tr", fmt.Sprintf(`"%s" -tcppeer.dial %s`, exe, l.Addr()))
			t.Cleanup(func() { schtasks("/delete", "/f", "/tn", task) })
			schtasks("/run", "/tn", task)
			requireUser(t, accept(t, l), systemSID)
		})
	}
}

// TestEndedPeer proves that the row of a half-closed connection that outlives
// its process names nobody, also while a handle keeps the process ID.
func TestEndedPeer(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
		for _, hold := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, handle held %v", addr, hold), func(t *testing.T) {
				l := listen(t, "tcp", addr)
				cmd := exec.Command(exe, "-tcppeer.end", "-tcppeer.dial", l.Addr().String())
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				if hold {
					defer windows.CloseHandle(openToWait(t, cmd))
				}
				server := accept(t, l)
				if err := cmd.Wait(); err != nil {
					t.Fatal(err)
				}
				if _, err := server.Read(make([]byte, 1)); err != io.EOF {
					t.Fatalf("Read() = %v", err)
				}
				requireError(t, server, ErrUnidentified)
			})
		}
	}
}

func openToWait(t *testing.T, cmd *exec.Cmd) windows.Handle {
	t.Helper()
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	return process
}

func TestCheckRunningRefusesEndedProcess(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	l := listen(t, "tcp4", "127.0.0.1:0")
	cmd := exec.Command(exe, "-tcppeer.dial", l.Addr().String())
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	process := openToWait(t, cmd)
	defer windows.CloseHandle(process)
	server := accept(t, l)
	if err := checkRunning(process); err != nil {
		t.Fatal(err)
	}
	_ = server.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := checkRunning(process); !errors.Is(err, ErrUnidentified) {
		t.Fatalf("checkRunning() of an ended process = %v", err)
	}
}

// enableDebugPrivilege lets this administrator query processes of other users.
func enableDebugPrivilege(t *testing.T) {
	t.Helper()
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY,
		&token); err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	privileges := windows.Tokenprivileges{PrivilegeCount: 1}
	privileges.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	name, _ := windows.UTF16PtrFromString("SeDebugPrivilege")
	if err := windows.LookupPrivilegeValue(nil, name, &privileges.Privileges[0].Luid); err != nil {
		t.Fatal(err)
	}
	if err := windows.AdjustTokenPrivileges(token, false, &privileges, 0, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func testRow(l layout, s socket) []byte {
	row := make([]byte, l.size)
	put := func(a netip.AddrPort, addr, port int) {
		copy(row[addr:], a.Addr().AsSlice())
		binary.BigEndian.PutUint16(row[port:], a.Port())
	}
	put(s.local, l.local, l.localPort)
	put(s.remote, l.remote, l.remotePt)
	binary.NativeEndian.PutUint32(row[l.state:], s.state)
	binary.NativeEndian.PutUint32(row[l.pid:], s.pid)
	binary.NativeEndian.PutUint64(row[l.created:], uint64(s.created))
	return row
}

func TestParseTable(t *testing.T) {
	v6 := socket{local: netip.MustParseAddrPort("[::1]:80"), remote: netip.MustParseAddrPort("[::1]:81"), state: 5,
		pid: 8, created: 10}
	v4 := socket{local: testPeer, remote: testLocal, state: 5, pid: 4, created: 9}
	for _, c := range []struct {
		l layout
		s socket
	}{{layoutIPv4, v4}, {layoutIPv6, v6}} {
		head := make([]byte, rowsOffset)
		binary.NativeEndian.PutUint32(head, 2)
		table := slices.Concat(head, testRow(c.l, c.s), testRow(c.l, c.s))
		got, err := parseTable(table, c.l)
		if err != nil || !slices.Equal(got, []socket{c.s, c.s}) {
			t.Errorf("parseTable() = %v, %v, want twice %v", got, err, c.s)
		}
		for _, cut := range [][]byte{nil, table[:len(table)-1]} {
			if got, err := parseTable(cut, c.l); got != nil || !errors.Is(err, ErrUnidentified) {
				t.Errorf("parseTable() of %d bytes = %v, %v", len(cut), got, err)
			}
		}
	}
}

func TestOwnerOfRefuses(t *testing.T) {
	own := socket{local: testLocal, remote: testPeer, state: rowEstablished, pid: 4, created: 5}
	peer := socket{local: testPeer, remote: testLocal, state: rowEstablished, pid: 8, created: 6}
	with := func(change func(*socket)) socket {
		s := peer
		change(&s)
		return s
	}
	if got, err := ownerOf([]socket{own, peer}, testLocal, testPeer); err != nil || got != peer {
		t.Fatalf("ownerOf() = %v, %v", got, err)
	}
	for _, state := range []uint32{rowFinWait1, rowFinWait2, rowCloseWait} {
		s := with(func(s *socket) { s.state = state })
		if got, err := ownerOf([]socket{own, s}, testLocal, testPeer); err != nil || got != s {
			t.Errorf("ownerOf() in state %d = %v, %v", state, got, err)
		}
	}
	for name, sockets := range map[string][]socket{
		"no peer":     {own},
		"other port":  {own, with(func(s *socket) { s.local = testOther })},
		"no process":  {own, with(func(s *socket) { s.pid = 0 })},
		"no age":      {own, with(func(s *socket) { s.created = 0 })},
		"CLOSING":     {own, with(func(s *socket) { s.state = 9 })},
		"LAST_ACK":    {own, with(func(s *socket) { s.state = 10 })},
		"TIME_WAIT":   {own, with(func(s *socket) { s.state = 11 })},
		"SYN_SENT":    {own, with(func(s *socket) { s.state = 3 })},
		"two sockets": {own, peer, with(func(s *socket) { s.pid = 12 })},
	} {
		if got, err := ownerOf(sockets, testLocal, testPeer); got != (socket{}) || !errors.Is(err, ErrUnidentified) {
			t.Errorf("%s: ownerOf() = %v, %v", name, got, err)
		}
	}
}

// A process younger than the socket only reuses the process ID of its creator.
func TestCheckCreatedRefusesYoungerProcess(t *testing.T) {
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user); err != nil {
		t.Fatal(err)
	}
	at := *(*int64)(unsafe.Pointer(&[2]uint32{created.LowDateTime, created.HighDateTime}))
	if err := checkCreated(windows.CurrentProcess(), at); err != nil {
		t.Fatal(err)
	}
	if err := checkCreated(windows.CurrentProcess(), at-1); !errors.Is(err, ErrUnidentified) {
		t.Fatalf("checkCreated() of an older socket = %v", err)
	}
}
