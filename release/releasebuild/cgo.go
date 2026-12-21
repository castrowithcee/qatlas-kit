package releasebuild

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// CGO builds one target with cgo. The application names the C compiler, the flags and the preparing step;
// the build supplies no default for any of them. In the arguments of Compiler, CFlags, LDFlags and in the
// values of Env, "{version}", "{goos}", "{goarch}" and "{prepare}" are replaced by the version, the target
// and the output directory of Prepare. In the arguments of Prepare, "{dir}" stands for that directory
// instead of "{prepare}". The directory has the same path for every build of the same module directory,
// version and target, because a path in a flag is part of the build identity and would otherwise make two
// builds differ.
type CGO struct {
	// Compiler is the C compiler command with its arguments, such as ["cc", "-target", "{goarch}"]. It is
	// required. Arguments must not contain both kinds of quote, because go splits CC at whitespace and quotes.
	Compiler []string `json:"compiler"`
	// CFlags and LDFlags become CGO_CFLAGS and CGO_LDFLAGS, replacing any value of the environment.
	CFlags  []string `json:"cflags"`
	LDFlags []string `json:"ldflags"`
	// Env holds more environment variables for the preparing step and the build, such as CGO_LDFLAGS_ALLOW.
	// It must not set CGO_ENABLED, GOOS, GOARCH, SOURCE_DATE_EPOCH, CC, CGO_CFLAGS or CGO_LDFLAGS.
	Env map[string]string `json:"env"`
	// Prepare, if set, is a command that runs in the module directory before the build of this target, as an
	// argument list and never through a shell, for instance to build a C library into "{dir}". It sees the
	// environment of the build. A failure stops the build. It may also install the compiler.
	Prepare []string `json:"prepare"`
}

var (
	envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	ownedEnv       = []string{"CGO_ENABLED", "GOOS", "GOARCH", "SOURCE_DATE_EPOCH", "CC", "CGO_CFLAGS", "CGO_LDFLAGS"}
)

// cgoSettings checks Config.CGO against the targets.
func (c Config) cgoSettings() error {
	for _, key := range slices.Sorted(maps.Keys(c.CGO)) {
		if !slices.Contains(c.Targets, key) {
			return fmt.Errorf("cgo target %q is not one of the targets", key)
		}
		if err := c.CGO[key].check(); err != nil {
			return fmt.Errorf("cgo %s: %w", key, err)
		}
	}
	return nil
}

func (g CGO) check() error {
	if len(g.Compiler) == 0 || g.Compiler[0] == "" {
		return errors.New("compiler command is required")
	}
	if g.Prepare != nil && (len(g.Prepare) == 0 || g.Prepare[0] == "") {
		return errors.New("prepare command must not be empty")
	}
	var uses bool
	for _, list := range [][]string{g.Compiler, g.CFlags, g.LDFlags} {
		for _, arg := range list {
			if arg == "" || strings.ContainsFunc(arg, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
				return fmt.Errorf("argument %q must be non-empty without control characters", arg)
			}
			if strings.ContainsAny(arg, `'"`) && strings.Contains(arg, `'`) && strings.Contains(arg, `"`) {
				return fmt.Errorf("argument %q must not contain both kinds of quote", arg)
			}
			uses = uses || strings.Contains(arg, "{prepare}")
		}
	}
	for name, value := range g.Env {
		if !envNamePattern.MatchString(name) || slices.Contains(ownedEnv, name) {
			return fmt.Errorf("environment variable %q is not allowed", name)
		}
		if strings.ContainsRune(value, 0) {
			return fmt.Errorf("value of %s contains a NUL byte", name)
		}
		uses = uses || strings.Contains(value, "{prepare}")
	}
	for _, arg := range g.Prepare {
		if strings.ContainsRune(arg, 0) {
			return errors.New("prepare argument contains a NUL byte")
		}
	}
	if uses && g.Prepare == nil {
		return errors.New(`"{prepare}" needs a prepare command`)
	}
	return nil
}

// quote joins args for CC, CGO_CFLAGS and CGO_LDFLAGS, which go splits at whitespace with single and
// double quotes and no escapes.
func quote(args []string) string {
	out := make([]string, len(args))
	for i, arg := range args {
		switch {
		case !strings.ContainsAny(arg, " \t'\""):
			out[i] = arg
		case !strings.Contains(arg, "'"):
			out[i] = "'" + arg + "'"
		default:
			out[i] = `"` + arg + `"`
		}
	}
	return strings.Join(out, " ")
}

// prepareDir returns a fresh, empty directory for the output of the preparing step of t. Its name derives
// from the module directory, version and target and is stable across builds, see CGO.
func (p *plan) prepareDir(t target) (string, error) {
	abs, err := filepath.Abs(p.Dir)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs + "\x00" + p.Version + "\x00" + t.goos + "/" + t.goarch))
	dir := filepath.Join(os.TempDir(), "release-prepare-"+hex.EncodeToString(sum[:8]))
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	return dir, os.Mkdir(dir, 0o700)
}

// cgoBuild runs the preparing step of t, if any, and returns the environment for the go build with cgo.
// The returned function removes the directory of the step.
func (p *plan) cgoBuild(ctx context.Context, g CGO, t target) ([]string, func(), error) {
	cleanup := func() {}
	prepare := ""
	if g.Prepare != nil {
		dir, err := p.prepareDir(t)
		if err != nil {
			return nil, cleanup, err
		}
		prepare, cleanup = dir, func() { os.RemoveAll(dir) }
	}
	fill := strings.NewReplacer("{version}", p.Version, "{goos}", t.goos, "{goarch}", t.goarch, "{prepare}", prepare)
	each := func(args []string) []string {
		out := make([]string, len(args))
		for i, arg := range args {
			out[i] = fill.Replace(arg)
		}
		return out
	}
	extra := []string{"CGO_ENABLED=1", "GOOS=" + t.goos, "GOARCH=" + t.goarch,
		"CC=" + quote(each(g.Compiler)), "CGO_CFLAGS=" + quote(each(g.CFlags)), "CGO_LDFLAGS=" + quote(each(g.LDFlags))}
	for _, name := range slices.Sorted(maps.Keys(g.Env)) {
		extra = append(extra, name+"="+fill.Replace(g.Env[name]))
	}
	env := p.env(extra...)
	if g.Prepare != nil {
		args := each(g.Prepare)
		for i := range args {
			args[i] = strings.ReplaceAll(args[i], "{dir}", prepare)
		}
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = p.Dir, env, p.log, p.log
		if err := cmd.Run(); err != nil {
			return nil, cleanup, fmt.Errorf("prepare %s/%s: %w", t.goos, t.goarch, err)
		}
	}
	return env, cleanup, nil
}
