package snippetsync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/internal/winname"
	"github.com/castrowithcee/qatlas-kit/snippets"
)

// The limits of a source that is not the person's own. Package snippets reads no larger file and not more of them.
const (
	maxForeignFile  = 1 << 20
	maxForeignFiles = 7000
	maxForeignPart  = 200
	maxForeignDepth = 10
	// maxTarget is the longest target of a link in bytes.
	maxTarget = 4 << 10
)

// The modes of the files in a tree of Git.
const (
	modeFile    = "100644"
	modeProgram = "100755"
	modeLink    = "120000"
)

// file is a file in a commit.
type file struct {
	mode, id, path string
	size           int64
	target         string // of a link in the person's own source
}

// inScope reports whether the file at belongs to a source that is not the person's own.
func inScope(at string) bool {
	return at == snippets.SourceFile || strings.HasPrefix(at, snippets.SnippetFolder+"/") || strings.HasPrefix(at, snippets.ScriptFolder+"/")
}

// inWorkFolder reports whether at lies in the folder for the work.
func inWorkFolder(at string) bool {
	first, _, _ := strings.Cut(at, "/")
	return strings.EqualFold(first, snippets.WorkFolder)
}

// isLeftover reports whether at is, or lies in, what editors and systems leave behind.
func isLeftover(at string) bool {
	return slices.ContainsFunc(strings.Split(at, "/"), func(part string) bool {
		return slices.ContainsFunc(leftovers, func(pattern string) bool {
			ok, _ := path.Match(pattern, part)
			return ok
		})
	})
}

// isGitFolder reports whether some system takes name for the folder of the repository.
func isGitFolder(name string) bool {
	name = strings.Map(func(r rune) rune { // macOS passes over some characters that nobody sees
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	name, _, _ = strings.Cut(name, ":")
	name = strings.ToLower(strings.TrimRight(name, ". "))
	return name == ".git" || strings.HasPrefix(name, "git~")
}

// isComposing finds the parts of letters that macOS puts together, such as the two dots of an ü.
func isComposing(r rune) bool { return r >= 0x300 && r <= 0x36f || r >= 0x1100 && r <= 0x11ff }

// nameProblem returns why the file at from a repository is not written to the folder, or an empty text.
func nameProblem(at string, limited bool, system string) string {
	parts := strings.Split(at, "/")
	for i, part := range parts {
		why := ""
		if limited || system == "windows" {
			why = winname.Problem(part)
		}
		switch {
		case part == "", part == ".", part == "..":
			return "it is no plain path"
		case why != "":
			return why
		case isGitFolder(part):
			return "it could lead into a repository"
		case strings.ContainsFunc(part, unicode.IsControl):
			return "it holds control characters"
		case system == "darwin" && !utf8.ValidString(part):
			return "it is no text in UTF-8"
		case i == 0 && inWorkFolder(part):
			return "it belongs to the work on this device"
		}
	}
	switch {
	case isLeftover(at):
		return "an editor or a system left it behind"
	case !limited:
		return ""
	case !inScope(at):
		return "it is no part of the snippets and scripts"
	case len(parts) > maxForeignDepth:
		return "it lies too deep"
	case strings.EqualFold(path.Ext(at), ".md"):
		return "it is a text for people, and an agent could take it for its instructions"
	}
	for _, part := range parts {
		switch {
		case part[0] == '.':
			return "it begins with a dot"
		case hasControl(part):
			return "it holds characters that nobody sees"
		case strings.ContainsFunc(part, isComposing):
			return "macOS spells it in another way"
		case len(part) > maxForeignPart:
			return "it is too long"
		}
	}
	return ""
}

// leftOut returns the files of a commit that do not come to the folder, each with the reason. They stay in the
// repository. have are the ones that are there already: of two names that are the same on some system they win.
func leftOut(files []file, have map[string]bool, limited bool, system string) map[string]string {
	out := map[string]string{}
	exact := !limited && system != "windows" && system != "darwin"
	names := map[string]string{} // folded to the name as it is spelled, for a folder with / at the end
	free := func(at string, take bool) bool {
		for end := 1; end <= len(at); end++ {
			if end < len(at) && at[end] != '/' {
				continue
			}
			key, name := strings.ToLower(strings.ToUpper(at[:end])), at[:min(end+1, len(at))]
			if other, taken := names[key]; taken && other != name {
				return false
			}
			if take {
				names[key] = name
			}
		}
		return true
	}
	files = slices.Clone(files)
	slices.SortStableFunc(files, func(a, b file) int {
		rank := func(f file) int {
			if have[f.path] {
				return 0
			}
			return 1
		}
		return cmp.Compare(rank(a), rank(b))
	})
	count := 0
	for _, f := range files {
		why := nameProblem(f.path, limited, system)
		switch {
		case why != "":
		case f.mode == modeLink && (limited || system == "windows"):
			why = "it is a link"
		case f.mode == modeLink && !staysInside(f.path, f.target):
			why = "it is a link that may lead out of the source"
		case f.mode != modeFile && f.mode != modeProgram && f.mode != modeLink:
			why = "it is a repository of its own"
		case limited && f.size > maxForeignFile:
			why = "it is too large"
		case limited && count >= maxForeignFiles:
			why = "there are too many files"
		case !exact && !free(f.path, false):
			why = "another name differs only in capital letters"
		}
		if why != "" {
			out[f.path] = why
			continue
		}
		free(f.path, true)
		count++
	}
	return out
}

// staysInside reports whether a link at with this target leads to a place in the source, whatever other links do.
func staysInside(at, target string) bool {
	if target == "" || strings.HasPrefix(target, "/") || strings.ContainsFunc(target, unicode.IsControl) {
		return false
	}
	parts := strings.Split(target, "/")
	up := 0
	for up < len(parts) && parts[up] == ".." {
		up++
	}
	// Behind another part .. depends on where that one leads.
	return up <= strings.Count(at, "/") && !slices.ContainsFunc(parts[up:], func(part string) bool { return part == ".." || isGitFolder(part) }) &&
		!inWorkFolder(path.Join(path.Dir(at), target))
}

// files returns the files of a commit in the order of Git. No commit has none.
func (r *repo) files(ctx context.Context, commit string) ([]file, error) {
	if commit == "" {
		return nil, nil
	}
	out, err := r.run(ctx, call{args: []string{"ls-tree", "-r", "-z", "-l", "--full-tree", commit}})
	if err != nil {
		return nil, err
	}
	var files []file
	var links []int
	for _, line := range splitNUL(out) {
		head, at, _ := strings.Cut(line, "\t")
		fields := strings.Fields(head)
		if len(fields) != 4 {
			return nil, errors.New("git ls-tree: the answer cannot be read")
		}
		f := file{mode: fields[0], id: fields[2], path: at}
		f.size, _ = strconv.ParseInt(fields[3], 10, 64) // a submodule has none
		if f.mode == modeLink && !r.limited && f.size <= maxTarget {
			links = append(links, len(files))
		}
		files = append(files, f)
	}
	ids := make([]string, len(links))
	for i, at := range links {
		ids[i] = files[at].id
	}
	return files, r.blobs(ctx, ids, func(i int, content io.Reader) error {
		target, err := io.ReadAll(content)
		files[links[i]].target = string(target)
		return err
	})
}

// blobs gives the content of each blob to each, in their order.
func (r *repo) blobs(ctx context.Context, ids []string, each func(i int, content io.Reader) error) error {
	if len(ids) == 0 {
		return nil
	}
	out, in := io.Pipe()
	done := make(chan error, 1)
	go func() {
		_, err := r.run(ctx, call{args: []string{"cat-file", "--batch"}, stdin: strings.Join(ids, "\n") + "\n", out: in})
		_ = in.CloseWithError(err)
		done <- err
	}()
	err := readBatch(out, len(ids), each)
	_ = out.CloseWithError(errors.New("the rest is not read"))
	if failed := <-done; failed != nil && (err == nil || ctx.Err() != nil) {
		err = failed
	}
	return err
}

// indexed is a file in the index.
type indexed struct {
	file
	// absent says that the file is not in the folder on purpose. Git has a mark for it, so a person sees no deletion
	// either.
	absent bool
}

// index returns the files in the index, and whether one is in conflict.
func (r *repo) index(ctx context.Context, env []string) (files map[string]indexed, conflict bool, err error) {
	out, err := r.run(ctx, call{env: env, args: []string{"ls-files", "-s", "-t", "-z"}})
	if err != nil {
		return nil, false, err
	}
	files = map[string]indexed{}
	for _, line := range splitNUL(out) {
		head, at, _ := strings.Cut(line, "\t")
		fields := strings.Fields(head)
		if len(fields) != 4 {
			return nil, false, errors.New("git ls-files: the answer cannot be read")
		}
		conflict = conflict || fields[3] != "0"
		files[at] = indexed{file: file{mode: fields[1], id: fields[2], path: at}, absent: fields[0] == "S"}
	}
	return files, conflict, nil
}

// present returns the paths of the files that are in the folder, as far as the index knows.
func present(index map[string]indexed) map[string]bool {
	have := make(map[string]bool, len(index))
	for at, f := range index {
		if !f.absent {
			have[at] = true
		}
	}
	return have
}

// change is a file of the folder that is not as the last commit has it.
type change struct {
	path string
	gone bool
}

// changes returns what a commit would record. everything also gives what lies in the folder and gets into no commit.
func (r *repo) changes(ctx context.Context, env []string, everything bool) ([]change, error) {
	args := []string{"status", "--porcelain", "-z", "--no-renames", "--untracked-files=all", "--ignore-submodules=all"}
	if r.limited {
		// The .gitignore of a stranger must not keep a change from being recorded.
		args = append(args, "--ignored=traditional")
		if !everything {
			args = append(args, "--", snippets.SourceFile, snippets.SnippetFolder, snippets.ScriptFolder)
		}
	}
	out, err := r.run(ctx, call{env: env, args: args})
	if err != nil {
		return nil, err
	}
	var found []change
	for _, line := range splitNUL(out) {
		if len(line) < 4 {
			return nil, errors.New("git status: the answer cannot be read")
		}
		code, at := line[:2], line[3:]
		if inWorkFolder(at) || isLeftover(at) {
			continue
		}
		if !everything {
			unknown := code == "??" || code == "!!"
			if strings.HasSuffix(at, "/") || // a repository in the folder, which would become a submodule
				r.limited && (!inScope(at) || unknown && nameProblem(at, true, "") != "") {
				continue
			}
		}
		missing := code[1] == 'D'
		if code == "D " {
			// The index lacks it. Where capital letters do not count, Git may not say that it is there all the same.
			_, err := os.Lstat(filepath.Join(r.dir, filepath.FromSlash(at)))
			missing = err != nil
		}
		found = append(found, change{path: at, gone: missing})
	}
	return found, nil
}

// setIndex changes entries of the index: it removes the files in gone, takes the ones in set as they are in a commit,
// and marks the ones in absent as not being in the folder and those in back as being there.
func (r *repo) setIndex(ctx context.Context, env []string, gone, set []file, absent, back []string) error {
	var lines strings.Builder
	for _, f := range gone {
		fmt.Fprintf(&lines, "0 %s\t%s\x00", strings.Repeat("0", len(f.id)), f.path)
	}
	for _, f := range set {
		fmt.Fprintf(&lines, "%s %s 0\t%s\x00", f.mode, f.id, f.path)
	}
	for _, c := range []call{
		{args: []string{"update-index", "-z", "--index-info"}, stdin: lines.String()},
		{args: []string{"update-index", "--skip-worktree", "-z", "--stdin"}, stdin: joinNUL(absent)},
		{args: []string{"update-index", "--no-skip-worktree", "-z", "--stdin"}, stdin: joinNUL(back)},
	} {
		if c.stdin == "" {
			continue
		}
		c.env = env
		if _, err := r.run(ctx, c); err != nil {
			return err
		}
	}
	return nil
}

func joinNUL(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	return strings.Join(paths, "\x00") + "\x00"
}

// dropAttributes makes the attributes in a repository of others count for nothing, also for a person who runs Git there.
func dropAttributes(root *os.Root) error {
	const (
		at   = ".git/info/attributes"
		line = "* -text -ident -filter !eol !working-tree-encoding\n"
	)
	data, err := root.ReadFile(filepath.FromSlash(at))
	if err != nil && !errors.Is(err, os.ErrNotExist) || strings.HasSuffix(string(data), "\n"+line) || string(data) == line {
		return err
	}
	if len(data) > 0 {
		data = append(data, '\n')
	}
	return errors.Join(root.MkdirAll(".git/info", 0o700), root.WriteFile(filepath.FromSlash(at), append(data, line...), 0o600))
}
