//go:build !linux && !darwin

package syscheck

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/localipc"
)

func TestChannelDirUnchecked(t *testing.T) {
	e := localipc.ServiceEndpoint{Dir: "/run/example", SocketBase: "control", ServiceUser: "example", Group: "example"}
	wantSeverity(t, runCheck(t, NewChannelDir(base(), ChannelSpec{Endpoint: e})), doctor.SeverityUnchecked)
}
