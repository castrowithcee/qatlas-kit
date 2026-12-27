package configfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fileretry"
)

const (
	fileMode = 0o600
	dirMode  = 0o700
	// tempSuffix ends the name of every temporary file, after its prefix and a random number.
	tempSuffix = ".tmp"
	// staleTempAge is how old a temporary file must be to count as left over by an interrupted write. A write
	// needs it for moments only.
	staleTempAge = time.Hour
)

// ResolvePath chooses a flag path, file environment variable, directory environment variable, or default directory.
// Environment variable names, the default directory, and the file name belong to the caller.
func ResolvePath(flagPath, fileEnv, dirEnv, defaultDir, fileName string) (string, error) {
	if flagPath != "" {
		return flagPath, nil
	}
	if fileEnv != "" {
		if path := os.Getenv(fileEnv); path != "" {
			return path, nil
		}
	}
	if fileName == "" || filepath.Base(fileName) != fileName || fileName == "." || fileName == ".." {
		return "", errors.New("invalid configuration file name")
	}
	if dirEnv != "" {
		if dir := os.Getenv(dirEnv); dir != "" {
			return filepath.Join(dir, fileName), nil
		}
	}
	if defaultDir == "" {
		return "", errors.New("missing default configuration directory")
	}
	return filepath.Join(defaultDir, fileName), nil
}

// HasCurrentSchema reads the file and asks the caller to extract its schema version.
// A missing, unreadable, or malformed file does not count as current.
func HasCurrentSchema(path string, current int, version func([]byte) (int, error)) bool {
	if version == nil {
		return false
	}
	var data []byte
	err := fileretry.Do(func() (err error) {
		data, err = os.ReadFile(path)
		return err
	}, fileretry.Options{Transient: fileretry.Transient})
	if err != nil {
		return false
	}
	got, err := version(data)
	return err == nil && got == current
}

// prepare checks the caller's document before creating any file, then verifies that the
// bytes to be written decode into a valid document.
func prepare[T any](value T, validate func(T) error, encode func(T) ([]byte, error), decode func([]byte) (T, error)) ([]byte, error) {
	if validate == nil || encode == nil || decode == nil {
		return nil, errors.New("missing configuration codec callback")
	}
	if err := validate(value); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}
	data, err := encode(value)
	if err != nil {
		return nil, fmt.Errorf("encode configuration: %w", err)
	}
	decoded, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("encoded configuration cannot be decoded: %w", err)
	}
	if err := validate(decoded); err != nil {
		return nil, fmt.Errorf("encoded configuration is invalid: %w", err)
	}
	return data, nil
}

// replace writes only after prepare and any required pre-replacement steps have succeeded.
// The caller must hold the document lock and verify the expected revision.
func replace(path string, data []byte) error {
	target := path
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			target, err = filepath.EvalSymlinks(path)
			if err != nil {
				return fmt.Errorf("resolve configuration link %s: %w", path, err)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect configuration path %s: %w", path, err)
	}
	return replaceResolved(target, data, nil, nil)
}

// replaceResolved is the final write step after all checks on this exact target. retry repeats the
// rename on a transient failure; nil uses the default classification.
func replaceResolved(target string, data []byte, beforeRename func() error, retry func(func() error) error) error {
	return replaceWithTemp(target, data, "", false, beforeRename, retry)
}

// replaceWithTemp is replaceResolved with a chosen temporary file prefix; "" keeps the default. With
// private, the replacement keeps the private permissions of the temporary file instead of taking the
// target's.
func replaceWithTemp(target string, data []byte, tempPrefix string, private bool, beforeRename func() error, retry func(func() error) error) error {
	if retry == nil {
		retry = func(op func() error) error {
			return fileretry.Do(op, fileretry.Options{Transient: fileretry.Transient})
		}
	}
	dir := filepath.Dir(target)
	if err := MkdirPrivate(dir); err != nil {
		return err
	}
	if tempPrefix == "" {
		tempPrefix = "." + filepath.Base(target) + "-"
	}
	removeStaleTemps(target, tempPrefix)
	tmp, err := os.CreateTemp(dir, tempPrefix+"*"+tempSuffix)
	if err != nil {
		return fmt.Errorf("create temporary configuration: %w", err)
	}
	name := tmp.Name()
	moved := false
	defer func() {
		if !moved {
			_ = os.Remove(name)
		}
	}()
	if err := restrictFile(name); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("restrict temporary configuration: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temporary configuration: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temporary configuration: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary configuration: %w", err)
	}
	if !private {
		if err := preservePermissions(target, name); err != nil {
			return fmt.Errorf("preserve configuration permissions: %w", err)
		}
	}
	if err := retry(func() error {
		if beforeRename != nil {
			if err := beforeRename(); err != nil {
				return err
			}
		}
		return os.Rename(name, target)
	}); err != nil {
		return fmt.Errorf("replace configuration: %w", err)
	}
	moved = true
	return nil
}

// removeStaleTemps removes the temporary files that interrupted writes with tempPrefix left beside target. It
// keeps whatever is not surely one of them and ignores failures, since a leftover never blocks a write.
func removeStaleTemps(target, tempPrefix string) {
	dir := filepath.Dir(target)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == filepath.Base(target) || !isTempName(name, tempPrefix) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || time.Since(info.ModTime()) < staleTempAge {
			continue
		}
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// isTempName reports whether name is one os.CreateTemp makes from tempPrefix and tempSuffix, whose random
// part is a decimal uint32.
func isTempName(name, tempPrefix string) bool {
	rest, ok := strings.CutPrefix(name, tempPrefix)
	if !ok {
		return false
	}
	random, ok := strings.CutSuffix(rest, tempSuffix)
	if !ok {
		return false
	}
	n, err := strconv.ParseUint(random, 10, 32)
	return err == nil && strconv.FormatUint(n, 10) == random
}

// MkdirPrivate creates dir and its missing parents with access for the current user alone. A folder that exists stays
// as it is.
func MkdirPrivate(dir string) error {
	var missing []string
	for path := dir; ; path = filepath.Dir(path) {
		_, err := os.Lstat(path)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect configuration directory %s: %w", path, err)
		}
		missing = append(missing, path)
		if parent := filepath.Dir(path); parent == path {
			return fmt.Errorf("cannot find existing parent for %s", dir)
		}
	}
	return mkdirMissing(missing)
}

// mkdirMissing creates the directories of missing, listed from the innermost to the outermost.
func mkdirMissing(missing []string) error {
	for i := len(missing) - 1; i >= 0; i-- {
		if err := os.Mkdir(missing[i], dirMode); err != nil {
			if errors.Is(err, os.ErrExist) {
				// Another access created it first. Only a real directory is accepted, and it is not ours to restrict.
				if info, statErr := os.Lstat(missing[i]); statErr == nil && info.IsDir() {
					continue
				}
			}
			return fmt.Errorf("create configuration directory %s: %w", missing[i], err)
		}
		if err := restrictDir(missing[i]); err != nil {
			return fmt.Errorf("restrict configuration directory %s: %w", missing[i], err)
		}
	}
	return nil
}
