package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// lookPart builds the part of one spec with a FieldLook, in the state that shows its input, and returns its key table
// and how it is drawn.
type lookPart func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target))

var lookParts = map[string]lookPart{
	"FormSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		f := allKindsForm(t, own, nil)
		return f.table, func() (string, []Target) { return f.View(st, 60, 60) }
	},
	"FilterBarSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		keys := sampleKeymap(t, CharsetUnicode)
		b, err := NewFilterBar(FilterBarSpec{Fields: sampleFields(), Keys: sampleFilterKeys, FieldLook: own}, keys,
			newTranslator(t, i18n.English, listCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		b.Focus(false)
		b.View(st, 100)
		b.Update(keyOf("enter"))
		return keys, func() (string, []Target) {
			bar, targets := b.View(st, 100)
			panel, more := b.ValueList(st, 60, 20)
			return bar + "\n" + strconv.Itoa(b.Height()) + "\n" + panel, append(targets, more...)
		}
	},
	"ListSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		l, keys := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.FieldLook, s.Search = own, SearchAsTyped })
		return keys, func() (string, []Target) { return l.View(st, 40, 12) }
	},
	"HelpSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		spec := searchSpec(i18n.English)
		spec.FieldLook = own
		keys := f9Keymap(t)
		h, err := NewHelp(spec, keys, newTranslator(t, i18n.English, helpCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		searchFor(t, h, "water")
		return keys, func() (string, []Target) { return h.View(st, 60, 20) }
	},
	"ActionOverviewSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		o := newActionOverview(t, i18n.English, "", func(s *ActionOverviewSpec) { s.FieldLook = own })
		return o.keys, func() (string, []Target) { return o.View(st, 60, 20) }
	},
	"TextViewSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		v := newText(t, TextViewSpec{FieldLook: own}, i18n.English)
		v.searching = true
		return v.keys, func() (string, []Target) { return v.View(st, 60, 8) }
	},
	"LogViewSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		l := newLog(t, LogViewSpec{FieldLook: own}, i18n.English)
		l.Append(numbered(20)...)
		l.searching = true
		// The form of the period is built when the choice opens, so it has to follow a switch while it stands open.
		l.openFilter()
		return l.keys, func() (string, []Target) {
			view, targets := l.View(st, 60, 8)
			modal, more := l.ModalView(st, 60, 12)
			return view + "\n" + modal, append(targets, more...)
		}
	},
	"FileBrowserSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		b := optionLoaded(t, func(s *FileBrowserSpec) { s.FieldLook = own })
		b.Update(press("/"))
		return b.keys, func() (string, []Target) { return b.View(st, 60, 14) }
	},
	"DocTabsKeys": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		keys := docKeymap(t)
		spec := sampleDocTabsKeys()
		spec.FieldLook = own
		d, err := NewDocTabs(spec, keys, newTranslator(t, i18n.English, frameCatalogs(), keys))
		if err != nil {
			t.Fatal(err)
		}
		if err := d.Set(manyDocs(4), "d1"); err != nil {
			t.Fatal(err)
		}
		d.OpenChoice()
		screen := strings.TrimSuffix(strings.Repeat(strings.Repeat(" ", 80)+"\n", 24), "\n")
		return keys, func() (string, []Target) {
			view, targets, ok := d.Overlay(st, screen, 80, 24, Rect{Width: 80, Height: 24})
			if !ok {
				t.Fatal("the choice does not fit")
			}
			return view, targets
		}
	},
	"EditorSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		e := newEditor(t, EditorSpec{FieldLook: own}, "one\ntwo")
		e.openSearch()
		return e.keys, func() (string, []Target) { return e.View(st, 60, 10) }
	},
	"DialogSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		spec := unlockSpec()
		spec.FieldLook = own
		d := newSampleDialog(t, spec, i18n.English)
		return d.keys, func() (string, []Target) { return d.View(st, 50, 12) }
	},
	"ChatSpec": func(t *testing.T, st Styles, own FieldLook) (*Keymap, func() (string, []Target)) {
		c := newChat(t, i18n.English)
		c.spec.FieldLook = own
		c.active, c.at = true, chatAtField
		return c.keys, func() (string, []Target) { return c.View(st, 60, 10) }
	},
}

// A part with a FieldLook in its spec is missing in lookParts above: add it, and draw it with lookOf.
func TestEveryPartWithAFieldLookIsListed(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if s, ok := spec.Type.(*ast.StructType); ok {
				for _, field := range s.Fields.List {
					if id, ok := field.Type.(*ast.Ident); ok && id.Name == "FieldLook" && slices.ContainsFunc(field.Names, (*ast.Ident).IsExported) {
						found = append(found, spec.Name.Name)
					}
				}
			}
			return false
		})
	}
	slices.Sort(found)
	if want := slices.Sorted(maps.Keys(lookParts)); !slices.Equal(found, want) {
		t.Errorf("specs with a FieldLook\n got %v\nlisted %v", found, want)
	}
}

// sameTargets compares what a click meets, without the pointers into the part that drew them.
func sameTargets(a, b []Target) bool {
	return slices.EqualFunc(a, b, func(x, y Target) bool {
		return x.Rect == y.Rect && x.Zone == y.Zone && x.Action == y.Action && x.Item == y.Item
	})
}

// Keymap.SetLook makes every part drawn as with its own FieldsFlat, on a part that is already built, and back.
func TestEveryPartFollowsTheLookOfTheKeyTable(t *testing.T) {
	for name, build := range lookParts {
		for look, st := range looks(t) {
			keys, draw := build(t, st, FieldsFramed)
			framed, framedTargets := draw()
			if err := keys.SetLook(FieldsFlat); err != nil {
				t.Fatal(err)
			}
			flat, flatTargets := draw()
			_, own := build(t, st, FieldsFlat)
			want, wantTargets := own()
			if flat == framed || flat != want || !sameTargets(flatTargets, wantTargets) {
				t.Errorf("%s, %s: the common look is not the flat one\n%s\nwant\n%s", name, look, ansi.Strip(flat), ansi.Strip(want))
			}
			if err := keys.SetLook(FieldsFramed); err != nil {
				t.Fatal(err)
			}
			if back, targets := draw(); back != framed || !sameTargets(targets, framedTargets) {
				t.Errorf("%s, %s: switched back\n%s\nwant\n%s", name, look, ansi.Strip(back), ansi.Strip(framed))
			}
		}
	}
}

func TestTheLookOfTheKeyTable(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	if keys.Look() != FieldsFramed {
		t.Error("a new key table is not framed")
	}
	if err := keys.SetLook(FieldsFlat + 1); err == nil || keys.Look() != FieldsFramed {
		t.Errorf("an unknown look is taken: %v", err)
	}
	if err := keys.Page("x").SetLook(FieldsFlat); err != nil || keys.Look() != FieldsFlat {
		t.Errorf("a page view does not share the look: %v", err)
	}
	f := allKindsForm(t, FieldsFramed, func(s *FormSpec) { s.Compact = true })
	st := looks(t)["mono"]
	compact, _ := f.View(st, 60, 40)
	if err := f.table.SetLook(FieldsFlat); err != nil {
		t.Fatal(err)
	}
	if view, _ := f.View(st, 60, 40); view != compact {
		t.Errorf("a compact form got lines\n%s", ansi.Strip(view))
	}
}

// In the flat look the buttons of the action bar stand side by side without a point, and every click target covers the
// cells of its own button.
func TestFlatActionBarHasNoPoints(t *testing.T) {
	all := looks(t)
	for _, name := range []string{"dark", "asciidark", "noneascii"} {
		for _, width := range []int{45, 80, 100, 200} {
			f := barFrame(t, all[name], i18n.English)
			spec := barSpec(width)
			framed, _ := f.Render(spec)
			if err := f.keys.SetLook(FieldsFlat); err != nil {
				t.Fatal(err)
			}
			out, targets := f.Render(spec)
			at := f.Workspace(spec).Y - 1
			row := plainRows(out)[at]
			if ansi.StringWidth(row) != width || strings.ContainsAny(row, "•|") {
				t.Errorf("%s, %d: %q", name, width, row)
			}
			var buttons []string
			end := 0
			for _, tg := range targets {
				if tg.Rect.Y != at || tg.Action == "" {
					continue
				}
				cells := ansi.Cut(row, tg.Rect.X, tg.Rect.X+tg.Rect.Width)
				label := strings.TrimSpace(cells)
				if tg.Rect.X < end || label == "" || cells != " "+label+" " {
					t.Errorf("%s, %d: target %+v covers %q", name, width, tg, cells)
				}
				end = tg.Rect.X + tg.Rect.Width
				buttons = append(buttons, label)
			}
			if len(buttons) < 3 || strings.Join(strings.Fields(row), " ") != strings.Join(buttons, " ") {
				t.Errorf("%s, %d: buttons %v in %q", name, width, buttons, row)
			}
			if err := f.keys.SetLook(FieldsFramed); err != nil {
				t.Fatal(err)
			}
			if back, _ := f.Render(spec); back != framed {
				t.Errorf("%s, %d: switched back %q", name, width, plainRows(back)[at])
			}
		}
	}
}
