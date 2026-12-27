package snippetsync

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The errors below say why a transfer did not end. The folder and its commits stay as they are, and a later transfer
// takes them up.
var (
	// ErrUnreachable means that the server of the address did not answer.
	ErrUnreachable = errors.New("the remote cannot be reached")
	// ErrNoAccess means that the server refused the login of the person, or there is none.
	ErrNoAccess = errors.New("the login for the remote is missing or refused")
	// ErrReadOnly means that the login may read the remote but not change it.
	ErrReadOnly = errors.New("the remote may be read but not changed")
	// ErrRejected means that the remote refused the changes, as for a protected branch.
	ErrRejected = errors.New("the remote refused the changes")
	// ErrDiverged means that both sides have changes that no merge can hold: a file on one side has the name of a folder
	// on the other, and it is one that may not get another name.
	ErrDiverged = errors.New("the changes of the source and its remote cannot be merged")
)

const (
	// answerTime limits the first question to the remote.
	answerTime = time.Minute

	addressKey      = "snippets.address"
	remoteBranchKey = "snippets.remotebranch"
	branches        = "refs/heads/"
)

// The messages of Git, curl and ssh in English. What they do not know stays an error with the text of Git.
var (
	noAnswer = regexp.MustCompile(`(?i)could not resolve (host|proxy)|failed to connect to|couldn't connect to|connection (refused|reset|timed out|closed by)|operation timed out|operation too slow|no route to host|(network|host) is (unreachable|down)|timeout, server|returned error: 50[234]\b`)
	noLogin  = regexp.MustCompile(`(?i)could not read (username|password)|unable to get password from user|terminal prompts disabled|authentication failed for|permission denied \(|too many authentication failures|returned error: 40[13]\b`)
	// noWriting is only for a remote that has just been read.
	noWriting = regexp.MustCompile(`(?i)\b(denied|forbidden|not allowed|read-only|unauthori[sz]ed|not authori[sz]ed|insufficient)\b`)
	refused   = regexp.MustCompile(`(?m)^ ?! \[remote rejected\]`)
	outrun    = regexp.MustCompile(`(?m)^ ?! \[rejected\]`)
	// hidden is what is said of a repository that is not there, and by many servers of one the login may not see.
	hidden = regexp.MustCompile(`(?i)not found|correct access rights`)
)

// net is run for a call that reaches address, which is one of args. All calls that leave the device go through it. It
// takes the login of the user, and where that does not suffice, the deploy key of the source and then the token for the
// host. ErrUnreachable, ErrNoAccess and *HostKeyError tell what Git, curl or ssh say, or kindOf where it knows more.
func (r *repo) net(ctx context.Context, address string, kindOf func(message, address string) error, args ...string) ([]byte, error) {
	var failed []error
	var unknown func() error // asks for the key of a server that ssh does not know
	for l := r.login; l < logins; l++ {
		if l == byKey && unknown != nil { // ssh would stop at the same key
			continue
		}
		target, c, err := r.prepare(ctx, l, address, args)
		if errors.Is(err, errNoLogin) {
			continue
		}
		if err != nil {
			return nil, withOthers(err, failed)
		}
		out, err := r.run(ctx, c)
		var said *gitError
		if err == nil {
			r.login = l
		}
		if !errors.As(err, &said) {
			return out, err
		}
		if strings.Contains(said.message, "Host key verification failed") {
			ask := func() error { return r.hostKeyError(ctx, l, target, err) }
			if strings.Contains(said.message, "HAS CHANGED") || strings.Contains(said.message, "REVOKED") {
				return nil, ask()
			}
			unknown = ask
			continue
		}
		kind := kindOf(said.message, target)
		if l != ofUser {
			err = fmt.Errorf("with %s: %w", [...]string{byKey: "the deploy key", byToken: "the stored token"}[l], err)
		}
		if kind != nil {
			err = fmt.Errorf("%w: %w", kind, err)
		}
		switch {
		case kind == ErrNoAccess, kind == ErrReadOnly:
			failed = append([]error{err}, failed...)
		case kind == nil && hidden.MatchString(said.message), kind == ErrUnreachable && l != ofUser:
			failed = append(failed, err)
		default:
			if kind == ErrRejected || kind == errAgain { // it let the person in
				r.login = l
			}
			return nil, withOthers(err, failed)
		}
	}
	if unknown != nil {
		return nil, withOthers(unknown(), failed)
	}
	if len(failed) == 0 {
		return nil, ErrNoAccess // what was stored went away
	}
	return nil, withOthers(failed[0], failed[1:])
}

// withOthers adds the texts of what failed before to err, which stays the only one for errors.Is.
func withOthers(err error, others []error) error {
	for _, other := range others {
		err = fmt.Errorf("%w; %v", err, other)
	}
	return err
}

// hostKeyError turns err, for a server whose key ssh does not know or knows as another one, into a *HostKeyError.
func (r *repo) hostKeyError(ctx context.Context, l login, address string, err error) error {
	way, wayErr := r.sshTo(ctx, l, address)
	if wayErr != nil {
		return fmt.Errorf("%w (%v)", err, wayErr)
	}
	switch key, trust, keyErr := r.hostKey(ctx, way); {
	case keyErr != nil:
		return fmt.Errorf("%w (%v)", err, keyErr)
	case trust.known: // it was a server on the way there
		return err
	default:
		return &HostKeyError{key}
	}
}

// kindOf tells ErrUnreachable and ErrNoAccess from the messages of a failed call. Any other failure is nil.
func kindOf(message, address string) error {
	switch said := without(message, address, "remote:"); {
	case noAnswer.MatchString(said):
		return ErrUnreachable
	case noLogin.MatchString(said):
		return ErrNoAccess
	}
	return nil
}

// pushKindOf is kindOf for a push to a remote that has just been read. errAgain says that it has other commits.
func pushKindOf(message, address string) error {
	kind := kindOf(message, address)
	switch {
	case refused.MatchString(message):
		return ErrRejected
	case outrun.MatchString(message):
		return errAgain
	case kind == ErrUnreachable:
		return kind
	case kind == ErrNoAccess, noWriting.MatchString(without(message, address, "fatal:")):
		return ErrReadOnly
	}
	return nil
}

// without leaves out the address and the lines that begin with prefix. What the server says stands behind remote: and is
// no message of Git.
func without(message, address, prefix string) string {
	lines := slices.DeleteFunc(strings.Split(message, "\n"), func(line string) bool { return strings.HasPrefix(line, prefix) })
	return strings.ReplaceAll(strings.Join(lines, "\n"), clean(address), "")
}

// tip asks the remote for the branch to work with, and where it stands: with no commit if the remote is empty.
func (r *repo) tip(ctx context.Context, address, local string) (branch, commit string, err error) {
	ctx, cancel := context.WithTimeoutCause(ctx, answerTime, fmt.Errorf("%w: there is no answer after %v", ErrUnreachable, answerTime))
	defer cancel()
	out, err := r.net(ctx, address, kindOf, "ls-remote", "--symref", "--", address, "HEAD", branches+"*")
	if err != nil {
		return "", "", err
	}
	first := ""
	found := map[string]string{}
	for line := range strings.Lines(string(out)) {
		value, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if target, ok := strings.CutPrefix(value, "ref: "); ok && name == "HEAD" {
			first = target
		} else if strings.HasPrefix(name, branches) {
			found[name] = value
		}
	}
	if len(found) == 0 {
		return local, "", nil
	}
	known := ""
	if r.known[addressKey] == address {
		known = r.known[remoteBranchKey]
	}
	for _, name := range []string{known, first, local} {
		if found[name] != "" {
			branch = name
			break
		}
	}
	if branch == "" && len(found) == 1 {
		for branch = range found {
			break
		}
	}
	if branch == "" {
		return "", "", errors.New("the remote names no main branch")
	}
	// The name comes from the server and becomes part of an argument.
	if branch != known && branch != local {
		if _, err := r.run(ctx, call{args: []string{"check-ref-format", branch}}); err != nil {
			return "", "", fmt.Errorf("the remote has a branch with the name %q, which is not allowed", clean(branch))
		}
	}
	return branch, found[branch], nil
}

// fetch gets the branch of the remote and returns its commit. An interrupted one leaves nothing but files that Git does
// not use.
func (r *repo) fetch(ctx context.Context, address, branch string) (string, error) {
	if _, err := r.net(ctx, address, kindOf, "fetch", "--quiet", "--no-tags", "--", address, "+"+branch+":"+remoteRef); err != nil {
		return "", err
	}
	found, err := r.resolve(ctx, remoteRef+"^{commit}")
	if err != nil {
		return "", err
	}
	if found[0] == "" {
		return "", errors.New("the branch of the remote is no commit")
	}
	return found[0], nil
}

// push moves the branch of the remote on to commit. It never takes a commit away from the remote: errAgain says that
// the remote has others. dry changes nothing and asks only for the right to write.
func (r *repo) push(ctx context.Context, address, commit, branch string, dry bool) error {
	args := []string{"push"}
	if dry {
		args = append(args, "--dry-run")
	}
	_, err := r.net(ctx, address, pushKindOf, append(args, "--", address, commit+":"+branch)...)
	return err
}
