package launchd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
	"github.com/castrowithcee/qatlas-kit/sysservice/internal/servicename"
)

const launchctl = "/bin/launchctl"

type options struct {
	root       string
	run        func(ctx context.Context, name string, args ...string) ([]byte, error)
	chown      func(name string, uid, gid int) error
	retryDelay time.Duration
}

// Option changes how the functions of this package reach the host.
type Option func(*options)

// WithRoot prepends dir to every host path. It is meant for tests.
func WithRoot(dir string) Option { return func(o *options) { o.root = dir } }

// WithRunner replaces running a command, launchctl or dscl by its absolute path, and returns its standard
// output. It is meant for tests.
func WithRunner(run func(ctx context.Context, name string, args ...string) ([]byte, error)) Option {
	return func(o *options) { o.run = run }
}

func newOptions(opts []Option) options {
	o := options{run: runCommand, chown: os.Chown, retryDelay: 500 * time.Millisecond}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// hostPath returns the POSIX path p below the root, or p itself without a root.
func (o options) hostPath(p string) string {
	if o.root == "" {
		return p
	}
	return filepath.Join(o.root, filepath.FromSlash(p))
}

// runQuiet runs a command and discards its output: it is untrusted text and stays out of errors.
func (o options) runQuiet(ctx context.Context, name string, args ...string) error {
	_, err := o.run(ctx, name, args...)
	return err
}

func (o options) launchctl(ctx context.Context, args ...string) error {
	if err := o.runQuiet(ctx, launchctl, args...); err != nil {
		return fmt.Errorf("launchctl %s failed: %w", strings.Join(args, " "), err)
	}
	return nil
}

// bootstrap loads plist into the system domain. launchd may still be tearing down a job it just unloaded,
// so a failed attempt is repeated a few times.
func (o options) bootstrap(ctx context.Context, plist string) error {
	var err error
	for range 10 {
		if err = o.launchctl(ctx, "bootstrap", "system", plist); err == nil || errors.Is(err, errors.ErrUnsupported) {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.Join(err, ctx.Err())
		case <-time.After(o.retryDelay):
		}
	}
	return err
}

// checkPlist reads the property list at name, which must be a regular file, and validates it for d.
func checkPlist(name string, d Daemon) error {
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", name)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if err := ValidatePlist(data, d); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Install sets the daemon d up without loading it: the hidden user and group, the program copied from
// executable, the configuration and state directories owned by the account, and the property list. It
// keeps an account only if it carries the marks of the kit. It does not check for root.
func Install(ctx context.Context, d Daemon, executable string, opts ...Option) error {
	plist, err := Plist(d)
	if err != nil {
		return err
	}
	if executable == "" {
		return errors.New("the executable to install is missing")
	}
	o := newOptions(opts)
	service := d.service()
	p := ServicePaths(d.Program, service)
	id, err := o.ensureAccount(ctx, service)
	if err != nil {
		return err
	}
	if err := installProgram(executable, o.hostPath(p.Program)); err != nil {
		return err
	}
	for _, dir := range []string{o.hostPath(p.Config), o.hostPath(p.State)} {
		if err := o.ownedDir(dir, id); err != nil {
			return err
		}
	}
	return writeFile(o.hostPath(p.Plist), 0o644, func(w io.Writer) error {
		_, err := w.Write(plist)
		return err
	})
}

// ownedDir creates dir if needed and gives it to the account with mode 0750. An existing symbolic link is
// refused, so the change of owner cannot reach another directory.
func (o options) ownedDir(dir string, id int) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if err := o.chown(dir, id, id); err != nil {
		return err
	}
	return os.Chmod(dir, 0o750)
}

// installProgram copies the regular file src to dst with mode 0755, unless both are the same file.
func installProgram(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}
	if target, err := os.Stat(dst); err == nil && os.SameFile(info, target) {
		return nil
	}
	return writeFile(dst, 0o755, func(w io.Writer) error {
		_, err := io.Copy(w, in)
		return err
	})
}

// writeFile writes name through a temporary file in its directory, so a reader never sees a partial file.
func writeFile(name string, mode fs.FileMode, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), "."+filepath.Base(name)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(write(f), f.Chmod(mode), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}

// Start validates the installed property list of d and loads it, which starts the daemon.
func Start(ctx context.Context, d Daemon, opts ...Option) error {
	if err := d.validate(); err != nil {
		return err
	}
	o := newOptions(opts)
	plist := o.hostPath(ServicePaths(d.Program, d.service()).Plist)
	if err := checkPlist(plist, d); err != nil {
		return err
	}
	return o.bootstrap(ctx, plist)
}

// Stop unloads service, which stops the daemon until it is started again.
func Stop(ctx context.Context, service string, opts ...Option) error {
	if err := servicename.ValidateService(service); err != nil {
		return err
	}
	return newOptions(opts).launchctl(ctx, "bootout", "system/"+service)
}

// Remove unloads service if it is loaded and deletes its property list, user and group. It deletes the
// account only if it carries the marks of the kit, and it keeps the program and the configuration and
// state directories.
func Remove(ctx context.Context, service string, opts ...Option) error {
	if err := servicename.ValidateService(service); err != nil {
		return err
	}
	o := newOptions(opts)
	// print fails for a service that is not loaded, and launchd reports nothing else that is safe to read.
	err := o.runQuiet(ctx, launchctl, "print", "system/"+service)
	if errors.Is(err, errors.ErrUnsupported) {
		return err
	}
	if err == nil {
		if err := o.launchctl(ctx, "bootout", "system/"+service); err != nil {
			return err
		}
	}
	if err := os.Remove(o.hostPath(ServicePaths(service, service).Plist)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return o.removeAccount(ctx, service)
}

// Companion returns the property list of service as a selfupdate companion. For an invalid service name
// the companion has no path, which selfupdate refuses before it writes anything.
func Companion(service string, opts ...Option) selfupdate.Companion {
	c := selfupdate.Companion{Entry: PlistEntry(service)}
	if servicename.ValidateService(service) == nil {
		c.Path = newOptions(opts).hostPath(ServicePaths(service, service).Plist)
	}
	return c
}

// Restart restarts the daemon d. When result lists its property list as written, Restart validates it,
// unloads the daemon and loads it again; otherwise it restarts the loaded daemon. After a self-update an
// error names the installed version and the failed step. With a zero result Restart simply restarts the
// daemon. It does not check for root.
func Restart(ctx context.Context, d Daemon, result selfupdate.Result, opts ...Option) error {
	if err := d.validate(); err != nil {
		return err
	}
	o := newOptions(opts)
	service := d.service()
	fail := func(err error) error {
		if result.Latest == "" {
			return err
		}
		return fmt.Errorf("version %s is installed, but %w", result.Latest, err)
	}
	plist := o.hostPath(ServicePaths(d.Program, service).Plist)
	if !slices.Contains(result.Companions, plist) {
		if err := o.launchctl(ctx, "kickstart", "-k", "system/"+service); err != nil {
			return fail(err)
		}
		return nil
	}
	if err := checkPlist(plist, d); err != nil {
		return fail(fmt.Errorf("the written property list is invalid: %w", err))
	}
	if err := o.launchctl(ctx, "bootout", "system/"+service); err != nil {
		return fail(err)
	}
	if err := o.bootstrap(ctx, plist); err != nil {
		return fail(err)
	}
	return nil
}
