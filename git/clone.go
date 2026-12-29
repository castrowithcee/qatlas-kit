package git

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/redact"
)

// Account is who logs in at an https address for one clone, with a password or a token. The zero value is off: what the
// host has, such as a helper or an agent, logs in then.
type Account struct {
	User, Password string
}

// CloneSpec is one clone.
type CloneSpec struct {
	// From is what ParseSource returned. Clone checks it again.
	From Source
	// Dir is the folder the new one goes into, a path of h.Files(); it is made where it is missing. Name is the new
	// folder.
	Dir, Name string
	Account   Account
	// TempPrefix begins the name of the hidden folder in Dir that holds the clone until it is complete.
	TempPrefix fsys.TempPrefix
	Report     Report
}

// LeftoverError says that a clone failed for Cause and that what it left at Path could not be removed for Err.
type LeftoverError struct {
	Path       string
	Err, Cause error
}

func (e *LeftoverError) Error() string {
	return fmt.Sprintf("%v; %s holds an unfinished clone: %v", e.Cause, e.Path, e.Err)
}

// Unwrap gives both reasons.
func (e *LeftoverError) Unwrap() []error { return []error{e.Cause, e.Err} }

var (
	// ErrLogin means that the Git host refused who the host logs in as, or that it does not know the Git host yet.
	ErrLogin = errors.New("the login at the Git host failed")
	// ErrAccount is an Account that lacks a part, holds a control character or comes with an address other than https.
	ErrAccount = errors.New("an account needs a user, a password and an https address")
)

// noLogin finds the words of git and ssh for a refused login.
var noLogin = regexp.MustCompile(`Permission denied \(|Host key verification failed|Too many authentication failures|` +
	`could not read (Username|Password)|Authentication failed|returned error: 40[13]`)

// removeTime is how long the removal of an unfinished clone may take after the end of its context.
const removeTime = time.Minute

// cloneEnv limits git to the transports that start no program of the address. noLogin reads what it says in English.
var cloneEnv = []string{"GIT_ALLOW_PROTOCOL=https:ssh", "LC_ALL=C"}

// The names of the variables that carry an Account to the helper.
const (
	userVariable     = "CLONE_USER"
	passwordVariable = "CLONE_PASSWORD"
)

const accountHelper = `!f() { test "$1" = get && printf 'username=%s\npassword=%s\n' "$` + userVariable + `" "$` + passwordVariable + `"; }; f`

// Clone brings the repository into the new folder spec.Name in spec.Dir. An entry that is there already is fsys.ErrExist
// and stays as it is. The folder appears only when the clone is complete; before that it lies beside it under a hidden
// name, which goes again after a failure, or is a *LeftoverError. Submodules stay out. It asks nothing, stores no
// credentials and runs the hooks and text filters of the configuration of the host, but none of them with an Account.
func Clone(ctx context.Context, h Host, spec CloneSpec) (err error) {
	ctx = fsys.OwnRights(ctx)
	files := h.Files()
	windows := files.Can(fsys.WindowsNames)
	from, err := ParseSource(spec.From.URL)
	if err != nil {
		return err
	}
	if a := spec.Account; a != (Account{}) && (a.User == "" || a.Password == "" || !strings.HasPrefix(from.URL, "https://") ||
		strings.ContainsFunc(a.User+a.Password, unicode.IsControl)) {
		return ErrAccount
	}
	if err := fsys.CheckPath(fsys.OpMkdir, spec.Dir); err != nil {
		return err
	}
	target := path.Join(spec.Dir, spec.Name)
	if spec.Name == "" || spec.Name == "." || spec.Name == ".." || strings.Contains(spec.Name, "/") {
		return &fsys.Error{Op: fsys.OpMkdir, Path: target, Kind: fsys.ErrInvalid}
	}
	if err := fsys.CheckName(files, fsys.OpMkdir, target); err != nil {
		return err
	}
	tempName, err := spec.TempPrefix.Name(windows)
	if err != nil {
		return err
	}
	switch _, err := files.Lstat(ctx, target); {
	case err == nil:
		return &fsys.Error{Op: fsys.OpMkdir, Path: target, Kind: fsys.ErrExist}
	case !errors.Is(err, fsys.ErrNotExist):
		return err
	}
	made, err := makeFolders(ctx, files, spec.Dir)
	defer func() {
		if err == nil {
			return
		}
		after, stop := context.WithTimeout(context.WithoutCancel(ctx), removeTime)
		defer stop()
		// One that holds something by now stays.
		for _, dir := range slices.Backward(made) {
			_ = files.Remove(after, dir)
		}
	}()
	if err != nil {
		return err
	}
	temp := path.Join(spec.Dir, tempName)
	if err := files.Mkdir(ctx, temp, 0o777); err != nil {
		return err
	}
	if err := cloneInto(ctx, h, spec, from.URL, temp); err != nil {
		return discard(ctx, files, temp, err)
	}
	if err := files.Rename(ctx, temp, target); err != nil {
		return discard(ctx, files, temp, err)
	}
	return nil
}

// makeFolders makes dir and what is missing above it, and returns what it made.
func makeFolders(ctx context.Context, files fsys.FS, dir string) (made []string, err error) {
	var missing []string
	for at := path.Clean(dir); ; at = path.Dir(at) {
		_, err := files.Stat(ctx, at)
		if err == nil {
			break
		}
		if !errors.Is(err, fsys.ErrNotExist) || at == path.Dir(at) {
			return nil, err
		}
		missing = append(missing, at)
	}
	for _, at := range slices.Backward(missing) {
		if err := files.Mkdir(ctx, at, 0o777); err != nil {
			return made, err
		}
		made = append(made, at)
	}
	return made, nil
}

// cloneInto runs git clone from address into the empty folder temp.
func cloneInto(ctx context.Context, h Host, spec CloneSpec, address, temp string) error {
	args := []string{"-c", "submodule.recurse=false"}
	env := slices.Clone(cloneEnv)
	var secret []string
	var hidden redact.Redactor
	if a := spec.Account; a != (Account{}) {
		// Hooks and filters inherit the environment of git, and with it the account.
		off, err := noPrograms(ctx, h, spec.Dir)
		if err != nil {
			return err
		}
		u, err := url.Parse(address)
		if err != nil {
			return ErrSource
		}
		// The empty helper drops those of the user, since git tells each of them a password that worked. The new one
		// answers for this host alone, also where git is sent elsewhere.
		args = append(append(args, off...), "-c", "core.hooksPath="+nothing(h), "-c", "credential.helper=",
			"-c", "credential.https://"+u.Host+".helper="+accountHelper)
		// A rewritten address would hand the account to another program, such as an ssh command.
		env = append(env, "GIT_ALLOW_PROTOCOL=https")
		secret = []string{userVariable + "=" + a.User, passwordVariable + "=" + a.Password}
		hidden.Add(a.Password, url.QueryEscape(a.Password), url.PathEscape(a.Password),
			base64.StdEncoding.EncodeToString([]byte(a.User+":"+a.Password)))
	}
	args = append(args, "clone", "--progress", "--", address, argPath(h, temp))
	c := changing(spec.Dir, slices.Concat(env, sshEnv(ctx, h, spec.Dir)), args...)
	// A trace of the person's environment must not spell the password out.
	c.Unset = append(c.Unset, "GIT_TRACE_REDACT")
	c.Secret = secret
	// The first line names the hidden folder, which tells nobody anything.
	said := &talk{Report: spec.Report, skip: path.Base(temp)}
	// git repeats the address in its errors.
	out := &lines{take: func(line string) {
		said.take(strings.ReplaceAll(hidden.Apply(line), strings.TrimSuffix(address, "/"), "the address"))
	}}
	c.Stderr = out
	code, err := once(ctx, h, c)
	out.end()
	switch {
	case err != nil:
		return err
	case code == 0:
		return nil
	}
	text := strings.Join(strings.Fields(said.text()), " ")
	if text == "" {
		return ended{code: code}.refusal()
	}
	refused := &Error{Text: text, code: code}
	if noLogin.MatchString(text) {
		refused.Kind = ErrLogin
	}
	return refused
}

// discard removes the unfinished clone at temp, which Clone made and nobody else knows of, and returns cause.
func discard(ctx context.Context, files fsys.FS, temp string, cause error) error {
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), removeTime)
	defer stop()
	var err error
	if files.Can(fsys.WindowsNames) {
		// A process that was just ended can hold its folder a moment longer.
		for try := 0; ; try++ {
			err = fsys.RemoveAll(ctx, files, temp)
			if err == nil || errors.Is(err, fsys.ErrNotExist) && try > 0 || try == 20 {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if errors.Is(err, fsys.ErrNotExist) {
			err = nil
		}
	} else {
		var said bytes.Buffer
		var code int
		code, err = files.Run(ctx, fsys.Command{Args: []string{"rm", "-rf", "--", temp}, Dir: path.Dir(temp), Stderr: &said})
		if err == nil && code != 0 {
			err = &Error{Text: strings.Join(strings.Fields(said.String()), " ")}
		}
	}
	if err != nil {
		return &LeftoverError{Path: temp, Err: err, Cause: cause}
	}
	return cause
}
