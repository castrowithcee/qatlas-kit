package snippetsync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/snippets"
)

const (
	metaEnding = ".yaml"
	// maxReadable is the largest file of a source that package snippets reads, a script apart.
	maxReadable = 64 << 10
	// maxSecond is the longest name of a second version in bytes, and maxEnding the longest ending it keeps.
	maxSecond = 160
	maxEnding = 32
	// maxCrossed is how many times the search for the common state looks behind merges that crossed.
	maxCrossed = 4
)

// version is what a state has at one place: a file, or a script with its metadata. The zero version is nothing.
type version struct{ main, meta file }

func (v version) none() bool { return v.main.id == "" && v.meta.id == "" }

func same(a, b version) bool {
	return a.main.id == b.main.id && a.main.mode == b.main.mode && a.meta.id == b.meta.id && a.meta.mode == b.meta.mode
}

// side says which of the two states has a version.
type side int

const (
	ours   side = 1
	theirs side = 2
)

// unit is a place in the three states, and what the merged one has there.
type unit struct {
	base, ours, theirs, now version
	from                    side
	split                   bool // both sides changed it, each in its own way
}

// merging brings two states of a source together. It works on names and contents alone. The result does not depend on
// which of the two states is called ours, except for what lies outside of a limited source.
type merging struct {
	limited bool
	// read gives the contents of blobs.
	read     func(ids []string, each func(id string, data []byte)) error
	contents map[string][]byte
	made     map[string]bool // the ones no state has
	seconds  int             // the second versions in the last result

	units map[string]*unit
	taken map[string]bool // the names in use, folded
	// moved are the scripts that have another path now than on a side, both without the folder.
	moved map[side]map[string]string
}

// merge returns the files of the merged state. base is the last common one, or nothing.
func (m *merging) merge(base, mine, other map[string]file) (map[string]file, error) {
	m.collect(base, mine, other)
	m.seconds, m.moved = 0, map[side]map[string]string{ours: {}, theirs: {}}
	places := slices.Sorted(maps.Keys(m.units))
	var wanted []file
	var split []string
	for _, at := range places {
		u := m.units[at]
		b, o, t := u.base, u.ours, u.theirs
		switch {
		case m.limited && !inScope(at):
			u.now, u.from = t, theirs
		case same(o, t):
			u.now, u.from = o, ours|theirs
		case at == snippets.SourceFile:
			wanted = append(wanted, o.main, t.main)
		case same(o, b), o.none() && !same(t, b):
			u.now, u.from = t, theirs
		case same(t, b), t.none():
			u.now, u.from = o, ours
		default:
			u.split = true
			split = append(split, at)
			if isSnippet(at) {
				wanted = append(wanted, b.main, o.main, t.main)
			}
			wanted = append(wanted, b.meta, o.meta, t.meta)
		}
	}
	if err := m.load(wanted, ""); err != nil {
		return nil, err
	}
	if u := m.units[snippets.SourceFile]; u != nil && u.from == 0 {
		u.now = m.sourceFile(u)
	}
	for _, at := range split {
		m.keepBoth(at, m.units[at])
	}
	if err := m.clearFolders(places); err != nil {
		return nil, err
	}
	if err := m.followScripts(); err != nil {
		return nil, err
	}
	out := map[string]file{}
	for at, u := range m.units {
		if f := u.now.main; f.id != "" {
			f.path = at
			out[f.path] = f
		}
		if f := u.now.meta; f.id != "" {
			f.path = at + metaEnding
			out[f.path] = f
		}
	}
	return out, nil
}

// collect sorts the files of the states by their place.
func (m *merging) collect(states ...map[string]file) {
	m.units, m.taken = map[string]*unit{}, map[string]bool{}
	names := map[string]bool{}
	for i, state := range states {
		for at := range state {
			names[at] = true
			for part := at; i > 0 && part != "." && !m.taken[fold(part)]; part = path.Dir(part) {
				m.taken[fold(part)] = true
			}
		}
	}
	for i, state := range states {
		for at, f := range state {
			of, isMeta := strings.CutSuffix(at, metaEnding)
			isMeta = isMeta && isScript(of) && names[of]
			if !isMeta {
				of = at
			}
			u := m.units[of]
			if u == nil {
				u = &unit{}
				m.units[of] = u
			}
			v := []*version{&u.base, &u.ours, &u.theirs}[i]
			if isMeta {
				v.meta = f
			} else {
				v.main = f
			}
		}
	}
	for _, u := range m.units {
		evenModes(&u.base.main, &u.ours.main, &u.theirs.main)
		evenModes(&u.base.meta, &u.ours.meta, &u.theirs.meta)
	}
}

func fold(at string) string { return strings.ToLower(strings.ToUpper(at)) }

func isSnippet(at string) bool {
	return strings.HasPrefix(at, snippets.SnippetFolder+"/") && strings.HasSuffix(at, metaEnding)
}

func isScript(at string) bool {
	ending := strings.ToLower(path.Ext(at))
	return strings.HasPrefix(at, snippets.ScriptFolder+"/") && ending != metaEnding && ending != ".yml"
}

func isRegular(f file) bool { return f.mode == modeFile || f.mode == modeProgram }

// evenModes gives all three the mode the merged file has, so that only the contents are compared after it.
func evenModes(b, o, t *file) {
	if !isRegular(*o) || !isRegular(*t) {
		return
	}
	if o.mode != t.mode {
		mode := modeProgram
		if b.mode == modeProgram { // one side took it away
			mode = modeFile
		}
		o.mode, t.mode = mode, mode
	}
	if isRegular(*b) {
		b.mode = o.mode
	}
}

// load reads the files that package snippets could read. With a text it keeps only the contents that hold it.
func (m *merging) load(files []file, holds string) error {
	var ids []string
	for _, f := range files {
		if _, known := m.contents[f.id]; !known && isRegular(f) && f.size <= maxReadable {
			ids = append(ids, f.id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	return m.read(slices.Compact(ids), func(id string, data []byte) {
		if bytes.Contains(data, []byte(holds)) {
			m.contents[id] = data
		}
	})
}

// edited returns f with another content. One that cannot be read or written stays as it is.
func (m *merging) edited(f file, edit func([]byte) ([]byte, error)) file {
	data, known := m.contents[f.id]
	if !known {
		return f
	}
	next, err := edit(data)
	if err != nil || bytes.Equal(next, data) {
		return f
	}
	f.id, f.size = blobID(next, len(f.id)), int64(len(next))
	m.contents[f.id], m.made[f.id] = next, true
	return f
}

// marked returns v as the second version with the number n, which its name tells.
func (m *merging) marked(at string, v version, n int) version {
	mark := fmt.Sprintf(" (%d)", n)
	if isSnippet(at) {
		v.main = m.edited(v.main, func(data []byte) ([]byte, error) {
			return snippets.EditSnippet(data, func(s *snippets.Snippet) error {
				s.Name, s.Translations = s.Name+mark, markedNames(s.Translations, mark)
				return nil
			})
		})
	}
	v.meta = m.edited(v.meta, func(data []byte) ([]byte, error) {
		return snippets.EditScriptInfo(data, func(s *snippets.ScriptInfo) error {
			if s.Name != "" { // else the name of the file is the one to show
				s.Name += mark
			}
			s.Translations = markedNames(s.Translations, mark)
			return nil
		})
	})
	return v
}

// markedNames returns translations with the mark after each name.
func markedNames(translations map[string]snippets.Translation, mark string) map[string]snippets.Translation {
	out := maps.Clone(translations)
	for lang, t := range out {
		if t.Name != "" {
			t.Name += mark
			out[lang] = t
		}
	}
	return out
}

// damaged reports whether package snippets cannot use v.
func (m *merging) damaged(at string, v version) bool {
	known, err := true, error(nil)
	var data []byte
	switch {
	case v.main.id == "":
		return true
	case isSnippet(at):
		data, known = m.contents[v.main.id]
		_, err = snippets.EditSnippet(data, func(*snippets.Snippet) error { return nil })
	case v.meta.id != "":
		data, known = m.contents[v.meta.id]
		_, err = snippets.EditScriptInfo(data, func(*snippets.ScriptInfo) error { return nil })
	}
	return !known || err != nil
}

// keepBoth settles a place that both sides changed. One version keeps it, and the other one gets a place beside it.
func (m *merging) keepBoth(at string, u *unit) {
	m.seconds++
	// One side may have settled an earlier conflict here and moved the common version away, while the other one went on
	// with it. Then the newer version belongs where the common one went.
	for n := 2; !u.base.none(); n++ {
		to := secondName(at, n, m.limited)
		second := m.units[to]
		if second == nil {
			break
		}
		if !second.base.none() || second.split {
			continue
		}
		was := m.marked(at, u.base, n)
		switch {
		case second.ours.none() && same(second.theirs, was):
			u.now, u.from = u.theirs, theirs
			second.now, second.from = m.marked(at, u.ours, n), ours
			m.move(at, to, ours)
			return
		case second.theirs.none() && same(second.ours, was):
			u.now, u.from = u.ours, ours
			second.now, second.from = m.marked(at, u.theirs, n), theirs
			m.move(at, to, theirs)
			return
		}
	}
	// Any order will do that is the same on every device.
	rank := func(v version) string {
		return fmt.Sprint(m.damaged(at, v), v.main.mode, v.main.id, v.meta.mode, v.meta.id)
	}
	second, from := u.theirs, theirs
	u.now, u.from = u.ours, ours
	if rank(second) < rank(u.now) {
		u.now, u.from, second, from = u.theirs, theirs, u.ours, ours
	}
	m.move(at, m.putBeside(at, second, from), from)
}

// putBeside gives v a free place beside at and returns it. If the same second version is there already, that is it.
func (m *merging) putBeside(at string, v version, from side) string {
	for n := 2; ; n++ {
		to := secondName(at, n, m.limited)
		of, _ := strings.CutSuffix(to, metaEnding)
		there := m.units[to]
		if there != nil && !there.split && !there.now.none() && same(there.now, m.marked(at, v, n)) {
			return to
		}
		// Metadata must not get to a script they do not belong to.
		if m.taken[fold(to)] || m.taken[fold(to+metaEnding)] || m.taken[fold(of)] {
			continue
		}
		m.taken[fold(to)] = true
		m.units[to] = &unit{now: m.marked(at, v, n), from: from}
		return to
	}
}

// secondName is the name of the version number n of the file at. Every system allows it.
func secondName(at string, n int, limited bool) string {
	allowed := func(at string) bool { return nameProblem(at, limited, "windows") == "" && !hasControl(at) }
	folder, name := path.Split(at)
	ending := path.Ext(name)
	stem := strings.TrimSuffix(name, ending)
	if stem == "" || len(ending) > maxEnding {
		stem, ending = name, ""
	}
	number := "-" + strconv.Itoa(n)
	for len(stem)+len(number)+len(ending) > maxSecond {
		_, size := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-size]
	}
	if to := folder + stem + number + ending; allowed(to) {
		return to
	}
	folder = ""
	if top, _, below := strings.Cut(at, "/"); below && inScope(at) {
		folder = top + "/"
	}
	if to := folder + "file" + number + ending; allowed(to) {
		return to
	}
	return folder + "file" + number
}

// move remembers that the script at has the path to for the snippets of a side.
func (m *merging) move(at, to string, from side) {
	if !isScript(at) {
		return
	}
	for _, one := range []side{ours, theirs} {
		if from&one != 0 {
			m.moved[one][strings.TrimPrefix(at, snippets.ScriptFolder+"/")] = strings.TrimPrefix(to, snippets.ScriptFolder+"/")
		}
	}
}

// clearFolders moves each file away that has the name of a folder on the other side.
func (m *merging) clearFolders(places []string) error {
	folders := map[string]bool{}
	for at, u := range m.units {
		if !u.now.none() {
			for dir := path.Dir(at); dir != "." && !folders[dir]; dir = path.Dir(dir) {
				folders[dir] = true
			}
		}
	}
	for _, at := range places {
		u := m.units[at]
		if u.now.none() || !(u.now.main.id != "" && folders[at]) && !(u.now.meta.id != "" && folders[at+metaEnding]) {
			continue
		}
		if at == snippets.SourceFile || m.limited && !inScope(at) {
			return fmt.Errorf("%w: %q is a file on one side and a folder on the other", ErrDiverged, at)
		}
		from := ours | theirs
		if u.split { // the other one has its place already
			from = u.from
		}
		m.move(at, m.putBeside(at, u.now, u.from), from)
		u.now = version{}
	}
	return nil
}

// followScripts lets each snippet refer to the script it was written with. One that both sides have alike stays as it
// is, unless the path is gone for both.
func (m *merging) followScripts() error {
	if len(m.moved[ours])+len(m.moved[theirs]) == 0 {
		return nil
	}
	paths := func(from side) map[string]string {
		if from != ours|theirs {
			return m.moved[from]
		}
		both := map[string]string{}
		for at, to := range m.moved[ours] {
			if m.moved[theirs][at] == to {
				both[at] = to
			}
		}
		return both
	}
	const reference = "{{script:"
	var wanted []file
	for at, u := range m.units {
		if isSnippet(at) && len(paths(u.from)) > 0 {
			wanted = append(wanted, u.now.main)
		}
	}
	if err := m.load(wanted, reference); err != nil {
		return err
	}
	for at, u := range m.units {
		if !isSnippet(at) || !bytes.Contains(m.contents[u.now.main.id], []byte(reference)) {
			continue
		}
		u.now.main = m.edited(u.now.main, func(data []byte) ([]byte, error) {
			return snippets.EditSnippet(data, func(s *snippets.Snippet) error {
				to := paths(u.from)
				for _, at := range slices.Sorted(maps.Keys(to)) {
					if next, err := s.WithScript(at, to[at]); err == nil {
						*s = next
					}
				}
				return nil
			})
		})
	}
	return nil
}

// sourceFile settles the file with the version of the source: the newer version wins, then the side that changed it,
// then one with a name, and then any order that is the same on every device. A file whose version cannot be read counts
// as the newest, so that the merged state is refused like one from the remote.
func (m *merging) sourceFile(u *unit) version {
	type head struct {
		Version int    `yaml:"version"`
		Name    string `yaml:"name"`
	}
	read := func(v version) head {
		h := head{Version: 1}
		if v.none() {
			return h
		}
		data, known := m.contents[v.main.id]
		if err := yaml.Unmarshal(data, &h); err != nil || !known || h.Version < 1 {
			return head{Version: math.MaxInt}
		}
		return h
	}
	o, t := read(u.ours), read(u.theirs)
	switch {
	case o.Version != t.Version:
		if o.Version > t.Version {
			return u.ours
		}
		return u.theirs
	case same(u.ours, u.base):
		return u.theirs
	case same(u.theirs, u.base), u.theirs.none():
		return u.ours
	case u.ours.none():
		return u.theirs
	case (o.Name == "") != (t.Name == ""):
		if o.Name != "" {
			return u.ours
		}
		return u.theirs
	case u.ours.main.mode+u.ours.main.id < u.theirs.main.mode+u.theirs.main.id:
		return u.ours
	}
	return u.theirs
}

// merge makes a commit of the two states at.commit and tip, which has both as its parents, and returns it. It moves no
// branch and touches nothing in the folder. The caller holds the lock of the source.
func (r *repo) merge(ctx context.Context, root *os.Root, at head, tip string) (string, error) {
	m := &merging{limited: r.limited, contents: map[string][]byte{}, made: map[string]bool{},
		read: func(ids []string, each func(string, []byte)) error {
			return r.blobs(ctx, ids, func(i int, content io.Reader) error {
				data, err := io.ReadAll(content)
				each(ids[i], data)
				return err
			})
		}}
	base, err := r.common(ctx, m, at.commit, tip, maxCrossed)
	if err != nil {
		return "", err
	}
	mine, errMine := r.state(ctx, at.commit)
	other, errOther := r.state(ctx, tip)
	if err := errors.Join(errMine, errOther); err != nil {
		return "", err
	}
	merged, err := m.merge(base, mine, other)
	if err != nil {
		return "", err
	}
	tree, err := r.writeTree(ctx, root, m, merged)
	if err != nil {
		return "", err
	}
	message := "Merge the changes of both sides\n"
	if m.seconds > 0 {
		message = fmt.Sprintf("Merge, with both versions of %d files\n", m.seconds)
	}
	return r.commitTree(ctx, tree, message, at.commit, tip)
}

// state is files by their paths.
func (r *repo) state(ctx context.Context, commit string) (map[string]file, error) {
	files, err := r.files(ctx, commit)
	out := make(map[string]file, len(files))
	for _, f := range files {
		out[f.path] = f
	}
	return out, err
}

// common returns the last state that both commits come from, or nothing for two histories without one. After merges that
// crossed there are two, and what a merge of them gives is the state that both sides know.
func (r *repo) common(ctx context.Context, m *merging, a, b string, crossed int) (map[string]file, error) {
	found, err := r.answer(ctx, call{args: []string{"merge-base", "--all", a, b}})
	if err != nil || found == "" {
		return nil, err
	}
	bases := strings.Fields(found)
	first, err := r.state(ctx, bases[0])
	if err != nil {
		return nil, err
	}
	for _, base := range bases[1:] {
		next, err := r.state(ctx, base)
		if err != nil {
			return nil, err
		}
		if len(bases) == 2 && crossed > 0 {
			before, err := r.common(ctx, m, bases[0], bases[1], crossed-1)
			if err != nil {
				return nil, err
			}
			if merged, err := m.merge(before, first, next); !errors.Is(err, ErrDiverged) {
				return merged, err
			}
		}
		// Where they differ nothing counts as common, so both sides stay.
		maps.DeleteFunc(first, func(at string, f file) bool { return next[at].id != f.id || next[at].mode != f.mode })
	}
	return first, nil
}

// writeTree writes the new contents and the tree of files, with an index of its own.
func (r *repo) writeTree(ctx context.Context, root *os.Root, m *merging, files map[string]file) (string, error) {
	defer func() { _ = root.RemoveAll(stage) }()
	if err := errors.Join(root.RemoveAll(stage), root.Mkdir(stage, 0o700)); err != nil {
		return "", err
	}
	var all []file
	var ids []string
	var names strings.Builder
	for _, at := range slices.Sorted(maps.Keys(files)) {
		f := files[at]
		all = append(all, f)
		if !m.made[f.id] {
			continue
		}
		if err := root.WriteFile(staged(len(ids)), m.contents[f.id], 0o600); err != nil {
			return "", err
		}
		names.WriteString(staged(len(ids)) + "\n")
		ids = append(ids, f.id)
	}
	if len(ids) > 0 {
		out, err := r.run(ctx, call{args: []string{"hash-object", "-w", "--no-filters", "--stdin-paths"}, stdin: names.String()})
		if err != nil {
			return "", err
		}
		if !slices.Equal(strings.Fields(string(out)), ids) {
			return "", errors.New("git hash-object: the answer is another one than expected")
		}
	}
	const own = "merged"
	remove := func() error {
		return errors.Join(root.RemoveAll(snippets.WorkFolder+"/"+own), root.RemoveAll(snippets.WorkFolder+"/"+own+".lock"))
	}
	if err := remove(); err != nil {
		return "", err
	}
	defer func() { _ = remove() }()
	env := []string{"GIT_INDEX_FILE=" + r.inWork(own)}
	if err := r.setIndex(ctx, env, nil, all, nil, nil); err != nil {
		return "", err
	}
	return r.answer(ctx, call{env: env, args: []string{"write-tree"}})
}
