package snippetpick

import (
	"cmp"
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The fields of the filter bar. A value is anyValue or the name of a source or a tag behind valueMark, and for the
// system fitsValue comes first.
const (
	fieldSource tui.FieldID = "source"
	fieldTag    tui.FieldID = "tag"
	fieldSystem tui.FieldID = "system"

	anyValue  tui.ChoiceID = "any"
	fitsValue tui.ChoiceID = "fits"
	valueMark              = ":"
)

// maxReason is the most characters of an error the note above the rows shows.
const maxReason = 120

// offer is an entry that applies to the entries of the tool, with the names it asks for and what {} stands for.
type offer struct {
	entry snippetlist.Entry
	from  *snippetlist.Source
	names []string
	list  []string
	// missing are the scripts the snippet refers to and its source does not hold.
	missing []string
}

// applies returns the entries {} stands for and whether a snippet with the pattern files is offered. The pattern is
// matched against the last element of each entry with path.Match; where it is set, an entry must match, and {} stands
// for the matching ones. An invalid pattern is an error.
func applies(files string, entries []string) (list []string, ok bool, err error) {
	if files == "" {
		return entries, true, nil
	}
	if _, err := path.Match(files, ""); err != nil {
		return nil, false, err
	}
	for _, e := range entries {
		name := e[strings.LastIndexAny(e, `/\`)+1:]
		if hit, _ := path.Match(files, name); hit {
			list = append(list, e)
		}
	}
	return list, len(list) > 0, nil
}

// load reads the list of the application and sets the rows, their sections and the filters.
func (p *Picker) load() error {
	p.offers, p.skipped, p.unfit = map[tui.ItemID]offer{}, 0, 0
	p.loaded, p.err = p.spec.List.Load()
	if p.err != nil {
		p.loaded = &snippetlist.Collection{}
	}
	from := map[string]*snippetlist.Source{}
	for i := range p.loaded.Sources {
		from[p.loaded.Sources[i].Name] = &p.loaded.Sources[i]
	}
	var items []tui.ListItem
	for _, e := range p.loaded.Entries() {
		if e.Shell != "" && e.Shell != cmp.Or(p.spec.Shell, snippets.ShellSh) {
			continue
		}
		o, ok, err := p.offer(e, from[e.Source])
		switch {
		case err != nil:
			p.skipped++
		case !ok:
			p.unfit++
		default:
			id := tui.ItemID(e.Key())
			p.offers[id] = o
			items = append(items, tui.ListItem{ID: id, Group: e.Source, Cells: p.cells(o)})
		}
	}
	groups := p.sections()
	if err := errors.Join(p.list.SetItems(items), p.list.SetGroups(groups), p.setBar(groups)); err != nil {
		return err
	}
	p.show(p.asks())
	return nil
}

func (p *Picker) offer(e snippetlist.Entry, from *snippetlist.Source) (o offer, ok bool, err error) {
	o = offer{entry: e, from: from}
	var need snippets.Needs
	var files string
	if e.Script != nil {
		files = e.Script.Files
		need, err = e.Script.Needs()
	} else {
		files = e.Snippet.Files
		need, err = e.Snippet.Needs()
		o.missing = from.Contents.MissingScripts(e.Snippet.Snippet)
	}
	if err != nil {
		return o, false, err
	}
	o.names = need.Names
	o.list, ok, err = applies(files, p.spec.Entries)
	return o, ok, err
}

// cells are the columns of the row of o.
func (p *Picker) cells(o offer) []string {
	e, kind, text := o.entry, TextKindCommand, ""
	warning := ""
	switch {
	case e.Script != nil:
		kind, text = TextKindScript, strings.TrimSpace(e.Script.Path+" "+e.Script.Args)
		if e.Script.Err != nil {
			warning = p.text.Lookup(TextRowDamaged)
		}
	default:
		if e.Snippet.KindOf() == snippets.KindText {
			kind = TextKindText
		}
		text = preview(e.Snippet.Command)
		if len(o.missing) > 0 {
			warning = p.text.Lookup(TextRowMissing, strings.Join(o.missing, ", "))
		}
	}
	if warning != "" {
		text = warnMark + warning + "  " + text
	}
	return []string{e.Name, p.text.Lookup(kind), text, strings.Join(e.Tags, ", ")}
}

// warnMark begins the text of a row that cannot be used as it is.
const warnMark = "! "

// tone draws the text of a row with a warning in the warning style.
func tone(cell string) tui.TextStyle {
	if strings.HasPrefix(cell, warnMark) {
		return tui.StyleWarn
	}
	return tui.StyleText
}

// preview is the first line of a text and the number of further ones.
func preview(text string) string {
	first, rest, more := strings.Cut(strings.TrimSpace(text), "\n")
	if more {
		return strings.TrimSpace(first) + " +" + strconv.Itoa(strings.Count(rest, "\n")+1)
	}
	return first
}

// nameOf is the name to show for a source. One of others may call itself anything, so its name on this device, which
// the person chose, stands beside it.
func nameOf(s *snippetlist.Source) string {
	if s.Own || s.Title == s.Name {
		return s.Title
	}
	return s.Title + " (" + s.Name + ")"
}

// sections are the sources with a row in the order of the list, the own ones first.
func (p *Picker) sections() []tui.ListGroup {
	used := map[string]bool{}
	for _, o := range p.offers {
		used[o.entry.Source] = true
	}
	var own, others []tui.ListGroup
	for i := range p.loaded.Sources {
		s := &p.loaded.Sources[i]
		g := tui.ListGroup{Key: s.Name, Title: nameOf(s)}
		switch {
		case !used[s.Name]:
		case s.Own:
			own = append(own, g)
		default:
			others = append(others, g)
		}
	}
	p.list.SetGrouped(len(own)+len(others) > 1)
	return append(own, others...)
}

// setBar gives the list the filters that change something: the source where there are several, the tag where one does not
// stand on every entry, and the system where an entry is for others only. What was chosen stays where it still exists.
func (p *Picker) setBar(sources []tui.ListGroup) error {
	tags, hides := map[string]int{}, false
	for _, o := range p.offers {
		for _, tag := range o.entry.Tags {
			tags[tag]++
		}
		hides = hides || p.spec.System != "" && len(o.entry.OS) > 0 && !slices.Contains(o.entry.OS, p.spec.System)
	}
	named := func(names []string, show func(i int) string) []tui.Choice {
		out := []tui.Choice{{ID: anyValue, Label: tui.TextFilterAll}}
		for i, name := range names {
			out = append(out, tui.Choice{ID: tui.ChoiceID(valueMark + name), Text: show(i)})
		}
		return out
	}
	var fields []tui.FilterField
	if len(sources) > 1 {
		var names []string
		for _, s := range sources {
			names = append(names, s.Key)
		}
		fields = append(fields, tui.FilterField{ID: fieldSource, Label: TextFilterSource,
			Options: named(names, func(i int) string { return sources[i].Title })})
	}
	var names []string
	narrows := false
	for tag, n := range tags {
		names, narrows = append(names, tag), narrows || n < len(p.offers)
	}
	if narrows {
		slices.Sort(names)
		fields = append(fields, tui.FilterField{ID: fieldTag, Label: TextFilterTag, Options: named(names, func(i int) string { return names[i] })})
	}
	if hides {
		fields = append(fields, tui.FilterField{ID: fieldSystem, Label: TextFilterSystem,
			Options: []tui.Choice{{ID: fitsValue, Label: systems[p.spec.System]}, {ID: anyValue, Label: tui.TextFilterAll}}})
	}
	if len(fields) == 0 {
		p.bar = nil
		return p.list.SetBar(nil)
	}
	for i, f := range fields {
		was := p.bar.value(f.ID)
		if p.all {
			was = anyValue
		}
		if slices.ContainsFunc(f.Options, func(o tui.Choice) bool { return o.ID == was }) {
			fields[i].Selected = was
		}
	}
	k := p.spec.Keys
	bar, err := tui.NewFilterBar(tui.FilterBarSpec{Fields: fields, FieldLook: p.spec.FieldLook, Keys: tui.FilterBarKeys{
		Left: k.List.Left, Right: k.List.Right, Next: k.Next, Prev: k.Prev, Up: k.List.Up, Down: k.List.Down,
		PageUp: k.List.PageUp, PageDown: k.List.PageDown, Enter: k.List.Enter, Back: k.List.Back}}, p.keys, p.text)
	if err != nil {
		return err
	}
	p.bar = &filterBar{bar}
	return p.list.SetBar(bar)
}

// systems are the systems a target may have, with their names.
var systems = map[string]tui.TextID{snippets.OSLinux: TextSystemLinux, snippets.OSMacOS: TextSystemMacOS, snippets.OSWindows: TextSystemWindows}

type filterBar struct{ *tui.FilterBar }

// value is the value in force of a field, empty without the field or a bar.
func (b *filterBar) value(id tui.FieldID) tui.ChoiceID {
	if b == nil {
		return ""
	}
	return b.Value(id)
}

// chosen is the source or the tag chosen in a field, or empty.
func (b *filterBar) chosen(id tui.FieldID) string {
	name, _ := strings.CutPrefix(string(b.value(id)), valueMark)
	if b.value(id) == anyValue {
		return ""
	}
	return name
}

// asked is what the search line and the filters ask for.
type asked struct{ search, source, tag, system string }

func (p *Picker) asks() asked {
	now := asked{p.list.Query(), p.bar.chosen(fieldSource), p.bar.chosen(fieldTag), p.spec.System}
	if p.bar.value(fieldSystem) == anyValue {
		now.system = ""
	}
	return now
}

// narrow shows what the search and the filters leave, where they changed since the last time.
func (p *Picker) narrow() {
	if now := p.asks(); now != p.asked {
		p.show(now)
	}
}

func (p *Picker) show(now asked) {
	p.asked = now
	p.view = p.loaded.View(snippetlist.Query{Search: now.search, Source: now.source, Tag: now.tag, System: now.system,
		Keep: func(e snippetlist.Entry) bool { _, ok := p.offers[tui.ItemID(e.Key())]; return ok }})
	shown := map[tui.ItemID]bool{}
	for _, e := range slices.Concat(p.view.Own, p.view.Others) {
		shown[tui.ItemID(e.Key())] = true
	}
	p.list.SetMatch(func(id tui.ItemID) bool { return shown[id] })
}

// empty is the sentence of the list without a row: the reason the list cannot be used, or the next step.
func (p *Picker) empty() string {
	var format *snippets.FormatError
	var newer *snippets.NewerError
	switch {
	case errors.As(p.err, &format):
		return p.text.Lookup(TextErrFormat, p.err.Error())
	case errors.As(p.err, &newer):
		return p.text.Lookup(TextErrNewer, p.err.Error())
	case p.err != nil:
		return p.text.Lookup(TextErrRead, p.err.Error())
	case len(p.offers) == 0 && p.unfit > 0:
		return p.text.Lookup(TextEmptyNoFit)
	case p.view.Hidden > 0 && p.view.Rest == 0:
		return p.text.Lookup(TextEmptyFilter)
	case p.spec.Keys.New != "":
		return p.text.Lookup(TextEmptyKey, p.keys.Label(p.spec.Keys.New))
	}
	return p.text.Lookup(TextEmptyBare)
}

// note is the line above the rows: what went wrong, and how many entries are not in the rows.
func (p *Picker) note() (text string, warn bool) {
	if p.err != nil {
		return p.failure, p.failure != ""
	}
	var parts []string
	add := func(id tui.TextID, args ...any) { parts = append(parts, p.text.Lookup(id, args...)) }
	if p.failure != "" {
		parts = append(parts, p.failure)
	}
	var unread, problems []string
	for i := range p.loaded.Sources {
		s := &p.loaded.Sources[i]
		if s.Err != nil {
			unread = append(unread, nameOf(s)+": "+reason(s.Err))
		}
		for _, problem := range s.Contents.Problems {
			problems = append(problems, nameOf(s)+", "+problem.Path+": "+reason(problem.Err))
		}
	}
	if len(unread) > 0 {
		add(TextSourcesUnread, len(unread), unread[0])
	}
	if len(problems) > 0 {
		add(TextFilesDamaged, len(problems), problems[0])
	}
	if p.loaded.Err != nil {
		add(TextUseUnread, reason(p.loaded.Err))
	}
	if p.skipped > 0 {
		add(TextNotOffered, p.skipped)
	}
	warn = len(parts) > 0
	if p.said != "" {
		parts = append(parts, p.said)
	}
	if p.view.Rest > 0 {
		add(TextRest, p.view.Rest)
	}
	if p.view.Hidden > 0 {
		add(TextHidden, p.view.Hidden)
	}
	return strings.Join(parts, " "), warn
}

// reason is an error in a few words, without the path of the file where that is known.
func reason(err error) string {
	text := err.Error()
	if format := (*snippets.FormatError)(nil); errors.As(err, &format) {
		text = format.Reason
	}
	if r := []rune(text); len(r) > maxReason {
		text = string(r[:maxReason]) + "…"
	}
	return text
}
