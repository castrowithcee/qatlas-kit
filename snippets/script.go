package snippets

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// ScriptInfo is what the metadata of a script say. The fields mean the same as those of a Snippet.
type ScriptInfo struct {
	// Name is the name to show, the file name where the metadata give none.
	Name    string
	Tags    []string
	OS      []string
	Files   string
	Confirm bool
	// Variables describe the values Args asks for, by name.
	Variables map[string]Variable
	Keys      map[string]string
	Replaces  string
	// Args are the arguments of the script with their placeholders, on one line. It belongs to no shell.
	Args string
	// Translations are the metadata in other languages. In chooses from them, and a script has no Text there.
	Translations map[string]Translation
}

// StoredScript is a script of a Source.
type StoredScript struct {
	// Path is the path of the file below the folder of the scripts, with / and the ending. A snippet refers to the
	// script with it, as {{script:path}}.
	Path string
	// File is the file on this computer.
	File string
	// Revision is the content of the script and of its metadata as they were read. It changes with either.
	Revision Revision
	ScriptInfo
	// Err says why the metadata cannot be used. The script then has its file name only and gives no call, as nobody
	// knows whether it asks first.
	Err error
	// first is the line of the script that begins with #!, or empty.
	first string
}

var inScript = schema{
	"name": nil, "tags": nil, "os": nil, "files": nil, "confirm": nil, "keys": anyKey, "variables": inSource["variables"], "replaces": nil,
	"args": nil, "translations": translationSchema,
}

func scriptPath(at string) string { return path.Join(ScriptFolder, at) }

func metaPath(at string) string { return scriptPath(at) + fileEnding }

// isMeta reports whether a file in the folder of the scripts holds metadata by its name.
func isMeta(at string) bool {
	ending := strings.ToLower(path.Ext(at))
	return ending == fileEnding || ending == ".yml"
}

// scriptProblem returns why at cannot name a script on every system and in a snippet, or an empty text.
func scriptProblem(at string) string {
	switch why := idProblem(at); {
	case why != "":
		return why
	case strings.Contains(at+"}", "}}"):
		return "it holds }} or ends with }, so no snippet could refer to it"
	case isMeta(at):
		return "a file with this ending holds the metadata of a script"
	}
	return ""
}

// listScripts returns the paths of the scripts, sorted.
func listScripts(root *os.Root, out *Contents) (scripts []string, files listing) {
	var meta []string
	known := map[string]bool{}
	files = listFolder(root, ScriptFolder, maxScripts, out, func(at string) string {
		if isMeta(at) {
			meta = append(meta, at)
			return ""
		}
		known[at] = true
		why := scriptProblem(at)
		if why == "" {
			scripts = append(scripts, at)
		}
		return why
	})
	for _, at := range meta {
		of, ok := strings.CutSuffix(at, fileEnding)
		switch {
		case !ok:
			out.problem(scriptPath(at), "the metadata of a script must end with %s", fileEnding)
		case !known[of]:
			out.problem(scriptPath(at), "it holds the metadata of the script %q, which is missing", of)
		}
	}
	slices.Sort(scripts)
	return scripts, files
}

func (s *Source) loadScripts(root *os.Root, out *Contents) error {
	scripts, _ := listScripts(root, out)
	used := map[string]string{}
	for _, at := range scripts {
		files, err := s.readScript(root, at)
		if err == nil && files.rev == configfile.RevisionAbsent {
			continue // it is gone meanwhile
		}
		if other, ok := used[foldID(at)]; ok && err == nil {
			err = fmt.Errorf("the name is the same as %q on systems that do not tell capital letters from small ones", other)
		}
		if err != nil {
			out.Problems = append(out.Problems, Problem{Path: scriptPath(at), Err: err})
			continue
		}
		used[foldID(at)] = at
		script := s.script(at, files)
		if script.Err != nil {
			out.Problems = append(out.Problems, Problem{Path: metaPath(at), Err: script.Err})
		}
		out.Scripts = append(out.Scripts, script)
	}
	return nil
}

// scriptFiles are a script and its metadata as they were read.
type scriptFiles struct {
	content, meta []byte
	// contentRev and metaRev are a RevisionAbsent for a missing file.
	contentRev, metaRev Revision
	// metaErr is why the file of the metadata cannot be read.
	metaErr error
	// rev stands for both files, and is a RevisionAbsent where the script is missing.
	rev Revision
}

func (s *Source) readScript(root *os.Root, at string) (f scriptFiles, err error) {
	if f.content, f.contentRev, err = s.revision(root, scriptPath(at)); err != nil {
		return f, err
	}
	f.meta, f.metaRev, f.metaErr = s.revision(root, metaPath(at))
	if f.contentRev == configfile.RevisionAbsent {
		return f, nil
	}
	both := string(f.contentRev) + "\n" + string(f.metaRev)
	if f.metaErr != nil {
		both += "unreadable"
	}
	f.rev, err = s.disk.RevisionOf([]byte(both))
	return f, err
}

// script returns the script at with what f holds.
func (s *Source) script(at string, f scriptFiles) StoredScript {
	out := StoredScript{Path: at, File: s.file(scriptPath(at)), Revision: f.rev, Err: f.metaErr, first: firstLine(f.content)}
	if out.Err == nil {
		out.ScriptInfo, _, out.Err = parseMeta(s.file(metaPath(at)), f.meta)
	}
	if out.Name == "" {
		out.Name = path.Base(at)
	}
	return out
}

// firstLine returns the line that begins with #!, or an empty text. It is cut where it is longer than any system reads.
func firstLine(content []byte) string {
	line, _, _ := bytes.Cut(bytes.TrimPrefix(content, []byte("\ufeff")), []byte("\n"))
	if !bytes.HasPrefix(line, []byte("#!")) {
		return ""
	}
	return string(bytes.TrimSuffix(line[:min(len(line), maxFirstLine+1)], []byte("\r")))
}

// parseMeta reads the metadata of a script. It returns them and the document, whose top node is always a mapping.
func parseMeta(file string, data []byte) (ScriptInfo, *yaml.Node, error) {
	doc, err := document(file, data, 0)
	if err != nil {
		return ScriptInfo{}, nil, err
	}
	var e struct {
		entry `yaml:",inline"`
		Args  string `yaml:"args"`
	}
	if err := doc.Content[0].Decode(&e); err != nil {
		return ScriptInfo{}, nil, formatError(file, err)
	}
	info := ScriptInfo{Name: e.Name, Tags: e.Tags, OS: e.OS, Files: e.Files, Confirm: e.Confirm, Variables: e.Variables,
		Keys: e.Keys, Replaces: e.Replaces, Args: e.Args, Translations: e.Translations}
	key, reason := info.check()
	switch {
	case e.Command != "":
		key, reason = "text", "the text of a script is its file"
	case e.Shell != "":
		key, reason = "shell", "a script names its interpreter in its first line or by its ending"
	case e.Kind != "" && e.Kind != KindCommand:
		key, reason = "kind", `the kind of a script can only be "command"`
	}
	if reason != "" {
		return ScriptInfo{}, nil, checkError(file, doc.Content[0], key, reason)
	}
	return info, doc, nil
}

// snippet returns what i has in common with a Snippet.
func (i ScriptInfo) snippet() Snippet {
	return Snippet{Name: i.Name, Tags: i.Tags, OS: i.OS, Files: i.Files, Confirm: i.Confirm, Variables: i.Variables, Keys: i.Keys, Replaces: i.Replaces,
		Translations: i.Translations}
}

// check returns the key a problem belongs to and its reason, or an empty reason.
func (i ScriptInfo) check() (key, reason string) {
	sn := i.snippet()
	sn.Command = "a script"
	if sn.Name == "" {
		sn.Name = "a script"
	}
	if key, reason = sn.checkInSource(); reason != "" {
		return key, reason
	}
	if hasControl(i.Args) {
		return "args", "args must not contain control characters"
	}
	if _, err := splitArgs(i.Args); err != nil {
		return "args", "args: " + err.Error()
	}
	return "", ""
}

// node returns i as YAML the way the metadata hold it.
func (i ScriptInfo) node() *yaml.Node {
	n := fieldsNode(i.snippet())
	n.putText("args", i.Args)
	return n.Node
}

// encodeMeta is encodeSame for metadata, which must be read as want.
func encodeMeta(file string, doc *yaml.Node, want ScriptInfo) ([]byte, error) {
	data, err := encodeSame(file, doc, 0)
	if err != nil {
		return nil, err
	}
	read, _, err := parseMeta(file, data)
	if err == nil && !equal(read.node(), want.node()) {
		err = errors.New("the metadata would not come back the same")
	}
	if err != nil {
		return nil, fmt.Errorf("%s cannot be written without loss: %w", file, err)
	}
	return data, nil
}

// ReadScript returns the script at byte for byte, unless it or its metadata have another revision than seen, which is
// an ErrChanged.
func (s *Source) ReadScript(at string, seen Revision) ([]byte, error) {
	var out []byte
	err := s.peek(at, func(root *os.Root) error {
		files, err := s.seenScript(root, at, seen)
		if err == nil && files.rev == configfile.RevisionAbsent {
			err = &configfile.ConflictError{Path: s.file(scriptPath(at))}
		}
		out = files.content
		return err
	})
	return out, err
}

// peek lets work read the source, and refuses at where it cannot name a script. A missing source is an ErrChanged.
func (s *Source) peek(at string, work func(root *os.Root) error) error {
	if err := CheckScriptPath(at); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return &configfile.ConflictError{Path: s.file(scriptPath(at))}
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return work(root)
}

// seenScript reads the script at, or returns an ErrChanged unless it has the revision seen.
func (s *Source) seenScript(root *os.Root, at string, seen Revision) (scriptFiles, error) {
	if err := takeScripts(root).spelled(at); err != nil {
		return scriptFiles{}, err
	}
	files, err := s.readScript(root, at)
	if err == nil && files.rev != seen {
		err = &configfile.ConflictError{Path: s.file(scriptPath(at))}
	}
	if err != nil {
		return scriptFiles{}, err
	}
	return files, nil
}

// scriptStock is what lies in the folder of the scripts, with the paths that are the same on systems that do not tell
// capital letters from small ones.
type scriptStock struct {
	paths map[string][]string
	count int
}

func takeScripts(root *os.Root) scriptStock {
	_, files := listScripts(root, &Contents{})
	out := scriptStock{paths: map[string][]string{}, count: len(files.all)}
	for _, at := range files.all {
		out.paths[foldID(at)] = append(out.paths[foldID(at)], at)
	}
	return out
}

// spelled returns an error if the script at, its metadata or a folder on the way is there in other letters. Windows and
// macOS would take it for the same, and then no reference would name it exactly.
func (k scriptStock) spelled(at string) error {
	ways := []string{at, at + fileEnding}
	for dir := path.Dir(at); dir != "."; dir = path.Dir(dir) {
		ways = append(ways, dir)
	}
	for _, way := range ways {
		if there := k.paths[foldID(way)]; len(there) > 0 && !slices.Contains(there, way) {
			return fmt.Errorf("%w: %q differs only in capital letters from %q", ErrScriptExists, way, there[0])
		}
	}
	return nil
}
