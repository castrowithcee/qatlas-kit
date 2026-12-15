//go:build windows

package localipc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"slices"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	adminsSID = "S-1-5-32-544"
	// serviceClientAccess lacks FILE_CREATE_PIPE_INSTANCE, which GENERIC_WRITE
	// includes, so a client cannot serve an instance of the service's pipe.
	serviceClientAccess = windows.FILE_READ_DATA | windows.FILE_WRITE_DATA | windows.FILE_READ_ATTRIBUTES |
		windows.READ_CONTROL | windows.SYNCHRONIZE
)

var procImpersonateNamedPipeClient = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")

func servicePath(e ServiceEndpoint) (string, error) {
	if !pipeComponent(e.SocketBase) || e.ServiceUser == "" || e.Group == "" {
		return "", fmt.Errorf("%s: socket base, service user, or group is invalid", e.label())
	}
	path := pipeNamespace + e.SocketBase
	if len(utf16.Encode([]rune(path))) >= 256 {
		return "", fmt.Errorf("%s: pipe name is too long", e.label())
	}
	return path, nil
}

func listenService(e ServiceEndpoint, opts ListenOptions) (net.Listener, error) {
	if opts.Successor || opts.Earlier != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), errHandoverUnsupported)
	}
	if opts.CrossVersion != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), errCrossVersionService)
	}
	path, err := e.Path()
	if err != nil {
		return nil, err
	}
	user, err := lookupSID(e.ServiceUser, false)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	group, err := lookupSID(e.Group, true)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	sa, err := servicePipeSecurity(user, group)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	l, err := servePipe(path, sa, func(c net.Conn) (int, error) { return admitService(c, group.String()) },
		opts.Refused)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	return l, nil
}

// lookupSID resolves an account name. A group must be a local or domain group,
// not a well-known one such as Everyone.
func lookupSID(name string, group bool) (*windows.SID, error) {
	sid, _, kind, err := windows.LookupSID("", name)
	if err != nil {
		return nil, fmt.Errorf("cannot find account %q: %w", name, err)
	}
	if group && kind != windows.SidTypeAlias && kind != windows.SidTypeGroup {
		return nil, fmt.Errorf("account %q is not a local group", name)
	}
	return sid, nil
}

// servicePipeSecurity makes the pipe ServiceUser's, which only a process
// running as it or holding a privilege can set, and lets only SYSTEM,
// administrators and ServiceUser create instances.
func servicePipeSecurity(user, group *windows.SID) (*windows.SecurityAttributes, error) {
	sd, err := windows.SecurityDescriptorFromString(fmt.Sprintf(
		"O:%[1]sD:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;%[1]s)(A;;%#[3]x;;;%[2]s)",
		user, group, serviceClientAccess))
	if err != nil {
		return nil, fmt.Errorf("cannot describe who may open the service pipe: %w", err)
	}
	return &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}, nil
}

func admitService(conn net.Conn, group string) (int, error) {
	p, err := peerOf(conn)
	if err != nil {
		return p.PID, err
	}
	return p.PID, admitPeer(p, group)
}

func admitPeer(p Peer, group string) error {
	if slices.Contains(p.GroupSIDs, adminsSID) || slices.Contains(p.GroupSIDs, group) {
		return nil
	}
	return refusal(RefusedOtherUser, "peer is neither an administrator nor a member of the group")
}

func peerOf(conn net.Conn) (Peer, error) {
	pipe, ok := conn.(*pipeConn)
	if !ok || !pipe.server {
		return Peer{}, refusal(RefusedUnidentified, "not the server end of a named pipe connection")
	}
	var pid uint32
	_ = windows.GetNamedPipeClientProcessId(pipe.h, &pid)
	token, err := clientToken(pipe.h)
	if err != nil {
		return Peer{PID: int(pid)}, refusal(RefusedUnidentified, "the client's token cannot be read: %v", err)
	}
	defer token.Close()
	return peerOfToken(token, int(pid))
}

func peerOfToken(token windows.Token, pid int) (Peer, error) {
	p := Peer{PID: pid}
	user, err := token.GetTokenUser()
	if err != nil {
		return p, refusal(RefusedUnidentified, "the client's user cannot be read")
	}
	groups, err := token.GetTokenGroups()
	if err != nil {
		return p, refusal(RefusedUnidentified, "the client's groups cannot be read")
	}
	p.SID = user.User.Sid.String()
	p.GroupSIDs = []string{}
	for _, g := range groups.AllGroups() {
		if g.Attributes&windows.SE_GROUP_ENABLED != 0 && g.Attributes&windows.SE_GROUP_USE_FOR_DENY_ONLY == 0 {
			p.GroupSIDs = append(p.GroupSIDs, g.Sid.String())
		}
	}
	return p, nil
}

// clientToken reads the token the client opened the pipe with. It
// impersonates on a thread of its own: a thread that cannot revert ends with
// its goroutine instead of running on as the client.
func clientToken(h windows.Handle) (windows.Token, error) {
	type result struct {
		token windows.Token
		err   error
	}
	done := make(chan result, 1)
	go func() {
		runtime.LockOSThread()
		var r result
		if ok, _, err := procImpersonateNamedPipeClient.Call(uintptr(h)); ok == 0 {
			r.err = err
		} else {
			// An identification token cannot open objects, so access is checked as this process.
			r.err = windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &r.token)
		}
		if windows.RevertToSelf() == nil {
			runtime.UnlockOSThread()
		}
		done <- r
	}()
	r := <-done
	return r.token, r.err
}

func dialService(ctx context.Context, e ServiceEndpoint) (net.Conn, error) {
	path, err := e.Path()
	if err != nil {
		return nil, err
	}
	own, err := currentUserSID()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	allowed := []*windows.SID{own}
	if sid, err := lookupSID(e.ServiceUser, false); err == nil {
		allowed = append(allowed, sid)
	}
	conn, err := openPipe(ctx, path, serviceClientAccess)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	return establish(ctx, conn, e.label(), func(c net.Conn) (int, error) { return checkServiceServer(c, allowed) },
		nil)
}

// checkServiceServer relies on the pipe's owner: a client cannot read the
// token of a service running under another account, and no instance of the
// pipe can be served by a process the pipe's security does not let create one.
func checkServiceServer(conn net.Conn, allowed []*windows.SID) (int, error) {
	pipe, ok := conn.(*pipeConn)
	if !ok {
		return 0, refusal(RefusedUnidentified, "not a named pipe connection")
	}
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(pipe.h, &pid); err != nil {
		return 0, refusal(RefusedUnidentified, "the serving process is unavailable")
	}
	owner, err := pipeOwner(pipe.h)
	if err != nil {
		return int(pid), err
	}
	if !slices.ContainsFunc(allowed, owner.Equals) {
		return int(pid), refusal(RefusedNotPrivate, "the pipe belongs to neither the service user nor this user")
	}
	return int(pid), nil
}

func checkServiceEndpointDir(e ServiceEndpoint) error {
	return fmt.Errorf("%s: a named pipe has no directory: %w", e.label(), errors.ErrUnsupported)
}
