package snippetsource

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// The actions below return a *Problem as their error.

// act runs one action under the claim of the source.
func (m *Manager) act(ctx context.Context, name string, work func() error) error {
	release, err := m.claim(name)
	if err != nil {
		return err
	}
	defer release()
	if err := ctx.Err(); err != nil {
		return problem(ctx, err)
	}
	address := ""
	if e, ok, err := m.entry(name); err == nil && ok {
		address = e.Address
	}
	return asError(problem(ctx, work()).forAddress(address))
}

// Sync brings the source and its remote to the same state.
func (m *Manager) Sync(ctx context.Context, name string) error {
	return m.act(ctx, name, func() error { return m.folder.Sync(ctx, name) })
}

// CheckAccess asks the remote what the login may do, and changes nothing there.
func (m *Manager) CheckAccess(ctx context.Context, name string) (access snippetsync.Access, err error) {
	err = m.act(ctx, name, func() (err error) {
		access, err = m.folder.CheckAccess(ctx, name)
		return err
	})
	return access, err
}

// Disconnect takes the remote away from the source. Its snippets, history and deploy key stay.
func (m *Manager) Disconnect(ctx context.Context, name string) error {
	return m.act(ctx, name, func() error { return m.folder.Disconnect(ctx, name) })
}

// Remove deletes a further source with its folder and deploy key. discard says that changes the remote did not get may
// be lost. The own collection and provided sources are never removed.
func (m *Manager) Remove(ctx context.Context, name string, discard bool) error {
	return m.act(ctx, name, func() error {
		if m.isOwn(name) {
			return snippetsync.ErrOwn
		}
		if _, ok := m.provided(name); ok {
			return &Problem{Kind: ProblemProvided, Step: StepTurnOff}
		}
		return m.folder.Remove(ctx, name, discard)
	})
}

// SetEnabled turns a further source on or off for every program. A provided source that is turned on for the first
// time comes into the list and is got, and the Attempt says how that went. Otherwise the Attempt is nil.
func (m *Manager) SetEnabled(ctx context.Context, name string, enabled bool) (*Attempt, error) {
	if p, ok := m.provided(name); ok && enabled {
		if _, listed, err := m.entry(p.Name); err == nil && !listed {
			a := m.run(ctx, &Attempt{Name: p.Name, Address: p.Address}, m.list)
			return a, asError(a.Problem)
		}
	}
	return nil, m.act(ctx, name, func() error {
		err := m.folder.SetDisabled(name, !enabled)
		if _, ok := m.provided(name); ok && !enabled && errors.Is(err, snippetsync.ErrUnknown) {
			return nil // it is not listed, so it is off
		}
		return err
	})
}

// Impact is what disconnecting or removing a source would do. A token of the host stays in both cases.
type Impact struct {
	Name, Folder, Address string
	// Count is the number of snippets and scripts.
	Count int
	// Unsent says that something may be on this device alone, which Disconnect keeps and Remove loses. Detail says
	// what, or why it cannot be told.
	Unsent bool
	Detail string
	// HasDeployKey says that a deploy key lies on this device, which Disconnect keeps and Remove deletes.
	HasDeployKey bool
	// TokenHost is the host with a token for the address, or empty.
	TokenHost string
}

// Impact tells before Disconnect or Remove what stays and what would be lost. It asks no server.
func (m *Manager) Impact(ctx context.Context, name string) (Impact, error) {
	var out Impact
	err := m.act(ctx, name, func() error {
		e, ok, err := m.entry(name)
		if err != nil {
			return err
		}
		if !ok {
			return snippetsync.ErrUnknown
		}
		source, err := m.folder.Source(e.Name)
		if err != nil {
			return err
		}
		out = Impact{Name: e.Name, Folder: source.Dir(), Address: clean(e.Address)}
		n, _, countErr := m.count(e.Name)
		out.Count = n
		if err := m.folder.Unsent(ctx, e.Name); errors.Is(err, snippetsync.ErrNotTransferred) {
			// A source without snippets that never got a repository holds nothing.
			if n > 0 || countErr != nil || !errors.Is(err, snippetsync.ErrNoRepository) {
				out.Unsent, out.Detail = true, clean(err.Error())
			}
		} else if err != nil {
			return err
		}
		keys, err := m.folder.Keys()
		if err != nil {
			return err
		}
		for _, k := range keys {
			out.HasDeployKey = out.HasDeployKey || k == e.Name
		}
		if host, err := snippetsync.TokenHost(e.Address); err == nil {
			hosts, err := m.folder.Tokens(ctx)
			if err != nil {
				return err
			}
			for _, h := range hosts {
				if h == host {
					out.TokenHost = host
				}
			}
		}
		return nil
	})
	return out, err
}

// SetToken stores the token for host, with the user it belongs to, which most servers do not look at. The bytes of
// token are overwritten in any case.
func (m *Manager) SetToken(ctx context.Context, host, user string, token []byte) error {
	defer clear(token)
	// An error of the store of the application may repeat what it got.
	hide := &redact.Redactor{}
	hide.Add(string(token))
	p := problem(ctx, m.folder.SetToken(ctx, host, user, token))
	if p != nil {
		p.Detail = hide.Apply(p.Detail)
	}
	return asError(p)
}

// RemoveToken deletes the token for host from this device. It stays valid at the server.
func (m *Manager) RemoveToken(ctx context.Context, host string) error {
	return asError(problem(ctx, m.folder.RemoveToken(ctx, host)))
}

// DeployKey returns the public part of the deploy key of the source, and makes the key if there is none.
func (m *Manager) DeployKey(ctx context.Context, name string) (public string, err error) {
	err = m.act(ctx, name, func() (err error) {
		if public, err = m.folder.PublicKey(name); !errors.Is(err, snippetsync.ErrNoKey) {
			return err
		}
		if m.isOwn(name) {
			if err := m.ensureOwn(); err != nil {
				return err
			}
		}
		public, err = m.folder.MakeKey(name)
		if errors.Is(err, snippetsync.ErrKeyExists) { // another program made it
			public, err = m.folder.PublicKey(name)
		}
		return err
	})
	return public, err
}

// AcceptHostKey takes the key of a server that a person agreed to, as Problem.HostKey had it. A key that changed is
// refused.
func (m *Manager) AcceptHostKey(ctx context.Context, name string, key snippetsync.HostKey) error {
	return m.act(ctx, name, func() error { return m.folder.AcceptHostKey(ctx, name, key) })
}
