package snippetsync

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"github.com/castrowithcee/qatlas-kit/filelock"
	"github.com/castrowithcee/qatlas-kit/fileretry"
)

var (
	// ErrNoToken means that no token is stored for the host.
	ErrNoToken = errors.New("there is no token for this host")
	// ErrTokenStore means that the place for the tokens did not answer, as a vault that is locked. The error of the place
	// is within it. Whether there is a token is not known then.
	ErrTokenStore = errors.New("the stored token cannot be read")
)

// TokenStore keeps the tokens, one for each host. A host comes in the one spelling that TokenHost returns. An
// application replaces the files of this package with WithTokenStore, for example by its vault. The methods are called
// while a transfer runs, also from several goroutines, so they must not ask a person.
type TokenStore interface {
	// Token returns the token for host and the user it belongs to, which is empty where the server does not look at it.
	// Without a token the error is an ErrNoToken. Any other error, as for a place that is locked, ends the transfer with
	// an ErrTokenStore. The bytes belong to the caller, who overwrites them.
	Token(ctx context.Context, host string) (user string, token []byte, err error)
	// SetToken stores a token and replaces the one that is there. The bytes are overwritten after it returns, so it must
	// not keep them.
	SetToken(ctx context.Context, host, user string, token []byte) error
	// RemoveToken deletes the token. Without one the error is an ErrNoToken.
	RemoveToken(ctx context.Context, host string) error
	// Tokens returns the hosts there is a token for.
	Tokens(ctx context.Context) ([]string, error)
}

// SetToken stores the token of the person for host, which is a name or an address with :port where it is not 443, and
// replaces the one that is there. It counts for each source on this host. Most servers do not look at the user, which is
// empty then. The bytes of token are overwritten in any case.
func (f *Folder) SetToken(ctx context.Context, host, user string, token []byte) error {
	defer clear(token)
	host, err := hostOf(host)
	if err == nil {
		err = checkToken(user, token)
	}
	if err != nil {
		return err
	}
	return f.tokens.SetToken(ctx, host, user, token)
}

// RemoveToken deletes the token for host from this device. Without one the error is an ErrNoToken. The token itself
// stays valid until the person takes it back at the server.
func (f *Folder) RemoveToken(ctx context.Context, host string) error {
	host, err := hostOf(host)
	if err != nil {
		return err
	}
	return f.tokens.RemoveToken(ctx, host)
}

// Tokens returns the hosts there is a token for, and nothing of the tokens.
func (f *Folder) Tokens(ctx context.Context) ([]string, error) { return f.tokens.Tokens(ctx) }

// checkToken refuses what would become another line in the talk with Git. No error repeats it.
func checkToken(user string, token []byte) error {
	switch {
	case hasControl(user) || strings.Contains(user, ":") || len(user) > 256:
		return errors.New("the user of the token is not allowed")
	case len(token) < 4: // redact hides nothing shorter
		return errors.New("the token is too short")
	case len(token) > 8<<10:
		return errors.New("the token is too long")
	case !utf8.Valid(token) || bytes.ContainsFunc(token, unsafeRune):
		return errors.New("the token holds a line break or another control character")
	}
	return nil
}

// tokenFiles keeps each token in a file of its own, with the user in the first line. There are no older versions of it.
type tokenFiles struct{ f *Folder }

const tokenPrefix = "token-"

// path spells : in another way, as Windows does not allow it. No host holds a +.
func (t tokenFiles) path(host string) string {
	return t.f.localPath(tokenPrefix + strings.ReplaceAll(host, ":", "+"))
}

func (t tokenFiles) Token(_ context.Context, host string) (string, []byte, error) {
	data, err := os.ReadFile(t.path(host))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil, ErrNoToken
	}
	if err != nil {
		return "", nil, err
	}
	user, token, ok := bytes.Cut(data, []byte("\n"))
	if !ok {
		clear(data)
		return "", nil, errors.New("the file with the token is damaged")
	}
	return string(user), token, nil
}

func (t tokenFiles) SetToken(_ context.Context, host, user string, token []byte) error {
	return t.alone(host, func(path, fresh string) error {
		data := append(append(make([]byte, 0, len(user)+1+len(token)), user...), '\n')
		data = append(data, token...)
		defer clear(data)
		if err := configfile.WriteNewPrivateFile(fresh, data); err != nil {
			return err
		}
		err := fileretry.Do(func() error { return os.Rename(fresh, path) }, fileretry.Options{Transient: fileretry.Transient})
		if err != nil {
			return errors.Join(err, os.Remove(fresh))
		}
		return nil
	})
}

func (t tokenFiles) RemoveToken(_ context.Context, host string) error {
	return t.alone(host, func(path, _ string) error {
		err := removeFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return ErrNoToken
		}
		return err
	})
}

func (t tokenFiles) Tokens(context.Context) ([]string, error) {
	names, err := t.f.localNames(tokenPrefix)
	var hosts []string
	for _, name := range names {
		host := strings.ReplaceAll(name, "+", ":")
		if plain, err := hostOf(host); err == nil && plain == host {
			hosts = append(hosts, host)
		}
	}
	return hosts, err
}

// alone runs work while no other program changes a token. fresh is a free name, also after an interrupted call.
func (t tokenFiles) alone(host string, work func(path, fresh string) error) error {
	if err := t.f.MakeLocal(); err != nil {
		return err
	}
	lock, err := os.OpenFile(t.f.localPath("lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := filelock.Lock(lock); err != nil {
		return err
	}
	defer func() { _ = filelock.Unlock(lock) }()
	path := t.path(host)
	fresh := t.f.localPath("new-" + strings.TrimPrefix(path, t.f.localPath(tokenPrefix)))
	if err := removeFile(fresh); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return work(path, fresh)
}

func removeFile(path string) error {
	return fileretry.Do(func() error { return os.Remove(path) }, fileretry.Options{Transient: fileretry.Transient})
}
