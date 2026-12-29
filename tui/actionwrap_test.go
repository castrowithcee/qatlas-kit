package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// manySpec is a page with more actions than one narrow row holds.
func manySpec(width, height int) FrameSpec {
	spec := sampleSpec(width, height)
	spec.Footer = nil
	for _, id := range []ActionID{"save", "new", "remove", "quit", "info", "enter"} {
		spec.Bar = append(spec.Bar, BarAction{Action: id, Label: "ex." + TextID(id)})
	}
	spec.Bar[5].Label = "ex.open"
	return spec
}

func TestActionBarWraps(t *testing.T) {
	for name, base := range looks(t) {
		for _, icons := range []bool{false, true} {
			for _, lang := range []i18n.Lang{i18n.English, "de"} {
				st := base
				if icons {
					st = st.WithIcons(markIcons(t, IconChoice{NoPictures: true}, false))
				}
				keys := markedKeys(t, st)
				f := styledFrame{NewFrame(keys, newTranslator(t, lang, frameCatalogs(), keys)), st}
				for _, width := range []int{26, 56, 80, 120} {
					for height := 4; height <= 24; height++ {
						spec := manySpec(width, height)
						ws := f.Workspace(spec)
						out, targets := f.Render(spec)
						rows := plainRows(out)
						if len(rows) != height {
							t.Fatalf("%s %dx%d: %d rows", name, width, height, len(rows))
						}
						for i, row := range rows {
							if w := ansi.StringWidth(row); w != width {
								t.Errorf("%s %dx%d: row %d is %d cells", name, width, height, i, w)
							}
						}
						one := spec
						one.Bar = spec.Bar[:1]
						more := f.Workspace(one).Height - ws.Height
						if more < 0 || more > 0 && ws.Height < FooterMinWorkspace {
							t.Errorf("%s %dx%d: %d more rows, workspace %d", name, width, height, more, ws.Height)
						}
						var found []ActionID
						for _, target := range targets {
							if target.Rect.Y >= ws.Y-1-more && target.Rect.Y < ws.Y {
								found = append(found, target.Action)
							}
						}
						// Every button stands while the workspace has room for more rows.
						if width >= 56 && ws.Height > FooterMinWorkspace {
							for _, a := range spec.Bar {
								if !slices.Contains(found, a.Action) {
									t.Errorf("%s %dx%d: %q is missing", name, width, height, a.Action)
								}
							}
						}
					}
				}
			}
		}
	}
}

func TestActionBarSecondRowAndBareIcons(t *testing.T) {
	st := looks(t)["noneascii"]
	keys := markedKeys(t, st)
	text := newTranslator(t, i18n.English, frameCatalogs(), keys)
	f := styledFrame{NewFrame(keys, text), st}
	spec := manySpec(26, 24)
	ws := f.Workspace(spec)
	out, targets := f.Render(spec)
	rows := plainRows(out)
	last := targets[slices.IndexFunc(targets, func(t Target) bool { return t.Action == "enter" })]
	if last.Rect.Y != ws.Y-1 || !strings.HasPrefix(rowFrom(rows[last.Rect.Y], last.Rect.X), " Open ") {
		t.Fatalf("last button at %+v:\n%s", last.Rect, out)
	}
	if got, ok := NewMouseMap(targets, true, nil).at(last.Rect.X+1, last.Rect.Y, Target.element); !ok || got.Action != "enter" {
		t.Errorf("click on the last row: %+v", got)
	}

	uni := looks(t)["dark"].WithIcons(markIcons(t, IconChoice{NoPictures: true}, false))
	keys = markedKeys(t, uni)
	text = newTranslator(t, i18n.English, frameCatalogs(), keys)
	f = styledFrame{NewFrame(keys, text), uni}
	spec = manySpec(52, 10) // no room for a second row
	_, targets = f.Render(spec)
	button := func(id ActionID) Target {
		return targets[slices.IndexFunc(targets, func(t Target) bool { return t.Action == id })]
	}
	bare, named := button("new"), button("save")
	if bare.tipName != "New" || named.tipName != "" {
		t.Fatalf("new %+v, save %+v", bare, named)
	}
	tip := func(target Target) string {
		return ansi.Strip(strings.Join(target.tipLines(uni, TooltipSpec{Keys: keys, Input: InputNavigation, Text: text}, 40, ""), "\n"))
	}
	if first, _, _ := strings.Cut(tip(bare), "\n"); !strings.HasPrefix(first, "New") {
		t.Errorf("tooltip of an icon: %q", tip(bare))
	}
	if strings.HasPrefix(tip(named), "Save\n") {
		t.Errorf("tooltip of a named button: %q", tip(named))
	}
}

func TestCapitalize(t *testing.T) {
	for in, want := range map[string]string{
		"run now": "Run now", "ändern": "Ändern", "● wrap": "● Wrap", "- wrap": "- Wrap", "iOS setup": "iOS setup",
		"{nosuch}": "{nosuch}", "+3 ›": "+3 ›", "": "",
	} {
		if got := capitalize(in); got != want {
			t.Errorf("capitalize(%q) = %q, want %q", in, got, want)
		}
	}
}
