package snippetsync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/redact"
	"github.com/castrowithcee/qatlas-kit/snippets"
)

// ErrNoGit means that Git is not installed. Snippets can be read and changed without it, but without a history.
var ErrNoGit = errors.New("git is not installed or not in the search path")

const (
	// maxOutput is what one call of Git may return in bytes, and maxMessage what is kept of its messages.
	maxOutput  = 16 << 20
	maxMessage = 4 << 10
	// killDelay is how long a cancelled call may take to put its files in order.
	killDelay = 5 * time.Second
)

// inherited are the variables of Git that come from the environment: where the configuration of the user lies and how
// the user logs in. Any other one, such as GIT_DIR, may be meant for another repository.
var inherited = []string{
	"GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_NOSYSTEM",
	"GIT_SSH", "GIT_SSH_COMMAND", "GIT_SSH_VARIANT",
	"GIT_SSL_CAINFO", "GIT_SSL_CAPATH", "GIT_SSL_CERT", "GIT_SSL_KEY",
}

// repo runs Git for the repository of one source. Every call of Git in this package goes through run.
type repo struct {
	program string
	dir     string // the folder of the source
	// limited says that the source is not the person's own, see Entry.Own.
	limited bool
	// known are the settings of this package, the names for a commit and the command for ssh, as Git is configured.
	known map[string]string
	// silent turns off what the configuration of the user names: programs for filters and hooks.
	silent []string

	// keyFile and tokens are the stored logins. login is the one that worked last, so the calls of one transfer do not
	// begin with one that failed. The next transfer begins with the login of the user again.
	keyFile string
	tokens  TokenStore
	login   login
	keyWay  *sshWay
}

// call is one call of Git.
type call struct {
	args  []string
	stdin string
	// out gets the output in place of the caller, and without a limit.
	out io.Writer
	// env and config hold for this call alone and win over what run sets. Other programs may see config, as it stands
	// among the arguments, so a secret belongs into env.
	env    []string
	config []string
	// protocols are the ways Git may reach a repository, with : between them. Without them it reaches none.
	protocols string
	// outside is a call that does not work on the repository, such as the one that makes it.
	outside bool
	// hide are the secrets of this call, which no message repeats.
	hide *redact.Redactor
}

// gitError is a call of Git that failed.
type gitError struct {
	command string
	code    int
	message string // cleaned
}

func (e *gitError) Error() string {
	if e.message == "" {
		return fmt.Sprintf("git %s failed with code %d", e.command, e.code)
	}
	return fmt.Sprintf("git %s: %s", e.command, e.message)
}

// saidNo reports whether Git ran and answered with code 1, which stands for no or nothing in many commands.
func saidNo(err error) bool {
	var failed *gitError
	return errors.As(err, &failed) && failed.code == 1
}

// findGit returns the path of the installed Git.
func findGit(ctx context.Context) (string, error) {
	program, err := exec.LookPath("git")
	if err != nil || runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(program), ".exe") {
		return "", ErrNoGit
	}
	if runtime.GOOS == "darwin" && program == "/usr/bin/git" {
		// Without the developer tools this program only opens a window that offers to install them.
		if err := exec.CommandContext(ctx, "/usr/bin/xcode-select", "-p").Run(); err != nil {
			if ctx.Err() != nil {
				return "", context.Cause(ctx)
			}
			return "", ErrNoGit
		}
	}
	return program, nil
}

// openRepo prepares the calls for the source in the folder dir, which must exist.
func openRepo(ctx context.Context, program, dir string, limited bool) (*repo, error) {
	r := &repo{program: program, dir: dir, limited: limited, known: map[string]string{}}
	out, err := r.run(ctx, call{args: []string{"config", "--null", "--get-regexp", `^(filter|hook|snippets|user|author|committer)\.|^core\.sshcommand$`}})
	if err != nil && !saidNo(err) {
		return nil, err
	}
	for _, setting := range splitNUL(out) {
		key, value, _ := strings.Cut(setting, "\n")
		kind, rest, _ := strings.Cut(key, ".")
		if kind != "filter" && kind != "hook" {
			r.known[key] = value
			continue
		}
		end := strings.LastIndexByte(rest, '.')
		if end < 0 {
			continue
		}
		name := kind + "." + rest[:end]
		if strings.Contains(name, "=") {
			return nil, fmt.Errorf("the configuration of git holds %q, which cannot be turned off", clean(name))
		}
		off := []string{name + ".enabled=false"}
		if kind == "filter" {
			off = []string{name + ".clean=", name + ".smudge=", name + ".process=", name + ".required=false"}
		}
		if !slices.Contains(r.silent, off[0]) {
			r.silent = append(r.silent, off...)
		}
	}
	return r, nil
}

// run calls Git and returns its output. A failure is a *gitError, or the cause of ctx once that has ended.
func (r *repo) run(ctx context.Context, c call) ([]byte, error) {
	var args []string
	for _, setting := range slices.Concat(r.settings(), r.silent, c.config) {
		args = append(args, "-c", setting)
	}
	cmd := exec.CommandContext(ctx, r.program, append(append(args, "--no-pager"), c.args...)...)
	cmd.Dir, cmd.WaitDelay = r.dir, killDelay
	cmd.Env = append(r.environment(os.Environ(), c), c.env...)
	if c.stdin != "" {
		cmd.Stdin = strings.NewReader(c.stdin)
	}
	out, said := &limited{most: maxOutput}, &tail{}
	cmd.Stdout, cmd.Stderr = out, said
	if c.out != nil {
		cmd.Stdout = c.out
	}
	err := runContained(cmd)
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return nil, fmt.Errorf("git %s: %w", c.args[0], context.Cause(ctx))
	case out.full:
		return nil, fmt.Errorf("git %s: the answer is larger than %d MiB", c.args[0], maxOutput>>20)
	case errors.As(err, &exit):
		return nil, &gitError{command: c.args[0], code: exit.ExitCode(), message: c.message(string(said.kept))}
	case err != nil && !errors.Is(err, exec.ErrWaitDelay): // Git is done, and a helper it started stays on
		return nil, fmt.Errorf("git %s: %w", c.args[0], err)
	}
	return out.kept, nil
}

// message is what a person may read of what Git said.
func (c call) message(said string) string {
	if c.hide == nil {
		return clean(said)
	}
	if len(said) >= maxMessage { // the begin may be the rest of a secret
		_, said, _ = strings.Cut(said, "\n")
	}
	// What clean leaves out could tear a secret apart, or put one together.
	return c.hide.Apply(clean(c.hide.Apply(said)))
}

// settings are the settings that hold in every call, whatever the user has configured.
func (r *repo) settings() []string {
	// There is nothing at this path, and nothing but Git writes there.
	none := filepath.ToSlash(filepath.Join(r.dir, ".git", "none"))
	return []string{
		"core.hooksPath=" + none,
		"core.fsmonitor=false",
		"core.attributesFile=" + none,
		"core.askPass=",
		"core.autocrlf=false", // the content is the same on every device
		"core.safecrlf=false",
		"core.splitIndex=false",
		// With them Git refuses a whole tree for one name. Git writes no file here, and nameProblem checks each.
		"core.protectNTFS=false",
		"core.protectHFS=false",
		"credential.interactive=false",
		"user.useConfigOnly=true", // no name from the account and the computer
		"i18n.commitEncoding=UTF-8",
		"commit.gpgSign=false",
		"gc.auto=0",
		"maintenance.auto=false",
		"submodule.recurse=false",
		"fetch.recurseSubmodules=false",
		"push.recurseSubmodules=no",
	}
}

// environment returns the variables for a call. The last one of a name counts.
func (r *repo) environment(from []string, c call) []string {
	var env []string
	for _, entry := range from {
		name, _, _ := strings.Cut(entry, "=")
		name = strings.ToUpper(name)
		if strings.HasPrefix(name, "GIT_") && !slices.Contains(inherited, name) || name == "SSH_ASKPASS" || name == "LANGUAGE" {
			continue
		}
		env = append(env, entry)
	}
	protocols := c.protocols
	if protocols == "" {
		protocols = "none"
	}
	env = append(env,
		"LC_ALL=C",
		"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS_REQUIRE=never", "GCM_INTERACTIVE=never",
		"GIT_ALLOW_PROTOCOL="+protocols,
		"GIT_ATTR_NOSYSTEM=1", "GIT_NO_REPLACE_OBJECTS=1", "GIT_OPTIONAL_LOCKS=0",
	)
	if !c.outside {
		// Git does not search for a repository, so it never takes one around the source.
		env = append(env, "GIT_DIR="+filepath.ToSlash(filepath.Join(r.dir, ".git")), "GIT_WORK_TREE="+filepath.ToSlash(r.dir))
	}
	return env
}

// answer is run for a command that answers with one line. No answer is an empty text.
func (r *repo) answer(ctx context.Context, c call) (string, error) {
	out, err := r.run(ctx, c)
	if saidNo(err) {
		err = nil
	}
	return strings.TrimRight(string(out), "\r\n"), err
}

func splitNUL(out []byte) []string {
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
}

// limited keeps what is written up to most bytes and refuses more, which ends the program that writes.
type limited struct {
	kept []byte
	most int
	full bool
}

func (l *limited) Write(p []byte) (int, error) {
	if len(l.kept)+len(p) > l.most {
		l.full = true
		return 0, errors.New("too much output")
	}
	l.kept = append(l.kept, p...)
	return len(p), nil
}

// tail keeps the end of what is written, where Git gives the reason.
type tail struct{ kept []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.kept = append(t.kept, p...)
	if over := len(t.kept) - maxMessage; over > 0 {
		t.kept = append(t.kept[:0], t.kept[over:]...)
	}
	return len(p), nil
}

// inWork is the path of a file in the folder for the work, as Git takes it.
func (r *repo) inWork(name string) string {
	return filepath.ToSlash(filepath.Join(r.dir, snippets.WorkFolder, name))
}
