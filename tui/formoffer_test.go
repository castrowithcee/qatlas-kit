package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// offerSpec is a short form that is answered: a text and a text area with values on offer, and a plain text.
func offerSpec(s *FormSpec) {
	s.Sections = nil
	s.Fields = []FormField{
		{ID: "size", Kind: FieldText, LabelText: "size\x1b[2J", Note: "in\x1b litres", Offers: []string{"5", "10", "", "10\u202e0"}, Value: FormValue{Text: "7"}},
		{ID: "text", Kind: FieldTextArea, LabelText: "text", Offers: []string{"one", "a\nb"}},
		{ID: "name", Kind: FieldText, LabelText: "name"},
	}
	s.Keys.Toggle = ""
	s.Creates, s.ButtonsBelow, s.Finish = true, true, "reload"
	s.Buttons = []FormButton{{Action: "back", Label: "b.cancel"}, {Action: "reload", Label: "b.save", Primary: true}}
}

func offerForm(t *testing.T, edit func(*FormSpec)) *Form {
	t.Helper()
	return newSampleForm(t, i18n.English, func(s *FormSpec) {
		offerSpec(s)
		if edit != nil {
			edit(s)
		}
	})
}

func formText(f *Form, id FieldID) string { return f.Values()[id].Text }

func TestOffersAreTakenByKeyAndKeepWhatIsTyped(t *testing.T) {
	f := offerForm(t, nil)
	// A typed character goes to the text also while a value is marked, and the mark goes.
	formKeys(f, "down")
	typeForm(f, "x")
	if got := formText(f, "size"); got != "7x" || f.Focused() != "size" || f.markedOffer() != nil {
		t.Fatalf("value %q, focus %q", got, f.Focused())
	}
	// Up takes the mark away and leaves the text.
	formKeys(f, "down", "right", "up")
	if got := formText(f, "size"); got != "7x" || f.markedOffer() != nil {
		t.Fatalf("value %q after up", got)
	}
	// Enter takes the marked value and stays, so what it gave is seen before the next enter goes on.
	if act, ok := formKeys(f, "down", "right", "enter"); act != "" || !ok || formText(f, "size") != "10" || f.Focused() != "size" {
		t.Fatalf("enter gave %q, value %q, focus %q", act, formText(f, "size"), f.Focused())
	}
	// The mark begins at the value of the field and stops at the ends. Tab takes another one, then goes on.
	formKeys(f, "down", "left", "left", "tab")
	if got := formText(f, "size"); got != "5" || f.Focused() != "size" {
		t.Fatalf("tab gave %q, focus %q", got, f.Focused())
	}
	formKeys(f, "down", "tab")
	if f.Focused() != "text" {
		t.Fatalf("focus %q", f.Focused())
	}
	// Down from the values goes to the next field, and a value of several lines keeps them.
	formKeys(f, "down", "right", "enter")
	if got := formText(f, "text"); got != "a\nb" {
		t.Fatalf("value %q", got)
	}
	formKeys(f, "down", "down")
	if f.Focused() != "name" {
		t.Fatalf("focus %q", f.Focused())
	}
	// A mark does not wait behind the buttons.
	f.Focus("size")
	formKeys(f, "down", "shift+tab", "tab")
	if f.Focused() != "size" || f.markedOffer() != nil {
		t.Fatalf("focus %q, mark %v", f.Focused(), f.markedOffer())
	}
	// One step of undo takes a value back, and an empty one empties the field.
	f.Focus("size")
	formKeys(f, "down", "right", "right", "enter")
	if got := formText(f, "size"); got != "" {
		t.Fatalf("value %q", got)
	}
	formKeys(f, "ctrl+z")
	if got := formText(f, "size"); got != "5" {
		t.Fatalf("undo gave %q", got)
	}
	formKeys(f, "end", "down")
	if !f.Paste("0") || formText(f, "size") != "50" || f.markedOffer() != nil {
		t.Fatalf("paste gave %q", formText(f, "size"))
	}
}

func TestOffersAreClickedAndDrawnEscaped(t *testing.T) {
	f := offerForm(t, nil)
	lines, ts := drawForm(t, f, 60, 30)
	view := strings.Join(lines, "\n")
	for _, want := range []string{`size\x1b[2J`, `in\x1b litres`, `10\u202e0`, "( ) empty", `( ) a\nb`} {
		if !strings.Contains(view, want) {
			t.Errorf("%q missing in\n%s", want, view)
		}
	}
	if strings.Contains(view, "(x)") {
		t.Errorf("a value is ticked that is not in the field:\n%s", view)
	}
	at := slices.IndexFunc(ts, func(t Target) bool { return t.Item == formOfferRef+"text\x001" })
	if at < 0 {
		t.Fatal("no target for a value of another field")
	}
	if act, ok := f.Click(clickAt(NewMouseMap(ts, true, nil), ts[at].Rect.X+1, ts[at].Rect.Y)); act != "" || !ok || formText(f, "text") != "a\nb" || f.Focused() != "text" {
		t.Fatalf("click gave %q %v, value %q", act, ok, formText(f, "text"))
	}
	lines, _ = drawForm(t, f, 60, 30)
	if !strings.Contains(strings.Join(lines, "\n"), `(x) a\nb`) {
		t.Errorf("the taken value is not ticked:\n%s", strings.Join(lines, "\n"))
	}
	for _, item := range []string{"text\x009", "text\x00-1", "gone\x000", "name\x000", "text"} {
		if _, ok := clickFormItem(f, formOfferRef+item); ok {
			t.Errorf("%q is taken", item)
		}
	}
	// A click without the focus only moves it.
	g := offerForm(t, func(s *FormSpec) { s.ClickFocuses = true })
	g.SetFocused(false)
	if _, ok := clickFormItem(g, formOfferRef+"text\x001"); !ok || formText(g, "text") != "" || g.Focused() != "text" {
		t.Errorf("value %q, focus %q", formText(g, "text"), g.Focused())
	}
}

// Many values scroll in few rows with the mark in view, and the bar leads to the others.
func TestManyOffersScroll(t *testing.T) {
	var many []string
	for i := range 60 {
		many = append(many, fmt.Sprintf("value-%02d", i))
	}
	f := offerForm(t, func(s *FormSpec) { s.Fields[0].Offers = many })
	lines, ts := drawForm(t, f, 40, 20)
	if view := strings.Join(lines, "\n"); !strings.Contains(view, "value-00") || strings.Contains(view, "value-20") {
		t.Fatalf("not the first rows:\n%s", view)
	}
	bar := slices.IndexFunc(ts, func(t Target) bool { _, ok := t.bar.part.(offerScroll); return ok })
	if bar < 0 {
		t.Fatal("no scroll bar")
	}
	ts[bar].bar.part.scrollTo(1 << 10)
	if lines, _ := drawForm(t, f, 40, 20); !strings.Contains(strings.Join(lines, "\n"), "value-59") {
		t.Fatalf("the bar does not lead to the end:\n%s", strings.Join(lines, "\n"))
	}
	formKeys(f, "down")
	for range 31 {
		formKeys(f, "right")
		if lines, _ := drawForm(t, f, 40, 20); !strings.Contains(strings.Join(lines, "\n"), ">( ) value-") {
			t.Fatalf("the mark is out of sight:\n%s", strings.Join(lines, "\n"))
		}
	}
	if formKeys(f, "enter"); formText(f, "size") != "value-31" {
		t.Errorf("value %q", formText(f, "size"))
	}
}

func TestFinishIsEnterInTheLastField(t *testing.T) {
	f := offerForm(t, nil)
	for _, id := range []FieldID{"text", "name"} {
		if act, ok := formKeys(f, "enter"); act != "" || !ok || f.Focused() != id {
			t.Fatalf("enter gave %q, focus %q", act, f.Focused())
		}
	}
	if formText(f, "text") != "" {
		t.Errorf("enter broke a line: %q", formText(f, "text"))
	}
	lines, _ := drawForm(t, f, 60, 30)
	if !strings.Contains(lines[len(lines)-1], "> save") {
		t.Errorf("the button is not the answer to enter: %q", lines[len(lines)-1])
	}
	if act, ok := formKeys(f, "enter"); act != "reload" || !ok {
		t.Fatalf("enter in the last field gave %q %v", act, ok)
	}
	// Without the option enter ends there.
	f = offerForm(t, func(s *FormSpec) { s.Finish = "" })
	f.Focus("name")
	if act, _ := formKeys(f, "enter"); act != "" {
		t.Errorf("enter gave %q", act)
	}
}

func TestAboveStandsOverTheFieldsAndGivesWay(t *testing.T) {
	above := func(_ Styles, width, most int) []string {
		return []string{"head one", "head two", strings.Repeat("w", width+9)}[:min(most, 3)]
	}
	f := offerForm(t, func(s *FormSpec) { s.Above = above })
	least := 0
	for height := 40; height > 0; height-- {
		view, ts := f.View(looks(t)["mono"], 50, height)
		lines := strings.Split(ansi.Strip(view), "\n")
		if len(lines) != height || strings.Contains(view, "Resize") {
			break
		}
		for _, l := range lines {
			if lipgloss.Width(l) != 50 {
				t.Fatalf("height %d: row of %d cells", height, lipgloss.Width(l))
			}
		}
		if strings.Contains(view, "head one") {
			least = height
		}
		if at := slices.IndexFunc(ts, func(t Target) bool { return t.Item == formFieldRef+"size" }); at < 0 || !strings.Contains(strings.Join(lines[ts[at].Rect.Y:ts[at].Rect.Y+ts[at].Rect.Height], "\n"), "7") {
			t.Fatalf("height %d: the focused field has no target on its rows:\n%s", height, strings.Join(lines, "\n"))
		}
	}
	if least == 0 || least > 8 {
		t.Errorf("the rows above need %d rows", least)
	}
}

func TestScrollsKeepsTheWindowInALowRoom(t *testing.T) {
	screen := strings.TrimSuffix(strings.Repeat(strings.Repeat(" ", 80)+"\n", 16), "\n")
	room := Rect{Width: 80, Height: 16}
	f := offerForm(t, nil)
	if _, _, ok := f.Overlay(looks(t)["mono"], screen, 80, 16, room); ok {
		t.Fatal("the fields fit without scrolling")
	}
	f = offerForm(t, func(s *FormSpec) { s.Scrolls = true })
	f.Focus("name")
	view, ts, ok := f.Overlay(looks(t)["mono"], screen, 80, 16, room)
	if !ok || !strings.Contains(ansi.Strip(view), "> name") || !slices.ContainsFunc(ts, func(t Target) bool { return t.bar.part == scroller(f) }) {
		t.Fatalf("ok %v:\n%s", ok, ansi.Strip(view))
	}
	if _, _, ok := f.Overlay(looks(t)["mono"], screen, 80, 16, Rect{Width: 80, Height: 6}); ok {
		t.Error("a room below the focused field is taken")
	}
}

// A compact form takes a row for a value, and where the rows run out only the focused field explains itself.
func TestCompactShowsManyFields(t *testing.T) {
	compact := func(s *FormSpec) { s.Compact, s.Buttons, s.FieldLook = true, nil, FieldsFlat }
	f := offerForm(t, compact)
	lines, _ := drawForm(t, f, 60, 12)
	if view := strings.Join(lines, "\n"); strings.ContainsAny(view, "╭━│") || !strings.Contains(view, "in\\x1b") || !strings.Contains(view, "( ) one") {
		t.Errorf("wide:\n%s", view)
	}
	f.Focus("name")
	lines, _ = drawForm(t, f, 60, 3)
	view := strings.Join(lines, "\n")
	if !strings.HasPrefix(lines[2], "> name") || !strings.Contains(lines[0], "size") || strings.Contains(view, "( )") {
		t.Errorf("low:\n%s", view)
	}
}

func TestOfferSpecIsChecked(t *testing.T) {
	keys := sampleKeymap(t, CharsetUnicode)
	text := newTranslator(t, i18n.English, formCatalogs(), keys)
	for name, tt := range map[string]struct {
		edit func(*FormSpec)
		want string
	}{
		"two labels":        {func(s *FormSpec) { s.Fields[0].Label = "f.name" }, "both a label"},
		"offers on a date":  {func(s *FormSpec) { s.Fields[2].Kind, s.Fields[2].Offers = FieldDate, []string{"x"} }, "offer values"},
		"control in a line": {func(s *FormSpec) { s.Fields[0].Offers = []string{"a\nb"} }, "control character"},
		"unknown finish":    {func(s *FormSpec) { s.Finish = "store" }, `finish "store"`},
		"choice needs toggle": {func(s *FormSpec) {
			s.Fields[2] = FormField{ID: "k", Kind: FieldChoice, Label: "f.kind", Choices: []Choice{{ID: "a", Label: "c.herb"}}}
		}, "form key toggle"},
		"no label, no text yet": {func(s *FormSpec) { s.Fields[1].LabelText = "" }, "no label"},
	} {
		spec := sampleFormSpec()
		offerSpec(&spec)
		tt.edit(&spec)
		if _, err := NewForm(spec, keys, text); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", name, err, tt.want)
		}
	}
}
