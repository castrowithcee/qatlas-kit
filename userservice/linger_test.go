package userservice

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
)

const (
	showLinger   = "loginctl show-user 4242 --property=Linger"
	listUsers    = "loginctl list-users --no-legend"
	enableLinger = "loginctl --no-ask-password enable-linger 4242"
)

func withUID(uid int) Option { return func(o *options) { o.uid = uid } }

func newLingerService(t *testing.T, replies map[string]reply) (*Service, *fake) {
	t.Helper()
	f := &fake{replies: replies}
	s, err := New(Config{Program: "tool"}, withGOOS("linux"), withUID(4242), withEnv(map[string]string{"HOME": "/home/example"}), f.runner())
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func TestLinger(t *testing.T) {
	failed := reply{out: "invented manager output", err: exitError(1)}
	tests := []struct {
		name    string
		replies map[string]reply
		want    bool
		wantErr string
	}{
		{"enabled", map[string]reply{showLinger: {out: "Linger=yes\n"}}, true, ""},
		{"disabled", map[string]reply{showLinger: {out: "Linger=no\n"}}, false, ""},
		{"not logged in", map[string]reply{showLinger: failed, listUsers: {out: " 997 example yes lingering\n14242 other no active\n"}}, false, ""},
		{"nobody logged in", map[string]reply{showLinger: failed}, false, ""},
		{"known user unreadable", map[string]reply{showLinger: failed, listUsers: {out: "4242 example no active\n"}}, false, "show-user"},
		{"no login manager", map[string]reply{showLinger: failed, listUsers: failed}, false, "list-users"},
		{"unknown value", map[string]reply{showLinger: {out: "Linger=invented manager output\n"}}, false, "show-user"},
		{"no value", map[string]reply{}, false, "show-user"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := newLingerService(t, tt.replies)
			got, err := s.Linger(context.Background())
			if got != tt.want || (err != nil) != (tt.wantErr != "") {
				t.Fatalf("got %v, %v", got, err)
			}
			if err != nil && (!strings.Contains(err.Error(), tt.wantErr) || strings.Contains(err.Error(), "invented manager output")) {
				t.Fatalf("error %v", err)
			}
		})
	}
}

func TestEnableLinger(t *testing.T) {
	ctx := context.Background()
	failed := reply{out: "invented manager output", err: exitError(1)}

	s, f := newLingerService(t, nil)
	if err := s.EnableLinger(ctx); err != nil {
		t.Fatal(err)
	}
	if got := f.take(); !slices.Equal(got, []string{enableLinger}) {
		t.Fatalf("calls %q", got)
	}

	for name, replies := range map[string]map[string]reply{
		"logged in":     {enableLinger: failed, showLinger: {out: "Linger=no\n"}},
		"not logged in": {enableLinger: failed, showLinger: failed},
	} {
		s, _ = newLingerService(t, replies)
		err := s.EnableLinger(ctx)
		var refused *LingerRefusedError
		if !errors.As(err, &refused) || refused.Command != "loginctl enable-linger 4242" || !strings.Contains(err.Error(), refused.Command) {
			t.Fatalf("%s: %v", name, err)
		}
		if !errors.Is(err, exitError(1)) || strings.Contains(err.Error(), "invented manager output") {
			t.Fatalf("%s: %v", name, err)
		}
	}

	s, _ = newLingerService(t, map[string]reply{enableLinger: failed, showLinger: {out: "Linger=yes\n"}})
	if err := s.EnableLinger(ctx); err != nil {
		t.Fatalf("already enabled: %v", err)
	}

	s, _ = newLingerService(t, map[string]reply{enableLinger: failed, showLinger: failed, listUsers: failed})
	err := s.EnableLinger(ctx)
	var refused *LingerRefusedError
	if err == nil || errors.As(err, &refused) || strings.Contains(err.Error(), "invented manager output") {
		t.Fatalf("no login manager: %v", err)
	}
}

func TestLingerUnsupported(t *testing.T) {
	ctx := context.Background()
	for _, goos := range []string{"darwin", "windows"} {
		f := &fake{}
		s := &Service{o: options{goos: goos}}
		f.runner()(&s.o)
		if _, err := s.Linger(ctx); !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: Linger: %v", goos, err)
		}
		if err := s.EnableLinger(ctx); !errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: EnableLinger: %v", goos, err)
		}
		if got := f.take(); len(got) != 0 {
			t.Errorf("%s: calls %q", goos, got)
		}
	}
}

func TestOnlyEnableLingerChangesLingering(t *testing.T) {
	ctx := context.Background()
	f := &fake{replies: map[string]reply{
		"systemctl --user show --property=ActiveState,MainPID,UnitFileState tool.service": {out: "ActiveState=active\nMainPID=4242\nUnitFileState=enabled\n"},
	}}
	s := newHostService(t, "linux", f)
	update := func(ctx context.Context) error {
		return s.RestartAfterUpdate(ctx, selfupdate.Result{Latest: "v1.1.0", Companions: []string{s.Paths().Definition}})
	}
	status := func(ctx context.Context) error { _, err := s.Status(ctx); return err }
	companion := func(context.Context) error { _, err := s.Companion(); return err }
	for i, do := range []func(context.Context) error{s.Install, s.Start, status, s.Restart, companion, update, s.Stop, s.Remove} {
		if err := do(ctx); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	calls := f.take()
	if _, err := s.Linger(ctx); err == nil {
		t.Fatal("empty state accepted")
	}
	if got := f.take(); slices.ContainsFunc(got, func(c string) bool { return strings.Contains(c, "enable-linger") }) {
		t.Fatalf("Linger ran %q", got)
	}
	for _, c := range calls {
		if !strings.HasPrefix(c, "systemctl --user ") {
			t.Errorf("unexpected call %q", c)
		}
	}
}

// TestIntegrationLinger only reads: the login manager keeps one file for each user who lingers.
func TestIntegrationLinger(t *testing.T) {
	if os.Getenv(integrationEnv) == "" {
		t.Skip("set " + integrationEnv + "=1 to read the login manager")
	}
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has lingering")
	}
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(filepath.Join("/var/lib/systemd/linger", u.Username))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	want := err == nil
	s, err := New(Config{Program: "tool"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Linger(context.Background()); err != nil || got != want {
		t.Fatalf("got %v, %v, want %v", got, err, want)
	}
	// No system logs this user ID in.
	if s, err = New(Config{Program: "tool"}, withUID(65534)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Linger(context.Background()); err != nil || got {
		t.Fatalf("user who is not logged in: %v, %v", got, err)
	}
}
