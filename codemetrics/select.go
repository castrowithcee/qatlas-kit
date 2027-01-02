package codemetrics

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/git"
)

// selection finds the files of a project. Every file it takes is reached through folders that are no links.
type selection struct {
	Project
	files                fsys.FS
	ctx                  context.Context
	skipNames, skipPaths map[string]bool
	// listed holds the folders read so far by their path below the root, nil for one that could not be read.
	listed map[string]map[string]fsys.Info
	found  []candidate
	result Result
}

func validName(rel string) bool { return utf8.ValidString(rel) }

// skips reports whether the folder at rel is one Project.Skip leaves out.
func (s *selection) skips(rel string) bool { return s.skipPaths[rel] || s.skipNames[path.Base(rel)] }

// list reads the folder at rel. A folder that cannot be read is noted once; the error ends the run.
func (s *selection) list(rel string) (map[string]fsys.Info, error) {
	if entries, ok := s.listed[rel]; ok {
		return entries, nil
	}
	entries, err := fsys.Entries(s.ctx, s.files, path.Join(s.Root, rel))
	switch {
	case err == nil:
	case rel == "" || s.ctx.Err() != nil || errors.Is(err, fsys.ErrDisconnected):
		return nil, err
	case !errors.Is(err, fsys.ErrNotExist):
		s.result.Skipped = append(s.result.Skipped, Skipped{Path: strings.ToValidUTF8(rel, "\uFFFD"), Folder: true,
			Reason: Unreadable, Error: strings.ToValidUTF8(err.Error(), "\uFFFD")})
	}
	s.listed[rel] = entries
	return entries, nil
}

// walk takes every file below the folder at rel.
func (s *selection) walk(rel string) error {
	entries, err := s.list(rel)
	if err != nil {
		return err
	}
	delete(s.listed, rel)
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		info, at := entries[name], path.Join(rel, name)
		switch {
		case name == ".git":
		case isDir(info):
			if !s.skips(at) {
				err = s.walk(at)
			}
		case info.Mode.IsRegular():
			err = s.add(at, info)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// resolve takes the regular files among names, which come from git and are not trusted.
func (s *selection) resolve(names []string) error {
	for _, name := range names {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		if err := s.lookup(name); err != nil {
			return err
		}
	}
	return nil
}

// lookup goes down to name one part at a time. A part that is no folder, such as a link, ends the way.
func (s *selection) lookup(name string) error {
	parts := strings.Split(name, "/")
	dir := ""
	for i, part := range parts {
		// Windows would read more than one part into a name with a backslash or a colon.
		if part == "" || part == "." || part == ".." || s.files.Can(fsys.WindowsNames) && strings.ContainsAny(part, `\:`) {
			return nil
		}
		entries, err := s.list(dir)
		if err != nil || entries == nil {
			return err
		}
		at := path.Join(dir, part)
		info, ok := entries[part]
		if !ok {
			// Where case or the form of a character does not count, git may write a name other than the folder does.
			info, err = s.files.Lstat(s.ctx, path.Join(s.Root, at))
			if errors.Is(err, fsys.ErrDisconnected) {
				return err
			}
			if err != nil {
				return nil
			}
		}
		switch {
		case i == len(parts)-1:
			if info.Mode&fs.ModeType == 0 {
				return s.add(at, info)
			}
		case !isDir(info) || s.skips(at):
			return nil
		}
		dir = at
	}
	return nil
}

// maxGitOutput bounds what is kept of one answer of git; a variable for the tests only.
var maxGitOutput = 64 << 20

var errCut = errors.New("git says too much")

// limited keeps what is written to it up to maxGitOutput.
type limited struct{ bytes.Buffer }

func (l *limited) Write(p []byte) (int, error) {
	room := maxGitOutput - l.Len()
	l.Buffer.Write(p[:min(len(p), room)])
	if len(p) > room {
		return room, errCut
	}
	return len(p), nil
}

// git starts a git that only reads in the root and returns its output, cut where the error is errCut.
func (s *selection) git(args ...string) (out []byte, said string, code int, err error) {
	for again := false; ; again = true {
		var stdout limited
		var stderr bytes.Buffer
		c := git.ReadCall(s.Host, s.Root, args...)
		c.Stdout, c.Stderr, c.LowPriority = &stdout, &stderr, s.LowPriority
		code, err = s.Host.Run(s.ctx, c)
		if !errors.Is(err, git.ErrHeld) || again || s.ctx.Err() != nil {
			return stdout.Bytes(), strings.Join(strings.Fields(stderr.String()), " "), code, err
		}
	}
}

func refusal(said string, code int) error {
	return &git.Error{Text: fmt.Sprintf("git ended with code %d: %s", code, said)}
}

// gitFiles are the files git knows below the root, tracked or new and not ignored. ok is false where the root is
// in no working tree or the host cannot run git.
func (s *selection) gitFiles() (names []string, ok bool, err error) {
	out, said, code, err := s.git("rev-parse", "--is-inside-work-tree")
	switch {
	case errors.Is(err, git.ErrMissing) || errors.Is(err, fsys.ErrUnsupported):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case code != 0 && strings.Contains(said, "not a git repository"):
		return nil, false, nil
	case code != 0:
		return nil, false, refusal(said, code)
	case strings.TrimSpace(string(out)) != "true":
		return nil, false, nil
	}
	out, said, code, err = s.git("ls-files", "-z", "--cached", "--others", "--exclude-standard")
	switch {
	case errors.Is(err, errCut):
		return nil, false, ErrTooLarge
	case err != nil:
		return nil, false, err
	case code != 0:
		return nil, false, refusal(said, code)
	}
	seen := map[string]bool{}
	for name := range strings.SplitSeq(string(out), "\x00") {
		// A file with a conflict comes more than once.
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	return names, true, nil
}
