package snippetsource

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// Outcome is how an attempt to connect ended.
type Outcome string

// The outcomes.
const (
	Connected Outcome = "connected"
	// NeedsAccess wants a token or a deploy key, or one that may write: Problem.Ways says which.
	NeedsAccess    Outcome = "needs-access"
	UnknownHostKey Outcome = "unknown-host-key"
	ChangedHostKey Outcome = "changed-host-key"
	Failed         Outcome = "failed"
)

// Attempt is one try to connect, which Resume goes on with and Abandon gives up.
type Attempt struct {
	Name, Address string
	Own           bool
	Outcome       Outcome
	// Problem is nil if Outcome is Connected.
	Problem *Problem

	// made says that a call of this attempt listed the source or gave the own collection its address.
	made bool
}

// Input is what is wrong with what a person typed for a connection.
type Input struct {
	// Name and Address are problems that stop the connection, or nil.
	Name, Address *Problem
	// SameAddress is the name of a source that has this address already, which is only a hint.
	SameAddress string
}

// CheckInput checks the address for the own collection, with an empty name, or the name and address of a new source.
// It reads the list only, and the error is a *Problem that says it cannot be read.
func (m *Manager) CheckInput(name, address string) (Input, error) {
	var in Input
	entries, err := m.folder.Load()
	if err != nil {
		return in, problem(context.Background(), err)
	}
	if err := snippetsync.CheckAddress(address); err != nil {
		in.Address = &Problem{Kind: ProblemAddress, Step: StepFixAddress, Detail: clean(err.Error())}
		if errors.Is(err, snippetsync.ErrCredentials) {
			in.Address.Kind = ProblemCredentials
		}
	}
	for _, p := range m.opts.Provided {
		entries = append(entries, snippetsync.Entry{Name: p.Name, Address: p.Address})
	}
	for _, e := range entries {
		own := name == "" && m.isOwn(e.Name)
		if !own && e.Address != "" && sameAddress(e.Address, address) && in.SameAddress == "" {
			in.SameAddress = e.Name
		}
		if name != "" && strings.EqualFold(e.Name, name) {
			in.Name = &Problem{Kind: ProblemNameTaken, Step: StepOtherName}
		}
	}
	if name == "" {
		return in, nil
	}
	if err := snippetsync.CheckName(name); err != nil {
		in.Name = &Problem{Kind: ProblemName, Step: StepOtherName, Detail: clean(err.Error())}
	} else if m.isOwn(name) {
		in.Name = &Problem{Kind: ProblemNameTaken, Step: StepOtherName}
	}
	return in, nil
}

func sameAddress(a, b string) bool {
	plain := func(s string) string { return strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git") }
	return plain(a) == plain(b)
}

// Connect gives the own collection the remote at address and transfers both ways. The remote may be empty or hold
// snippets. A collection with this address already is transferred only.
func (m *Manager) Connect(ctx context.Context, address string) *Attempt {
	a := &Attempt{Name: m.opts.Own, Address: address, Own: true}
	return m.run(ctx, a, m.connectOwn)
}

// Add puts the source at address into the list under name and gets it.
func (m *Manager) Add(ctx context.Context, name, address string) *Attempt {
	a := &Attempt{Name: name, Address: address}
	return m.run(ctx, a, func(ctx context.Context, a *Attempt) error {
		in, err := m.CheckInput(name, address)
		switch {
		case err != nil:
			return err
		case in.Name != nil:
			return in.Name
		case in.Address != nil:
			return in.Address
		}
		return m.list(ctx, a)
	})
}

// Resume tries again, after access was given or a key of a server accepted.
func (m *Manager) Resume(ctx context.Context, a *Attempt) *Attempt {
	next := &Attempt{Name: a.Name, Address: a.Address, Own: a.Own, made: a.made}
	if a.Own {
		return m.run(ctx, next, m.connectOwn)
	}
	return m.run(ctx, next, func(ctx context.Context, a *Attempt) error {
		e, ok, err := m.entry(a.Name)
		switch {
		case err != nil:
			return err
		case !ok:
			return m.list(ctx, a) // it went away, or never came into the list
		case e.Address != a.Address:
			return snippetsync.ErrHasRemote
		}
		return m.folder.Sync(ctx, e.Name)
	})
}

// run does one try under the claim of the source and sets how it ended.
func (m *Manager) run(ctx context.Context, a *Attempt, try func(context.Context, *Attempt) error) *Attempt {
	release, err := m.claim(a.Name)
	if err == nil {
		defer release()
		err = ctx.Err()
		if err == nil {
			err = try(ctx, a)
		}
	}
	a.Problem = problem(ctx, err).forAddress(a.Address)
	switch {
	case a.Problem == nil:
		a.Outcome = Connected
	case len(a.Problem.Ways) > 0:
		a.Outcome = NeedsAccess
	case a.Problem.Kind == ProblemUnknownHostKey:
		a.Outcome = UnknownHostKey
	case a.Problem.Kind == ProblemChangedHostKey:
		a.Outcome = ChangedHostKey
	default:
		a.Outcome = Failed
	}
	return a
}

func (m *Manager) connectOwn(ctx context.Context, a *Attempt) error {
	if err := snippetsync.CheckAddress(a.Address); err != nil {
		in, loadErr := m.CheckInput("", a.Address)
		if loadErr != nil {
			return loadErr
		}
		return in.Address
	}
	if err := m.ensureOwn(); err != nil {
		return err
	}
	before, _, err := m.entry(a.Name)
	if err != nil {
		return err
	}
	err = m.folder.Connect(ctx, before.Name, a.Address)
	if before.Address != "" {
		return err
	}
	now, _, loadErr := m.entry(a.Name)
	if loadErr != nil {
		return errors.Join(err, loadErr)
	}
	a.made = a.made || now.Address == a.Address
	if err != nil && ctx.Err() != nil && now.Address == a.Address {
		return errors.Join(err, m.takeBack(ctx, func(ctx context.Context) error { return m.folder.Disconnect(ctx, now.Name) }))
	}
	return err
}

// list adds the further source of a and gets it.
func (m *Manager) list(ctx context.Context, a *Attempt) error {
	source, err := m.folder.Source(a.Name)
	if err != nil {
		return err
	}
	// What lies there belongs to someone, and giving up the attempt would delete it.
	if files, err := os.ReadDir(source.Dir()); len(files) > 0 {
		return &Problem{Kind: ProblemFolderInUse, Step: StepOtherName, Detail: clean(source.Dir())}
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := m.folder.Add(snippetsync.Entry{Name: a.Name, Address: a.Address}); err != nil {
		return err
	}
	a.made = true
	err = m.folder.Sync(ctx, a.Name)
	if err != nil && ctx.Err() != nil {
		a.made = false
		return errors.Join(err, m.takeBack(ctx, func(ctx context.Context) error { return m.folder.Remove(ctx, a.Name, true) }))
	}
	return err
}

// takeBack undoes a step of a cancelled call, which its context must not stop.
func (m *Manager) takeBack(ctx context.Context, undo func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	return undo(ctx)
}

// Abandon gives up an attempt that did not connect: it removes the source Add listed, or disconnects what Connect gave
// the own collection. A source that holds snippets meanwhile stays, with ProblemUnsent. The error is a *Problem.
func (m *Manager) Abandon(ctx context.Context, a *Attempt) error {
	if a.Outcome == Connected || !a.made {
		return nil
	}
	release, err := m.claim(a.Name)
	if err != nil {
		return err
	}
	defer release()
	e, ok, err := m.entry(a.Name)
	if err != nil || !ok || e.Address != a.Address {
		return asError(problem(ctx, err))
	}
	if a.Own {
		return asError(problem(ctx, m.folder.Disconnect(ctx, e.Name)))
	}
	if _, provided := m.provided(e.Name); provided {
		return asError(problem(ctx, m.folder.SetDisabled(e.Name, true)))
	}
	n, _, err := m.count(e.Name)
	// A new source without a snippet holds nothing of the person, also where Git cannot tell.
	discard := err == nil && n == 0
	return asError(problem(ctx, m.folder.Remove(ctx, e.Name, discard)))
}

// asError keeps a nil Problem a nil error.
func asError(p *Problem) error {
	if p == nil {
		return nil
	}
	return p
}
