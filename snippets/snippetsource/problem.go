package snippetsource

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// Kind says what went wrong.
type Kind string

// The kinds of a Problem.
const (
	ProblemCancelled      Kind = "cancelled"
	ProblemUnreachable    Kind = "unreachable"
	ProblemNoAccess       Kind = "no-access"
	ProblemReadOnly       Kind = "read-only"
	ProblemUnknownHostKey Kind = "unknown-host-key"
	ProblemChangedHostKey Kind = "changed-host-key"
	ProblemTokenStore     Kind = "token-store"
	ProblemRejected       Kind = "rejected"
	ProblemDiverged       Kind = "diverged"
	ProblemUnfinished     Kind = "unfinished"
	ProblemOtherBranch    Kind = "other-branch"
	ProblemDetached       Kind = "detached"
	ProblemGitBusy        Kind = "git-busy"
	ProblemNoGit          Kind = "no-git"
	ProblemNoRepository   Kind = "no-repository"
	ProblemNoRemote       Kind = "no-remote"
	ProblemHasRemote      Kind = "has-remote"
	ProblemOwn            Kind = "own"
	ProblemProvided       Kind = "provided"
	ProblemUnsent         Kind = "unsent"
	ProblemUnknownSource  Kind = "unknown-source"
	ProblemName           Kind = "name"
	ProblemNameTaken      Kind = "name-taken"
	ProblemFolderInUse    Kind = "folder-in-use"
	ProblemAddress        Kind = "address"
	ProblemCredentials    Kind = "credentials"
	ProblemNoToken        Kind = "no-token"
	ProblemNewer          Kind = "newer-version"
	ProblemDamaged        Kind = "damaged-file"
	// ProblemBusy says that this Manager runs another action for the source.
	ProblemBusy Kind = "busy"
	// ProblemOther is anything else. Detail says what.
	ProblemOther Kind = "other"
)

// Step is what a person can do about a Problem.
type Step string

// The next steps.
const (
	StepRetry          Step = "retry"
	StepWait           Step = "wait"
	StepGiveAccess     Step = "give-access"   // a token or a deploy key
	StepAllowWriting   Step = "allow-writing" // at the server, or another token or key
	StepAcceptHostKey  Step = "accept-host-key"
	StepInspectHostKey Step = "inspect-host-key" // with the tools of ssh
	StepUnlockStore    Step = "unlock-token-store"
	StepCheckServer    Step = "check-branch-rules"
	StepRenameFile     Step = "rename-file"
	StepFinishGit      Step = "finish-git-work"
	StepSwitchBranch   Step = "switch-branch"
	StepClearGitLock   Step = "clear-git-lock"
	StepInstallGit     Step = "install-git"
	StepConnect        Step = "connect"
	StepDisconnect     Step = "disconnect-first"
	StepTurnOff        Step = "turn-off"
	StepSync           Step = "sync-first" // or discard the changes
	StepReload         Step = "reload"
	StepOtherName      Step = "other-name"
	StepFixAddress     Step = "fix-address"
	StepUpdate         Step = "update-program"
	StepRepairFile     Step = "repair-file"
	StepReadDetail     Step = "read-detail"
)

// Way is a way to give access to a remote.
type Way string

// The ways.
const (
	WayToken     Way = "token"
	WayDeployKey Way = "deploy-key"
)

// Problem is why something failed. It is the error of every action.
type Problem struct {
	Kind Kind
	Step Step
	// Detail is the text of the failure without control characters. It may have several lines.
	Detail string
	// HostKey is set for ProblemUnknownHostKey and ProblemChangedHostKey.
	HostKey *snippetsync.HostKey
	// Host is the host a token is stored for, and Ways are the ways to give access, both set for ProblemNoAccess and
	// ProblemReadOnly of a remote that is not a path on this device.
	Host string
	Ways []Way
}

func (p *Problem) Error() string {
	// fmt calls Error on a nil field too. The panic it would recover from can crash a Windows process: go.dev/issue/81238.
	if p == nil {
		return "<nil>"
	}
	if p.Detail == "" {
		return string(p.Kind)
	}
	return p.Detail
}

var kinds = []struct {
	err  error
	kind Kind
	step Step
}{
	{snippetsync.ErrUnreachable, ProblemUnreachable, StepRetry},
	{snippetsync.ErrNoAccess, ProblemNoAccess, StepGiveAccess},
	{snippetsync.ErrReadOnly, ProblemReadOnly, StepAllowWriting},
	{snippetsync.ErrTokenStore, ProblemTokenStore, StepUnlockStore},
	{snippetsync.ErrRejected, ProblemRejected, StepCheckServer},
	{snippetsync.ErrDiverged, ProblemDiverged, StepRenameFile},
	{snippetsync.ErrUnfinished, ProblemUnfinished, StepFinishGit},
	{snippetsync.ErrOtherBranch, ProblemOtherBranch, StepSwitchBranch},
	{snippetsync.ErrDetached, ProblemDetached, StepSwitchBranch},
	{snippetsync.ErrBusy, ProblemGitBusy, StepClearGitLock},
	{snippetsync.ErrNotTransferred, ProblemUnsent, StepSync}, // before ErrNoGit, which it may wrap
	{snippetsync.ErrNoGit, ProblemNoGit, StepInstallGit},
	{snippetsync.ErrNoRepository, ProblemNoRepository, StepRetry},
	{snippetsync.ErrNoRemote, ProblemNoRemote, StepConnect},
	{snippetsync.ErrHasRemote, ProblemHasRemote, StepDisconnect},
	{snippetsync.ErrOwn, ProblemOwn, StepReload},
	{snippetsync.ErrUnknown, ProblemUnknownSource, StepReload},
	{snippetsync.ErrExists, ProblemNameTaken, StepOtherName},
	{snippetsync.ErrCredentials, ProblemCredentials, StepFixAddress},
	{snippetsync.ErrNoToken, ProblemNoToken, StepReload},
}

// problem turns err into the Problem of it, with nil for nil. A call whose ctx ended is cancelled, whatever it said.
func problem(ctx context.Context, err error) *Problem {
	var p *Problem
	var key *snippetsync.HostKeyError
	var newer *snippets.NewerError
	var damaged *snippets.FormatError
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil || errors.Is(err, context.Canceled):
		return &Problem{Kind: ProblemCancelled, Step: StepRetry, Detail: clean(err.Error())}
	case errors.As(err, &p):
		return p
	case errors.As(err, &key):
		p = &Problem{Kind: ProblemUnknownHostKey, Step: StepAcceptHostKey, HostKey: &key.HostKey}
		if key.Changed {
			p.Kind, p.Step = ProblemChangedHostKey, StepInspectHostKey
		}
	case errors.As(err, &newer):
		p = &Problem{Kind: ProblemNewer, Step: StepUpdate}
	case errors.As(err, &damaged):
		p = &Problem{Kind: ProblemDamaged, Step: StepRepairFile}
	default:
		p = &Problem{Kind: ProblemOther, Step: StepReadDetail}
		for _, k := range kinds {
			if errors.Is(err, k.err) {
				p.Kind, p.Step = k.kind, k.step
				break
			}
		}
	}
	p.Detail = clean(err.Error())
	return p
}

// forAddress adds the ways to give access, where the problem is one that access solves.
func (p *Problem) forAddress(address string) *Problem {
	if p == nil || p.Kind != ProblemNoAccess && p.Kind != ProblemReadOnly {
		return p
	}
	if host, err := snippetsync.TokenHost(address); err == nil {
		p.Host, p.Ways = host, []Way{WayToken, WayDeployKey}
	}
	return p
}

// clean drops control characters and those that hide or turn text. Line breaks stay.
func clean(text string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf):
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, "\uFFFD")))
}
