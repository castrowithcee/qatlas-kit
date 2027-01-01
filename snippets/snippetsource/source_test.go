package snippetsource

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// isolate gives Git a home of the test and none of the settings of the person who runs it.
func isolate(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, entry := range os.Environ() {
		if name, value, _ := strings.Cut(entry, "="); strings.HasPrefix(name, "GIT_") {
			t.Setenv(name, value) // restores it
			_ = os.Unsetenv(name)
		}
	}
	home := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME"} {
		t.Setenv(name, home)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func newRemote(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--quiet", "--bare", "-b", "main", dir).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	return dir
}

// fake puts failures in the place of what would need a server.
type fake struct {
	Folder
	connect, sync func(ctx context.Context, name string) error
	setToken      func(token []byte) error
	accept        func(key snippetsync.HostKey) error
}

func (f *fake) AcceptHostKey(ctx context.Context, name string, key snippetsync.HostKey) error {
	if f.accept != nil {
		return f.accept(key)
	}
	return f.Folder.AcceptHostKey(ctx, name, key)
}

func (f *fake) Connect(ctx context.Context, name, address string) error {
	if f.connect != nil {
		return f.connect(ctx, name)
	}
	return f.Folder.Connect(ctx, name, address)
}

func (f *fake) Sync(ctx context.Context, name string) error {
	if f.sync != nil {
		return f.sync(ctx, name)
	}
	return f.Folder.Sync(ctx, name)
}

func (f *fake) SetToken(ctx context.Context, host, user string, token []byte) error {
	if f.setToken != nil {
		return f.setToken(token)
	}
	return f.Folder.SetToken(ctx, host, user, token)
}

const web = "https://example.com/team/snippets.git"

func newManager(t *testing.T, provided ...Provided) (*Manager, *fake) {
	t.Helper()
	isolate(t)
	f, err := snippetsync.New(filepath.Join(t.TempDir(), "sources"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(f, Options{Own: "mine", Provided: provided})
	if err != nil {
		t.Fatal(err)
	}
	fk := &fake{Folder: f}
	m.folder = fk
	return m, fk
}

func overview(t *testing.T, m *Manager) Overview {
	t.Helper()
	o, err := m.Overview(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func add(t *testing.T, m *Manager, name string) {
	t.Helper()
	s, err := m.folder.Source(name)
	if err == nil {
		_, err = s.Add(snippets.Snippet{Name: "Say hello", Command: "echo hello"})
	}
	if err != nil {
		t.Fatal(err)
	}
}

func is(t *testing.T, s Source, state State, actions ...Action) {
	t.Helper()
	if s.State != state || !slices.Equal(s.Actions, actions) {
		t.Errorf("%s: state %q, actions %q, problem %v", s.Name, s.State, s.Actions, s.Problem)
	}
}

func kind(err error) Kind {
	var p *Problem
	if errors.As(err, &p) {
		return p.Kind
	}
	return ""
}

func TestOptions(t *testing.T) {
	f, err := snippetsync.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, opts := range []Options{{}, {Own: "a b"}, {Own: "mine", Provided: []Provided{{"Mine", web}}},
		{Own: "mine", Provided: []Provided{{"team", "ext::sh"}}}} {
		if _, err := New(f, opts); err == nil {
			t.Errorf("%+v", opts)
		}
	}
}

func TestStates(t *testing.T) {
	remote, others := newRemote(t), newRemote(t)
	m, _ := newManager(t, Provided{"extra", newRemote(t)})
	o := overview(t, m)
	is(t, o.Own, StateLocal, ActionConnect)
	is(t, o.Others[0], StateNew, ActionEnable)
	if o.Own.Listed || o.Others[0].Listed || o.Others[0].Enabled {
		t.Error("reading listed a source")
	}
	if _, err := os.Lstat(o.Own.Folder); err == nil {
		t.Error("reading made a folder")
	}

	add(t, m, "mine")
	if a := m.Connect(t.Context(), remote); a.Outcome != Connected {
		t.Fatal(a.Outcome, a.Problem)
	}
	o = overview(t, m)
	is(t, o.Own, StateUpToDate, ActionSync, ActionCheckAccess, ActionDisconnect)
	if o.Own.Count != 1 || o.Own.Access != snippetsync.Write || o.Own.Transferred.IsZero() {
		t.Error(o.Own.Count, o.Own.Access, o.Own.Transferred)
	}
	add(t, m, "mine")
	is(t, overview(t, m).Own, StatePending, ActionSync, ActionCheckAccess, ActionDisconnect)
	if err := m.Sync(t.Context(), "mine"); err != nil {
		t.Fatal(err)
	}

	if a := m.Add(t.Context(), "team", others); a.Outcome != Connected {
		t.Fatal(a.Outcome, a.Problem)
	}
	team := func() Source { return overview(t, m).Others[0] }
	is(t, team(), StateUpToDate, ActionDisable, ActionSync, ActionCheckAccess, ActionRemove)
	if _, err := m.SetEnabled(t.Context(), "team", false); err != nil {
		t.Fatal(err)
	}
	is(t, team(), StateUpToDate, ActionEnable, ActionRemove)

	a, err := m.SetEnabled(t.Context(), "extra", true)
	if err != nil || a == nil || a.Outcome != Connected {
		t.Fatal(a, err)
	}
	extra := overview(t, m).Others[1]
	if !extra.Listed || !extra.Provided || slices.Contains(extra.Actions, ActionRemove) {
		t.Error(extra)
	}
	if k := kind(m.Remove(t.Context(), "extra", true)); k != ProblemProvided {
		t.Error(k)
	}
	if k := kind(m.Remove(t.Context(), "mine", true)); k != ProblemOwn {
		t.Error(k)
	}
	if _, err := m.SetEnabled(t.Context(), "extra", false); err != nil {
		t.Fatal(err)
	}

	// A remote that is gone.
	if err := os.RemoveAll(remote); err != nil {
		t.Fatal(err)
	}
	if err := m.Sync(t.Context(), "mine"); err == nil {
		t.Fatal("synced")
	}
	if own := overview(t, m).Own; own.State != StateFailed || own.Problem.Detail == "" {
		t.Error(own.State, own.Problem)
	}
}

func TestImpact(t *testing.T) {
	m, _ := newManager(t)
	add(t, m, "mine")
	if a := m.Connect(t.Context(), newRemote(t)); a.Outcome != Connected {
		t.Fatal(a.Problem)
	}
	in, err := m.Impact(t.Context(), "mine")
	if err != nil || in.Unsent || in.Count != 1 {
		t.Fatal(in, err)
	}
	add(t, m, "mine")
	if in, err = m.Impact(t.Context(), "mine"); err != nil || !in.Unsent || in.Detail == "" {
		t.Fatal(in, err)
	}
	if err := m.Disconnect(t.Context(), "mine"); err != nil {
		t.Fatal(err)
	}
	if own := overview(t, m).Own; own.State != StateLocal || own.Count != 2 {
		t.Error(own.State, own.Count)
	}

	if a := m.Add(t.Context(), "team", newRemote(t)); a.Outcome != Connected {
		t.Fatal(a.Problem)
	}
	if in, err = m.Impact(t.Context(), "team"); err != nil || in.Unsent {
		t.Fatal(in, err)
	}
	add(t, m, "team")
	if in, err = m.Impact(t.Context(), "team"); err != nil || !in.Unsent {
		t.Fatal(in, err)
	}
	if k := kind(m.Remove(t.Context(), "team", false)); k != ProblemUnsent {
		t.Fatal(k)
	}
	if err := m.Remove(t.Context(), "team", true); err != nil {
		t.Fatal(err)
	}
	if n := len(overview(t, m).Others); n != 0 {
		t.Error(n)
	}
}

func TestOutcomes(t *testing.T) {
	key := &snippetsync.HostKeyError{HostKey: snippetsync.HostKey{Host: "example.com", Fingerprint: "SHA256:invented"}}
	changed := &snippetsync.HostKeyError{HostKey: snippetsync.HostKey{Host: "example.com", Changed: true}}
	m, fk := newManager(t)
	for _, c := range []struct {
		err     error
		outcome Outcome
		kind    Kind
		step    Step
	}{
		{fmt.Errorf("%w: \x1b[31mdenied\u202e", snippetsync.ErrNoAccess), NeedsAccess, ProblemNoAccess, StepGiveAccess},
		{snippetsync.ErrReadOnly, NeedsAccess, ProblemReadOnly, StepAllowWriting},
		{key, UnknownHostKey, ProblemUnknownHostKey, StepAcceptHostKey},
		{changed, ChangedHostKey, ProblemChangedHostKey, StepInspectHostKey},
		{snippetsync.ErrUnreachable, Failed, ProblemUnreachable, StepRetry},
		{snippetsync.ErrTokenStore, Failed, ProblemTokenStore, StepUnlockStore},
		{errors.New("something"), Failed, ProblemOther, StepReadDetail},
	} {
		fk.connect = func(context.Context, string) error { return c.err }
		a := m.Connect(t.Context(), web)
		p := a.Problem
		if a.Outcome != c.outcome || p.Kind != c.kind || p.Step != c.step || strings.ContainsAny(p.Detail, "\x1b\u202e") {
			t.Errorf("%v: %v %+v", c.err, a.Outcome, p)
		}
		if (a.Outcome == NeedsAccess) != (p.Host == "example.com" && len(p.Ways) == 2) {
			t.Errorf("%v: ways %q %q", c.err, p.Host, p.Ways)
		}
		if err := m.Abandon(t.Context(), a); err != nil {
			t.Error(err)
		}
		if own := overview(t, m).Own; own.Address != "" || own.State != StateLocal {
			t.Error(own.Address, own.State)
		}
	}

	// Access by deploy key: it is made once and shown again, and the attempt goes on.
	fk.connect = func(context.Context, string) error { return snippetsync.ErrNoAccess }
	a := m.Connect(t.Context(), web)
	public, err := m.DeployKey(t.Context(), a.Name)
	again, err2 := m.DeployKey(t.Context(), a.Name)
	if err != nil || err2 != nil || public != again || !strings.HasPrefix(public, "ssh-ed25519 ") {
		t.Fatal(public, again, err, err2)
	}
	if own := overview(t, m).Own; !own.HasDeployKey || !slices.Contains(own.Actions, ActionDeployKey) {
		t.Error(own.HasDeployKey, own.Actions)
	}
	// By token.
	if err := m.SetToken(t.Context(), "example.com", "", []byte(strings.Repeat("t", 12))); err != nil {
		t.Fatal(err)
	}
	if got := overview(t, m).TokenHosts; !slices.Equal(got, []string{"example.com"}) {
		t.Error(got)
	}
	fk.connect = func(context.Context, string) error { return nil }
	if next := m.Resume(t.Context(), a); next.Outcome != Connected || next.Problem != nil {
		t.Error(next.Outcome, next.Problem)
	}
	if err := m.RemoveToken(t.Context(), "example.com"); err != nil {
		t.Fatal(err)
	}
}

func TestAddThatNeedsAccess(t *testing.T) {
	m, fk := newManager(t)
	fk.sync = func(context.Context, string) error { return snippetsync.ErrNoAccess }
	a := m.Add(t.Context(), "team", web)
	if a.Outcome != NeedsAccess {
		t.Fatal(a.Outcome, a.Problem)
	}
	if s := overview(t, m).Others[0]; s.State != StateNew || !s.Listed {
		t.Error(s.State, s.Listed)
	}
	if next := m.Resume(t.Context(), a); next.Outcome != NeedsAccess {
		t.Error(next.Outcome, next.Problem)
	}
	if err := m.Abandon(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if n := len(overview(t, m).Others); n != 0 {
		t.Error(n)
	}
}

func TestInput(t *testing.T) {
	m, _ := newManager(t, Provided{"extra", web})
	in, err := m.CheckInput("EXTRA", "https://example.com/team/snippets")
	if err != nil || in.Name == nil || in.Name.Kind != ProblemNameTaken || in.Address != nil || in.SameAddress != "extra" {
		t.Fatal(in, err)
	}
	if in, _ = m.CheckInput("mine", "https://ada:x@example.com/a.git"); in.Name == nil || in.Address.Kind != ProblemCredentials {
		t.Error(in)
	}
	if in, _ = m.CheckInput("a b", ""); in.Name.Kind != ProblemName || in.Address.Kind != ProblemAddress {
		t.Error(in)
	}
	if a := m.Add(t.Context(), "extra", web); a.Outcome != Failed || a.Problem.Kind != ProblemNameTaken {
		t.Error(a.Outcome, a.Problem)
	}
	s, err := m.folder.Source("team")
	if err != nil {
		t.Fatal(err)
	}
	add(t, m, "team")
	if a := m.Add(t.Context(), "team", web); a.Problem.Kind != ProblemFolderInUse {
		t.Error(a.Problem)
	}
	if _, err := os.Stat(s.Dir()); err != nil {
		t.Error(err)
	}
}

func TestCancel(t *testing.T) {
	m, fk := newManager(t)
	add(t, m, "mine")
	remote := newRemote(t)

	// The own collection got its address already when the person ends the call.
	ctx, cancel := context.WithCancel(t.Context())
	real := fk.Folder
	fk.connect = func(ctx context.Context, name string) error {
		if err := real.Connect(context.WithoutCancel(ctx), name, remote); err != nil {
			return err
		}
		cancel()
		return ctx.Err()
	}
	a := m.Connect(ctx, remote)
	if a.Outcome != Failed || a.Problem.Kind != ProblemCancelled {
		t.Fatal(a.Outcome, a.Problem)
	}
	if own := overview(t, m).Own; own.Address != "" || own.Count != 1 {
		t.Error(own.Address, own.Count)
	}

	// A new source, while a second action for it is refused.
	ctx, cancel = context.WithCancel(t.Context())
	started := make(chan struct{})
	fk.sync = func(ctx context.Context, _ string) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}
	done := make(chan *Attempt)
	go func() { done <- m.Add(ctx, "team", remote) }()
	<-started
	if k := kind(m.Sync(t.Context(), "TEAM")); k != ProblemBusy {
		t.Error(k)
	}
	if s := overview(t, m).Others[0]; !s.Busy || s.Actions != nil {
		t.Error(s.Busy, s.Actions)
	}
	cancel()
	if a := <-done; a.Problem.Kind != ProblemCancelled {
		t.Fatal(a.Problem)
	}
	if n := len(overview(t, m).Others); n != 0 {
		t.Error("the source stayed", n)
	}
	if k := kind(m.Sync(ctx, "mine")); k != ProblemCancelled {
		t.Error(k)
	}
}

func TestTokenShowsNowhere(t *testing.T) {
	m, fk := newManager(t)
	token := "invented+" + strings.Repeat("Z7", 8)
	given := []byte(token)
	fk.setToken = func(b []byte) error { return fmt.Errorf("the store refused %s", b) }
	err := m.SetToken(t.Context(), "example.com", "", given)
	if err == nil || string(given) != strings.Repeat("\x00", len(token)) {
		t.Fatal(err, given)
	}
	fk.setToken = nil
	if err := m.SetToken(t.Context(), "example.com", "ada", []byte(token)); err != nil {
		t.Fatal(err)
	}
	fk.sync = func(context.Context, string) error { return snippetsync.ErrNoAccess }
	a := m.Add(t.Context(), "team", web)
	in, inErr := m.Impact(t.Context(), "team")
	if inErr != nil || in.TokenHost != "example.com" {
		t.Fatal(in, inErr)
	}
	o := overview(t, m)
	for _, v := range []any{err, a, *a, a.Problem, *a.Problem, o, in, m, *fk} {
		if text := fmt.Sprintf("%v %+v %#v", v, v, v); strings.Contains(text, token) {
			t.Errorf("the token is in %T", v)
		}
	}
}

func TestNilProblemPrintsWithoutPanic(t *testing.T) {
	if got := (*Problem)(nil).Error(); got != "<nil>" {
		t.Errorf("Error of a nil Problem = %q", got)
	}
	want := "{  false  <nil> false} {Name: Address: Own:false Outcome: Problem:<nil> made:false}"
	if got := fmt.Sprintf("%v %+v", Attempt{}, Attempt{}); got != want {
		t.Errorf("an Attempt without a problem prints %q, want %q", got, want)
	}
}

func TestAcceptHostKey(t *testing.T) {
	m, fk := newManager(t)
	reported := snippetsync.HostKey{Address: "git@example.com:team/snippets.git", Host: "example.com", Type: "ssh-ed25519",
		Fingerprint: "SHA256:invented"}
	fk.sync = func(context.Context, string) error { return &snippetsync.HostKeyError{HostKey: reported} }
	a := m.Add(t.Context(), "team", web)
	if a.Outcome != UnknownHostKey || a.Problem.HostKey == nil {
		t.Fatal(a.Outcome, a.Problem)
	}
	var got []snippetsync.HostKey
	fk.accept = func(key snippetsync.HostKey) error {
		got = append(got, key)
		return nil
	}
	if err := m.AcceptHostKey(t.Context(), a.Name, *a.Problem.HostKey); err != nil || !slices.Equal(got, []snippetsync.HostKey{reported}) {
		t.Fatal(err, got)
	}
	changed := reported
	changed.Fingerprint, changed.Changed = "SHA256:another", true
	fk.accept = func(snippetsync.HostKey) error { return &snippetsync.HostKeyError{HostKey: changed} }
	err := m.AcceptHostKey(t.Context(), a.Name, reported)
	var p *Problem
	if !errors.As(err, &p) || p.Kind != ProblemChangedHostKey || p.Step != StepInspectHostKey || p.HostKey == nil || *p.HostKey != changed {
		t.Fatal(err)
	}
}
