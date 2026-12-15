//go:build windows

package localipc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

const usersSID = "S-1-5-32-545"

var procCreateRestrictedToken = windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")

func accountName(t *testing.T, sid *windows.SID) string {
	t.Helper()
	account, domain, _, err := sid.LookupAccount("")
	if err != nil {
		t.Skipf("account of %s unknown: %v", sid, err)
	}
	return domain + `\` + account
}

// testWindowsService serves the channel as this process's user to the local
// group Users, of which this process must be an enabled member.
func testWindowsService(t *testing.T) ServiceEndpoint {
	t.Helper()
	own, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	users, err := windows.StringToSid(usersSID)
	if err != nil {
		t.Fatal(err)
	}
	self, err := peerOfToken(windows.GetCurrentProcessToken(), os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(self.GroupSIDs, usersSID) {
		t.Skip("this process is no enabled member of Users")
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	return ServiceEndpoint{Dir: `C:\unused`, SocketBase: "example-svc-" + hex.EncodeToString(nonce[:]),
		ServiceUser: accountName(t, own), Group: accountName(t, users), ErrorName: "example"}
}

func acceptOne(l net.Listener) <-chan error {
	accepted := make(chan error, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			accepted <- err
			return
		}
		defer c.Close()
		own, err := currentUserSID()
		if err != nil {
			accepted <- err
			return
		}
		p, err := PeerOf(c)
		switch {
		case err != nil:
		case p.PID != os.Getpid() || p.SID != own.String() || !slices.Contains(p.GroupSIDs, usersSID):
			err = errors.New("the peer is not this process")
		}
		accepted <- err
		var b [1]byte
		_, _ = c.Read(b[:])
	}()
	return accepted
}

func TestWindowsServiceChannel(t *testing.T) {
	e := testWindowsService(t)
	if path, err := e.Path(); err != nil || path != pipeNamespace+e.SocketBase {
		t.Fatalf("Path() = %q, %v", path, err)
	}
	l, err := e.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	accepted := acceptOne(l)
	conn, err := e.Dial(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := <-accepted; err != nil {
		t.Fatal(err)
	}
	checkServicePipeSecurity(t, e, conn.(*pipeConn).h)
	_, err = PeerOf(conn)
	requireRefusal(t, err, RefusedUnidentified)
	if _, err := e.Listen(); !errors.Is(err, ErrRunning) {
		t.Fatalf("second service listener = %v", err)
	}
	if _, err := e.ListenWith(ListenOptions{Successor: true}); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("service successor = %v", err)
	}
	if _, err := e.ListenWith(ListenOptions{CrossVersion: &CrossVersion{Secret: testSecret(1)}}); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("service cross-version = %v", err)
	}
	if err := e.CheckDir(); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("CheckDir() = %v", err)
	}
}

// checkServicePipeSecurity requires that the pipe belongs to the service user
// and that the group may not create an instance of it.
func checkServicePipeSecurity(t *testing.T, e ServiceEndpoint, h windows.Handle) {
	t.Helper()
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	user, _ := lookupSID(e.ServiceUser, false)
	group, _ := lookupSID(e.Group, true)
	owner, _, err := sd.Owner()
	if err != nil || !owner.Equals(user) {
		t.Fatalf("pipe owner = %v, %v", owner, err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatalf("pipe DACL = %v", err)
	}
	found := false
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if group.Equals((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
			found = true
			if uint32(ace.Mask) != serviceClientAccess || ace.Mask&windows.FILE_APPEND_DATA != 0 {
				t.Fatalf("group may do %#x on the pipe: %s", ace.Mask, sd)
			}
		}
	}
	if !found {
		t.Fatalf("group missing from the pipe DACL: %s", sd)
	}
}

// restrictedToken is this process's token with administrators and Users
// turned into deny-only groups.
func restrictedToken(t *testing.T) windows.Token {
	t.Helper()
	var process windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY,
		&process); err != nil {
		t.Fatal(err)
	}
	defer process.Close()
	var disable []windows.SIDAndAttributes
	for _, s := range []string{adminsSID, usersSID} {
		sid, err := windows.StringToSid(s)
		if err != nil {
			t.Fatal(err)
		}
		disable = append(disable, windows.SIDAndAttributes{Sid: sid})
	}
	var restricted windows.Token
	if ok, _, err := procCreateRestrictedToken.Call(uintptr(process), 0, uintptr(len(disable)),
		uintptr(unsafe.Pointer(&disable[0])), 0, 0, 0, 0, uintptr(unsafe.Pointer(&restricted))); ok == 0 {
		t.Fatalf("CreateRestrictedToken: %v", err)
	}
	defer restricted.Close()
	var impersonation windows.Token
	if err := windows.DuplicateTokenEx(restricted, windows.TOKEN_IMPERSONATE|windows.TOKEN_QUERY, nil,
		windows.SecurityImpersonation, windows.TokenImpersonation, &impersonation); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = impersonation.Close() })
	return impersonation
}

// dialAs dials on a thread that impersonates token, so the server sees token.
func dialAs(t *testing.T, e ServiceEndpoint, token windows.Token) (net.Conn, error) {
	t.Helper()
	type result struct {
		conn net.Conn
		err  error
	}
	done := make(chan result, 1)
	go func() {
		runtime.LockOSThread()
		var r result
		if r.err = windows.SetThreadToken(nil, token); r.err == nil {
			r.conn, r.err = e.Dial(context.Background())
		}
		if windows.RevertToSelf() == nil {
			runtime.UnlockOSThread()
		}
		done <- r
	}()
	r := <-done
	return r.conn, r.err
}

// The pipe lets the service user in, so a client of this user whose token
// holds administrators and Users only for deny reaches Accept, which refuses it.
func TestWindowsServiceRefusesOutsider(t *testing.T) {
	e := testWindowsService(t)
	l, err := e.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	accepted := acceptOne(l)
	conn, err := dialAs(t, e, restrictedToken(t))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	err = <-accepted
	requireRefusal(t, err, RefusedOtherUser)
	var peerErr *PeerError
	if !errors.As(err, &peerErr) || peerErr.PID != os.Getpid() {
		t.Fatalf("refusal = %v, want process %d", err, os.Getpid())
	}
}

func TestWindowsServiceClientRejectsForeignOwner(t *testing.T) {
	e := testWindowsService(t)
	l, err := e.Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	accepted := acceptOne(l)
	path, _ := e.Path()
	conn, err := openPipe(context.Background(), path, serviceClientAccess)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	stranger, err := windows.StringToSid("S-1-5-21-1000-2000-3000-4242")
	if err != nil {
		t.Fatal(err)
	}
	pid, err := checkServiceServer(conn, []*windows.SID{stranger})
	requireRefusal(t, err, RefusedNotPrivate)
	if pid != os.Getpid() {
		t.Fatalf("foreign server refused with process %d, want %d", pid, os.Getpid())
	}
	_ = conn.Close()
	<-accepted
}

func TestWindowsServiceAdmission(t *testing.T) {
	const group = "S-1-5-21-1000-2000-3000-4242"
	for name, tc := range map[string]struct {
		peer Peer
		ok   bool
	}{
		"administrator": {Peer{SID: "S-1-5-21-1-2-3-1001", GroupSIDs: []string{usersSID, adminsSID}}, true},
		"member":        {Peer{SID: "S-1-5-21-1-2-3-1001", GroupSIDs: []string{usersSID, group}}, true},
		"outsider":      {Peer{SID: "S-1-5-21-1-2-3-1001", GroupSIDs: []string{usersSID}}, false},
		"no groups":     {Peer{SID: "S-1-5-21-1-2-3-1001"}, false},
	} {
		err := admitPeer(tc.peer, group)
		if tc.ok {
			if err != nil {
				t.Errorf("%s: admitPeer() = %v", name, err)
			}
			continue
		}
		t.Logf("case %s", name)
		requireRefusal(t, err, RefusedOtherUser)
	}
}

func TestWindowsServiceRejectsInvalidNames(t *testing.T) {
	e := testWindowsService(t)
	for name, bad := range map[string]ServiceEndpoint{
		"base":     {SocketBase: `a\b`, ServiceUser: e.ServiceUser, Group: e.Group},
		"no base":  {ServiceUser: e.ServiceUser, Group: e.Group},
		"no user":  {SocketBase: e.SocketBase, Group: e.Group},
		"no group": {SocketBase: e.SocketBase, ServiceUser: e.ServiceUser},
	} {
		if _, err := bad.Path(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	userAsGroup := e
	userAsGroup.Group = e.ServiceUser
	if _, err := userAsGroup.Listen(); err == nil {
		t.Fatal("a user accepted as the group")
	}
}
