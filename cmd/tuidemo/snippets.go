package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetlist"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetpick"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// sampleSources are the files of the invented sources by path: an own one and two of others. They hold commands, one
// of several lines, a text, a script and what refers to it, a snippet whose script is gone and one for other systems.
// Several values have a comment, a default and choices, and plan-week has more of them than a shell has rows for. The
// picker runs none of them.
func sampleSources() map[string]string {
	elsewhere := snippets.OSWindows
	if snippets.SystemHere() == elsewhere {
		elsewhere = snippets.OSLinux
	}
	return map[string]string{
		"mine/snippets/show-tail.yaml":   "name: show-tail\ntext: tail -n 20 {}\ntags: [logs, files]\nfiles: \"*.log\"\n",
		"mine/snippets/count-lines.yaml": "name: count-lines\ntext: wc -l {}\ntags: [files]\n",
		"mine/snippets/greet.yaml":       "name: greet\ntext: echo hello {{who}} from {{place}}\ntags: [demo]\nvariables:\n  who:\n    comment: a name, such as Ada\ntranslations:\n  de:\n    name: begrüßen\n    variables:\n      who:\n        comment: ein Name, etwa Ada\n",
		"mine/snippets/water-note.yaml":  "name: water-note\ntext: |\n  echo watered {{bed}} >> notes.txt\n  tail -n 3 notes.txt\ntags: [garden]\nvariables:\n  bed:\n    choices: [herbs, roses]\n",
		"mine/snippets/plan-week.yaml": "name: plan-week\ntext: |\n  # One line for each bed and day.\n  echo {{day}} {{bed}} {{minutes}} min {{tool}} >> plan.txt\n" +
			"  echo {{helper}} {{note}} {{phone}} >> plan.txt\n  sort plan.txt | head -n {{lines}}\ntags: [garden]\nvariables:\n" +
			"  day:\n    comment: the day of the week\n    default: monday\n    choices: [monday, wednesday, friday, every day]\n" +
			"  bed:\n    comment: which bed gets the water\n    choices: [herbs, roses, tomatoes]\n" +
			"  minutes:\n    comment: how long the water runs\n    default: \"5\"\n    choices: [\"5\", \"10\", \"20\"]\n" +
			"  tool:\n    default: hose\n    choices: [hose, watering can]\n" +
			"  helper:\n    comment: who comes along, empty for nobody\n" +
			"  lines:\n    comment: how many lines to show at the end\n    default: \"3\"\n",
		"mine/snippets/tidy-temp.yaml": "name: tidy-temp\ntext: rm -- {}\ntags: [cleanup]\nfiles: \"*.tmp\"\nconfirm: true\n",

		"team/" + snippets.SourceFile:     "version: 1\nname: Garden team\n",
		"team/snippets/water-now.yaml":    "name: water-now\ntext: \"{{script:beds/water.sh}} {{bed}} 5\"\ntags: [garden]\n",
		"team/snippets/handover.yaml":     "name: handover\nkind: text\ntext: |\n  Hello {{who}}, these beds are watered.\n  What is still open stands in notes.txt.\ntags: [garden]\nvariables:\n  who:\n    comment: who takes over\n",
		"team/snippets/old-report.yaml":   "name: old-report\ntext: \"{{script:report.sh}} --all\"\n",
		"team/snippets/copy-notes.yaml":   "name: copy-notes\ntext: clip notes.txt\nos: [" + elsewhere + "]\n",
		"team/scripts/beds/water.sh":      "#!/bin/sh\n# Writes down what to water. $1 is the bed, $2 the minutes.\necho \"water $1 for $2 minutes\"\n",
		"team/scripts/beds/water.sh.yaml": "name: water a bed\nargs: \"{{bed}} {{minutes}}\"\ntags: [garden]\nvariables:\n  bed:\n    comment: the bed to water\n    choices: [herbs, roses]\n  minutes:\n    default: \"5\"\n    choices: [\"5\", \"10\"]\n",

		"weather/" + snippets.SourceFile: "version: 1\nname: Weather\n",
		"weather/snippets/forecast.yaml": "name: forecast\ntext: echo sunny in {{place}}\ntags: [demo]\n",
	}
}

// snippetSources is the temporary folder with the sample sources and their list, and the repositories that stand in
// for servers beside it.
type snippetSources struct {
	// root holds everything, dir the sources and remotes the repositories.
	root, dir, remotes string
	list               *snippetlist.List
	// folder is what the Snippets tab manages. It outlives a panel, as the language makes a new one.
	folder *demoFolder
}

// newSnippetSources writes the sample sources. One entry of others counts as used, so it shows without a search.
func newSnippetSources() (s *snippetSources, err error) {
	s = &snippetSources{}
	// The folder of the own collection stands on the screen, so its name has always the same length.
	s.root = filepath.Join(os.TempDir(), fmt.Sprintf("tuidemo-snippets-%010d", rand.Uint32()))
	if err := os.Mkdir(s.root, 0o700); err != nil {
		return nil, err
	}
	s.dir, s.remotes = filepath.Join(s.root, "sources"), filepath.Join(s.root, "remotes")
	defer func() {
		if err != nil {
			s.remove()
		}
	}()
	if err := isolateGit(s.root); err != nil {
		return nil, err
	}
	folder, err := snippetsync.New(s.dir)
	if err != nil {
		return nil, err
	}
	s.folder = newDemoFolder(folder, s.remotes)
	for _, name := range []string{"mine", "team", "weather"} {
		if err := folder.Add(snippetsync.Entry{Name: name, Own: name == "mine"}); err != nil {
			return nil, err
		}
	}
	if err := writeFiles(s.dir, sampleSources()); err != nil {
		return nil, err
	}
	if s.list, err = snippetlist.New(folder); err != nil {
		return nil, err
	}
	loaded, err := s.list.Load()
	if err != nil {
		return nil, err
	}
	for _, e := range loaded.Entries() {
		if e.Script != nil {
			return s, s.list.Used(e)
		}
	}
	return s, nil
}

func (s *snippetSources) remove() {
	if s != nil {
		_ = os.RemoveAll(s.root) // the folder is the program's own
	}
}

// sampleEntries are the invented names a tool would hand over for {}, such as the selected files.
func sampleEntries() []string { return []string{"harvest.log", "notes.txt", "scratch.tmp"} }

// snippetKeys are the actions of the table the picker reads.
func snippetKeys() snippetpick.Keys {
	return snippetpick.Keys{
		List: tui.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast,
			Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack},
		Next: actZoneNext, Prev: actZonePrev, Confirm: actYes, Cancel: actNo,
		New: actSnipNew, Edit: actSnipEdit, Save: tui.ActionSave, Toggle: actToggle,
	}
}

// openSnippets opens the picker as a window over the screen, as a terminal user interface offers it. The line it
// returns is shown and run by nothing.
func (m *model) openSnippets() {
	if m.sources == nil {
		sources, err := newSnippetSources()
		if err != nil {
			m.fail(err)
			return
		}
		m.sources = sources
	}
	m.sources.list.SetLanguage(string(uiprefs.Language(m.prefs.Language)))
	// Runs asks before a content of others is given, although the demo runs nothing. The sources lie in no repository, so
	// the demo itself says that the one of the team takes changes and the one with the weather does not.
	keys := m.keys.Page(pageSnippets)
	p, err := snippetpick.New(snippetpick.Spec{Keys: snippetKeys(), List: m.sources.list, Runs: true, System: snippets.SystemHere(),
		Entries: sampleEntries(), Writable: func(source string) bool { return source == "team" }, Tool: "tuidemo"}, keys, m.text)
	if err != nil {
		m.fail(err)
		return
	}
	m.windows.Open(p, func(act tui.ActionID) (tea.Cmd, bool) {
		if act != actEnter {
			m.cancelled()
			return nil, true
		}
		res, _ := p.Result()
		m.snippet = res.Line
		m.say(tui.MessageResult, m.text.Lookup(textSnippetDone, tui.Escape(res.Entry.Name)))
		return nil, true
	}).Keys(keys)
}

// runSnippetShell shows the other way of the picker: under the input line of a shell, with the words as the start
// filter. It prints the line the person took, as a tool would hand it to the shell, and runs nothing.
func runSnippetShell(prefs uiprefs.Prefs, look tui.FieldLook, words []string, in io.Reader, out io.Writer, environ []string) error {
	keys, err := tui.NewKeymap(keyTable(), tui.DetectCharsetMode(environ))
	if err != nil {
		return err
	}
	if err := keys.SetLook(look); err != nil {
		return err
	}
	keys = keys.Page(pageSnippets)
	text, err := tui.NewTranslator(uiprefs.Language(prefs.Language), catalog(), keys)
	if err != nil {
		return err
	}
	themes, err := tui.NewThemeSet([]tui.Theme{tui.DarkTheme("demo-dark"), tui.PastelTheme("demo-pastel"), tui.LightTheme("demo-light")})
	if err != nil {
		return err
	}
	styles, _ := themes.Resolve(prefs.Theme, tui.DetectColorProfile(out, environ), tui.DetectCharsetMode(environ), nil)
	sources, err := newSnippetSources()
	if err != nil {
		return err
	}
	defer sources.remove()
	line, chosen, err := snippetpick.Shell(in, out, environ, snippetpick.ShellSpec{
		Spec: snippetpick.Spec{Keys: snippetKeys(), List: sources.list, System: snippets.SystemHere(), Entries: sampleEntries(),
			Filter: strings.Join(words, " ")},
		Styles: styles,
	}, keys, text)
	if err != nil {
		return err
	}
	if !chosen {
		_, err = fmt.Fprintln(out, text.Lookup(tui.TextCancelled))
		return err
	}
	_, err = fmt.Fprintln(out, text.Lookup(textSnippetLine, tui.Escape(line)))
	return err
}
