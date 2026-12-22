package userservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
)

const maxName = 64

var (
	programPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	namePattern    = regexp.MustCompile(`^[a-z][a-z0-9-]*(?:\.[a-z][a-z0-9-]*)*$`)
	// Arguments need no quoting in a unit, a property list or a command line and expand nothing there.
	argPattern = regexp.MustCompile(`^[A-Za-z0-9_.,:=@/+-]+$`)
	// Windows refuses these as file names, also with an extension.
	devicePattern = regexp.MustCompile(`^(?:con|prn|aux|nul|com[0-9]|lpt[0-9])(?:\.|$)`)
)

// Config names a user service and the program it starts.
type Config struct {
	Program string   // program the service starts
	Name    string   // name of the service, its definition and its directories; empty means Program
	Args    []string // arguments after the program
}

func (c Config) name() string {
	if c.Name == "" {
		return c.Program
	}
	return c.Name
}

func (c Config) validate() error {
	if !programPattern.MatchString(c.Program) || devicePattern.MatchString(c.Program) {
		return fmt.Errorf("program name %q must match %s and must not be a device name", c.Program, programPattern)
	}
	name := c.name()
	if len(name) > maxName || !namePattern.MatchString(name) || devicePattern.MatchString(name) {
		return fmt.Errorf("service name %q must match %s, have at most %d characters and must not be a device name", name, namePattern, maxName)
	}
	for _, a := range c.Args {
		if !argPattern.MatchString(a) {
			return fmt.Errorf("argument %q must match %s", a, argPattern)
		}
	}
	return nil
}

// Paths are the absolute paths of a user service on its system.
type Paths struct {
	Program    string // executable
	Definition string // systemd unit or launch agent property list; empty on Windows, whose entry is a registry value
	Config     string // configuration directory
	State      string // state directory
}

// Status reports the state of a user service.
type Status struct {
	Installed bool // the entry that starts the service at login exists
	Running   bool
	PID       int // process ID of the running service, 0 if it does not run
}

type options struct {
	goos   string
	uid    int
	getenv func(string) string
	run    func(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Option changes how a Service reaches the host.
type Option func(*options)

// WithRunner replaces running the service manager command name with args; it returns the standard output.
// It is meant for tests.
func WithRunner(run func(ctx context.Context, name string, args ...string) ([]byte, error)) Option {
	return func(o *options) { o.run = run }
}

// WithEnv replaces reading the environment variables the paths derive from. It is meant for tests.
func WithEnv(getenv func(key string) string) Option {
	return func(o *options) { o.getenv = getenv }
}

// runCommand returns only the standard output: the error output of a service manager is untrusted text and
// stays out of errors.
func runCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = &out
	err := cmd.Run()
	return out.Bytes(), err
}

type backend interface {
	install(ctx context.Context) error
	start(ctx context.Context) error
	stop(ctx context.Context) error
	restart(ctx context.Context) error
	remove(ctx context.Context) error
	status(ctx context.Context) (Status, error)
}

// Service is the user service of one program for the user running the calling process.
type Service struct {
	cfg   Config
	paths Paths
	o     options
	b     backend
}

// New validates cfg and derives the paths of its service on the running system.
func New(cfg Config, opts ...Option) (*Service, error) {
	o := options{goos: runtime.GOOS, uid: os.Getuid(), getenv: os.Getenv, run: runCommand}
	for _, opt := range opts {
		opt(&o)
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	cfg.Args = slices.Clone(cfg.Args)
	p, err := pathsFor(o.goos, o.getenv, cfg)
	if err != nil {
		return nil, err
	}
	s := &Service{cfg: cfg, paths: p, o: o}
	switch o.goos {
	case "linux":
		s.b = systemd{s}
	case "darwin":
		s.b = launchd{s}
	default:
		if s.b, err = newWindowsBackend(s); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Paths returns the paths of the service.
func (s *Service) Paths() Paths { return s.paths }

// Install writes the entry that starts the service at login. The program must already be a regular file at
// its path. Install does not start the service.
func (s *Service) Install(ctx context.Context) error {
	info, err := os.Stat(s.paths.Program)
	if err != nil {
		return fmt.Errorf("program of service %s: %w", s.cfg.name(), err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("program of service %s is not a regular file: %s", s.cfg.name(), s.paths.Program)
	}
	return s.b.install(ctx)
}

// Start starts the service unless it runs.
func (s *Service) Start(ctx context.Context) error { return s.b.start(ctx) }

// Stop stops the service until it is started again or the user logs in again. For a user who lingers, a login
// does not start it, the next boot does.
func (s *Service) Stop(ctx context.Context) error { return s.b.stop(ctx) }

// Restart restarts the service, or starts it if it does not run.
func (s *Service) Restart(ctx context.Context) error { return s.b.restart(ctx) }

// Remove stops the service and removes its entry. A service that is not installed is no error.
func (s *Service) Remove(ctx context.Context) error { return s.b.remove(ctx) }

// Status reports whether the entry exists and whether the service runs. An entry that fails its check is an
// error.
func (s *Service) Status(ctx context.Context) (Status, error) { return s.b.status(ctx) }

// Companion returns the systemd unit of the service as a selfupdate companion. Only Linux has a definition
// a release archive can carry, because it names the program relative to the home directory; on macOS and
// Windows the error wraps errors.ErrUnsupported.
func (s *Service) Companion() (selfupdate.Companion, error) {
	if s.o.goos != "linux" {
		return selfupdate.Companion{}, fmt.Errorf("a release cannot carry the user service definition on %s: %w", s.o.goos, errors.ErrUnsupported)
	}
	return selfupdate.Companion{Entry: UnitEntry(s.cfg.name()), Path: s.paths.Definition}, nil
}

// RestartAfterUpdate restarts the service after an installation. On Linux it first checks a unit that
// result lists as written and reloads the user's systemd. An error names the installed version and the
// failed step.
func (s *Service) RestartAfterUpdate(ctx context.Context, result selfupdate.Result) error {
	if s.o.goos == "linux" && slices.Contains(result.Companions, s.paths.Definition) {
		if _, err := s.definition(func(unit []byte) error { return ValidateUnit(unit, s.cfg) }); err != nil {
			return fmt.Errorf("version %s is installed, but its unit was refused: %w", result.Latest, err)
		}
		if err := (systemd{s}).ctl(ctx, "daemon-reload"); err != nil {
			return fmt.Errorf("version %s is installed, but %w", result.Latest, err)
		}
	}
	if err := s.b.restart(ctx); err != nil {
		return fmt.Errorf("version %s is installed, but restarting service %s failed: %w", result.Latest, s.cfg.name(), err)
	}
	return nil
}

// definition reads the installed definition and checks it; a missing one is not installed.
func (s *Service) definition(check func([]byte) error) (bool, error) {
	data, err := os.ReadFile(s.paths.Definition)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := check(data); err != nil {
		return false, fmt.Errorf("%s: %w", s.paths.Definition, err)
	}
	return true, nil
}

// writeDefinition replaces the definition atomically, so the service manager never reads half a file.
func (s *Service) writeDefinition(data []byte) error {
	dir, base := filepath.Split(s.paths.Definition)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+base+"-*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o644)
	}
	if err == nil {
		err = os.Rename(f.Name(), s.paths.Definition)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

func (s *Service) removeDefinition() error {
	if err := os.Remove(s.paths.Definition); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func pathsFor(goos string, getenv func(string) string, cfg Config) (Paths, error) {
	name := cfg.name()
	switch goos {
	case "linux", "darwin":
		home := getenv("HOME")
		if !path.IsAbs(home) {
			return Paths{}, errors.New("HOME must be an absolute path")
		}
		p := Paths{Program: path.Join(home, ".local/bin", cfg.Program)}
		if goos == "darwin" {
			support := path.Join(home, "Library/Application Support", name)
			p.Definition = path.Join(home, "Library/LaunchAgents", name+".plist")
			p.Config, p.State = path.Join(support, "config"), path.Join(support, "state")
			return p, nil
		}
		config := xdgDir(getenv("XDG_CONFIG_HOME"), path.Join(home, ".config"))
		p.Definition = path.Join(config, "systemd/user", name+".service")
		p.Config = path.Join(config, name)
		p.State = path.Join(xdgDir(getenv("XDG_STATE_HOME"), path.Join(home, ".local/state")), name)
		return p, nil
	case "windows":
		home := getenv("USERPROFILE")
		if !windowsAbs(home) {
			return Paths{}, errors.New("USERPROFILE must be an absolute path")
		}
		local := windowsDir(getenv("LOCALAPPDATA"), windowsJoin(home, `AppData\Local`))
		roaming := windowsDir(getenv("APPDATA"), windowsJoin(home, `AppData\Roaming`))
		return Paths{
			Program: windowsJoin(local, "Programs", cfg.Program, "bin", cfg.Program+".exe"),
			Config:  windowsJoin(roaming, name),
			State:   windowsJoin(local, name),
		}, nil
	}
	return Paths{}, fmt.Errorf("user services on %s: %w", goos, errors.ErrUnsupported)
}

// xdgDir follows the XDG base directory rule: a relative or empty value is ignored.
func xdgDir(value, fallback string) string {
	if path.IsAbs(value) {
		return path.Clean(value)
	}
	return fallback
}

func windowsDir(value, fallback string) string {
	if windowsAbs(value) {
		return windowsJoin(value)
	}
	return fallback
}

func windowsAbs(p string) bool {
	return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') &&
		('a' <= p[0]|0x20 && p[0]|0x20 <= 'z')
}

func windowsJoin(parts ...string) string {
	for i, p := range parts {
		parts[i] = strings.TrimRight(strings.ReplaceAll(p, "/", `\`), `\`)
	}
	return strings.Join(parts, `\`)
}
