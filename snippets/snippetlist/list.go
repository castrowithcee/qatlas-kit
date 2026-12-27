package snippetlist

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

// ErrUnconfirmable means that the content of an entry is not known for sure, such as where a script is missing, so no
// confirmation can be remembered for it.
var ErrUnconfirmable = errors.New("the content of the entry cannot be confirmed")

// List is the list of one folder of sources. New returns one.
type List struct {
	folder *snippetsync.Folder
	state  *configfile.Store[[]byte]
	now    func() time.Time
	lang   string
}

// New returns the list of folder. It reads and creates nothing.
func New(folder *snippetsync.Folder) (*List, error) {
	if folder == nil {
		return nil, errors.New("the folder of the sources is required")
	}
	state, err := newState(folder)
	if err != nil {
		return nil, err
	}
	return &List{folder: folder, state: state, now: time.Now}, nil
}

// SetLanguage sets the language of the entries that Load returns from now on, a tag such as de-AT. Empty, as after New,
// gives each entry as its file has it, with its translations. It must not run at the same time as another method.
func (l *List) SetLanguage(lang string) { l.lang = lang }

// Language is the one SetLanguage set.
func (l *List) Language() string { return l.lang }

// Entry is a snippet or a script of a source. Exactly one of Snippet and Script is set.
type Entry struct {
	// Source is the name of the source, Own whether it belongs to the person.
	Source string
	Own    bool
	// ID is the ID of the snippet or the path of the script.
	ID string
	// Snippet and Script are in the language of the List. To change one, take it from Source.Contents, as writing a
	// translated one would put it in place of the original and its translations.
	Snippet *snippets.Stored
	Script  *snippets.StoredScript
	// Name, Tags and OS are those of the snippet or script. Shell is the shell of a command, and empty for a text and
	// a script.
	Name  string
	Tags  []string
	OS    []string
	Shell string
	// LastUsed is the last run that Used was told of, or zero.
	LastUsed time.Time
	// Unconfirmed reports that the entry is of others and its content was not confirmed, as it was loaded.
	Unconfirmed bool

	// print is the hash of the content as loaded, and sure whether it covers all that the call depends on.
	print string
	sure  bool
	// original is the name without a translation.
	original string
}

// Source is a source that takes part in a Collection.
type Source struct {
	Name string
	// Title is the name the source gives itself, or Name.
	Title string
	Own   bool
	// Contents is what was read, for the scripts of a call and its Problems. Err says why nothing was read.
	Contents snippets.Contents
	Err      error
}

// Collection is what Load read.
type Collection struct {
	// Sources are the sources that are on, in the order of the list.
	Sources []Source
	// Err says why the file of use and confirmations counts as empty, or is nil.
	Err error
	// entries are in the order of the list and without the replaced ones.
	entries []Entry
}

// Load reads every source that is on, with what is remembered about its entries. An error means that the list of the
// sources cannot be read.
func (l *List) Load() (*Collection, error) {
	listed, err := l.folder.Load()
	if err != nil {
		return nil, err
	}
	state, stateErr := l.read()
	out := &Collection{Err: stateErr}
	for _, e := range listed {
		if e.Disabled {
			continue
		}
		source := l.source(e)
		out.Sources = append(out.Sources, source)
		for _, entry := range entriesOf(source) {
			record := state.Entries[entry.Key()]
			entry.LastUsed = record.Used
			entry.Unconfirmed = !entry.Own && (!entry.sure || record.Confirmed != entry.print)
			out.entries = append(out.entries, entry.in(l.lang))
		}
	}
	out.entries = withoutReplaced(out.entries)
	out.sort()
	return out, nil
}

// Source returns the source called name for reading and changing its files. Load says which sources there are.
func (l *List) Source(name string) (*snippets.Source, error) { return l.folder.Source(name) }

func (l *List) source(e snippetsync.Entry) Source {
	out := Source{Name: e.Name, Title: e.Name, Own: e.Own}
	source, err := l.folder.Source(e.Name)
	if err == nil {
		out.Contents, err = source.Load()
	}
	out.Err = err
	if out.Contents.Name != "" {
		out.Title = out.Contents.Name
	}
	return out
}

func entriesOf(source Source) []Entry {
	var out []Entry
	c := source.Contents
	for i := range c.Snippets {
		s := &c.Snippets[i]
		e := Entry{Source: source.Name, Own: source.Own, ID: s.ID, Snippet: s, Name: s.Name, Tags: s.Tags, OS: s.OS}
		if s.KindOf() == snippets.KindCommand {
			e.Shell = s.ShellOf()
		}
		e.print, e.sure = fingerprint(c, &e)
		out = append(out, e)
	}
	for i := range c.Scripts {
		s := &c.Scripts[i]
		e := Entry{Source: source.Name, Own: source.Own, ID: s.Path, Script: s, Name: s.Name, Tags: s.Tags, OS: s.OS}
		e.print, e.sure = fingerprint(c, &e)
		out = append(out, e)
	}
	return out
}

// in returns e in the language lang.
func (e Entry) in(lang string) Entry {
	e.original = e.Name
	if lang == "" {
		return e
	}
	if e.Script != nil {
		script := *e.Script
		script.ScriptInfo = script.In(lang)
		e.Script, e.Name = &script, script.Name
	} else {
		sn := *e.Snippet
		sn.Snippet = sn.In(lang)
		e.Snippet, e.Name = &sn, sn.Name
	}
	return e
}

// fingerprint is the hash of everything that decides what e runs. It reports false where a part of it is not known.
func fingerprint(c snippets.Contents, e *Entry) (string, bool) {
	sure := true
	parts := []string{e.Source, e.kind(), e.ID}
	if e.Script != nil {
		parts = append(parts, string(e.Script.Revision))
		sure = e.Script.Err == nil
	} else {
		parts = append(parts, string(e.Snippet.Revision))
		need, err := e.Snippet.Needs()
		sure = err == nil
		for _, at := range need.Scripts {
			i := slices.IndexFunc(c.Scripts, func(s snippets.StoredScript) bool { return s.Path == at })
			if i < 0 {
				parts, sure = append(parts, at, ""), false
				continue
			}
			parts = append(parts, at, string(c.Scripts[i].Revision))
			sure = sure && c.Scripts[i].Err == nil
		}
	}
	data, err := json.Marshal(parts)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), sure
}

func (e *Entry) kind() string {
	if e.Script != nil {
		return "script"
	}
	return "snippet"
}

// Key names the entry among those of all sources, also in the file of use. The name of a source holds no /.
func (e *Entry) Key() string { return e.Source + "/" + e.kind() + "/" + e.ID }

func (e *Entry) replaces() string {
	if e.Script != nil {
		return e.Script.Replaces
	}
	return e.Snippet.Replaces
}

// Asks reports whether e says that a person is to be asked every time before it runs.
func (e *Entry) Asks() bool {
	if e.Script != nil {
		return e.Script.Confirm
	}
	return e.Snippet.Confirm
}

// withoutReplaced drops the entries of others that an own entry stands in for.
func withoutReplaced(entries []Entry) []Entry {
	replaced := map[string]bool{}
	for _, e := range entries {
		if source, id, ok := strings.Cut(e.replaces(), "/"); ok && e.Own {
			replaced[strings.ToLower(e.kind()+"/"+source+"/"+id)] = true
		}
	}
	return slices.DeleteFunc(entries, func(e Entry) bool {
		return !e.Own && replaced[strings.ToLower(e.kind()+"/"+e.Source+"/"+e.ID)]
	})
}

// Used remembers that e ran now.
func (l *List) Used(e Entry) error {
	return l.change(e.Key(), func(r *record, now time.Time) { r.Used = now })
}

// Confirm remembers that a person agreed to run e with the content it was loaded with. An entry of an own source needs
// none. It returns ErrUnconfirmable where the content is not known.
func (l *List) Confirm(e Entry) error {
	switch {
	case e.Own:
		return nil
	case !e.sure:
		return fmt.Errorf("%w: %q", ErrUnconfirmable, e.Source+"/"+e.ID)
	}
	return l.change(e.Key(), func(r *record, _ time.Time) { r.Confirmed = e.print })
}

// Check reads the source of e again and reports whether to ask before it runs: the entry says so, or it is of others
// and its content is not confirmed. An entry that is not as it was loaded is a snippets.ErrChanged, and one that cannot
// be read another error. With an error ask is true.
func (l *List) Check(e Entry) (ask bool, err error) {
	listed, err := l.folder.Load()
	if err != nil {
		return true, err
	}
	i := slices.IndexFunc(listed, func(s snippetsync.Entry) bool { return s.Name == e.Source && !s.Disabled })
	if i < 0 {
		return true, fmt.Errorf("%w: the source %q is gone or off", snippets.ErrChanged, e.Source)
	}
	source := l.source(listed[i])
	if source.Err != nil {
		return true, source.Err
	}
	now, err := same(source, e)
	if err != nil {
		return true, err
	}
	state, _ := l.read()
	return now.Asks() || !now.Own && (!now.sure || state.Entries[now.Key()].Confirmed != now.print), nil
}

// same returns e as source holds it now, or a snippets.ErrChanged if it is not what was loaded.
func same(source Source, e Entry) (Entry, error) {
	for _, now := range entriesOf(source) {
		if now.Key() == e.Key() && now.print == e.print {
			return now, nil
		}
	}
	return Entry{}, fmt.Errorf("%w: %q", snippets.ErrChanged, e.Source+"/"+e.ID)
}

// ScriptText is the content of a script.
type ScriptText struct {
	Path    string
	Content []byte
}

// Scripts reads what e runs beside its own text: the script itself, or each script the snippet refers to, for a person
// who is to see all of it before Confirm. A content that is not the one e was loaded with is a snippets.ErrChanged, and
// a script that is missing or cannot be read another error.
func (l *List) Scripts(e Entry) ([]ScriptText, error) {
	source := l.source(snippetsync.Entry{Name: e.Source, Own: e.Own})
	if source.Err != nil {
		return nil, source.Err
	}
	now, err := same(source, e)
	if err != nil {
		return nil, err
	}
	paths := []string{now.ID}
	if now.Snippet != nil {
		need, err := now.Snippet.Needs()
		if err != nil {
			return nil, err
		}
		paths = need.Scripts
	}
	files, err := l.folder.Source(e.Source)
	if err != nil {
		return nil, err
	}
	var out []ScriptText
	for _, at := range paths {
		i := slices.IndexFunc(source.Contents.Scripts, func(s snippets.StoredScript) bool { return s.Path == at })
		if i < 0 {
			return nil, fmt.Errorf("%w: %q", snippets.ErrNoScript, at)
		}
		content, err := files.ReadScript(at, source.Contents.Scripts[i].Revision)
		if err != nil {
			return nil, err
		}
		out = append(out, ScriptText{Path: at, Content: content})
	}
	return out, nil
}
