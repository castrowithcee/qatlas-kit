package snippetsource

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// State is how a source stands.
type State string

// The states of a source.
const (
	// StateLocal is a source without a remote.
	StateLocal State = "local"
	// StateNew has an address and was never transferred.
	StateNew State = "new"
	// StateUpToDate had everything when the remote was last seen.
	StateUpToDate State = "up-to-date"
	// StatePending has changes the remote did not get yet.
	StatePending State = "pending"
	// StateFailed has a Problem.
	StateFailed State = "failed"
)

// Action is something a source allows. Each is a method of Manager.
type Action string

// The actions.
const (
	ActionConnect       Action = "connect"
	ActionSync          Action = "sync"
	ActionCheckAccess   Action = "check-access"
	ActionDisconnect    Action = "disconnect"
	ActionRemove        Action = "remove"
	ActionEnable        Action = "enable"
	ActionDisable       Action = "disable"
	ActionSetToken      Action = "set-token"
	ActionDeployKey     Action = "deploy-key" // makes one or shows the public part
	ActionAcceptHostKey Action = "accept-host-key"
)

// Source is how one source stands.
type Source struct {
	// Name is the name of the folder, which every action takes.
	Name string
	// Title is the name to show: the one the source gives itself, or else Name.
	Title   string
	Address string
	// Folder is where the source lies on this device.
	Folder string
	// Count is the number of snippets and scripts.
	Count int
	Own, Provided,
	// Listed says that the list has the source. Only the own collection and a provided source may lack it.
	Listed,
	Enabled,
	// HasDeployKey says that a deploy key of the source lies on this device.
	HasDeployKey,
	// Busy says that this Manager runs an action for the source.
	Busy bool
	// Access is Read, Write or empty while it is not known.
	Access snippetsync.Access
	State  State
	// Transferred is when the last transfer ended without an error, or zero.
	Transferred time.Time
	// Problem is why the source failed, or nil.
	Problem *Problem
	Actions []Action
}

// Overview is everything there is to draw.
type Overview struct {
	Own Source
	// Others are the further sources in the order of the list, then the provided ones the list lacks.
	Others []Source
	// TokenHosts are the hosts there is a token for on this device.
	TokenHosts []string
	// TokenProblem is why TokenHosts cannot be told, or nil.
	TokenProblem *Problem
}

// Overview reads how everything stands. It asks no server and changes nothing. The error is a *Problem and says that
// the list cannot be read or that ctx ended.
func (m *Manager) Overview(ctx context.Context) (Overview, error) {
	entries, err := m.folder.Load()
	if err != nil {
		return Overview{}, problem(ctx, err)
	}
	keys, err := m.folder.Keys()
	if err != nil {
		return Overview{}, problem(ctx, err)
	}
	hasKey := func(name string) bool {
		return slices.ContainsFunc(keys, func(k string) bool { return strings.EqualFold(k, name) })
	}
	own := snippetsync.Entry{Name: m.opts.Own, Own: true}
	listedOwn := false
	var others []snippetsync.Entry
	for _, e := range entries {
		if m.isOwn(e.Name) {
			own, listedOwn = e, true
		} else {
			others = append(others, e)
		}
	}
	listed := len(others)
	for _, p := range m.opts.Provided {
		if !slices.ContainsFunc(entries, func(e snippetsync.Entry) bool { return strings.EqualFold(e.Name, p.Name) }) {
			others = append(others, snippetsync.Entry{Name: p.Name, Address: p.Address, Disabled: true})
		}
	}
	var out Overview
	out.Own = m.source(ctx, own, listedOwn, hasKey(own.Name))
	for i, e := range others {
		out.Others = append(out.Others, m.source(ctx, e, i < listed, hasKey(e.Name)))
	}
	hosts, err := m.folder.Tokens(ctx)
	out.TokenProblem = problem(ctx, err)
	for _, h := range hosts {
		out.TokenHosts = append(out.TokenHosts, clean(h))
	}
	slices.Sort(out.TokenHosts)
	if ctx.Err() != nil {
		return Overview{}, problem(ctx, context.Cause(ctx))
	}
	return out, nil
}

func (m *Manager) source(ctx context.Context, e snippetsync.Entry, listed, key bool) Source {
	_, provided := m.provided(e.Name)
	s := Source{Name: e.Name, Title: e.Name, Address: clean(e.Address), Own: m.isOwn(e.Name), Provided: provided,
		Listed: listed, Enabled: !e.Disabled, HasDeployKey: key, Busy: m.isBusy(e.Name), State: StateLocal}
	if src, err := m.folder.Source(e.Name); err == nil {
		s.Folder = src.Dir()
	}
	n, contents, err := m.count(e.Name)
	s.Count, s.Problem = n, problem(ctx, err)
	if title := clean(contents.Name); title != "" {
		s.Title = strings.ReplaceAll(title, "\n", " ")
	}
	switch {
	case !listed:
		if e.Address != "" {
			s.State = StateNew
		}
	default:
		st, err := m.folder.State(ctx, e.Name)
		if err == nil {
			err = st.Err
		}
		if errors.Is(err, snippetsync.ErrNoRepository) { // nothing was recorded yet
			err = nil
		}
		s.Access, s.Transferred = st.Access, st.Transferred
		if p := problem(ctx, err).forAddress(e.Address); p != nil {
			s.Problem = p
		}
		switch {
		case e.Address == "":
		case st.Transferred.IsZero():
			s.State = StateNew
		case st.Pending:
			s.State = StatePending
		default:
			s.State = StateUpToDate
		}
	}
	if s.Problem != nil {
		s.State = StateFailed
	}
	s.Actions = actions(s)
	return s
}

// actions are what a source allows as it stands.
func actions(s Source) []Action {
	var out []Action
	switch {
	case s.Busy:
		return nil
	case !s.Own && s.Enabled:
		out = []Action{ActionDisable}
	case !s.Own:
		out = []Action{ActionEnable}
	case s.Address == "":
		out = []Action{ActionConnect}
	}
	if s.Listed && s.Address != "" && s.Enabled {
		out = append(out, ActionSync, ActionCheckAccess)
	}
	if s.Own && s.Address != "" {
		out = append(out, ActionDisconnect)
	}
	if !s.Own && s.Listed && !s.Provided {
		out = append(out, ActionRemove)
	}
	if p := s.Problem; p != nil && len(p.Ways) > 0 {
		out = append(out, ActionSetToken, ActionDeployKey)
	} else if s.HasDeployKey {
		out = append(out, ActionDeployKey)
	}
	if p := s.Problem; p != nil && p.Kind == ProblemUnknownHostKey {
		out = append(out, ActionAcceptHostKey)
	}
	return out
}
