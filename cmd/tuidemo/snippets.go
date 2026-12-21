package main

import (
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetpick"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// sampleSnippets are invented stored commands. The picker runs none of them.
func sampleSnippets() []snippets.Snippet {
	return []snippets.Snippet{
		{Name: "show-tail", Command: "tail -n 20 {}", Tags: []string{"logs", "files"}, Files: "*.log"},
		{Name: "count-lines", Command: "wc -l {}", Tags: []string{"files"}},
		{Name: "greet", Command: "echo hello {{who}} from {{place}}", Tags: []string{"demo"}},
		{Name: "water-note", Command: "echo watered {{bed}} >> notes.txt", Tags: []string{"garden"}},
		{Name: "tidy-temp", Command: "rm -- {}", Tags: []string{"cleanup"}, Confirm: true, Files: "*.tmp"},
	}
}

// sampleEntries are the invented names a tool would hand over for {}, such as the selected files.
func sampleEntries() []string { return []string{"harvest.log", "notes.txt", "scratch.tmp"} }

// snippetKeys are the actions of the table the picker reads.
func snippetKeys() snippetpick.Keys {
	return snippetpick.Keys{
		List: tui.ListKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown, First: actFirst, Last: actLast,
			Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack},
		Confirm: actYes, Cancel: actNo,
	}
}

// openSnippets opens the picker as a window over the screen, as a terminal user interface offers it. The line it
// returns is shown and run by nothing.
func (m *model) openSnippets() {
	p, err := snippetpick.New(snippetpick.Spec{Keys: snippetKeys(), Snippets: sampleSnippets(), Entries: sampleEntries()}, m.pageKeys(), m.text)
	m.open(p, err, func(act tui.ActionID) (tea.Cmd, bool) {
		if act != actEnter {
			m.cancelled()
			return nil, true
		}
		res, _ := p.Result()
		m.snippet = res.Line
		m.message = &tui.Message{Kind: tui.MessageResult, Text: m.text.Lookup(textSnippetDone, tui.Escape(res.Snippet.Name))}
		return nil, true
	})
}

// runSnippetShell shows the other way of the picker: under the input line of a shell, with the words as the start
// filter. It prints the line the person took, as a tool would hand it to the shell, and runs nothing.
func runSnippetShell(prefs uiprefs.Prefs, words []string, in io.Reader, out io.Writer, environ []string) error {
	keys, err := tui.NewKeymap(keyTable(), tui.DetectCharsetMode(environ))
	if err != nil {
		return err
	}
	keys = keys.Page(pageOf("pickers", "snippets"))
	text, err := tui.NewTranslator(uiprefs.Language(prefs.Language), catalog(), keys)
	if err != nil {
		return err
	}
	themes, err := tui.NewThemeSet([]tui.Theme{tui.DarkTheme("demo-dark"), tui.LightTheme("demo-light")})
	if err != nil {
		return err
	}
	styles, _ := themes.Resolve(prefs.Theme, tui.DetectColorProfile(out, environ), tui.DetectCharsetMode(environ), nil)
	line, chosen, err := snippetpick.Shell(in, out, environ, snippetpick.ShellSpec{
		Spec:   snippetpick.Spec{Keys: snippetKeys(), Snippets: sampleSnippets(), Entries: sampleEntries(), Filter: strings.Join(words, " ")},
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
