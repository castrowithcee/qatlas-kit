package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// The example addresses of the snippet sources in the settings. Nothing is ever asked over a network: a repository on this
// device in the temporary folder stands behind each of them, and no other address is reached.
const (
	addressMine    = "https://example.com/mine.git"
	addressHerbs   = "https://example.com/herbs.git"
	addressOrchard = "https://example.com/orchard.git" // the source the demo offers itself
	addressPrivate = "https://example.com/private.git" // needs a token or a deploy key
	addressSlow    = "https://example.com/slow.git"    // takes a while and can be cancelled
	addressNewKey  = "git@example.org:notes.git"       // the key of the server is not known
	addressOffline = "https://offline.example.com/notes.git"
)

// repositories are the repositories behind the addresses, each with the snippets it starts with.
var repositories = map[string]map[string]string{
	addressMine: nil,
	addressHerbs: {"snippets/list-herbs.yaml": "name: list-herbs\ntext: ls herbs\ntags: [garden]\n",
		"snippets/dry-herbs.yaml": "name: dry-herbs\ntext: echo drying {{herb}}\ntags: [garden]\n"},
	addressOrchard: {"snippets/pick-apples.yaml": "name: pick-apples\ntext: echo picking apples\ntags: [garden]\n"},
	addressPrivate: {"snippets/count-seeds.yaml": "name: count-seeds\ntext: wc -l seeds.txt\ntags: [garden]\n"},
	addressSlow:    {"snippets/turn-compost.yaml": "name: turn-compost\ntext: echo turning the compost\ntags: [garden]\n"},
	addressNewKey:  {"snippets/note-frost.yaml": "name: note-frost\ntext: echo frost tonight\ntags: [garden]\n"},
}

// demoFolder is the folder of the sample sources as the manager of the Snippets tab sees it. The list of the sources
// holds the paths of the repositories, the manager the example addresses, and the failures a real server would cause
// are made up here.
type demoFolder struct {
	*snippetsync.Folder
	remotes string
	// wait is how long the slow address takes.
	wait time.Duration

	mu       sync.Mutex
	accepted bool             // the key of example.org
	failed   map[string]error // why the last transfer of a source failed, by its name in small letters
	seed     sync.Once
	seedErr  error
}

func newDemoFolder(folder *snippetsync.Folder, remotes string) *demoFolder {
	return &demoFolder{Folder: folder, remotes: remotes, wait: 8 * time.Second, failed: map[string]error{}}
}

// path is the repository behind address, or address itself.
func (f *demoFolder) path(address string) string {
	if _, ok := repositories[address]; ok {
		return filepath.Join(f.remotes, repositoryName(address))
	}
	return address
}

func repositoryName(address string) string {
	return address[strings.LastIndexAny(address, "/:")+1:]
}

func (f *demoFolder) Load() ([]snippetsync.Entry, error) {
	entries, err := f.Folder.Load()
	for i, e := range entries {
		for address := range repositories {
			if e.Address == f.path(address) {
				entries[i].Address = address
			}
		}
	}
	return entries, err
}

func (f *demoFolder) Add(e snippetsync.Entry) error {
	e.Address = f.path(e.Address)
	return f.Folder.Add(e)
}

func (f *demoFolder) Connect(ctx context.Context, name, address string) error {
	if err := f.reach(ctx, name, address); err != nil {
		return err
	}
	return f.Folder.Connect(ctx, name, f.path(address))
}

func (f *demoFolder) Sync(ctx context.Context, name string) error {
	entries, err := f.Load()
	if err != nil {
		return err
	}
	at := slices.IndexFunc(entries, func(e snippetsync.Entry) bool { return strings.EqualFold(e.Name, name) })
	if at >= 0 && entries[at].Address != "" {
		if err := f.reach(ctx, name, entries[at].Address); err != nil {
			return err
		}
	}
	return f.Folder.Sync(ctx, name)
}

// State adds the made-up failure of the last transfer, which the real folder knows nothing of.
func (f *demoFolder) State(ctx context.Context, name string) (snippetsync.State, error) {
	state, err := f.Folder.State(ctx, name)
	f.mu.Lock()
	defer f.mu.Unlock()
	if failed := f.failed[strings.ToLower(name)]; failed != nil {
		state.Err = failed
	}
	return state, err
}

// AcceptHostKey keeps the consent in memory: the real one would write to the known_hosts file of the person.
func (f *demoFolder) AcceptHostKey(_ context.Context, _ string, _ snippetsync.HostKey) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accepted = true
	return nil
}

// reach answers as the server of address would and keeps a failure for State.
func (f *demoFolder) reach(ctx context.Context, name, address string) error {
	f.seed.Do(func() { f.seedErr = f.create(context.WithoutCancel(ctx)) })
	err := f.seedErr
	if err == nil {
		err = f.answer(ctx, name, address)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failed[strings.ToLower(name)] = err
	return err
}

func (f *demoFolder) answer(ctx context.Context, name, address string) error {
	switch address {
	case addressSlow:
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(f.wait):
		}
	case addressOffline:
		return fmt.Errorf("%w: the server of the demo does not answer", snippetsync.ErrUnreachable)
	case addressPrivate:
		hosts, err := f.Tokens(ctx)
		if err != nil {
			return err
		}
		keys, err := f.Keys()
		if err != nil {
			return err
		}
		if !slices.Contains(hosts, "example.com") && !slices.Contains(keys, name) {
			return fmt.Errorf("%w: the server of the demo asks for a token or a deploy key", snippetsync.ErrNoAccess)
		}
	case addressNewKey:
		f.mu.Lock()
		defer f.mu.Unlock()
		if !f.accepted {
			return &snippetsync.HostKeyError{HostKey: snippetsync.HostKey{Address: address, Host: "example.org", Type: "ssh-ed25519",
				Fingerprint: "SHA256:inventedFingerprintOfTheDemoServer"}}
		}
	}
	if _, ok := repositories[address]; !ok {
		return fmt.Errorf("%w: the demo reaches only its example addresses", snippetsync.ErrUnreachable)
	}
	return nil
}

// create makes the repositories and fills them, which needs Git. Without it the actions say that Git is missing.
func (f *demoFolder) create(ctx context.Context) error {
	if _, err := exec.LookPath("git"); err != nil {
		return snippetsync.ErrNoGit
	}
	seed, err := snippetsync.New(filepath.Join(f.remotes, "seed"))
	if err != nil {
		return err
	}
	for address, files := range repositories {
		path, name := f.path(address), strings.TrimSuffix(repositoryName(address), ".git")
		for _, args := range [][]string{{"init", "--quiet", "--bare", path}, {"-C", path, "symbolic-ref", "HEAD", "refs/heads/main"}} {
			if out, err := exec.CommandContext(ctx, "git", args...).CombinedOutput(); err != nil {
				return fmt.Errorf("make the repository of the demo: %w: %s", err, out)
			}
		}
		if len(files) == 0 {
			continue
		}
		if err := seed.Add(snippetsync.Entry{Name: name, Own: true, Address: path}); err != nil {
			return err
		}
		source, err := seed.Source(name)
		if err != nil {
			return err
		}
		if err := writeFiles(source.Dir(), files); err != nil {
			return err
		}
		if err := seed.Sync(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

func writeFiles(dir string, files map[string]string) error {
	for at, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(at))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// isolateGit makes the Git this program starts read nothing of what the person has set up, neither the configuration
// nor the files for ignored names and attributes.
func isolateGit(dir string) error {
	return errors.Join(os.Setenv("GIT_CONFIG_GLOBAL", os.DevNull), os.Setenv("GIT_CONFIG_NOSYSTEM", "1"),
		os.Setenv("XDG_CONFIG_HOME", dir))
}
