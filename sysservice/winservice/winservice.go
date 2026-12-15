package winservice

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/sysservice/internal/servicename"
)

// Values of the service control manager that the rules require.
const (
	startAutomatic = 0x2  // SERVICE_AUTO_START
	ownProcess     = 0x10 // SERVICE_WIN32_OWN_PROCESS
)

// Service names a Windows service and the command it runs.
type Service struct {
	Program string   // program the service starts
	Service string   // service, virtual account and directory name; empty means Program
	Args    []string // arguments after the program
}

// Paths are the absolute installation paths of a Windows service.
type Paths struct {
	Program string // executable
	Config  string // configuration directory
	State   string // state directory
}

// Definition is the part of a service definition in the service control manager that the rules check.
// The fields carry the names and values of mgr.Config in golang.org/x/sys/windows/svc/mgr.
type Definition struct {
	BinaryPathName   string // command line the service control manager runs
	ServiceStartName string // account the service runs as
	StartType        uint32
	ServiceType      uint32
}

type options struct{ root string }

// Option changes how the functions of this package reach the host.
type Option func(*options)

// WithRoot replaces the known folders by directories below dir: Program Files by <dir>\Program Files and
// ProgramData by <dir>\ProgramData. It is meant for tests.
func WithRoot(dir string) Option { return func(o *options) { o.root = dir } }

func newOptions(opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// folders returns the absolute Program Files and ProgramData directories.
func (o options) folders() (programFiles, programData string, err error) {
	if o.root == "" {
		return knownFolders()
	}
	if !filepath.IsAbs(o.root) {
		return "", "", fmt.Errorf("root %q must be an absolute path", o.root)
	}
	return filepath.Join(o.root, "Program Files"), filepath.Join(o.root, "ProgramData"), nil
}

func (s Service) service() string {
	if s.Service == "" {
		return s.Program
	}
	return s.Service
}

func (s Service) validate() error {
	if err := servicename.ValidateProgram(s.Program); err != nil {
		return err
	}
	if err := servicename.ValidateService(s.service()); err != nil {
		return err
	}
	for _, a := range s.Args {
		if !utf8.ValidString(a) || strings.IndexFunc(a, unicode.IsControl) >= 0 {
			return fmt.Errorf("argument %q must be valid UTF-8 without control characters", a)
		}
	}
	return nil
}

// account is the virtual service account of service.
func account(service string) string { return `NT SERVICE\` + service }

// ServicePaths returns the installation paths of the service that runs program; an empty service means
// program. It does not validate the names. Without WithRoot it reads the known folders of Windows and
// fails on other systems.
func ServicePaths(program, service string, opts ...Option) (Paths, error) {
	return newOptions(opts).paths(program, service)
}

func (o options) paths(program, service string) (Paths, error) {
	if service == "" {
		service = program
	}
	programFiles, programData, err := o.folders()
	if err != nil {
		return Paths{}, err
	}
	return Paths{
		Program: filepath.Join(programFiles, program, program+".exe"),
		Config:  filepath.Join(programData, service, "config"),
		State:   filepath.Join(programData, service, "state"),
	}, nil
}

// ServiceDefinition returns the definition of s, which passes ValidateDefinition for s.
func ServiceDefinition(s Service, opts ...Option) (Definition, error) {
	_, def, err := newOptions(opts).resolve(s)
	return def, err
}

// resolve validates s and returns its paths and definition.
func (o options) resolve(s Service) (Paths, Definition, error) {
	if err := s.validate(); err != nil {
		return Paths{}, Definition{}, err
	}
	p, err := o.paths(s.Program, s.service())
	if err != nil {
		return Paths{}, Definition{}, err
	}
	return p, Definition{
		BinaryPathName:   commandLine(append([]string{p.Program}, s.Args...)),
		ServiceStartName: account(s.service()),
		StartType:        startAutomatic,
		ServiceType:      ownProcess,
	}, nil
}

// builtinAccounts are the accounts a service runs as without its own account; all are privileged or shared.
var builtinAccounts = []string{
	"", "LocalSystem", `.\LocalSystem`, `NT AUTHORITY\SYSTEM`, `NT AUTHORITY\LocalService`, `NT AUTHORITY\NetworkService`,
}

// ValidateDefinition checks def against the fixed rules for s. It validates s first and then reports every
// violated rule.
func ValidateDefinition(def Definition, s Service, opts ...Option) error {
	_, want, err := newOptions(opts).resolve(s)
	if err != nil {
		return err
	}
	return checkDefinition(def, want)
}

// checkDefinition reports every field of def that differs from the definition want of the kit.
func checkDefinition(def, want Definition) error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if def.BinaryPathName != want.BinaryPathName {
		fail("BinaryPathName must be exactly %q, is %q", want.BinaryPathName, def.BinaryPathName)
	}
	switch {
	case isBuiltin(def.ServiceStartName):
		fail("ServiceStartName must not be a built-in account, is %q", def.ServiceStartName)
	case def.ServiceStartName != want.ServiceStartName:
		fail("ServiceStartName must be %q, is %q", want.ServiceStartName, def.ServiceStartName)
	}
	if def.StartType != want.StartType {
		fail("StartType must be automatic (%#x), is %#x", want.StartType, def.StartType)
	}
	if def.ServiceType != want.ServiceType {
		fail("ServiceType must be an own process (%#x), is %#x", want.ServiceType, def.ServiceType)
	}
	return errors.Join(errs...)
}

func isBuiltin(name string) bool {
	for _, b := range builtinAccounts {
		if strings.EqualFold(name, b) {
			return true
		}
	}
	return false
}

// commandLine joins args into a Windows command line, each quoted as syscall.EscapeArg does on Windows, so
// a path with spaces cannot be read as a shorter path.
func commandLine(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = escapeArg(a)
	}
	return strings.Join(quoted, " ")
}

// escapeArg quotes s by the rules of CommandLineToArgvW, as syscall.EscapeArg does on Windows.
func escapeArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, "\"\\ \t") {
		return s
	}
	hasSpace := strings.ContainsAny(s, " \t")
	if !strings.ContainsAny(s, `"\`) {
		return `"` + s + `"`
	}
	var b strings.Builder
	if hasSpace {
		b.WriteByte('"')
	}
	slashes := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\\':
			slashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes+1))
			slashes = 0
		default:
			slashes = 0
		}
		b.WriteByte(s[i])
	}
	if hasSpace {
		b.WriteString(strings.Repeat(`\`, slashes))
		b.WriteByte('"')
	}
	return b.String()
}

// Install sets the service s up without starting it: the program copied from executable into a directory
// that only administrators can change, the service in the service control manager and the configuration
// and state directories that only the service account, administrators and SYSTEM can reach. It keeps an
// existing service only if its definition passes ValidateDefinition. It does not check for administrator
// rights.
func Install(ctx context.Context, s Service, executable string, opts ...Option) error {
	p, def, err := newOptions(opts).resolve(s)
	if err != nil {
		return err
	}
	if executable == "" {
		return errors.New("the executable to install is missing")
	}
	return install(ctx, s.service(), s.Args, p, def, executable)
}

// Start validates the installed definition of s and starts the service.
func Start(ctx context.Context, s Service, opts ...Option) error {
	_, def, err := newOptions(opts).resolve(s)
	if err != nil {
		return err
	}
	return start(ctx, s.service(), def)
}

// Stop stops service and waits until it stopped. A service that does not run is left as it is.
func Stop(ctx context.Context, service string) error {
	if err := servicename.ValidateService(service); err != nil {
		return err
	}
	return stop(ctx, service)
}

// Restart validates the installed definition of s, stops the service and starts it again, so it runs the
// program now installed. After a self-update an error names the installed version and the failed step.
// With a zero result Restart simply restarts the service. It must run outside the service, and it does
// not check for administrator rights.
func Restart(ctx context.Context, s Service, result selfupdate.Result, opts ...Option) error {
	_, def, err := newOptions(opts).resolve(s)
	if err != nil {
		return err
	}
	if err := restart(ctx, s.service(), def); err != nil {
		if result.Latest == "" {
			return err
		}
		return fmt.Errorf("version %s is installed, but %w", result.Latest, err)
	}
	return nil
}

// Remove stops and deletes the service s if its definition passes ValidateDefinition, and takes the
// rights of its account off the configuration and state directories. It refuses a service with another
// definition and keeps the program and the directories with their files.
func Remove(ctx context.Context, s Service, opts ...Option) error {
	p, def, err := newOptions(opts).resolve(s)
	if err != nil {
		return err
	}
	return remove(ctx, s.service(), p, def)
}

// Run runs the program as a service under the service control manager. It reports the service as running
// and calls run with a context that ends when the manager stops the service or the system shuts down. When
// run returns, the service stops, with a service-specific exit code of 1 if run failed, and Run returns the
// error of run. A program started by the service control manager calls Run from main; outside the manager
// Run fails at once.
func Run(run func(ctx context.Context) error) error { return runService(run) }
