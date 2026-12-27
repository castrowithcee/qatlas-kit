package snippets

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// CheckScriptPath returns why at cannot be the path of a script, or nil.
func CheckScriptPath(at string) error {
	if why := scriptProblem(at); why != "" {
		return fmt.Errorf("script %q: %s", at, why)
	}
	return nil
}

// AddVersion writes sn as a new file, as Change would leave the file of the snippet id of the source of: with its
// comments, order and unknown keys. That source stays as it is, and nothing is written if the file there has another
// revision than seen, which is an ErrChanged. It is for an own version of a snippet of others, whose Replaces names the
// original.
func (s *Source) AddVersion(of *Source, id string, seen Revision, sn Snippet) (Stored, error) {
	if _, err := entryNode(sn); err != nil {
		return Stored{}, err
	}
	root, err := os.OpenRoot(of.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Stored{}, &configfile.ConflictError{Path: of.file(snippetPath(id))}
	}
	if err != nil {
		return Stored{}, err
	}
	defer func() { _ = root.Close() }()
	data, err := of.current(root, id, seen)
	if err != nil {
		return Stored{}, err
	}
	read, doc, err := parseSnippet(of.file(snippetPath(id)), data)
	if err != nil {
		return Stored{}, err
	}
	return s.add(sn, func(file string) ([]byte, Snippet, error) { return changed(file, doc, read, sn.writtenAs(read)) })
}

// AddScript writes a new script with its metadata, or none of both. A path in use is an ErrScriptExists, also in other
// capital letters.
func (s *Source) AddScript(at string, content []byte, info ScriptInfo) (StoredScript, error) {
	return s.addScript(at, content, info, nil)
}

// AddScriptVersion is AddScript with the comments, order and unknown keys of the metadata of the script from in the
// source of. That source stays as it is, and nothing is written if the script there or its metadata have another
// revision than seen, which is an ErrChanged.
func (s *Source) AddScriptVersion(of *Source, from string, seen Revision, at string, content []byte, info ScriptInfo) (StoredScript, error) {
	var meta []byte
	if err := of.peek(from, func(root *os.Root) error {
		files, err := of.seenScript(root, from, seen)
		if err == nil {
			err = files.metaErr
		}
		meta = files.meta
		return err
	}); err != nil {
		return StoredScript{}, err
	}
	return s.addScript(at, content, info, meta)
}

// addScript is AddScript with info in place of what the metadata meta say.
func (s *Source) addScript(at string, content []byte, info ScriptInfo, meta []byte) (StoredScript, error) {
	if key, reason := info.check(); reason != "" {
		return StoredScript{}, fmt.Errorf("%s: %s", key, reason)
	}
	if len(content) > maxScriptSize {
		return StoredScript{}, fmt.Errorf("script %q would be larger than %d KiB", at, maxScriptSize>>10)
	}
	if err := CheckScriptPath(at); err != nil {
		return StoredScript{}, err
	}
	if info.Name == path.Base(at) {
		info.Name = "" // the file name stays the name, also after the script gets another one
	}
	file := s.file(metaPath(at))
	read, doc, err := parseMeta(file, meta)
	if err != nil {
		return StoredScript{}, err
	}
	if next, err := changedMeta(file, doc, read, info); err != nil {
		return StoredScript{}, err
	} else if next != nil {
		meta = next
	}
	// done says that an earlier call was interrupted after the metadata.
	done := false
	free := func(root *os.Root) error {
		if err := takeScripts(root).spelled(at); err != nil {
			return err
		}
		there, err := s.readScript(root, at)
		if err = errors.Join(err, there.metaErr); err != nil {
			return err
		}
		done = len(meta) > 0 && bytes.Equal(there.meta, meta)
		if there.contentRev != configfile.RevisionAbsent || there.metaRev != configfile.RevisionAbsent && !done {
			return fmt.Errorf("%w: %q", ErrScriptExists, at)
		}
		return nil
	}
	// Look before the source is locked, so that a refusal leaves nothing behind.
	if root, err := os.OpenRoot(s.dir); err == nil {
		err = free(root)
		_ = root.Close()
		if err != nil {
			return StoredScript{}, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return StoredScript{}, err
	}
	var out StoredScript
	err = s.locked(func(root *os.Root) error {
		if err := free(root); err != nil {
			return err
		}
		if err := s.roomForScripts(root, 1+boolInt(len(meta) > 0)+missingFolders(root, ScriptFolder, at)); err != nil {
			return err
		}
		if err := s.writeHead(root); err != nil {
			return err
		}
		// The metadata come first, so that nobody ever finds a script that forgot to ask first.
		metaRev := configfile.RevisionAbsent
		if len(meta) > 0 && !done {
			var err error
			if metaRev, err = s.replace(root, metaPath(at), meta, metaRev); err != nil {
				return err
			}
		}
		if _, err := s.replace(root, scriptPath(at), content, configfile.RevisionAbsent); err != nil {
			if metaRev != configfile.RevisionAbsent {
				err = errors.Join(err, s.removeFile(root, metaPath(at), metaRev))
			}
			return err
		}
		files, err := s.readScript(root, at)
		out = s.script(at, files)
		return err
	})
	if err != nil {
		return StoredScript{}, err
	}
	return out, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// writtenAs returns s with the defaults that are written out in the file that holds read, so they stay there.
func (s Snippet) writtenAs(read Snippet) Snippet {
	if s.KindOf() == KindCommand && read.KindOf() == KindCommand {
		if s.Kind == "" {
			s.Kind = read.Kind
		}
		if s.Shell == "" && read.Shell == ShellSh {
			s.Shell = ShellSh
		}
	}
	return s
}

// add writes a new file with the content encode gives for its path.
func (s *Source) add(sn Snippet, encode func(file string) ([]byte, Snippet, error)) (Stored, error) {
	var out Stored
	err := s.locked(func(root *os.Root) error {
		files := takeStock(root)
		id := newID(sn.Name, files.has)
		data, read, err := encode(s.file(snippetPath(id)))
		if err != nil {
			return err
		}
		out, err = s.create(root, files, id, data, read)
		return err
	})
	if err != nil {
		return Stored{}, err
	}
	return out, nil
}

// Names are the values s asks for while a person still writes it: as Needs gives them, but also where a placeholder
// stands in a place that is refused.
func (s Snippet) Names() []string {
	parts, _ := s.partsOf()
	return needs(parts).Names
}

// Names are the values Args asks for while a person still writes it, also where it cannot be split into arguments yet.
func (i ScriptInfo) Names() []string {
	var parts []part
	for at := 0; at < len(i.Args); {
		name, size := named(i.Args[at:])
		if size == 0 {
			at++
			continue
		}
		parts = append(parts, part{kind: 'n', text: name})
		at += size
	}
	return needs(parts).Names
}
