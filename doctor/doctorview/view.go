package doctorview

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The IDs of the actions this package names.
const (
	// ActionRepair is the action of Actions that asks to repair the marked finding.
	ActionRepair tui.ActionID = "doctor.repair"
	// ActionOpen is the action the entry of Command runs. It has no key of its own; an application that
	// wants one adds an action with this ID to its table, or replaces Command.Action with its own.
	ActionOpen tui.ActionID = "doctor.open"
)

// Actions are the actions only this view needs, with their default keys, for an application to add to its
// key table; Keys then names them. The key of ActionRepair is no key of tui.StandardActions.
func Actions() []tui.Action {
	return []tui.Action{{ID: ActionRepair, Level: tui.LevelLetter, DefaultKeys: []string{"F"}, Help: TextKeyRepair, IconName: "tool"}}
}

// Command is the entry of the command line that opens the view: the name "doctor" for ActionOpen,
// available everywhere. The application adds it to its tui.CommandLineSpec and may change its name, aliases,
// action, key position and availability; running it does what the application does for its action.
func Command() tui.Command {
	return tui.Command{Name: "doctor", Kind: tui.CommandGo, Description: TextCommand, Action: ActionOpen, Available: tui.Always}
}

// Keys are the actions of the key table the view reads.
type Keys struct {
	// List are the keys of the list of findings; Toggle stays empty, the list has no tick boxes. Back also
	// cancels the question of a repair.
	List tui.ListKeys
	// Recheck runs every check again, such as tui.ActionReload.
	Recheck tui.ActionID
	// Repair repairs the marked finding, after a question unless the repair is harmless, such as ActionRepair.
	// Confirm and Cancel are the answers of that question, actions of the level tui.LevelConfirm. All three are set exactly when Spec.Repair is.
	Repair, Confirm, Cancel tui.ActionID
}

// Spec is what the view runs and the keys it reads.
type Spec struct {
	Keys Keys
	// Check runs the checks and returns their report: without IDs every check, with IDs only those, as
	// doctor.Registry.Run does. It is called in a tea.Cmd, never in Update. Required.
	Check func(ctx context.Context, ids ...string) (doctor.Report, error)
	// Repair carries out the repair of a finding, for example by calling its Repair.Run with the rights the
	// application chooses. It is called in a tea.Cmd and only after a person confirmed the plan, or asked for
	// the repair where it is marked doctor.Repair.Harmless. Nil, the
	// default, offers no repair.
	Repair func(ctx context.Context, f doctor.Finding) error
	// FieldLook draws the search field of the findings framed, the zero value, or flat, see tui.FieldLook.
	FieldLook tui.FieldLook
}

// View shows the findings of a run, the details of the marked one and runs checks and repairs through the
// functions of Spec. Update, Act and Click return the tea.Cmd to hand to the runtime; Handle takes its
// message back.
type View struct {
	spec Spec
	keys *tui.Keymap
	text tui.Translator
	list *tui.List

	// findings are in report order; shown are sorted by severity, and byID finds an entry in shown.
	findings []doctor.Finding
	shown    []doctor.Finding
	byID     map[tui.ItemID]int
	ran      bool
	charset  tui.CharsetMode
	tones    map[string]tui.TextStyle

	busy  bool
	token uint64
	// subject names the finding being repaired; empty while all checks run.
	subject string
	msg     *tui.Message

	dialog  *tui.Dialog
	pending doctor.Finding
	// window holds the open question on a window stack, nil where the application draws it itself.
	window *tui.Window
}

// New checks spec and returns a view without findings; Run starts the first run. It rejects a missing key
// table, translator or check function, a translator without the texts of Catalog, a key that names no action
// of keys or that two keys share, a repair function without the keys Repair, Confirm and Cancel, those keys
// without a repair function, and what tui.NewList and tui.NewDialog reject.
func New(spec Spec, keys *tui.Keymap, text tui.Translator) (*View, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the doctor view needs a key table and a translator")
	}
	var errs []error
	if spec.Check == nil {
		errs = append(errs, errors.New("the doctor view has no check function"))
	}
	for id := range Catalog()[i18n.English] {
		if _, ok := text.Find(id); !ok {
			errs = append(errs, fmt.Errorf("the translator lacks the text %q; merge Catalog into the catalog of the application", id))
			break
		}
	}
	k := spec.Keys
	l := k.List
	used := map[tui.ActionID]bool{}
	for _, id := range []tui.ActionID{l.Up, l.Down, l.PageUp, l.PageDown, l.First, l.Last, l.Left, l.Right, l.Enter, l.Search, l.Back, l.Toggle} {
		used[id] = true
	}
	own := []struct {
		name string
		id   tui.ActionID
	}{{"recheck", k.Recheck}, {"repair", k.Repair}, {"confirm", k.Confirm}, {"cancel", k.Cancel}}
	for i, o := range own {
		switch _, known := keys.KeyLabel(o.id); {
		case o.id == "" && (i == 0 || spec.Repair != nil):
			errs = append(errs, fmt.Errorf("the doctor view has no %s key", o.name))
		case o.id != "" && i > 0 && spec.Repair == nil:
			errs = append(errs, fmt.Errorf("the %s key %q needs a repair function", o.name, o.id))
		case o.id != "" && !known:
			errs = append(errs, fmt.Errorf("the %s key %q is no action of the key table", o.name, o.id))
		case o.id != "" && used[o.id]:
			errs = append(errs, fmt.Errorf("the %s key %q is another key of the view", o.name, o.id))
		}
		used[o.id] = true
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	columns := []tui.Column{
		{Title: TextColSeverity},
		{Title: TextColSubject, Flex: true},
		{Title: TextColArea, Dimmed: true},
	}
	if spec.Repair != nil {
		columns = append(columns, tui.Column{Title: TextColRepair, Dimmed: true, Optional: true})
	}
	v := &View{spec: spec, keys: keys, text: text, byID: map[tui.ItemID]int{}, tones: map[string]tui.TextStyle{}}
	columns[0].Tone = func(cell string) tui.TextStyle { return v.tones[cell] }
	list, err := tui.NewList(tui.ListSpec{Columns: columns, Keys: l, Empty: TextEmptyNotRun, FieldLook: spec.FieldLook}, keys, text)
	if err != nil {
		return nil, err
	}
	v.list = list
	if spec.Repair != nil {
		// The question is built when it is asked; building it once here refuses keys it cannot work with.
		if _, err := v.question(doctor.Finding{ID: "example", Repair: &doctor.Repair{}}); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// severity is how the view shows a severity: its rank in the list, its word, its mark in Unicode and ASCII
// and its style.
type severity struct {
	rank        int
	word        tui.TextID
	mark, ascii string
	style       tui.TextStyle
	known       bool
}

// order is the order of the list and of the summary: what needs a person first.
var order = [...]doctor.Severity{doctor.SeverityError, doctor.SeverityWarning, doctor.SeverityUnchecked, doctor.SeverityInfo, doctor.SeverityOK}

func severityOf(s doctor.Severity) severity {
	switch s {
	case doctor.SeverityError:
		return severity{1, TextSeverityError, "✗", "x", tui.StyleFail, true}
	case doctor.SeverityWarning:
		return severity{2, TextSeverityWarning, "⚠", "!", tui.StyleWarn, true}
	case doctor.SeverityUnchecked:
		return severity{3, TextSeverityUnchecked, "?", "?", tui.StyleHint, true}
	case doctor.SeverityInfo:
		return severity{4, TextSeverityInfo, "i", "i", tui.StyleText, true}
	case doctor.SeverityOK:
		return severity{5, TextSeverityOK, "✓", "+", tui.StyleOK, true}
	}
	// An unknown severity is shown first and by its own name, never as one of the known ones.
	return severity{0, "", "?", "?", tui.StyleFail, false}
}

// word is the severity as the view writes it: its translated word, or the escaped name of an unknown one.
func (v *View) word(s doctor.Severity) string {
	sv := severityOf(s)
	if !sv.known {
		return tui.Escape(string(s))
	}
	return v.text.Lookup(sv.word)
}

// label is the mark and word of a severity in the character set of the last drawing.
func (v *View) label(s doctor.Severity) string {
	sv := severityOf(s)
	mark := sv.ascii
	if v.charset == tui.CharsetUnicode {
		mark = sv.mark
	}
	return mark + " " + v.word(s)
}

// name is what a text calls a finding: its subject, or its ID where it has none.
func name(f doctor.Finding) string {
	if f.Subject != "" {
		return f.Subject
	}
	return f.ID
}

// refresh shows the findings again, sorted by severity and within one severity in report order.
func (v *View) refresh() {
	shown := slices.Clone(v.findings)
	slices.SortStableFunc(shown, func(a, b doctor.Finding) int {
		return cmp.Compare(severityOf(a.Severity).rank, severityOf(b.Severity).rank)
	})
	items := make([]tui.ListItem, len(shown))
	byID := make(map[tui.ItemID]int, len(shown))
	tones := map[string]tui.TextStyle{}
	for i, f := range shown {
		id := tui.ItemID(strconv.Quote(f.ID))
		byID[id] = i
		lead := v.label(f.Severity)
		tones[lead] = severityOf(f.Severity).style
		cells := []string{lead, name(f), f.Area}
		if v.spec.Repair != nil {
			cells = append(cells, v.repairCell(f))
		}
		items[i] = tui.ListItem{ID: id, Cells: cells, SearchText: strings.Join([]string{f.ID, string(f.Severity)}, " ")}
	}
	if err := v.list.SetItems(items); err != nil {
		v.msg = &tui.Message{Kind: tui.MessageError, Text: tui.Escape(err.Error())}
		return
	}
	v.shown, v.byID, v.tones = shown, byID, tones
}

func (v *View) repairCell(f doctor.Finding) string {
	switch {
	case f.Repair == nil:
		return ""
	case f.Repair.NeedsRoot:
		return v.text.Lookup(TextRepairRoot)
	}
	return v.text.Lookup(TextRepairAvailable)
}

// selected is the marked finding.
func (v *View) selected() (doctor.Finding, bool) {
	id, ok := v.list.Selected()
	if !ok {
		return doctor.Finding{}, false
	}
	i, ok := v.byID[id]
	if !ok {
		return doctor.Finding{}, false
	}
	return v.shown[i], true
}

// Selected is the marked finding, as the last run reported it.
func (v *View) Selected() (doctor.Finding, bool) { return v.selected() }

// Busy reports whether a run or a repair is under way; the view then starts no other.
func (v *View) Busy() bool { return v.busy }

// Confirming reports whether the question of a repair is open. While it is, the view takes the keys, clicks
// and wheel notches of the question, and the application draws ModalOverlay, or ModalView and Hints where
// that does not fit.
func (v *View) Confirming() bool { return v.dialog != nil }

// canRepair reports whether the repair action acts now: an executor, no run under way and a marked finding
// with a repair.
func (v *View) canRepair() bool {
	if v.spec.Repair == nil || v.busy {
		return false
	}
	f, ok := v.selected()
	return ok && f.Repair != nil
}

// Input is the input focus the view reads keys in: text while a filter is typed.
func (v *View) Input() tui.InputFocus {
	if v.dialog != nil {
		return v.dialog.Input()
	}
	return v.list.Input()
}

// Update handles a key. It returns the command that runs a check or a repair, nil for none, and handled
// false for a key the view leaves to the application, such as back without a filter.
func (v *View) Update(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if v.dialog != nil {
		answer, handled := v.dialog.Update(msg)
		if answer != "" {
			return v.answer(answer)
		}
		if v.keys.Is(msg, v.spec.Keys.List.Back, v.dialog.Input()) {
			return v.answer(v.spec.Keys.List.Back)
		}
		return nil, handled
	}
	if focus := v.list.Input(); focus != tui.InputText {
		for _, id := range []tui.ActionID{v.spec.Keys.Repair, v.spec.Keys.Recheck} {
			if id != "" && v.keys.Is(msg, id, focus) {
				// The list takes the key while its mark is out of sight, which only brings it into sight.
				if _, taken := v.list.Act(id); taken {
					return nil, true
				}
				return v.Act(id)
			}
		}
	}
	_, handled := v.list.Update(msg)
	return nil, handled
}

// Act runs an action of the view as its key does, for a click on a button of the action bar,
// or a command that stands for the key. While the question of a repair is open only its answers and back act.
func (v *View) Act(id tui.ActionID) (tea.Cmd, bool) {
	k := v.spec.Keys
	switch {
	case v.dialog != nil:
		return v.answer(id)
	case id == "":
		return nil, false
	case id == k.Recheck:
		return v.Run(), true
	case id == k.Repair:
		return v.ask(), true
	}
	_, handled := v.list.Act(id)
	return nil, handled
}

// Click handles a click on a target the view drew, or on its question while that is open; a button of the
// action bar comes as MouseResult.Action and acts as Act does. A click on no answer of the open
// question does nothing.
func (v *View) Click(r tui.MouseResult) (tea.Cmd, bool) {
	if v.dialog != nil {
		if answer, _ := v.dialog.Click(r); answer != "" {
			return v.answer(answer)
		}
		return nil, false
	}
	if !r.Handled {
		return nil, false
	}
	if r.Item == "" && r.Action != "" && (r.Action == v.spec.Keys.Repair || r.Action == v.spec.Keys.Recheck) {
		if _, taken := v.list.Act(r.Action); taken {
			return nil, true
		}
		return v.Act(r.Action)
	}
	_, handled := v.list.Click(r)
	return nil, handled
}

// Wheel scrolls the details of the open question, or the findings, by the notches of the wheel.
func (v *View) Wheel(steps int) {
	if v.dialog != nil {
		v.dialog.Wheel(steps)
		return
	}
	v.list.Wheel(steps)
}

// Paste inserts text into the filter while it is typed.
func (v *View) Paste(text string) bool {
	if v.dialog != nil {
		return false
	}
	return v.list.Paste(text)
}

// ask starts a harmless repair of the marked finding, opens the question of any other, or says why there is
// none.
func (v *View) ask() tea.Cmd {
	if v.busy || v.spec.Repair == nil {
		return nil
	}
	f, ok := v.selected()
	if !ok {
		return nil
	}
	if f.Repair == nil {
		v.msg = &tui.Message{Kind: tui.MessageStatus, Text: v.text.Lookup(TextNoRepair, tui.Escape(name(f)))}
		return nil
	}
	if f.Repair.Harmless {
		return v.start(&f)
	}
	d, err := v.question(f)
	if err != nil {
		v.msg = &tui.Message{Kind: tui.MessageError, Text: tui.Escape(err.Error())}
		return nil
	}
	v.dialog, v.pending = d, f
	return nil
}

// question is the dialog that asks to repair f: the question, what follows, the plan as details and the
// answers, the confirming one drawn as destroying and no answer on enter.
func (v *View) question(f doctor.Finding) (*tui.Dialog, error) {
	k := v.spec.Keys
	consequence := TextRepairConsequence
	if f.Repair.NeedsRoot {
		consequence = TextRepairConsequenceRoot
	}
	details := []tui.DialogLine{{Text: f.Repair.Summary}}
	for _, step := range f.Repair.Display {
		details = append(details, tui.DialogLine{Prefix: "- ", Text: step})
	}
	l := k.List
	return tui.NewDialog(tui.DialogSpec{
		Title:        TextRepairTitle,
		Question:     v.text.Lookup(TextRepairQuestion, tui.Escape(name(f))),
		Consequence:  v.text.Lookup(consequence),
		Details:      details,
		Irreversible: true,
		Answers:      []tui.Answer{{Action: k.Confirm, Label: TextRepairConfirm}, {Action: k.Cancel, Label: TextRepairCancel}},
		Danger:       k.Confirm,
		Keys:         tui.DialogKeys{Up: l.Up, Down: l.Down, PageUp: l.PageUp, PageDown: l.PageDown, First: l.First, Last: l.Last},
	}, v.keys, v.text)
}

// answer is an answer to the open question: confirm starts the repair, cancel and back close the question.
func (v *View) answer(id tui.ActionID) (tea.Cmd, bool) {
	k := v.spec.Keys
	switch {
	case v.dialog == nil || id == "":
		return nil, false
	case id == k.Confirm:
		f := v.pending
		v.closeQuestion()
		return v.start(&f), true
	case id == k.Cancel, id == k.List.Back:
		v.closeQuestion()
		return nil, true
	}
	return nil, false
}

func (v *View) closeQuestion() {
	v.dialog, v.pending = nil, doctor.Finding{}
	v.window.Close()
	v.window = nil
}

// OpenQuestion opens the question of a repair on s while it is open; without one it does nothing, so it may
// follow every key, click or action given to the view. The command of a confirmed repair comes back from
// tui.WindowStack.Update, for the application to run; every other answer closes the question and runs cancelled,
// where that is set. The help over the question opens on ScreenID.
func (v *View) OpenQuestion(s *tui.WindowStack, cancelled func() tea.Cmd) {
	asked := v.dialog
	if asked == nil {
		return
	}
	v.window = s.Open(asked, func(id tui.ActionID) (tea.Cmd, bool) {
		if v.dialog != asked {
			return nil, true
		}
		if id == v.spec.Keys.Confirm {
			return v.answer(id)
		}
		v.closeQuestion()
		if cancelled == nil {
			return nil, true
		}
		return cancelled(), true
	}).Screen(ScreenID)
}

// Hints are the keys of the view for FrameSpec.Footer: repair and check again where they act, then the keys of
// the list; while the question is open its answers. Each carries its action, so the frame shows none twice.
func (v *View) Hints() []tui.Hint {
	if v.dialog != nil {
		return v.dialog.Hints()
	}
	var hints []tui.Hint
	for _, b := range v.BarActions() {
		hints = append(hints, tui.Hint{Action: b.Action, Label: b.Label})
	}
	for _, h := range v.list.Hints() {
		// Enter opens nothing here, the details stand below the list; it only keeps a typed filter.
		if h.Action != v.spec.Keys.List.Enter || v.list.Searching() {
			hints = append(hints, h)
		}
	}
	return hints
}

// BarActions are the actions of the view for the action bar of the frame: repair where the marked finding
// has a repair, and check again, both only while no run is under way.
func (v *View) BarActions() []tui.BarAction {
	if v.busy || v.dialog != nil {
		return nil
	}
	var out []tui.BarAction
	if v.canRepair() {
		out = append(out, tui.BarAction{Action: v.spec.Keys.Repair, Label: TextKeyRepair})
	}
	return append(out, tui.BarAction{Action: v.spec.Keys.Recheck, Label: TextKeyRecheck})
}

// ModalOverlay draws the open question with styles over screen, the drawn screen of width by height cells,
// as tui.Dialog.Overlay does. ok is false while no question is open and where room is too small; the
// application then draws ModalView in the workspace and Hints in the action bar.
func (v *View) ModalOverlay(styles tui.Styles, screen string, width, height int, room tui.Rect) (view string, targets []tui.Target, ok bool) {
	if v.dialog == nil {
		return "", nil, false
	}
	return v.dialog.Overlay(styles, screen, width, height, room)
}

// ModalView draws the open question as the content of a workspace of width by height cells. Empty while no
// question is open.
func (v *View) ModalView(styles tui.Styles, width, height int) (string, []tui.Target) {
	if v.dialog == nil {
		return "", nil
	}
	return v.dialog.View(styles, width, height)
}
