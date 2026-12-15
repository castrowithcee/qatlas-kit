package userservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
)

func withGOOS(goos string) Option { return func(o *options) { o.goos = goos } }

func withEnv(env map[string]string) Option {
	return WithEnv(func(key string) string { return env[key] })
}

type exitError int

func (e exitError) Error() string { return "exit status " + strconv.Itoa(int(e)) }
func (e exitError) ExitCode() int { return int(e) }

type reply struct {
	out string
	err error
}

// fake records the service manager calls and answers each from replies by its command line.
type fake struct {
	calls   []string
	replies map[string]reply
}

func (f *fake) runner() Option {
	return WithRunner(func(_ context.Context, name string, args ...string) ([]byte, error) {
		call := strings.Join(append([]string{name}, args...), " ")
		f.calls = append(f.calls, call)
		r := f.replies[call]
		return []byte(r.out), r.err
	})
}

func (f *fake) take() []string {
	calls := f.calls
	f.calls = nil
	return calls
}

// newHostService returns a service of goos below a temporary home directory, with its program in place.
func newHostService(t *testing.T, goos string, f *fake) *Service {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the definition paths of Linux and macOS are POSIX paths")
	}
	home := t.TempDir()
	s, err := New(Config{Program: "tool", Args: []string{"run"}}, withGOOS(goos), withEnv(map[string]string{"HOME": home}), f.runner())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(s.Paths().Program), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Paths().Program, []byte("invented program"), 0o755); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	long := strings.Repeat("a", 65)
	for _, cfg := range []Config{
		{Program: ""},
		{Program: "Tool"},
		{Program: "../tool"},
		{Program: "tool --now"},
		{Program: "con"},
		{Program: strings.Repeat("a", 33)},
		{Program: "tool", Name: "Com.example"},
		{Program: "tool", Name: "a..b"},
		{Program: "tool", Name: ".tool"},
		{Program: "tool", Name: "tool."},
		{Program: "tool", Name: "tool/x"},
		{Program: "tool", Name: "nul.tool"},
		{Program: "tool", Name: long},
		{Program: "tool", Args: []string{""}},
		{Program: "tool", Args: []string{"two words"}},
		{Program: "tool", Args: []string{`"quoted"`}},
		{Program: "tool", Args: []string{"$HOME"}},
		{Program: "tool", Args: []string{"%h"}},
		{Program: "tool", Args: []string{"a;b"}},
		{Program: "tool", Args: []string{`back\slash`}},
	} {
		if _, err := New(cfg, withGOOS("linux"), withEnv(map[string]string{"HOME": "/home/example"})); err == nil {
			t.Errorf("%+v accepted", cfg)
		}
	}
	cfg := Config{Program: "tool", Name: "com.example.tool-agent", Args: []string{"run", "--port=8080", "/srv/x"}}
	if _, err := New(cfg, withGOOS("linux"), withEnv(map[string]string{"HOME": "/home/example"})); err != nil {
		t.Fatal(err)
	}
}

func TestPaths(t *testing.T) {
	cfg := Config{Program: "tool", Name: "tool-agent"}
	tests := []struct {
		name, goos string
		env        map[string]string
		want       Paths
	}{
		{"linux defaults", "linux", map[string]string{"HOME": "/home/example"}, Paths{
			Program:    "/home/example/.local/bin/tool",
			Definition: "/home/example/.config/systemd/user/tool-agent.service",
			Config:     "/home/example/.config/tool-agent",
			State:      "/home/example/.local/state/tool-agent",
		}},
		{"linux XDG", "linux", map[string]string{"HOME": "/home/example", "XDG_CONFIG_HOME": "/cfg/", "XDG_STATE_HOME": "/st"}, Paths{
			Program:    "/home/example/.local/bin/tool",
			Definition: "/cfg/systemd/user/tool-agent.service",
			Config:     "/cfg/tool-agent",
			State:      "/st/tool-agent",
		}},
		{"linux relative XDG ignored", "linux", map[string]string{"HOME": "/home/example", "XDG_CONFIG_HOME": "cfg", "XDG_STATE_HOME": "st"}, Paths{
			Program:    "/home/example/.local/bin/tool",
			Definition: "/home/example/.config/systemd/user/tool-agent.service",
			Config:     "/home/example/.config/tool-agent",
			State:      "/home/example/.local/state/tool-agent",
		}},
		{"darwin", "darwin", map[string]string{"HOME": "/Users/example"}, Paths{
			Program:    "/Users/example/.local/bin/tool",
			Definition: "/Users/example/Library/LaunchAgents/tool-agent.plist",
			Config:     "/Users/example/Library/Application Support/tool-agent/config",
			State:      "/Users/example/Library/Application Support/tool-agent/state",
		}},
		{"windows", "windows", map[string]string{"USERPROFILE": `C:\Users\example`, "LOCALAPPDATA": `D:\Local\`, "APPDATA": `D:\Roaming`}, Paths{
			Program: `D:\Local\Programs\tool\bin\tool.exe`,
			Config:  `D:\Roaming\tool-agent`,
			State:   `D:\Local\tool-agent`,
		}},
		{"windows defaults", "windows", map[string]string{"USERPROFILE": `C:\Users\example`, "LOCALAPPDATA": `relative`}, Paths{
			Program: `C:\Users\example\AppData\Local\Programs\tool\bin\tool.exe`,
			Config:  `C:\Users\example\AppData\Roaming\tool-agent`,
			State:   `C:\Users\example\AppData\Local\tool-agent`,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := pathsFor(tt.goos, func(k string) string { return tt.env[k] }, cfg)
			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v\nwant %+v", got, err, tt.want)
			}
		})
	}
	for goos, env := range map[string]map[string]string{
		"linux":   {"HOME": "home"},
		"darwin":  {},
		"windows": {"USERPROFILE": `Users\example`},
	} {
		if _, err := pathsFor(goos, func(k string) string { return env[k] }, cfg); err == nil {
			t.Errorf("%s: relative home accepted", goos)
		}
	}
	if _, err := New(cfg, withGOOS("plan9"), withEnv(nil)); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("plan9: %v", err)
	}
}

func TestInstallRefusesMissingProgram(t *testing.T) {
	for _, goos := range []string{"linux", "darwin"} {
		f := &fake{}
		s := newHostService(t, goos, f)
		if err := os.Remove(s.Paths().Program); err != nil {
			t.Fatal(err)
		}
		if err := s.Install(context.Background()); err == nil || len(f.calls) != 0 {
			t.Fatalf("%s: err %v, calls %q", goos, err, f.calls)
		}
		if err := os.Mkdir(s.Paths().Program, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := s.Install(context.Background()); err == nil || len(f.calls) != 0 {
			t.Fatalf("%s directory: err %v, calls %q", goos, err, f.calls)
		}
		if _, err := os.Stat(s.Paths().Definition); !os.IsNotExist(err) {
			t.Fatalf("%s: definition written: %v", goos, err)
		}
	}
}

func TestSystemdLifecycle(t *testing.T) {
	ctx := context.Background()
	f := &fake{}
	s := newHostService(t, "linux", f)
	if err := s.Install(ctx); err != nil {
		t.Fatal(err)
	}
	want, _ := Unit(s.cfg)
	if got, err := os.ReadFile(s.Paths().Definition); err != nil || string(got) != string(want) {
		t.Fatalf("unit %q, %v", got, err)
	}
	steps := []struct {
		do   func(context.Context) error
		want []string
	}{
		{nil, []string{"systemctl --user daemon-reload", "systemctl --user enable tool.service"}},
		{s.Start, []string{"systemctl --user start tool.service"}},
		{s.Restart, []string{"systemctl --user restart tool.service"}},
		{s.Stop, []string{"systemctl --user stop tool.service"}},
		{s.Remove, []string{"systemctl --user disable --now tool.service", "systemctl --user daemon-reload"}},
		{s.Remove, nil},
	}
	for i, step := range steps {
		if step.do != nil {
			if err := step.do(ctx); err != nil {
				t.Fatalf("step %d: %v", i, err)
			}
		}
		if got := f.take(); !slices.Equal(got, step.want) {
			t.Fatalf("step %d: calls %q, want %q", i, got, step.want)
		}
	}
	if _, err := os.Stat(s.Paths().Definition); !os.IsNotExist(err) {
		t.Fatalf("unit left: %v", err)
	}
}

func TestSystemdStatus(t *testing.T) {
	ctx := context.Background()
	const show = "systemctl --user show --property=ActiveState,MainPID,UnitFileState tool.service"
	f := &fake{replies: map[string]reply{}}
	s := newHostService(t, "linux", f)

	f.replies[show] = reply{out: "ActiveState=inactive\nMainPID=0\nUnitFileState=\n"}
	if st, err := s.Status(ctx); err != nil || st != (Status{}) {
		t.Fatalf("not installed: %+v, %v", st, err)
	}
	if err := s.Install(ctx); err != nil {
		t.Fatal(err)
	}
	f.replies[show] = reply{out: "MainPID=4242\nUnitFileState=enabled\nActiveState=active\n"}
	if st, err := s.Status(ctx); err != nil || st != (Status{Installed: true, Running: true, PID: 4242}) {
		t.Fatalf("running: %+v, %v", st, err)
	}
	f.replies[show] = reply{out: "ActiveState=failed\nMainPID=0\nUnitFileState=disabled\n"}
	if st, err := s.Status(ctx); err != nil || st != (Status{}) {
		t.Fatalf("disabled: %+v, %v", st, err)
	}
	for _, out := range []string{"ActiveState=active\nMainPID=invented-garbage\n", "MainPID=1\n", ""} {
		f.replies[show] = reply{out: out}
		if _, err := s.Status(ctx); err == nil || (out != "" && strings.Contains(err.Error(), "invented-garbage")) {
			t.Fatalf("%q: %v", out, err)
		}
	}
	f.replies[show] = reply{out: "invented manager output", err: exitError(1)}
	if _, err := s.Status(ctx); err == nil || strings.Contains(err.Error(), "invented manager output") {
		t.Fatalf("failing show: %v", err)
	}
	if err := os.WriteFile(s.Paths().Definition, []byte("[Service]\nExecStart=/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Status(ctx); err == nil {
		t.Fatal("foreign unit accepted")
	}
}

func TestLaunchdLifecycle(t *testing.T) {
	ctx := context.Background()
	uid := strconv.Itoa(os.Getuid())
	target := "gui/" + uid + "/tool"
	printCall := "launchctl print " + target
	f := &fake{replies: map[string]reply{printCall: {err: exitError(113)}}}
	s := newHostService(t, "darwin", f)

	if err := s.Install(ctx); err != nil || len(f.take()) != 0 {
		t.Fatalf("install: %v", err)
	}
	data, err := os.ReadFile(s.Paths().Definition)
	if err != nil || validateLaunchAgent(data, s.cfg, s.Paths().Program) != nil {
		t.Fatalf("plist %q, %v", data, err)
	}
	if st, err := s.Status(ctx); err != nil || st != (Status{Installed: true}) {
		t.Fatalf("installed: %+v, %v", st, err)
	}
	f.take()
	bootstrap := "launchctl bootstrap gui/" + uid + " " + s.Paths().Definition
	steps := []struct {
		loaded bool
		do     func(context.Context) error
		want   []string
	}{
		{false, s.Start, []string{printCall, bootstrap}},
		{true, s.Start, []string{printCall, "launchctl kickstart " + target}},
		{true, s.Restart, []string{printCall, "launchctl kickstart -k " + target}},
		{false, s.Restart, []string{printCall, bootstrap}},
		{true, s.Stop, []string{printCall, "launchctl bootout " + target}},
		{false, s.Stop, []string{printCall}},
		{true, s.Remove, []string{printCall, "launchctl bootout " + target}},
	}
	for i, step := range steps {
		f.replies[printCall] = reply{err: exitError(113)}
		if step.loaded {
			f.replies[printCall] = reply{out: target + " = {\n\tstate = running\n\tpid = 917\n}\n"}
		}
		if err := step.do(ctx); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if got := f.take(); !slices.Equal(got, step.want) {
			t.Fatalf("step %d: calls %q, want %q", i, got, step.want)
		}
	}
	if _, err := os.Stat(s.Paths().Definition); !os.IsNotExist(err) {
		t.Fatalf("plist left: %v", err)
	}
}

func TestLaunchdStatus(t *testing.T) {
	ctx := context.Background()
	printCall := "launchctl print gui/" + strconv.Itoa(os.Getuid()) + "/tool"
	f := &fake{replies: map[string]reply{}}
	s := newHostService(t, "darwin", f)
	if err := s.Install(ctx); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		out  string
		want Status
	}{
		{"gui/1/tool = {\n\tstate = running\n\tpid = 917\n\tendpoints = {\n\t\tpid = 5\n\t}\n}\n", Status{Installed: true, Running: true, PID: 917}},
		{"gui/1/tool = {\n\tstate = not running\n\tendpoints = {\n\t\tpid = 5\n\t}\n}\n", Status{Installed: true}},
	}
	for _, tt := range tests {
		f.replies[printCall] = reply{out: tt.out}
		if st, err := s.Status(ctx); err != nil || st != tt.want {
			t.Fatalf("%q: %+v, %v", tt.out, st, err)
		}
	}
	f.replies[printCall] = reply{err: errors.New("cannot run")}
	if _, err := s.Status(ctx); err == nil {
		t.Fatal("unreadable state accepted")
	}
	f.replies[printCall] = reply{err: exitError(113)}
	if err := os.WriteFile(s.Paths().Definition, []byte("<plist/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Status(ctx); err == nil {
		t.Fatal("foreign property list accepted")
	}
}

func TestRunnerOutputStaysOutOfErrors(t *testing.T) {
	uid := strconv.Itoa(os.Getuid())
	fail := reply{out: "invented manager output", err: exitError(1)}
	for goos, replies := range map[string]map[string]reply{
		"linux":  {"systemctl --user restart tool.service": fail},
		"darwin": {"launchctl print gui/" + uid + "/tool": {out: "\tpid = 3\n"}, "launchctl kickstart -k gui/" + uid + "/tool": fail},
	} {
		s := newHostService(t, goos, &fake{replies: replies})
		if err := s.Restart(context.Background()); err == nil || strings.Contains(err.Error(), "invented manager output") {
			t.Fatalf("%s: %v", goos, err)
		}
	}
}

func TestCompanion(t *testing.T) {
	s, err := New(Config{Program: "tool", Name: "tool-agent"}, withGOOS("linux"), withEnv(map[string]string{"HOME": "/home/example"}))
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Companion()
	want := selfupdate.Companion{Entry: "lib/systemd/user/tool-agent.service", Path: "/home/example/.config/systemd/user/tool-agent.service"}
	if err != nil || c != want {
		t.Fatalf("companion %+v, %v", c, err)
	}
	s, err = New(Config{Program: "tool"}, withGOOS("darwin"), withEnv(map[string]string{"HOME": "/Users/example"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Companion(); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("darwin: %v", err)
	}
}

func TestRestartAfterUpdate(t *testing.T) {
	ctx := context.Background()
	f := &fake{replies: map[string]reply{}}
	s := newHostService(t, "linux", f)
	unit, _ := Unit(s.cfg)
	if err := os.MkdirAll(filepath.Dir(s.Paths().Definition), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Paths().Definition, unit, 0o644); err != nil {
		t.Fatal(err)
	}
	written := selfupdate.Result{Current: "v1.0.0", Latest: "v1.1.0", Companions: []string{"/other", s.Paths().Definition}}
	tests := []struct {
		name   string
		result selfupdate.Result
		want   []string
	}{
		{"new unit", written, []string{"systemctl --user daemon-reload", "systemctl --user restart tool.service"}},
		{"unchanged unit", selfupdate.Result{Latest: "v1.1.0"}, []string{"systemctl --user restart tool.service"}},
	}
	for _, tt := range tests {
		if err := s.RestartAfterUpdate(ctx, tt.result); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := f.take(); !slices.Equal(got, tt.want) {
			t.Fatalf("%s: calls %q, want %q", tt.name, got, tt.want)
		}
	}

	f.replies["systemctl --user daemon-reload"] = reply{out: "invented manager output", err: exitError(1)}
	err := s.RestartAfterUpdate(ctx, written)
	if err == nil || !strings.Contains(err.Error(), "v1.1.0") || !strings.Contains(err.Error(), "daemon-reload") ||
		strings.Contains(err.Error(), "v1.0.0") || strings.Contains(err.Error(), "invented manager output") {
		t.Fatalf("reload error: %v", err)
	}
	if got := f.take(); !slices.Equal(got, []string{"systemctl --user daemon-reload"}) {
		t.Fatalf("restarted after failed reload: %q", got)
	}

	if err := os.WriteFile(s.Paths().Definition, []byte("[Service]\nExecStart=+/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.RestartAfterUpdate(ctx, written); err == nil || !strings.Contains(err.Error(), "v1.1.0") || len(f.take()) != 0 {
		t.Fatalf("foreign unit: %v", err)
	}
}
