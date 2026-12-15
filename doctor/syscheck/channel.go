package syscheck

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/localipc"
)

// ChannelSpec is the channel directory of a system service.
type ChannelSpec struct {
	Endpoint localipc.ServiceEndpoint
	// Runner runs the commands of the repair. Nil uses ExecRunner.
	Runner Runner
}

// NewChannelDir returns the check of the channel directory with the rule the service applies when it opens
// the channel (localipc.ServiceEndpoint.CheckDir), without opening it. The finding carries the reason of the
// refusal. Where the channel does not exist the check is unchecked. A repair is offered for a refusal of a
// real directory: it gives the directory to the service user and group and removes access for others. base
// supplies ID, Title, Area, Requires and Timeout; its Run is replaced.
func NewChannelDir(base doctor.Check, s ChannelSpec) doctor.Check {
	return prepare(base, func(context.Context) ([]doctor.Finding, error) { return s.run() })
}

func (s ChannelSpec) run() ([]doctor.Finding, error) {
	e := s.Endpoint
	err := e.CheckDir()
	if err == nil {
		return nil, nil
	}
	if errors.Is(err, errors.ErrUnsupported) {
		return []doctor.Finding{{Severity: doctor.SeverityUnchecked, Subject: e.Dir,
			Reason: "the service channel has no directory on this system"}}, nil
	}
	f := doctor.Finding{Severity: doctor.SeverityError, Subject: e.Dir, Cause: err.Error()}
	var re *localipc.RefusalError
	switch {
	case errors.As(err, &re):
		f.Cause = fmt.Sprintf("the service would refuse the directory (%s): %v", re.Reason, err)
		f.NextStep = "Give the directory to the service user and group and close it to others."
		if info, lerr := os.Lstat(e.Dir); lerr == nil && info.IsDir() &&
			accountName.MatchString(e.ServiceUser) && accountName.MatchString(e.Group) {
			f.Repair = s.repair()
		}
	case errors.Is(err, fs.ErrNotExist):
		f.NextStep = "Start the service so its manager creates the directory."
	default:
		f.NextStep = "Fix the cause and run the check again."
	}
	return []doctor.Finding{f}, nil
}

func (s ChannelSpec) repair() *doctor.Repair {
	e := s.Endpoint
	r := rootRepair("Give "+e.Dir+" to "+e.ServiceUser+":"+e.Group+" and close it to others", s.Runner,
		command{"chown", []string{"-h", e.ServiceUser + ":" + e.Group, e.Dir}},
		command{"chmod", []string{"o-rwx", e.Dir}})
	run := r.Run
	r.Run = func(ctx context.Context) error {
		// chown and chmod follow a link, so refuse a directory that became one after the plan was shown.
		if info, err := os.Lstat(e.Dir); err != nil || !info.IsDir() {
			return fmt.Errorf("%s is no longer a plain directory; run the check again", e.Dir)
		}
		return run(ctx)
	}
	return r
}
