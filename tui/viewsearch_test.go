package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// The search button shows the text as it was typed, in full and cut to the width; without one it names its action.
func TestSearchButtonKeepsTheTypedText(t *testing.T) {
	text := "one rose\ntwo roses" + strings.Repeat("\nfern", 1000) // so many rows that the position leaves no room
	type view interface {
		View(styles Styles, width, height int) (string, []Target)
		Update(msg tea.KeyPressMsg) bool
	}
	for name, open := range map[string]func() view{
		"log": func() view {
			l := newLog(t, LogViewSpec{}, i18n.English)
			for _, line := range strings.Split(text, "\n") {
				l.Append(LogLine{Text: line})
			}
			return l
		},
		"text": func() view {
			v := newText(t, TextViewSpec{}, i18n.English)
			v.SetText(text, nil)
			return v
		},
		"markdown": func() view { return newMarkdown(t, MarkdownViewSpec{}, i18n.English, text) },
	} {
		for _, look := range []string{"dark", "noneascii"} {
			t.Run(name+"/"+look, func(t *testing.T) {
				v := open()
				status := func(width int) string {
					screen, _ := v.View(looks(t)[look], width, 8)
					rows := strings.Split(ansi.Strip(screen), "\n")
					return rows[len(rows)-1]
				}
				if got := status(170); !strings.Contains(got, " Search ") {
					t.Errorf("without a text: %q", got)
				}
				v.Update(typed('/'))
				for _, r := range "rose" {
					v.Update(typed(r))
				}
				v.Update(keyOf("enter"))
				for _, width := range []int{170, 40} {
					if got := status(width); !strings.Contains(got, " rose match ") {
						t.Errorf("width %d: %q", width, got)
					}
				}
				if got := status(170); !strings.Contains(got, " Next match ") {
					t.Errorf("names of actions: %q", got)
				}
				// The first button of a log is that of its state, so only the other views cut the search.
				want := " ro"
				if name == "log" {
					want = " Pa"
				}
				if got := status(7); !strings.Contains(got, want) {
					t.Errorf("cut: %q", got)
				}
			})
		}
	}
}
