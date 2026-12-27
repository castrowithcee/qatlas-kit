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

// Entry is a snippet or a script of a source. Exactly one of Snippet and Script is set.
type Entry struct {
	// Source is the name of the source, Own whether it belongs to the person.
	Source string
	Own    bool
	// ID is the ID of the snippet or the path of the script.
	ID      string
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
	// entries are without the replaced ones.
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
			record := state.Entries[entry.key()]
			entry.LastUsed = record.Used
			entry.Unconfirmed = !entry.Own && (!entry.sure || record.Confirmed != entry.print)
			out.entries = append(out.entries, entry)
		}
	}
	out.entries = withoutReplaced(out.entries)
	return out, nil
}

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

// key names the entry in the file of use. The name of a source holds no /.
func (e *Entry) key() string { return e.Source + "/" + e.kind() + "/" + e.ID }

func (e *Entry) replaces() string {
	if e.Script != nil {
		return e.Script.Replaces
	}
	return e.Snippet.Replaces
}

func (e *Entry) asks() bool {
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
	return l.change(e.key(), func(r *record, now time.Time) { r.Used = now })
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
	return l.change(e.key(), func(r *record, _ time.Time) { r.Confirmed = e.print })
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
	for _, now := range entriesOf(source) {
		if now.key() != e.key() {
			continue
		}
		if now.print != e.print {
			break
		}
		state, _ := l.read()
		return now.asks() || !now.Own && (!now.sure || state.Entries[now.key()].Confirmed != now.print), nil
	}
	return true, fmt.Errorf("%w: %q", snippets.ErrChanged, e.Source+"/"+e.ID)
}
