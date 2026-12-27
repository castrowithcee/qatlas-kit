package snippets

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// scriptMark begins a reference to a script, as in {{script:backup/db.sh}}.
const scriptMark = "{{script:"

// ErrNoScript means that no file is known for a script a snippet refers to, so there is no call.
var ErrNoScript = errors.New("no file for script")

// scriptAt returns the path in the {{script:path}} that starts s and the length of the mark, or 0. The path ends at
// the first }} of the line and may be one that no script can have.
func scriptAt(s string) (string, int) {
	rest, ok := strings.CutPrefix(s, scriptMark)
	if !ok {
		return "", 0
	}
	line, _, _ := strings.Cut(rest, "\n")
	at, _, ok := strings.Cut(line, "}}")
	if !ok {
		return "", 0
	}
	return at, len(scriptMark) + len(at) + len("}}")
}

// withoutScripts returns s with nothing left of the paths in its references.
func withoutScripts(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, scriptMark)
		if i < 0 {
			return b.String() + s
		}
		_, n := scriptAt(s[i:])
		if n == 0 {
			b.WriteString(s[:i+len(scriptMark)])
			s = s[i+len(scriptMark):]
			continue
		}
		b.WriteString(s[:i] + scriptMark + "}}")
		s = s[i+n:]
	}
}

// asArgument returns the path of a script so that no program takes it for an option or looks it up elsewhere: a path
// that is not absolute begins with ./
func asArgument(path string) string {
	if path == "" || strings.ContainsRune(`/\.`, rune(path[0])) || len(path) > 1 && path[1] == ':' {
		return path
	}
	return "./" + path
}

// partsOf splits the text of s, also where a placeholder stands in a place that is refused, which is err then.
func (s Snippet) partsOf() (parts []part, err error) {
	if s.KindOf() == KindText {
		return textParts(s.Command), nil
	}
	ps, err := isPS(s.Shell)
	if err != nil {
		return nil, err
	}
	r := readCommand(s.Command, ps)
	return r.parts, r.err
}

// Needs is what a snippet needs before it gives a call.
type Needs struct {
	// Names are the values to ask for: each {{name}} once, in order of first use.
	Names []string
	// List reports whether the snippet holds {}.
	List bool
	// Scripts are the paths of the scripts it refers to, each once, in order of first use.
	Scripts []string
}

// Needs names what s needs, by its kind and its shell. It is Placeholders for a snippet that may refer to scripts, and
// a placeholder or reference in a place that is refused is the same error.
func (s Snippet) Needs() (Needs, error) {
	parts, err := s.partsOf()
	if err != nil {
		return Needs{}, err
	}
	return needs(parts), nil
}

func needs(parts []part) Needs {
	var out Needs
	var items []part
	items, out.List = asked(parts)
	for _, p := range items {
		if p.kind == 's' {
			out.Scripts = append(out.Scripts, p.text)
		} else {
			out.Names = append(out.Names, p.text)
		}
	}
	return out
}

// pointed returns text, which has the parts, with every reference to the script from pointing to the script to.
func pointed(text string, parts []part, from, to string) string {
	var b strings.Builder
	done := 0
	for _, p := range parts {
		if p.kind == 's' && p.text == from {
			b.WriteString(text[done:p.at] + scriptMark + to + "}}")
			done = p.at + len(scriptMark) + len(from) + len("}}")
		}
	}
	return b.String() + text[done:]
}

// WithScript returns s with every reference to the script from pointing to the script to instead, also in a place where
// a reference is refused, and in the texts of the translations.
func (s Snippet) WithScript(from, to string) (Snippet, error) {
	if err := CheckScriptPath(to); err != nil {
		return Snippet{}, err
	}
	parts, _ := s.partsOf()
	next := s
	next.Command = pointed(s.Command, parts, from, to)
	next.Translations = maps.Clone(s.Translations)
	for lang, t := range next.Translations {
		t.Text = pointed(t.Text, textParts(t.Text), from, to)
		next.Translations[lang] = t
	}
	// Where quotes stand in the wrong place, one in the path may decide what counts as a reference.
	want := needs(parts).Scripts
	for i := range want {
		if want[i] == from {
			want[i] = to
		}
	}
	after, _ := next.partsOf()
	slices.Sort(want)
	if got := needs(after).Scripts; !slices.Equal(slices.Sorted(slices.Values(got)), slices.Compact(want)) {
		return Snippet{}, fmt.Errorf("the reference to script %q cannot be changed to %q without changing others", from, to)
	}
	return next, nil
}

// MissingScripts returns the paths of the scripts that sn refers to and c does not hold, each once. Such a snippet
// gives no call. WithScript points it to another one.
func (c Contents) MissingScripts(sn Snippet) []string {
	parts, _ := sn.partsOf()
	return slices.DeleteFunc(needs(parts).Scripts, func(at string) bool { return c.script(at) >= 0 })
}

// ScriptFiles returns the file of each script that sn refers to, for Values.Scripts. place says where the file of a
// script lies on another computer; nil means the file in the source. A script that c does not hold is an ErrNoScript,
// and so is one for which place returns an empty text.
func (c Contents) ScriptFiles(sn Snippet, place func(StoredScript) string) (map[string]string, error) {
	need, err := sn.Needs()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, at := range need.Scripts {
		i, file := c.script(at), ""
		if i >= 0 {
			file = c.Scripts[i].File
			if place != nil {
				file = place(c.Scripts[i])
			}
		}
		if file == "" {
			return nil, fmt.Errorf("%w: %q", ErrNoScript, at)
		}
		out[at] = file
	}
	return out, nil
}

func (c Contents) script(at string) int {
	return slices.IndexFunc(c.Scripts, func(sc StoredScript) bool { return sc.Path == at })
}
