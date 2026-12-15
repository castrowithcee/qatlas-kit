//go:build linux || darwin

package localipc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func testServiceEndpoint(t *testing.T) ServiceEndpoint {
	t.Helper()
	me, err := user.Current()
	if err != nil {
		t.Skipf("current user unknown: %v", err)
	}
	group, err := user.LookupGroupId(strconv.Itoa(os.Getgid()))
	if err != nil {
		t.Skipf("primary group unknown: %v", err)
	}
	dir, err := os.MkdirTemp("/tmp", "svc-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	// macOS gives a new directory the group of its parent.
	if err := os.Chown(dir, -1, os.Getgid()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, gid, _ := ownerOf(info); gid != uint32(os.Getgid()) {
		t.Skip("temporary directory does not get the primary group")
	}
	return ServiceEndpoint{Dir: dir, SocketBase: "control", ServiceUser: me.Username, Group: group.Name,
		ErrorName: "example"}
}

func TestServiceChannel(t *testing.T) {
	e := testServiceEndpoint(t)
	l, err := e.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	path, err := e.Path()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Perm() != serviceSocketMode {
		t.Fatalf("socket = %v, %v", info, err)
	}
	accepted := acceptHeld(l, func(c net.Conn) error {
		if uid, err := PeerUID(c); err != nil || uid != uint32(os.Getuid()) {
			return errors.Join(err, errors.New("wrong peer user"))
		}
		p, err := PeerOf(c)
		if err != nil {
			return err
		}
		groups, err := os.Getgroups()
		if err != nil {
			return err
		}
		if p.PID != os.Getpid() || p.UID != uint32(os.Geteuid()) || p.GID != uint32(os.Getegid()) {
			return fmt.Errorf("peer = %+v, want this process", p)
		}
		for _, g := range groups {
			// macOS reports at most 16 groups.
			if len(p.Groups) < 16 && !slices.Contains(p.Groups, uint32(g)) {
				return fmt.Errorf("peer groups %v lack %d", p.Groups, g)
			}
		}
		return nil
	})
	conn, err := e.Dial(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := <-accepted; err != nil {
		t.Fatal(err)
	}
	if server, err := PeerOf(conn); err != nil || server.PID != os.Getpid() || server.UID != uint32(os.Geteuid()) {
		t.Fatalf("server = %+v, %v", server, err)
	}
	if _, err := e.ListenWith(ListenOptions{Successor: true}); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("service successor = %v", err)
	}
	if _, err := e.Listen(); !errors.Is(err, ErrRunning) {
		t.Fatalf("second service listener = %v", err)
	}
}

func TestServiceRejectsInvalidNamesAndOpenDirectory(t *testing.T) {
	e := testServiceEndpoint(t)
	for name, bad := range map[string]ServiceEndpoint{
		"relative dir": {Dir: "run/example", SocketBase: "control", ServiceUser: "example", Group: "example"},
		"no group":     {Dir: e.Dir, SocketBase: "control", ServiceUser: "example"},
		"no user":      {Dir: e.Dir, SocketBase: "control", Group: "example"},
		"base":         {Dir: e.Dir, SocketBase: "a/b", ServiceUser: "example", Group: "example"},
	} {
		if _, err := bad.Path(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	err := checkServiceDir(e.Dir, uint32(os.Getuid()), uint32(os.Getgid())+1)
	requireRefusal(t, err, RefusedNotPrivate)
	l, err := e.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := os.Chmod(e.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = e.Dial(context.Background())
	requireRefusal(t, err, RefusedNotPrivate)
	_ = l.Close()
	_, err = e.Listen()
	requireRefusal(t, err, RefusedNotPrivate)
}

func TestServiceClientRejectsForeignServer(t *testing.T) {
	e := testServiceEndpoint(t)
	l, err := e.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	accepted := acceptHeld(l, nil)
	path, _ := e.Path()
	stranger := []uint32{uint32(os.Getuid()) + 1}
	err = checkServiceFiles(path, stranger)
	requireRefusal(t, err, RefusedNotPrivate)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	pid, err := checkServer(conn, stranger)
	requireRefusal(t, err, RefusedOtherUser)
	if pid != os.Getpid() {
		t.Fatalf("server of a stranger refused with process %d, want %d", pid, os.Getpid())
	}
	if err := <-accepted; err != nil {
		t.Fatal(err)
	}
}

func TestServiceRejectsCrossVersion(t *testing.T) {
	e := testServiceEndpoint(t)
	_, err := e.ListenWith(ListenOptions{CrossVersion: &CrossVersion{Secret: testSecret(1)}})
	if !errors.Is(err, errors.ErrUnsupported) || !strings.Contains(err.Error(), "cross-version") {
		t.Fatalf("service cross-version = %v", err)
	}
	path, err := e.Path()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("refused service listener left a socket: %v", err)
	}
}

func TestServiceCheckDirMatchesListen(t *testing.T) {
	e := testServiceEndpoint(t)
	if err := e.CheckDir(); err != nil {
		t.Fatalf("CheckDir() of a private directory = %v", err)
	}
	// Another group, then open to others: CheckDir and Listen refuse with the same reason.
	rootGroup, err := user.LookupGroupId("0")
	if err != nil {
		t.Skipf("group 0 unknown: %v", err)
	}
	wrongGroup := e
	wrongGroup.Group = rootGroup.Name
	if os.Getgid() == 0 {
		t.Skip("running with group root")
	}
	for _, tc := range []struct {
		e    ServiceEndpoint
		mode os.FileMode
	}{{wrongGroup, 0o750}, {e, 0o755}} {
		if err := os.Chmod(e.Dir, tc.mode); err != nil {
			t.Fatal(err)
		}
		requireRefusal(t, tc.e.CheckDir(), RefusedNotPrivate)
		_, err := tc.e.Listen()
		requireRefusal(t, err, RefusedNotPrivate)
	}
	if err := os.Chmod(e.Dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() != 0 {
		wrongOwner := e
		wrongOwner.ServiceUser = "root"
		requireRefusal(t, wrongOwner.CheckDir(), RefusedNotPrivate)
	}
	missing := e
	missing.Dir = e.Dir + "/missing"
	if err := missing.CheckDir(); err == nil || errors.As(err, new(*RefusalError)) {
		t.Fatalf("missing directory = %v", err)
	}
	if err := e.CheckDir(); err != nil {
		t.Fatalf("CheckDir() must not open the channel: %v", err)
	}
	if path, _ := e.Path(); path != "" {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("CheckDir left a socket: %v", err)
		}
	}
}

// The listener cannot hand its socket to a group it does not belong to, so
// admission is checked on a real connection with the kernel's identity of
// this process against such a group.
func TestServiceRefusesOutsider(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root is admitted")
	}
	groups, err := os.Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	outside := uint32(4242)
	for outside == uint32(os.Getegid()) || slices.Contains(groups, int(outside)) {
		outside++
	}
	dir, err := os.MkdirTemp("/tmp", "svc-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	l, err := net.Listen("unix", dir+"/peer.sock")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	client, err := net.Dial("unix", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if _, err := admitService(server, uint32(os.Getegid())); err != nil {
		t.Fatalf("member refused: %v", err)
	}
	pid, err := admitService(server, outside)
	requireRefusal(t, err, RefusedOtherUser)
	if pid != os.Getpid() {
		t.Fatalf("refused process %d, want %d", pid, os.Getpid())
	}
}
