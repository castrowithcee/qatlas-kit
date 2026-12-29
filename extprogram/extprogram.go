package extprogram

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fileretry"
	"github.com/castrowithcee/qatlas-kit/internal/winname"
)

// The kinds of failure; test for them with errors.Is.
var (
	// ErrPlatform means that the description has nothing for this platform. It wraps errors.ErrUnsupported.
	ErrPlatform = fmt.Errorf("extprogram: platform not supported: %w", errors.ErrUnsupported)
	ErrNetwork  = errors.New("extprogram: download failed")
	ErrChecksum = errors.New("extprogram: checksum missing or wrong")
	ErrArchive  = errors.New("extprogram: invalid archive")
	ErrStorage  = errors.New("extprogram: cannot store the program")
)

// Platform is a pair of runtime.GOOS and runtime.GOARCH.
type Platform struct{ OS, Arch string }

// Source is the archive of a program for one platform.
type Source struct {
	// URL is the https address of a .tar.gz or .zip archive.
	URL string
	// SHA256 is the checksum of the archive as 64 hex digits.
	SHA256 string
	// MaxBytes is how large the archive may be.
	MaxBytes int64
	// Path is where the program lies in the archive, with slashes.
	Path string
}

// Program describes a foreign program in one version.
type Program struct {
	// Name and Version become parts of the path under which the program lies.
	Name, Version string
	Sources       map[Platform]Source
}

// Options tune Ensure. The zero value is safe.
type Options struct {
	// RedirectHosts are the host names a redirect may lead to.
	RedirectHosts []string
	// HTTPClient downloads; nil means a client with the default transport.
	HTTPClient *http.Client
	// Progress takes how much of the archive has arrived; total is -1 where unknown.
	Progress func(done, total int64)
}

const (
	lockName   = ".lock"
	tempPrefix = ".extprogram-tmp-"
)

var (
	nameForm     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
	checksumForm = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	folderForm   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}-[0-9a-f]{16}$`)
)

// place is where one version of a program lies.
type place struct {
	source Source
	// home is the folder of the program, version that of this version in it.
	home, version string
}

func (p place) folder() string  { return filepath.Join(p.home, p.version) }
func (p place) program() string { return filepath.Join(p.folder(), filepath.FromSlash(p.source.Path)) }

// present reports whether the version lies there with its program.
func (p place) present() (bool, error) {
	st, err := os.Lstat(p.folder())
	if err == nil && st.IsDir() {
		st, err = os.Lstat(p.program())
		if err == nil {
			return startable(st), nil
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("%w: %w", ErrStorage, err)
	}
	return false, nil
}

func startable(st fs.FileInfo) bool {
	return st.Mode().IsRegular() && (runtime.GOOS == "windows" || st.Mode().Perm()&0o111 != 0)
}

// locate checks the whole description and tells where the version of this platform lies.
func locate(dir string, p Program) (place, error) {
	for what, name := range map[string]string{"name": p.Name, "version": p.Version} {
		if !nameForm.MatchString(name) || winname.Problem(name) != "" {
			return place{}, fmt.Errorf("extprogram: invalid %s %q", what, name)
		}
	}
	for platform, s := range p.Sources {
		if err := check(platform, s); err != nil {
			return place{}, err
		}
	}
	s, ok := p.Sources[Platform{runtime.GOOS, runtime.GOARCH}]
	if !ok {
		return place{}, fmt.Errorf("%w: %s/%s", ErrPlatform, runtime.GOOS, runtime.GOARCH)
	}
	if dir == "" {
		return place{}, errors.New("extprogram: no folder")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return place{}, fmt.Errorf("%w: %w", ErrStorage, err)
	}
	sum := strings.ToLower(s.SHA256)
	return place{source: s, home: filepath.Join(dir, p.Name), version: p.Version + "-" + sum[:16]}, nil
}

func check(platform Platform, s Source) error {
	at := platform.OS + "/" + platform.Arch
	if !checksumForm.MatchString(s.SHA256) {
		return fmt.Errorf("%w: %s needs a SHA-256 of 64 hex digits", ErrChecksum, at)
	}
	// The address is not quoted: it may hold a password.
	u, err := url.Parse(s.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" {
		return fmt.Errorf("extprogram: %s needs an https address without user name and password", at)
	}
	if s.MaxBytes <= 0 {
		return fmt.Errorf("extprogram: %s needs a size limit above 0", at)
	}
	name, ok := entryPath(s.Path)
	ok = ok && name != "" && name == s.Path && !strings.ContainsRune(name, 0)
	if ok && platform.OS == "windows" {
		for elem := range strings.SplitSeq(name, "/") {
			ok = ok && winname.Problem(elem) == ""
		}
	}
	if !ok {
		return fmt.Errorf("extprogram: %s has an invalid program path %q", at, s.Path)
	}
	return nil
}

// Find returns the path of the program where this version already lies in dir. It takes no lock and writes nothing.
func Find(dir string, p Program) (program string, found bool, err error) {
	at, err := locate(dir, p)
	if err != nil {
		return "", false, err
	}
	found, err = at.present()
	if !found {
		return "", false, err
	}
	return at.program(), true, nil
}

// Ensure returns the path of the program in dir and downloads, checks and unpacks it first where it is not there.
// Calls for the same program, also of other processes, do not download twice.
func Ensure(ctx context.Context, dir string, p Program, opts Options) (string, error) {
	at, err := locate(dir, p)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	found, err := at.present()
	if err != nil {
		return "", err
	}
	if !found {
		if err := install(ctx, at, opts); err != nil {
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			return "", err
		}
	}
	return at.program(), nil
}

func install(ctx context.Context, at place, opts Options) error {
	if err := os.MkdirAll(at.home, 0o755); err != nil {
		return fmt.Errorf("%w: %w", ErrStorage, err)
	}
	unlock, err := lock(ctx, filepath.Join(at.home, lockName))
	if err != nil {
		return err
	}
	defer unlock()
	if found, err := at.present(); found || err != nil {
		return err
	}
	removeTemps(at.home)
	stage, err := os.MkdirTemp(at.home, tempPrefix)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrStorage, err)
	}
	// What stays behind after a failure here is removed by a later call.
	defer func() { _ = removeTree(stage) }()

	file, err := os.CreateTemp(stage, "download-")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrStorage, err)
	}
	defer func() { _ = file.Close() }()
	if err := fetch(ctx, at.source, file, opts); err != nil {
		return err
	}
	unpacked, err := unpack(ctx, file, stage, at.source.Path)
	// Windows removes no open file.
	_ = file.Close()
	if err != nil {
		return err
	}
	// A folder without its program, such as one a user damaged, makes way.
	if _, err := os.Lstat(at.folder()); err == nil {
		if err := rename(at.folder(), tempName(at.home)); err != nil {
			return fmt.Errorf("%w: %w", ErrStorage, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := rename(unpacked, at.folder()); err != nil {
		return fmt.Errorf("%w: %w", ErrStorage, err)
	}
	removeTemps(at.home)
	return nil
}

// RemoveOthers removes every version of the program in dir but the one the description names for this platform.
func RemoveOthers(ctx context.Context, dir string, p Program) error {
	at, err := locate(dir, p)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(at.home); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	unlock, err := lock(ctx, filepath.Join(at.home, lockName))
	if err != nil {
		return err
	}
	defer unlock()
	entries, err := os.ReadDir(at.home)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrStorage, err)
	}
	var failed []error
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Windows takes names that differ in case for one.
		if !e.IsDir() || !folderForm.MatchString(e.Name()) || strings.EqualFold(e.Name(), at.version) {
			continue
		}
		gone := tempName(at.home)
		err := rename(filepath.Join(at.home, e.Name()), gone)
		if err == nil {
			err = removeTree(gone)
		}
		if err != nil {
			failed = append(failed, err)
		}
	}
	removeTemps(at.home)
	if len(failed) > 0 {
		return fmt.Errorf("%w: %w", ErrStorage, errors.Join(failed...))
	}
	return nil
}

func tempName(home string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return filepath.Join(home, tempPrefix+hex.EncodeToString(b[:]))
}

func rename(from, to string) error {
	return fileretry.Do(func() error { return os.Rename(from, to) }, fileretry.Options{Transient: fileretry.Transient})
}

// removeTemps may only run under the lock.
func removeTemps(home string) {
	entries, err := os.ReadDir(home)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), tempPrefix) {
			_ = removeTree(filepath.Join(home, e.Name()))
		}
	}
}

// removeTree also removes folders that an archive made read-only. It follows no link.
func removeTree(dir string) error {
	_ = filepath.WalkDir(dir, func(at string, e fs.DirEntry, err error) error {
		if err == nil && e.IsDir() {
			_ = os.Chmod(at, 0o700)
		}
		return nil
	})
	return fileretry.Do(func() error { return os.RemoveAll(dir) }, fileretry.Options{Transient: fileretry.Transient})
}

// entryPath returns the canonical name of an archive entry, or "" for the top folder, with the rule of selfupdate:
// exactly one leading "./" is accepted because tar archives of "." carry it.
func entryPath(raw string) (string, bool) {
	name := strings.TrimSuffix(strings.TrimPrefix(raw, "./"), "/")
	if name == "" || name == "." {
		return "", raw == "./" || raw == "."
	}
	if strings.HasPrefix(name, "/") || strings.Contains(name, `\`) || path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") {
		return "", false
	}
	return name, true
}
