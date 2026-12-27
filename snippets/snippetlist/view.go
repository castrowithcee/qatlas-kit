package snippetlist

import (
	"cmp"
	"slices"
	"strings"
)

// Query is what a View shows. The zero value is the list without a search and without filters.
type Query struct {
	// Search is the text to find.
	Search string
	// Source, Tag, System and Shell are the filters. An empty one filters nothing. System is one of the OS values of
	// package snippets and empty where the system of the target is not known.
	Source, Tag, System, Shell string
	// Keep, if set, says which entries the application can offer at all, such as by the file name pattern of a snippet.
	// The others are neither listed nor counted.
	Keep func(Entry) bool
}

// View is the list for one Query.
type View struct {
	// Own are the entries of the own sources, Others those of the other sources.
	Own, Others []Entry
	// Rest counts the never used entries of others, which Others leaves out without a search and without a filter for a
	// source or a tag.
	Rest int
	// Hidden counts the entries that the filters leave out.
	Hidden int
}

// Entries returns all entries in the order of the list, the own ones first. A View has some of them in the same order.
func (c *Collection) Entries() []Entry { return slices.Clone(c.entries) }

// View returns the entries of q in their order.
func (c *Collection) View(q Query) View {
	var out View
	search := strings.ToLower(strings.TrimSpace(q.Search))
	calm := search == "" && q.Source == "" && q.Tag == ""
	for _, e := range c.entries {
		switch {
		case q.Keep != nil && !q.Keep(e), search != "" && !e.has(search):
		case !e.passes(q):
			out.Hidden++
		case e.Own:
			out.Own = append(out.Own, e)
		case calm && e.LastUsed.IsZero():
			out.Rest++
		default:
			out.Others = append(out.Others, e)
		}
	}
	return out
}

// sort puts the entries in the order of the list.
func (c *Collection) sort() {
	order := map[string]int{}
	for i, s := range c.Sources {
		order[s.Name] = i
	}
	byUse := func(a, b Entry) int { return b.LastUsed.Compare(a.LastUsed) }
	byName := func(a, b Entry) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Key(), b.Key()))
	}
	slices.SortFunc(c.entries, func(a, b Entry) int {
		switch {
		case a.Own != b.Own:
			if a.Own {
				return -1
			}
			return 1
		case a.Own:
			return cmp.Or(byUse(a, b), byName(a, b))
		}
		return cmp.Or(byUse(a, b), cmp.Compare(order[a.Source], order[b.Source]), byName(a, b))
	})
}

// has reports whether the lower case text search is in the name, the text or a tag of e.
func (e *Entry) has(search string) bool {
	texts := append([]string{e.Name, e.original}, e.Tags...)
	if e.Script != nil {
		texts = append(texts, e.Script.Path, e.Script.Args)
	} else {
		texts = append(texts, e.Snippet.Command)
	}
	return slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(strings.ToLower(t), search) })
}

func (e *Entry) passes(q Query) bool {
	return (q.Source == "" || e.Source == q.Source) &&
		(q.Tag == "" || slices.Contains(e.Tags, q.Tag)) &&
		(q.System == "" || len(e.OS) == 0 || slices.Contains(e.OS, q.System)) &&
		(q.Shell == "" || e.Shell == "" || e.Shell == q.Shell)
}

// Tags returns the tags of all entries, sorted, as values for Query.Tag.
func (c *Collection) Tags() []string { return c.values(func(e Entry) []string { return e.Tags }) }

// Systems returns the systems that entries name, sorted, as values for Query.System.
func (c *Collection) Systems() []string { return c.values(func(e Entry) []string { return e.OS }) }

// Shells returns the shells of the commands, sorted, as values for Query.Shell. The values for Query.Source are the
// names in Sources.
func (c *Collection) Shells() []string {
	return c.values(func(e Entry) []string { return []string{e.Shell} })
}

func (c *Collection) values(of func(Entry) []string) []string {
	var out []string
	for _, e := range c.entries {
		out = append(out, of(e)...)
	}
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), func(s string) bool { return s == "" })
}
