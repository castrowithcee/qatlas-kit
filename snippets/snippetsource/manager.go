package snippetsource

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// Provided is a source the tool offers. It is off until a person turns it on.
type Provided struct {
	Name, Address string
}

// Options are what the tool says about its sources.
type Options struct {
	// Own is the name of the folder of the own collection.
	Own string
	// Provided are the sources the tool offers.
	Provided []Provided
}

// Folder is what a Manager needs of the folder of the sources. *snippetsync.Folder satisfies it. A program with its own
// way to get at remotes, such as a simulation, wraps one. The methods behave as those of *snippetsync.Folder, and they
// report failures with its errors.
type Folder interface {
	Load() ([]snippetsync.Entry, error)
	Source(name string) (*snippets.Source, error)
	Add(snippetsync.Entry) error
	SetDisabled(name string, disabled bool) error
	State(ctx context.Context, name string) (snippetsync.State, error)
	Sync(ctx context.Context, name string) error
	CheckAccess(ctx context.Context, name string) (snippetsync.Access, error)
	Connect(ctx context.Context, name, address string) error
	Disconnect(ctx context.Context, name string) error
	Remove(ctx context.Context, name string, discard bool) error
	Unsent(ctx context.Context, name string) error
	SetToken(ctx context.Context, host, user string, token []byte) error
	RemoveToken(ctx context.Context, host string) error
	Tokens(ctx context.Context) ([]string, error)
	MakeKey(name string) (string, error)
	PublicKey(name string) (string, error)
	Keys() ([]string, error)
	AcceptHostKey(ctx context.Context, name string, key snippetsync.HostKey) error
}

// Manager holds the sources of one folder for one program. It may be used from several goroutines.
type Manager struct {
	folder Folder
	opts   Options

	mu   sync.Mutex
	busy map[string]bool // by the name in small letters
}

// New returns the Manager of folder. It reads and creates nothing.
func New(f Folder, opts Options) (*Manager, error) {
	if real, ok := f.(*snippetsync.Folder); f == nil || ok && real == nil {
		return nil, errors.New("the folder of the sources is required")
	}
	if err := snippetsync.CheckName(opts.Own); err != nil {
		return nil, fmt.Errorf("the own source: %w", err)
	}
	names := map[string]bool{strings.ToLower(opts.Own): true}
	for _, p := range opts.Provided {
		if err := errors.Join(snippetsync.CheckName(p.Name), snippetsync.CheckAddress(p.Address)); err != nil {
			return nil, fmt.Errorf("the provided source %q: %w", p.Name, err)
		}
		if names[strings.ToLower(p.Name)] {
			return nil, fmt.Errorf("the source %q is named twice", p.Name)
		}
		names[strings.ToLower(p.Name)] = true
	}
	opts.Provided = slices.Clone(opts.Provided)
	return &Manager{folder: f, opts: opts, busy: map[string]bool{}}, nil
}

// claim takes the source for one action until release is called.
func (m *Manager) claim(name string) (release func(), err error) {
	key := strings.ToLower(name)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy[key] {
		return nil, &Problem{Kind: ProblemBusy, Step: StepWait}
	}
	m.busy[key] = true
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.busy, key)
	}, nil
}

func (m *Manager) isBusy(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.busy[strings.ToLower(name)]
}

// entry returns the entry of the list, with ok false where it has none.
func (m *Manager) entry(name string) (e snippetsync.Entry, ok bool, err error) {
	entries, err := m.folder.Load()
	if err != nil {
		return e, false, err
	}
	for _, e := range entries {
		if strings.EqualFold(e.Name, name) {
			return e, true, nil
		}
	}
	return e, false, nil
}

func (m *Manager) provided(name string) (Provided, bool) {
	for _, p := range m.opts.Provided {
		if strings.EqualFold(p.Name, name) {
			return p, true
		}
	}
	return Provided{}, false
}

func (m *Manager) isOwn(name string) bool { return strings.EqualFold(name, m.opts.Own) }

// ensureOwn puts the own collection into the list.
func (m *Manager) ensureOwn() error {
	err := m.folder.Add(snippetsync.Entry{Name: m.opts.Own, Own: true})
	if errors.Is(err, snippetsync.ErrExists) {
		return nil
	}
	return err
}

// count returns how many snippets and scripts the source holds.
func (m *Manager) count(name string) (int, snippets.Contents, error) {
	s, err := m.folder.Source(name)
	if err != nil {
		return 0, snippets.Contents{}, err
	}
	c, err := s.Load()
	return len(c.Snippets) + len(c.Scripts), c, err
}
