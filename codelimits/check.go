package codelimits

import (
	"math"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/codemetrics"
)

// Excess is one rule a file or function is over: its value is larger than the limit.
type Excess struct {
	Rule   Rule
	Value  int
	Limit  Limit
	Origin Origin
}

// Entry is a file, or a function of one, that is over at least one limit.
type Entry struct {
	Target
	// Lines are those of the file or of the function, Chars those of the file, Complexity that of the function.
	Lines, Chars, Complexity int
	Over                     []Excess
}

// Report is the outcome of a check of a whole project.
type Report struct {
	// Entries are ordered by path, the file before its functions.
	Entries []Entry
	// Stale are the exceptions whose file or function no longer exists.
	Stale []Exception
}

type value struct {
	entry  int // where the entries hold the target
	target Target
	rule   Rule
	n      int
}

// values is every value of a file that a rule looks at, and the entries they belong to: the file and one per
// function name.
func values(f codemetrics.File) (entries []Entry, all []value) {
	entries = []Entry{{Target: Target{Path: f.Path}, Lines: f.Lines, Chars: f.Chars}}
	lines, chars := fileRules(f)
	file := entries[0].Target
	all = []value{{0, file, lines, f.Lines}, {0, file, chars, f.Chars}}
	if r, ok := f.Ratio(); ok {
		all = append(all, value{0, file, CommentRatio, int(math.Round(r * 100))})
	}
	if len(f.Blocks) > 0 {
		all = append(all, value{0, file, CommentBlock, f.Blocks[0].Lines()})
	}
	at := map[string]int{}
	for _, fn := range f.Funcs {
		// Broken source can give a function without a name, which no exception could name.
		if fn.Name == "" {
			continue
		}
		i, ok := at[fn.Name]
		if !ok {
			i = len(entries)
			at[fn.Name] = i
			entries = append(entries, Entry{Target: Target{f.Path, fn.Name}})
		}
		entries[i].Lines = max(entries[i].Lines, fn.Lines())
		entries[i].Complexity = max(entries[i].Complexity, fn.Complexity)
	}
	for i, e := range entries[1:] {
		all = append(all, value{i + 1, e.Target, FuncLines, e.Lines}, value{i + 1, e.Target, FuncComplexity, e.Complexity})
	}
	return entries, all
}

// Evaluate returns what of one file is over its limits; nothing for a file in a folder that is left out.
func (l Limits) Evaluate(f codemetrics.File) []Entry {
	if l.skipped(f.Path) {
		return nil
	}
	entries, all := values(f)
	for _, v := range all {
		lim, origin := l.TargetLimit(v.target, v.rule)
		if lim == Off || v.n <= int(lim) {
			continue
		}
		entries[v.entry].Over = append(entries[v.entry].Over, Excess{v.rule, v.n, lim, origin})
	}
	return slices.DeleteFunc(entries, func(e Entry) bool { return len(e.Over) == 0 })
}

// Check evaluates the measurement of the whole project and names the exceptions that match nothing any more.
func (l Limits) Check(r codemetrics.Result) Report {
	var out Report
	for _, f := range r.Files {
		out.Entries = append(out.Entries, l.Evaluate(f.File)...)
	}
	known, unsure := measured(r)
	for _, e := range l.project.Exceptions {
		if _, ok := known[targetRule{e.Target, e.Rule}]; !ok && !unsure(e.Target) && !l.skipped(e.Path) {
			out.Stale = append(out.Stale, e)
		}
	}
	return out
}

// measured returns every value of r by target and rule, and reports for a target without one whether it may
// exist all the same. A rule without a value for a file that is there, such as a comment rule, counts as known.
func measured(r codemetrics.Result) (map[targetRule]int, func(Target) bool) {
	known := map[targetRule]int{}
	files := map[string]bool{}
	blind := map[string]bool{}
	var folders []string
	for _, f := range r.Files {
		files[f.Path] = true
		if f.FuncErr != "" {
			blind[f.Path] = true
		}
		_, all := values(f.File)
		for _, v := range all {
			known[targetRule{v.target, v.rule}] = v.n
		}
	}
	for _, s := range r.Skipped {
		switch {
		case s.Folder:
			folders = append(folders, s.Path)
		case s.Reason == codemetrics.Unreadable:
			blind[s.Path] = true
		default:
			files[s.Path] = true
		}
	}
	for path := range files {
		for _, rule := range Rules() {
			key := targetRule{Target{Path: path}, rule}
			if _, ok := known[key]; !ok && !rule.PerFunction() {
				known[key] = 0
			}
		}
	}
	return known, func(t Target) bool {
		return blind[t.Path] || slices.ContainsFunc(folders, func(dir string) bool { return strings.HasPrefix(t.Path, dir+"/") })
	}
}

// freeze returns an entry for every excess of the project.
func (l Limits) freeze(r codemetrics.Result) []Frozen {
	var out []Frozen
	for _, e := range l.Check(r).Entries {
		for _, o := range e.Over {
			out = append(out, Frozen{e.Target, o.Rule, o.Value})
		}
	}
	return out
}

// Lowered counts what Lower changed.
type Lowered struct {
	Lowered, Removed int
}

// lower returns for each frozen entry the entry it becomes, nil where it is dropped. It never raises a value.
func (l Limits) lower(r codemetrics.Result) ([]*Frozen, Lowered) {
	known, unsure := measured(r)
	base := l.unfrozen()
	var out Lowered
	kept := make([]*Frozen, len(l.project.Frozen))
	for i, f := range l.project.Frozen {
		v, ok := known[targetRule{f.Target, f.Rule}]
		lim, _ := base.TargetLimit(f.Target, f.Rule)
		switch {
		case !ok && unsure(f.Target):
			kept[i] = &f
		case !ok || lim == Off || v <= int(lim) || l.skipped(f.Path):
			out.Removed++
		case v < f.Value:
			f.Value = v
			kept[i] = &f
			out.Lowered++
		default:
			kept[i] = &f
		}
	}
	return kept, out
}
