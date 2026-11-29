//go:build linux

package syscheck

import (
	"context"
	"errors"
	"os"
	"os/user"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/localipc"
)

func channelFixture(t *testing.T) localipc.ServiceEndpoint {
	t.Helper()
	me, err := user.Current()
	if err != nil {
		t.Skip(err)
	}
	g, err := user.LookupGroupId(strconv.Itoa(os.Getgid()))
	if err != nil {
		t.Skip(err)
	}
	dir, err := os.MkdirTemp("/tmp", "chan-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(dir); info == nil || info.Sys() == nil {
		t.Skip("no directory information")
	}
	return localipc.ServiceEndpoint{Dir: dir, SocketBase: "control", ServiceUser: me.Username, Group: g.Name}
}

func TestChannelDir(t *testing.T) {
	e := channelFixture(t)
	var rec calls
	spec := ChannelSpec{Endpoint: e, Runner: rec.run}
	wantSeverity(t, runCheck(t, NewChannelDir(base(), spec)), doctor.SeverityOK)

	if err := os.Chmod(e.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f := wantSeverity(t, runCheck(t, NewChannelDir(base(), spec)), doctor.SeverityError)
	// The reason is the one Listen refuses with.
	_, lerr := e.Listen()
	var re *localipc.RefusalError
	if !errors.As(lerr, &re) || !strings.Contains(f.Cause, string(re.Reason)) || re.Reason != localipc.RefusedNotPrivate {
		t.Fatalf("Listen = %v, cause %q", lerr, f.Cause)
	}
	if f.Subject != e.Dir || f.Repair == nil || !f.Repair.NeedsRoot || len(f.Repair.Display) != 2 {
		t.Fatalf("finding = %+v", f)
	}
	if err := f.Repair.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(rec.list) != 2 || !strings.HasPrefix(rec.list[1], "chmod o-rwx ") {
		t.Fatalf("commands = %q", rec.list)
	}
}

func TestChannelDirWrongGroupAndMissing(t *testing.T) {
	e := channelFixture(t)
	if os.Getgid() == 0 {
		t.Skip("running with group root")
	}
	wrong := e
	wrong.Group = "root"
	f := wantSeverity(t, runCheck(t, NewChannelDir(base(), ChannelSpec{Endpoint: wrong})), doctor.SeverityError)
	if !strings.Contains(f.Cause, string(localipc.RefusedNotPrivate)) {
		t.Fatalf("cause = %q", f.Cause)
	}
	missing := e
	missing.Dir = e.Dir + "/missing"
	f = wantSeverity(t, runCheck(t, NewChannelDir(base(), ChannelSpec{Endpoint: missing})), doctor.SeverityError)
	if f.Repair != nil {
		t.Fatal("repair for a missing directory")
	}
}
