//go:build linux || darwin

package localipc

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
)

const serviceSocketMode = 0o660

func servicePath(e ServiceEndpoint) (string, error) {
	if !filepath.IsAbs(e.Dir) || filepath.Clean(e.Dir) != e.Dir || !component(e.SocketBase) ||
		e.ServiceUser == "" || e.Group == "" {
		return "", fmt.Errorf("%s: directory, socket base, service user, or group is invalid", e.label())
	}
	path := filepath.Join(e.Dir, e.SocketBase+".sock")
	if len(path) > maxSocketPath {
		return "", &PathTooLongError{Path: path}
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
	gid, err := lookupGroupID(e.Group)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	l, err := listenSocket(socketSpec{
		path:       path,
		mode:       serviceSocketMode,
		gid:        int(gid),
		prepareDir: func(dir string) error { return checkServiceDir(dir, uint32(os.Getuid()), gid) },
		verify:     func(c net.Conn) (int, error) { return admitService(c, gid) },
		refused:    opts.Refused,
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	return l, nil
}

// checkServiceEndpointDir applies the rule of Listen to the directory as the service runs: owned by ServiceUser,
// group Group, closed to others. It opens nothing.
func checkServiceEndpointDir(e ServiceEndpoint) error {
	if _, err := e.Path(); err != nil {
		return err
	}
	gid, err := lookupGroupID(e.Group)
	if err != nil {
		return fmt.Errorf("%s: %w", e.label(), err)
	}
	uid, err := lookupUserID(e.ServiceUser)
	if err != nil {
		return fmt.Errorf("%s: cannot find user %q: %w", e.label(), e.ServiceUser, err)
	}
	if err := checkServiceDir(e.Dir, uid, gid); err != nil {
		return fmt.Errorf("%s: %w", e.label(), err)
	}
	return nil
}

func checkServiceDir(dir string, owner, gid uint32) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("service directory: %w", err)
	}
	uid, group, ok := ownerOf(info)
	if !info.IsDir() || !ok || uid != owner || group != gid || info.Mode().Perm()&0o007 != 0 {
		return refusal(RefusedNotPrivate, "service directory %q must belong to the service user and the group and be closed to others",
			dir)
	}
	return nil
}

func dialService(ctx context.Context, e ServiceEndpoint) (net.Conn, error) {
	path, err := e.Path()
	if err != nil {
		return nil, err
	}
	allowed := []uint32{uint32(os.Getuid())}
	if uid, err := lookupUserID(e.ServiceUser); err == nil {
		allowed = append(allowed, uid)
	}
	if err := checkServiceFiles(path, allowed); err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", e.label(), err)
	}
	return establish(ctx, conn, e.label(), func(c net.Conn) (int, error) { return checkServer(c, allowed) }, nil)
}

func checkServiceFiles(path string, allowed []uint32) error {
	for _, file := range []struct {
		path string
		kind fs.FileMode
	}{{filepath.Dir(path), fs.ModeDir}, {path, fs.ModeSocket}} {
		info, err := os.Lstat(file.path)
		if err != nil {
			return err
		}
		uid, _, ok := ownerOf(info)
		if info.Mode().Type() != file.kind || !ok || !slices.Contains(allowed, uid) || info.Mode().Perm()&0o007 != 0 {
			return refusal(RefusedNotPrivate, "%q does not belong to the service or is open to others", file.path)
		}
	}
	return nil
}

func checkServer(conn net.Conn, allowed []uint32) (int, error) {
	pid, err := PeerPID(conn)
	if err != nil {
		return 0, err
	}
	uid, err := PeerUID(conn)
	if err != nil {
		return pid, err
	}
	if !slices.Contains(allowed, uid) {
		return pid, refusal(RefusedOtherUser, "peer runs as neither the service user nor this user")
	}
	return pid, nil
}

func lookupGroupID(name string) (uint32, error) {
	g, err := user.LookupGroup(name)
	if err != nil {
		return 0, fmt.Errorf("cannot find group %q: %w", name, err)
	}
	id, err := strconv.ParseUint(g.Gid, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("group %q has an unusable id", name)
	}
	return uint32(id), nil
}

func lookupUserID(name string) (uint32, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return 0, err
	}
	return uint32(id), nil
}
