package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// BenchmarkFrame draws a frame with a sidebar, a status bar and more actions than one row of the action bar holds.
func BenchmarkFrame(b *testing.B) {
	set, err := NewThemeSet([]Theme{DarkTheme("bench")})
	if err != nil {
		b.Fatal(err)
	}
	styles, _ := set.Resolve("bench", ProfileTrueColor, CharsetUnicode, nil)
	keys, err := NewKeymap(sampleActions(), styles.Charset())
	if err != nil {
		b.Fatal(err)
	}
	text, err := NewTranslator(i18n.English, frameCatalogs(), keys)
	if err != nil {
		b.Fatal(err)
	}
	spec := statusBarSpec(110, 40)
	spec.Nav, spec.Sidebar = NavSidebar, &Sidebar{}
	for _, h := range []Hint{{Action: "new", Label: "ex.new"}, {Action: "delete", Label: "ex.yes"}, {Action: "reload", Label: "ex.setup"},
		{Action: "remove", Label: "ex.remove"}, {Action: "command", Label: "ex.advanced"}, {Action: "lock", Label: "ex.no"},
		{Action: "back", Label: "ex.back"}, {Action: "update", Label: "ex.general"}} {
		spec.Footer = append(spec.Footer, h)
	}
	f := NewFrame(keys, text)
	b.Run("render", func(b *testing.B) {
		for b.Loop() {
			f.Render(styles, spec)
		}
	})
	b.Run("workspace", func(b *testing.B) {
		for b.Loop() {
			f.Workspace(styles, spec)
		}
	})
}
