package codelimits

import (
	"path"
	"slices"
	"strings"
)

// Settings is what one level of the file, all projects or one project, sets. Whatever is absent is not set.
type Settings struct {
	Limits   map[Rule]Limit
	Switches map[Switch]bool
	// Skip is nil where not set. For all projects it replaces DefaultSkip, for a project it adds to that list.
	Skip []string
}

// Target is a file, or a function of one. Path is relative to the project with "/". Function names need not be
// unique in a file: a name stands for all functions of that name, whose largest value counts.
type Target struct {
	Path, Function string
}

// Exception lifts the limit of one rule for one file or function, to a number or Off. Reason says why.
type Exception struct {
	Target
	Rule   Rule
	Limit  Limit
	Reason string
}

// Frozen is the value a file or function had for a rule when the list was frozen or last lowered. It is the
// limit of exactly this target and rule.
type Frozen struct {
	Target
	Rule  Rule
	Value int
}

// Project is what the file holds for one project.
type Project struct {
	Settings
	Exceptions []Exception
	Frozen     []Frozen
}

// Config is the content of the file: the settings for all projects and what each project sets. The key of
// Projects is the folder of a project as ProjectRoot returns it.
type Config struct {
	Settings
	Projects map[string]Project
}

// Origin says where a limit in force comes from.
type Origin string

// The origins, the strongest first.
const (
	OriginException Origin = "exception"
	OriginFrozen    Origin = "frozen"
	OriginProject   Origin = "project"
	OriginGlobal    Origin = "global"
	OriginDefault   Origin = "default"
)

type targetRule struct {
	Target
	rule Rule
}

// Limits is what is in force for one project.
type Limits struct {
	global     Settings
	project    Project
	exceptions map[targetRule]Limit
	frozen     map[targetRule]int
}

// For returns what is in force for the project with the folder root. With an empty root, or one the file does
// not name, that is the settings for all projects and the defaults.
func (c Config) For(root string) Limits {
	l := Limits{global: c.Settings, project: c.Projects[root], exceptions: map[targetRule]Limit{}, frozen: map[targetRule]int{}}
	for _, e := range l.project.Exceptions {
		l.exceptions[targetRule{e.Target, e.Rule}] = e.Limit
	}
	for _, f := range l.project.Frozen {
		l.frozen[targetRule{f.Target, f.Rule}] = f.Value
	}
	return l
}

// Limit is the limit of the rule for the project, without exceptions and frozen entries, and where it comes
// from.
func (l Limits) Limit(r Rule) (Limit, Origin) {
	if v, ok := l.project.Limits[r]; ok {
		return v, OriginProject
	}
	if v, ok := l.global.Limits[r]; ok {
		return v, OriginGlobal
	}
	return r.Default(), OriginDefault
}

// TargetLimit is the limit of the rule for one file or function: exception, frozen entry, project, all
// projects, default.
func (l Limits) TargetLimit(t Target, r Rule) (Limit, Origin) {
	key := targetRule{t, r}
	if v, ok := l.exceptions[key]; ok {
		return v, OriginException
	}
	if v, ok := l.frozen[key]; ok {
		return Limit(v), OriginFrozen
	}
	return l.Limit(r)
}

// unfrozen is l without the frozen list.
func (l Limits) unfrozen() Limits {
	l.frozen = nil
	return l
}

// On reports whether the switch is on for the project.
func (l Limits) On(s Switch) bool {
	if v, ok := l.project.Switches[s]; ok {
		return v
	}
	if v, ok := l.global.Switches[s]; ok {
		return v
	}
	return switchDefaults[s]
}

// Skip is the folders to leave out of the project, as codemetrics.Project.Skip takes them: a name means every
// folder of that name, a path with slashes the one folder at that path below the root.
func (l Limits) Skip() []string {
	all := l.global.Skip
	if all == nil {
		all = DefaultSkip()
	}
	var out []string
	for _, entry := range slices.Concat(all, l.project.Skip) {
		if entry = strings.TrimSuffix(entry, "/"); !slices.Contains(out, entry) {
			out = append(out, entry)
		}
	}
	return out
}

// skipped reports whether the file at rel lies in a folder that is left out.
func (l Limits) skipped(rel string) bool {
	folders := strings.Split(rel, "/")
	folders = folders[:len(folders)-1]
	return slices.ContainsFunc(l.Skip(), func(entry string) bool {
		if strings.Contains(entry, "/") {
			return strings.HasPrefix(rel, path.Clean(entry)+"/")
		}
		return slices.Contains(folders, entry)
	})
}
