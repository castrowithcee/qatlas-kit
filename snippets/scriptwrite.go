package snippets

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

var (
	// ErrScriptExists means that another script, folder or file already has the path.
	ErrScriptExists = errors.New("the path of the script is in use")
	// ErrUnfinished means that a part of what several files make up is written. The same call again finishes it.
	ErrUnfinished = errors.New("only a part is written")
)

// ChangeScript gives the script at the metadata info. The script itself stays as it is, and so do comments, order and
// unknown keys of its metadata, whose file is made where it is missing. Nothing is written if the script or its
// metadata have another revision than seen, which is an ErrChanged, or if info is what the metadata say already.
func (s *Source) ChangeScript(at string, seen Revision, info ScriptInfo) (StoredScript, error) {
	if key, reason := info.check(); reason != "" {
		return StoredScript{}, fmt.Errorf("%s: %s", key, reason)
	}
	return s.changeScript(at, seen, func(root *os.Root, files scriptFiles) error {
		file := s.file(metaPath(at))
		read, doc, err := parseMeta(file, files.meta)
		if err != nil {
			return err
		}
		if read.Name == "" && info.Name == path.Base(at) {
			info.Name = "" // the file name stays the name, also after the script gets another one
		}
		data, err := changedMeta(file, doc, read, info)
		if err != nil || data == nil {
			return err
		}
		if files.metaRev == configfile.RevisionAbsent {
			if err := s.roomForScripts(root, 1); err != nil {
				return err
			}
		}
		_, err = s.replace(root, metaPath(at), data, files.metaRev)
		return err
	})
}

// changedMeta returns the content of a file whose document holds read, with info in its place, or nil if that is the same.
func changedMeta(file string, doc *yaml.Node, read, info ScriptInfo) ([]byte, error) {
	old, next := read.node(), info.node()
	if equal(old, next) {
		return nil, nil
	}
	merge(doc.Content[0], old, next, inScript)
	return encodeMeta(file, doc, info)
}

// EditScriptInfo is EditSnippet for the metadata of a script. Name is empty where the metadata give none.
func EditScriptInfo(data []byte, change func(*ScriptInfo) error) ([]byte, error) {
	const file = "the metadata"
	read, doc, err := parseMeta(file, data)
	if err != nil {
		return nil, err
	}
	info := read
	if err := change(&info); err != nil {
		return nil, err
	}
	if key, reason := info.check(); reason != "" {
		return nil, fmt.Errorf("%s: %s", key, reason)
	}
	next, err := changedMeta(file, doc, read, info)
	if next == nil && err == nil {
		return data, nil
	}
	return next, err
}

// WriteScript gives the script at the content, byte for byte, and leaves its metadata. An empty revision as seen makes a
// new script. If the script or its metadata have another revision than seen, or there is one already, nothing is written
// and that is an ErrChanged.
func (s *Source) WriteScript(at string, seen Revision, content []byte) (StoredScript, error) {
	if len(content) > maxScriptSize {
		return StoredScript{}, fmt.Errorf("script %q would be larger than %d KiB", at, maxScriptSize>>10)
	}
	return s.changeScript(at, seen, func(root *os.Root, files scriptFiles) error {
		isNew := files.contentRev == configfile.RevisionAbsent
		if !isNew && bytes.Equal(files.content, content) {
			return nil
		}
		if isNew {
			if err := s.roomForScripts(root, 1+missingFolders(root, ScriptFolder, at)); err != nil {
				return err
			}
			if err := s.writeHead(root); err != nil {
				return err
			}
		}
		_, err := s.replaceLike(root, scriptPath(at), scriptPath(at), content, files.contentRev)
		return err
	})
}

// changeScript runs work while the source is locked and the script at has the revision seen, and returns what it is then.
func (s *Source) changeScript(at string, seen Revision, work func(root *os.Root, files scriptFiles) error) (StoredScript, error) {
	// Look before the source is locked, so that a refusal leaves nothing behind.
	err := s.peek(at, func(root *os.Root) error { _, err := s.seenScript(root, at, seen); return err })
	if errors.Is(err, ErrChanged) && seen == configfile.RevisionAbsent {
		if _, statErr := os.Stat(s.dir); errors.Is(statErr, fs.ErrNotExist) {
			err = nil // the first script of a new source
		}
	}
	if err != nil {
		return StoredScript{}, err
	}
	var out StoredScript
	err = s.locked(func(root *os.Root) error {
		files, err := s.seenScript(root, at, seen)
		if err == nil {
			err = files.metaErr
		}
		if err == nil {
			err = work(root, files)
		}
		if err == nil {
			files, err = s.readScript(root, at)
		}
		out = s.script(at, files)
		return err
	})
	if err != nil {
		return StoredScript{}, err
	}
	return out, nil
}

// roomForScripts returns an error if added files and folders would be more than the source may hold.
func (s *Source) roomForScripts(root *os.Root, added int) error {
	if n := takeScripts(root).count; n+added > maxScripts {
		return fmt.Errorf("the source %s holds %d files and folders of scripts, and %d is the most", s.dir, n, maxScripts)
	}
	return nil
}

// RemoveScript deletes the script at and its metadata, unless one of them has another revision than seen, which is an
// ErrChanged. Snippets that refer to it stay as they are, see Contents.MissingScripts.
func (s *Source) RemoveScript(at string, seen Revision) error {
	check := func(root *os.Root) (scriptFiles, error) {
		files, err := s.seenScript(root, at, seen)
		if err == nil {
			err = files.metaErr
		}
		if err == nil && files.rev == configfile.RevisionAbsent {
			err = &configfile.ConflictError{Path: s.file(scriptPath(at))}
		}
		return files, err
	}
	if err := s.peek(at, func(root *os.Root) error { _, err := check(root); return err }); err != nil {
		return err
	}
	return s.locked(func(root *os.Root) error {
		files, err := check(root)
		if err != nil {
			return err
		}
		// The metadata go last, so an interruption leaves no script that forgot to ask first.
		err = s.removeFile(root, scriptPath(at), files.contentRev)
		if err == nil && files.metaRev != configfile.RevisionAbsent {
			err = s.removeFile(root, metaPath(at), files.metaRev)
		}
		return err
	})
}

// RenameScript gives the script from the path to, which may lie in another folder of the source, with its metadata, and
// changes every reference to it in the snippets of the source, also in those that Load reports as a Problem for their
// ID. Comments, order and unknown keys of the snippets stay.
//
// If the script or its metadata have another revision than seen, that is an ErrChanged, and a path in use is an
// ErrScriptExists. If a snippet file that may refer to the script cannot be read or changed, nothing is renamed and
// the error names it.
//
// The new files are written first and the old ones deleted last, so an interruption leaves a script behind every
// reference. That is an ErrUnfinished, and the same call again finishes it.
func (s *Source) RenameScript(from string, seen Revision, to string) (StoredScript, error) {
	if err := CheckScriptPath(to); err != nil {
		return StoredScript{}, err
	}
	plan := func(root *os.Root) error { _, err := s.renameSteps(root, from, seen, to); return err }
	if err := s.peek(from, plan); err != nil {
		return StoredScript{}, err
	}
	var out StoredScript
	err := s.locked(func(root *os.Root) error {
		steps, err := s.renameSteps(root, from, seen, to)
		if err != nil {
			return err
		}
		for i, step := range steps {
			if err := step(); err != nil && i > 0 {
				return fmt.Errorf("script %q is not fully renamed to %q, the same call again finishes it: %w: %w", from, to, ErrUnfinished, err)
			} else if err != nil {
				return err
			}
		}
		files, err := s.readScript(root, to)
		out = s.script(to, files)
		return err
	})
	if err != nil {
		return StoredScript{}, err
	}
	return out, nil
}

// renameSteps returns the writes of RenameScript in their order. After each of them every reference names a script,
// and a script is never without its metadata.
func (s *Source) renameSteps(root *os.Root, from string, seen Revision, to string) ([]func() error, error) {
	stock := takeScripts(root)
	if err := errors.Join(stock.spelled(from), stock.spelled(to)); err != nil {
		return nil, err
	}
	old, err := s.readScript(root, from)
	if err != nil {
		return nil, err
	}
	next, err := s.readScript(root, to)
	if err := errors.Join(err, old.metaErr, next.metaErr); err != nil {
		return nil, err
	}
	// What an interrupted call wrote is the same as what it was to move.
	fits := func(there, moved Revision) bool { return there == configfile.RevisionAbsent || there == moved }
	switch {
	case seen == configfile.RevisionAbsent:
		return nil, &configfile.ConflictError{Path: s.file(scriptPath(from))}
	case old.rev == seen:
		if !fits(next.contentRev, old.contentRev) || !fits(next.metaRev, old.metaRev) {
			return nil, fmt.Errorf("%w: %q", ErrScriptExists, to)
		}
	case next.rev == seen && old.contentRev == configfile.RevisionAbsent && fits(old.metaRev, next.metaRev):
		// Only the end is missing.
	default:
		return nil, &configfile.ConflictError{Path: s.file(scriptPath(from))}
	}
	if from == to {
		return nil, nil
	}

	var steps []func() error
	added := 0
	write := func(toAt, fromAt string, data []byte) {
		added++
		steps = append(steps, func() error {
			_, err := s.replaceLike(root, toAt, fromAt, data, configfile.RevisionAbsent)
			return err
		})
	}
	if old.contentRev != configfile.RevisionAbsent {
		if next.metaRev != old.metaRev {
			write(metaPath(to), metaPath(from), old.meta)
		}
		if next.contentRev != old.contentRev {
			write(scriptPath(to), scriptPath(from), old.content)
		}
	}
	if added > 0 {
		if err := s.roomForScripts(root, added+missingFolders(root, ScriptFolder, to)); err != nil {
			return nil, err
		}
	}
	changes, err := s.pointAll(root, from, to)
	if err != nil {
		return nil, err
	}
	steps = append(steps, changes...)
	remove := func(at string, rev Revision) {
		if rev != configfile.RevisionAbsent {
			steps = append(steps, func() error { return s.removeFile(root, at, rev) })
		}
	}
	remove(scriptPath(from), old.contentRev)
	remove(metaPath(from), old.metaRev)
	return steps, nil
}

// pointAll returns the writes that change every reference to the script from into one to the script to. It writes
// nothing itself and fails where a snippet might keep an old reference.
func (s *Source) pointAll(root *os.Root, from, to string) ([]func() error, error) {
	ids, files := listIDs(root, &Contents{})
	if files.unread != nil {
		return nil, fmt.Errorf("not every snippet can be read, so one may refer to the script: %w", files.unread)
	}
	var steps []func() error
	for _, id := range ids {
		at := snippetPath(id)
		data, rev, err := s.revision(root, at)
		if err != nil {
			return nil, fmt.Errorf("the snippet may refer to the script: %w", err)
		}
		read, doc, err := parseSnippet(s.file(at), data)
		if err != nil && bytes.Contains(data, []byte(scriptMark)) {
			return nil, fmt.Errorf("the snippet may refer to the script: %w", err)
		}
		if err != nil || rev == configfile.RevisionAbsent {
			continue
		}
		next, err := read.WithScript(from, to)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.file(at), err)
		}
		if next.Command == read.Command {
			continue
		}
		if data, _, err = changed(s.file(at), doc, read, next); err != nil {
			return nil, err
		}
		steps = append(steps, func() error { _, err := s.replace(root, at, data, rev); return err })
	}
	return steps, nil
}
