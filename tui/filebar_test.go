package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func barAt(p FileOptionsPlace) func(*FileBrowserSpec) {
	return func(s *FileBrowserSpec) { s.OptionsPlace = p }
}

func TestGoldenFileBrowserOptionsPlace(t *testing.T) {
	for name, place := range map[string]FileOptionsPlace{"above": FileOptionsAbove, "none": FileOptionsNone} {
		for _, state := range []string{"selected", "range", "columns"} {
			for _, width := range []int{80, 160} {
				golden := fmt.Sprintf("filebrowser.options.%s.%s.%d.golden", state, name, width)
				t.Run(golden, func(t *testing.T) {
					b := inOptionState(t, state, i18n.English, barAt(place))
					out, _ := b.View(looks(t)["noneascii"], width, 16)
					checkGolden(t, golden, out+"\n")
				})
			}
		}
	}
}

// Every control of the bar above the list is where it is drawn and does what the same control below does.
func TestFileBrowserOptionsAboveActOnClick(t *testing.T) {
	controls := []string{"range", "clear selection", "sort: name", "^ ascending", "[x] folders first", "[ ] hidden entries", "columns"}
	for _, control := range controls {
		var got [2]string
		for i, place := range []FileOptionsPlace{FileOptionsBelow, FileOptionsAbove} {
			b := inOptionState(t, "selected", i18n.English, barAt(place))
			clickText(t, b, 160, 16, "clear selection", control)
			got[i] = fmt.Sprint(b.Sort(), b.ShowsHidden(), b.Selection(), b.ranging(), b.choosing)
		}
		if got[0] != got[1] {
			t.Errorf("%s: below %s, above %s", control, got[0], got[1])
		}
	}
	b := inOptionState(t, "range", i18n.English, barAt(FileOptionsAbove))
	if clickText(t, b, 160, 16, "range from", "cancel"); b.ranging() {
		t.Error("cancel keeps the range")
	}
	b = inOptionState(t, "columns", i18n.English, barAt(FileOptionsAbove))
	if clickText(t, b, 160, 16, "", "done"); b.choosing {
		t.Error("done keeps the choice of columns")
	}
	// The rows move down by the bar, and their targets with them.
	b = inOptionState(t, "selected", i18n.English, barAt(FileOptionsAbove))
	clickText(t, b, 160, 16, "", "plan.md")
	if e, _ := b.Selected(); e.Name != "plan.md" {
		t.Errorf("a click on a row marks %q", e.Name)
	}
}

func TestFileBrowserOptionsWithoutBar(t *testing.T) {
	b := inOptionState(t, "selected", i18n.English, barAt(FileOptionsNone))
	texts := func() string {
		var out []string
		for _, o := range b.Options() {
			out = append(out, string(o.Action)+"="+o.Text+map[bool]string{true: "+"}[o.On])
		}
		return strings.Join(out, ", ")
	}
	want := "=2 selected, range=range, unselect=clear selection, sort=sort: name, reverse=ascending, " +
		"dirsfirst=folders first+, hidden=hidden entries, columns=columns"
	if got := texts(); got != want {
		t.Errorf("options = %q", got)
	}
	view, targets := b.View(looks(t)["noneascii"], 160, 16)
	if strings.Contains(ansi.Strip(view), "clear selection") || slices.ContainsFunc(targets, func(t Target) bool { return t.Item == fileCtlRef }) {
		t.Errorf("a bar is drawn:\n%s", view)
	}
	for _, id := range []ActionID{"sort", "reverse", "dirsfirst", "hidden"} {
		b.ActOption(id)
	}
	if b.Sort() != (FileSort{By: FileSortSize, Descending: true}) || !b.ShowsHidden() {
		t.Errorf("sort %+v, hidden %v", b.Sort(), b.ShowsHidden())
	}
	b.ActOption("unselect")
	b.ActOption("range")
	if got := texts(); !b.ranging() || !strings.HasPrefix(got, "back=") || len(b.Options()) != 2 {
		t.Errorf("options of a range = %q", got)
	}
	if b.ActOption("sort"); b.ranging() || b.Sort().By != FileSortSize {
		t.Errorf("a control during a range: ranging %v, sort %+v", b.ranging(), b.Sort())
	}
	b.ActOption("columns")
	if got := texts(); got != "columns=done" {
		t.Errorf("options of the columns = %q", got)
	}
	if b.ActOption("columns"); b.choosing {
		t.Error("done keeps the choice of columns")
	}
}

func TestFileBrowserRefusesAnUnknownOptionsPlace(t *testing.T) {
	keys, err := NewKeymap(optionActions(), CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	spec := optionSpec()
	spec.OptionsPlace = FileOptionsNone + 1
	if _, err := NewFileBrowser(spec, keys, newTranslator(t, i18n.English, fileCatalog(), keys)); err == nil {
		t.Error("NewFileBrowser takes it")
	}
	b := optionLoaded(t, barAt(FileOptionsAbove))
	if b.SetOptionsPlace(FileOptionsNone+1) == nil || b.spec.OptionsPlace != FileOptionsAbove {
		t.Error("SetOptionsPlace takes it")
	}
}
