package tui

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// iconForms are the ways icons can show, with the text of the icon "mark" where one shows as text.
var iconForms = []struct {
	name   string
	choice IconChoice
	pics   bool
	glyph  string
}{
	{"picture", IconChoice{}, true, "  "},
	{"nerd font", IconChoice{Form: IconNerdFont, NoPictures: true}, false, "\uf015"},
	{"symbol", IconChoice{NoPictures: true}, false, "\u2302"},
	{"none", IconChoice{Form: IconNone}, false, ""},
}

// markedKeys is a table of the sample menu in the flat look whose action "new" has an icon and "remove" has none.
func markedKeys(t *testing.T, st Styles, look FieldLook) *Keymap {
	t.Helper()
	actions := sampleActions()
	for i := range actions {
		if actions[i].ID == "new" || actions[i].ID == "save" {
			actions[i].IconName = "mark"
		}
	}
	k, err := NewKeymap(append(actions, overviewWays()...), st.Charset())
	if err != nil {
		t.Fatal(err)
	}
	if err := k.SetLook(look); err != nil {
		t.Fatal(err)
	}
	return k
}

func markIcons(t *testing.T, choice IconChoice, pics bool) *Icons {
	t.Helper()
	set := newIcons(t, IconsSpec{Own: []Icon{{Name: "mark", Symbol: "\u2302", NerdFont: "\uf015",
		Picture: Picture{Mono: squarePNG(t, 8, color.NRGBA{A: 0x80})}}}, Environ: []string{}})
	if pics {
		drawnBy(set, tea.ImageProtocolKitty)
	}
	choose(t, set, choice)
	return set
}

func TestActionIconsInTheBarAndTheContextMenu(t *testing.T) {
	const width, height = 60, 14
	for name, base := range looks(t) {
		for _, form := range iconForms {
			t.Run(name+" "+form.name, func(t *testing.T) {
				set := markIcons(t, form.choice, form.pics)
				st := base.WithIcons(set)
				glyph := form.glyph
				if st.Charset() != CharsetUnicode {
					glyph = ""
				}
				keys := markedKeys(t, st, FieldsFlat)
				text := newTranslator(t, "en", frameCatalogs(), keys)
				f := styledFrame{NewFrame(keys, text), st}
				spec := barSpec(width)
				view, targets := f.Render(spec)
				view, images := set.Place(st, view, width, spec.Height)
				y := f.Workspace(spec).Y - 1
				row := ansi.Strip(strings.Split(view, "\n")[y])
				save := " save "
				if glyph != "" {
					save = " " + glyph + " save "
				}
				if ansi.StringWidth(row) != width || !strings.Contains(row, save) || !strings.Contains(row, " Remove ") ||
					strings.Contains(row, "   Remove") {
					t.Fatalf("bar %q", row)
				}
				for _, target := range targets {
					if target.Rect.Y == y && target.Action == "save" {
						got := ansi.Cut(row, target.Rect.X, target.Rect.X+target.Rect.Width)
						if got != save {
							t.Errorf("the target of save covers %q, want %q", got, save)
						}
					}
				}
				if want := form.pics && glyph != ""; want != (len(images) > 0) {
					t.Errorf("%d pictures in the bar", len(images))
				}

				hints := []Hint{{Action: "new", Label: "ex.new"}, {Action: "remove", Label: "ex.remove", GroupStart: true}}
				menu, err := NewContextMenu(ContextMenuSpec{X: 2, Y: 1, Keys: menuKeys(), Actions: hints,
					Acts: func(ActionID) bool { return true }}, keys, text)
				if err != nil {
					t.Fatal(err)
				}
				view, targets, ok := menu.Overlay(st, sampleScreen(width, height), width, height, Rect{Width: width, Height: height})
				if !ok {
					t.Fatal("no menu")
				}
				view, _ = set.Place(st, view, width, height)
				var names []int
				var line int
				for i, row := range plainRows(view) {
					if ansi.StringWidth(row) != width {
						t.Errorf("row %d is %d cells wide: %q", i, ansi.StringWidth(row), row)
					}
					for _, label := range []string{"New", "Remove"} {
						if at := strings.Index(row, label); at >= 0 {
							names = append(names, lipgloss.Width(row[:at]))
							if key := keys.Label(ActionID(strings.ToLower(label))); strings.Index(row, key+" ") < at {
								t.Errorf("the key %q of %q does not stand right of it: %q", key, label, row)
							}
						}
					}
					if len(names) == 1 && strings.Contains(row, strings.Repeat(st.Glyph(GlyphRule), 4)) {
						line = i
					}
				}
				if len(names) != 2 || names[0] != names[1] || line == 0 {
					t.Errorf("names at %v, line in row %d:\n%s", names, line, ansi.Strip(view))
				}
				rows := slices.DeleteFunc(slices.Clone(targets), func(t Target) bool { return t.Item == "" })
				if len(rows) != 2 || rows[0].Rect.Y+2 != rows[1].Rect.Y {
					t.Errorf("row targets %v", rows)
				}
			})
		}
	}
}

func TestWithoutTheFlatLookIconsAndGroupsChangeNothing(t *testing.T) {
	st := looks(t)["dark"].WithIcons(markIcons(t, IconChoice{NoPictures: true}, false))
	draw := func(icon, parted bool) string {
		keys := markedKeys(t, st, FieldsFramed)
		if !icon {
			var err error
			if keys, err = NewKeymap(append(sampleActions(), overviewWays()...), st.Charset()); err != nil {
				t.Fatal(err)
			}
		}
		text := newTranslator(t, "en", frameCatalogs(), keys)
		bar, _ := styledFrame{NewFrame(keys, text), st}.Render(barSpec(60))
		menu, err := NewContextMenu(ContextMenuSpec{Keys: menuKeys(), Acts: func(ActionID) bool { return true },
			Actions: []Hint{{Action: "new", Label: "ex.new"}, {Action: "remove", Label: "ex.remove", GroupStart: parted}}}, keys, text)
		if err != nil {
			t.Fatal(err)
		}
		view, _, _ := menu.Overlay(st, sampleScreen(60, 14), 60, 14, Rect{Width: 60, Height: 14})
		return bar + view
	}
	if draw(true, true) != draw(false, false) {
		t.Error("the framed look changed")
	}
}

// A menu that scrolls counts the lines between groups and the mark passes over them.
func TestAContextMenuScrollsOverItsLines(t *testing.T) {
	st := looks(t)["noneascii"]
	keys := markedKeys(t, st, FieldsFlat)
	menu, err := NewContextMenu(ContextMenuSpec{Keys: menuKeys(), Acts: func(ActionID) bool { return true },
		Actions: []Hint{{Action: "save", Label: "ex.save"}, {Action: "new", Label: "ex.new", GroupStart: true},
			{Action: "remove", Label: "ex.remove", GroupStart: true}}}, keys, newTranslator(t, "en", frameCatalogs(), keys))
	if err != nil {
		t.Fatal(err)
	}
	draw := func() { menu.body(st, 20, 3) }
	menu.cursor = 0
	draw()
	menu.scrollTo(1)
	draw()
	if menu.offset != 1 || menu.cursor != 0 {
		t.Errorf("scrolled by one: offset %d, mark %d", menu.offset, menu.cursor)
	}
	menu.scrollTo(2)
	draw()
	if menu.offset != 2 || menu.cursor != 0 {
		t.Errorf("scrolled to the end: offset %d, mark %d", menu.offset, menu.cursor)
	}
	menu.Wheel(-1)
	draw()
	menu.scrollTo(0)
	draw()
	if menu.offset != 0 || menu.cursor != 0 {
		t.Errorf("scrolled back: offset %d, mark %d", menu.offset, menu.cursor)
	}
}

// A bar that runs short drops buttons, and takes the icons off before a name gives way to one.
func TestIconsGiveWayToNames(t *testing.T) {
	st := looks(t)["dark"].WithIcons(markIcons(t, IconChoice{NoPictures: true}, false))
	icon := st.Icon("mark")
	answer := barButton{label: "overwrite the file", class: barAnswer, icon: icon}
	left, _ := st.fitBar([]barButton{answer}, nil, 20, 0)
	if len(left) != 1 || left[0].icon != "" || left[0].label != answer.label {
		t.Errorf("left %+v", left)
	}
	hint := barButton{label: "new", class: barHint, icon: icon}
	left, _ = st.fitBar([]barButton{hint, hint}, nil, 7, 0)
	if len(left) != 1 || left[0].icon != icon {
		t.Errorf("left %+v", left)
	}
}
