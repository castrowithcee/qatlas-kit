package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// FieldKind is how a form field takes its value.
type FieldKind string

const (
	// FieldText is one line of text; it scrolls sideways and is never cut.
	FieldText FieldKind = "text"
	// FieldChoice is one of known values, never free text. It changes only by a value taken from its list,
	// which enter, toggle or a click opens: up and down move there, enter or a click takes a value and back
	// closes it unchanged. Left, right and the wheel never change the value. Where the list does not fit, it
	// shows the values around the mark beside a scroll bar.
	FieldChoice FieldKind = "choice"
	// FieldMultiple is any number of known values, each with a tick box; toggle ticks the one under the
	// cursor.
	FieldMultiple FieldKind = "multiple"
	// FieldMasked is a secret or a passphrase. What is typed is never shown, and an empty field keeps a
	// stored value.
	FieldMasked FieldKind = "masked"
	// FieldMaskedBlock is a multi-line secret such as a private key. It is shown as a placeholder with its
	// number of lines, never as content, and an empty field keeps a stored value. Paste replaces the whole
	// value; typed characters are appended, enter adds a line break, and backspace or delete clears the
	// field. The value is text with "\n" line breaks of at most 64 KiB, and a paste or key that would break
	// that or bring a character other than line break and tab is refused whole.
	FieldMaskedBlock FieldKind = "maskedblock"
	// FieldKey takes the next key pressed after enter.
	FieldKey FieldKind = "key"
	// FieldList shows the summary of a list the application edits in an editor of its own, opened by enter.
	FieldList FieldKind = "list"
	// FieldReadOnly shows a value and never takes the focus. Where the form scrolls, up, down, the wheel and the
	// scroll bar bring it into view without moving the focus.
	FieldReadOnly FieldKind = "readonly"
	// FieldDate is a date, or a date with the time of day where FormField.Date says so, typed as
	// YYYY-MM-DD or YYYY-MM-DD HH:MM in the local time zone of the process. It may be empty.
	FieldDate FieldKind = "date"
	// FieldPath is a file or folder path typed as text. While it has the focus, a list under it shows the
	// entries the application answers for the text, after the priority entries of FormField.Path: up and down
	// mark one, tab takes the marked one where it differs from the text and otherwise goes to the next field,
	// and a click takes one. A folder ends with a separator when taken, so the entries of the next level
	// follow. A "*" in the text asks for a search over several levels instead. The form reads no file
	// system: the application answers each PathLoad of TakePathLoad with SetPath, and checks the path when it
	// saves. The value is the text.
	FieldPath FieldKind = "path"
	// FieldTextArea is text of several lines with "\n" line breaks. It is one row high and grows with the text up
	// to FormField.Rows rows, then scrolls. Enter adds a line break, tab goes to the next field, up and down move
	// between the rows and leave the field at the first and the last one; home and end stay in the line. Paste keeps
	// line breaks, takes a tab as a space and drops other control characters. A value the application sets may
	// hold any character; a control character is shown as its escape.
	FieldTextArea FieldKind = "textarea"
	// FieldTags is a list of short entries drawn as chips. Enter or a comma makes the typed text a chip, the sign ×
	// on a chip or backspace in the empty input removes one, and no entry stands twice. While typing, the entries
	// FormField.Suggest answers stand under the field: up and down mark one, enter, tab or a click takes it. Text
	// still typed is part of the value and becomes a chip when the field is left or saved. Pasted line breaks and
	// commas separate entries. A value the application sets may hold any character, shown as its escape.
	FieldTags FieldKind = "tags"
)

func (k FieldKind) known() bool {
	switch k {
	case FieldText, FieldChoice, FieldMultiple, FieldMasked, FieldMaskedBlock, FieldKey, FieldList, FieldReadOnly, FieldDate, FieldPath, FieldTextArea, FieldTags:
		return true
	}
	return false
}

func (k FieldKind) typed() bool {
	return k == FieldText || k == FieldMasked || k == FieldDate || k == FieldPath || k == FieldTextArea || k == FieldTags
}

// secret reports whether the kind hides its value and may stand for a stored one.
func (k FieldKind) secret() bool { return k == FieldMasked || k == FieldMaskedBlock }

// maxBlockBytes is the most a FieldMaskedBlock holds, counted in bytes after line breaks are normalized.
const maxBlockBytes = 64 << 10

// FieldID is the stable, untranslated ID of a field of a form or a filter bar.
type FieldID string

// SectionID is the stable, untranslated ID of a section of a form.
type SectionID string

// ChoiceID is the stable, untranslated ID of a value of a choice field or of a field of a filter bar.
type ChoiceID string

// Choice is one value of a choice field or of a field of a filter bar. It carries exactly one of Label, a
// text ID the Translator looks up, and Text, a finished text of the application, such as a value from foreign
// data. Text is never looked up and never has placeholders replaced, and is drawn masked, so it may hold any
// characters.
type Choice struct {
	ID    ChoiceID
	Label TextID
	Text  string
}

// shown is the text of c before masking: Text as it is, else the Label looked up.
func (c Choice) shown(text Translator) string {
	if c.Text != "" {
		return c.Text
	}
	return text.Lookup(c.Label)
}

// problem says what is wrong with the text of c, or is empty.
func (c Choice) problem() string {
	switch {
	case c.Label == "" && c.Text == "":
		return "has no label and no text"
	case c.Label != "" && c.Text != "":
		return "has both a label and a text"
	}
	return ""
}

// FormValue is the value of a field: Text for text, masked, key, list and read-only fields, Choice for a
// choice, Selected for a multiple choice, in the order of the choices, and Time for a date, in the local time
// zone of the process, the zero time for an empty date, and Tags for the entries of a tag field. A text area
// holds Text. The other members stay empty.
type FormValue struct {
	Text     string
	Choice   ChoiceID
	Selected []ChoiceID
	Time     time.Time
	Tags     []string
}

func (v FormValue) clone() FormValue {
	v.Selected = slices.Clone(v.Selected)
	v.Tags = slices.Clone(v.Tags)
	return v
}

func (v FormValue) equal(o FormValue) bool {
	return v.Text == o.Text && v.Choice == o.Choice && slices.Equal(v.Selected, o.Selected) && slices.Equal(v.Tags, o.Tags) && v.Time.Equal(o.Time)
}

// DateField is what a date field adds to its FormField. Time adds the time of day, in minutes. Min and Max are
// the earliest and the latest value, both allowed; a zero one sets no bound, and a date without time compares
// by its day. Now is the clock of the field, time.Now where nil; the form never reads a clock but through it.
type DateField struct {
	Time     bool
	Min, Max time.Time
	Now      func() time.Time
}

func (d DateField) set() bool { return d.Time || !d.Min.IsZero() || !d.Max.IsZero() || d.Now != nil }

// FormField is one field of a form. Section names the section it stands in; Hint is the dimmed line under
// the focused field, in a flat form with FormSpec.Apply under every field, which is cut short with "…" or left out
// where the height does not hold the field with it, and elsewhere the note in the row of a read-only field. Stored says that a masked field has a
// value already, which an empty field keeps; the form is never handed that value. Date belongs to a date
// field only, Path to a path field. Rows is the most rows a text area shows, 0 for 8. Suggest belongs to a tag
// field and answers the entries that fit the typed text; the form never offers one it holds already. More says that the info key of the application explains more than Hint
// does; with FormKeys.Info set, the hint of the focused field ends in the sign GlyphInfo, a target that
// reports FormKeys.Info as a click. A read-only field takes no More. Status is a short text at the right end
// of the value of a text, masked, path or read-only field; the default shows none. KeepOpen belongs to a choice
// field only: with FormSpec.Apply its list stays open when a value is taken, so values can be tried one after
// the other. Without Apply it has no effect.
//
// LabelText and Note are finished texts of the application, such as those of foreign data, drawn masked. LabelText
// stands in place of Label. Note is a dimmed line under the field that stays without the focus too, where a field shows
// at most two rows of it. Offers belongs to a text field or a text area and are values that stand under it, each a
// button that puts it into the field, which takes any other text as well. The one in the field is ticked. Down leads
// from the text to the offers and further to the next field, left and right mark one, enter, tab or a click takes it, up
// leads back, and a typed character goes to the text from there too.
type FormField struct {
	ID      FieldID
	Section SectionID
	Kind    FieldKind
	Label   TextID
	Value   FormValue
	Choices []Choice
	Hint    TextID
	Stored  bool
	Date    DateField
	Path    PathSpec
	Rows    int
	Suggest func(typed string) []string
	More    bool
	Status  FormStatus

	KeepOpen  bool
	LabelText string
	Note      string
	Offers    []string
}

// FormSection is a section of a form. Lead is the line above its fields where the sections stand as a list.
// An advanced section stays closed and dimmed while none of its fields holds a value or a problem, the focus
// is not in it and the person has not opened it.
//
// TitleText is a finished text of the application, such as one that holds a name from foreign data, drawn masked. It
// stands in place of Title.
type FormSection struct {
	ID       SectionID
	Title    TextID
	Lead     TextID
	Advanced bool

	TitleText string
}

// name is the title of s before masking.
func (s FormSection) name(text Translator) string {
	if s.TitleText != "" {
		return s.TitleText
	}
	return text.Lookup(s.Title)
}

// FormProblem is a problem of a refused save, with its cause and the next step; Field names the field it
// stands under, empty or unknown for a problem that stands above the form.
type FormProblem struct {
	Field    FieldID
	Cause    string
	NextStep string
}

// FormWarning is a warning that is no error: it stands under Field for as long as the application keeps it,
// whatever the focus and whatever the person types, and never blocks a save. Text is finished text of the
// application. A warning with an empty or unknown Field stands above the form.
type FormWarning struct {
	Field FieldID
	Text  string
}

// FormKeys are the actions of the key table a form reads. Up, Down, Next and Prev move between the fields,
// PageUp and PageDown between the sections, Left and Right through a text or the boxes of a multiple
// choice, never through the values of a choice, First and Last to the ends of a text, Enter opens a choice, a
// list or a key and otherwise goes on, Toggle ticks a value or opens a choice,
// Save saves from any field, and Back closes an open list of values or ends taking a key. A form with FormSpec.Apply
// may leave Save empty; set, it confirms the text typed into the focused field there. Info is optional:
// it is the action of the application that explains the focused field, which the form never reads as a key.
// Set, it must be an action of the key table that no other form key and no button has, and it lets the
// sign of a field with More report it as a click. Left empty, the form draws no sign. Toggle may stay empty where no
// field is a choice or a multiple choice.
type FormKeys struct {
	Up, Down, Next, Prev, PageUp, PageDown, Left, Right, First, Last, Enter, Toggle, Save, Back ActionID
	Info                                                                                        ActionID
}

// FormButton is a button of a form, see FormSpec.Buttons. Action is the action of the key table it stands for: its
// key, its click and enter on the focused button all give it, as Update and Click report it. Label is its
// text; the button shows no key. Primary marks the main button, which stands last; it looks like the others, since
// only the focus and the answer to enter take a fill.
type FormButton struct {
	Action  ActionID
	Label   TextID
	Primary bool
}

// FormSpec is the content of a form. The application supplies every text and checks the values when it
// saves; the form knows no schema.
//
// While a value is unsaved, View shows a save bar in its bottom rows: the number of changes, discard and save. It
// takes the labels of the Buttons whose actions are Keys.Save and Keys.Back; the other Buttons are named by Hints
// for FrameSpec.Footer. A form drawn by Overlay stands in a window from then on: it has all Buttons below the fields and
// no save bar. Tab reaches the buttons on screen after the last field.
type FormSpec struct {
	// Title is the text in the frame of the form drawn by Overlay; without one the frame has no title.
	Title TextID
	// Lead is one or two sentences on the whole form, drawn dimmed under the title above the fields.
	Lead     TextID
	Fields   []FormField
	Sections []FormSection
	Keys     FormKeys
	Buttons  []FormButton
	// CloseOutside makes a click outside the frame of Overlay act as Back does: it reports Keys.Back with
	// handled false, so the application asks before it discards a changed form, and it closes an open list of
	// values or calendar first. The default leaves such a click to close only an open list or calendar.
	CloseOutside bool
	// ClickFocuses makes a click on the form, while SetFocused(false) holds, only give it the focus: the
	// field, button or section clicked takes it, and nothing opens, ticks or reports an action. The default
	// lets such a click act as it does with the focus. A click outside with CloseOutside acts as ever.
	ClickFocuses bool
	// Creates marks a form that makes a new entry: nothing of it is saved yet, so the save bar always stands and no
	// field is marked as changed. The default compares each field with its saved value.
	Creates bool
	// ButtonsBelow keeps the Buttons below the fields in View too, changed or not, in place of the save bar. The
	// default is the save bar.
	ButtonsBelow bool
	// FieldLook draws the fields framed, the zero value, or flat. A flat form sets each label above its field;
	// with Apply it sets it at the left and the value at the right, the hint below every field and a blank row between
	// two of them, in at most 100 columns.
	FieldLook FieldLook
	// Apply makes a form whose values take effect at once, such as a page of personal settings. The form calls it
	// once for each confirmed change, within the call that confirmed it: a value taken from a list or a calendar, a
	// box ticked, a key taken, and a text at enter or once its field is left. The application checks, saves and puts
	// the value in force, or returns why not: then the input stays with the problems under its field, and the value
	// before it stays in force. A secret comes without its text; SecretBytes gives it. Such a form marks no change,
	// has no save bar and names no save, and its lead says that changes apply at once. The default, nil, leaves the
	// values to a save.
	Apply func(field FieldID, value FormValue) []FormProblem
	// Finish is the action enter gives in the last field that takes input, for a short form that is answered and not
	// saved, such as the values of a call. Its button is drawn as the answer to enter while the focus is there. Enter
	// in a text area then goes on too, and line breaks come by paste. Empty, the default, ends enter at the last field.
	Finish ActionID
	// Above gives rows that stand over the fields and do not scroll with them, such as a preview of the result, styled
	// and escaped, at most most of them in width cells. Each drawing asks for them anew, with a smaller most where the
	// focused field does not fit below, and leaves them out where not even one row does. They stand in place of the
	// lead. The default is none.
	Above func(styles Styles, width, most int) []string
	// Scrolls lets the fields scroll in the window of Overlay where the room does not hold all of them. The default
	// reports ok false there.
	Scrolls bool
	// Compact draws one row for a value of one line, without frame, line and empty rows whatever FieldLook says, for a
	// low height such as below the input line of a shell. The field with the focus stands on a surface behind the marker
	// ">". Where the height does not hold every field, only that one keeps its note and its offers. The default is false.
	Compact bool
}

// look is the look the form is drawn with: that of its spec or of Keymap.SetLook, which Compact overrides.
func (f *Form) look() FieldLook {
	if f.compact {
		return FieldsFramed
	}
	return f.table.lookOf(f.own)
}

// The target items of a form start with a control character, which no ID holds.
const (
	formFieldRef   = "\x00F"
	formTickRef    = "\x00T"
	formOptionRef  = "\x00O"
	formSectionRef = "\x00S"
	formButtonRef  = "\x00B"
	// formCalendarRef is the symbol of a date field that opens its calendar.
	formCalendarRef = "\x00C"
	// formInfoRef is the sign of a field with More; it reports FormKeys.Info.
	formInfoRef = "\x00I"
	// formPanelRef is the panel of the open list of values or calendar, below its own targets.
	formPanelRef = "\x00L"
	// formChipRef is the remove sign of a chip, followed by the field ID and the index of the chip.
	formChipRef = "\x00G"
)

// formField is a field with what the form holds for it while it is edited.
type formField struct {
	FormField
	line   suggestLine
	choice int
	cursor int
	ticked []bool
	// initial is the last saved value and asked the value of the last save the form reported. For a secret typed
	// says instead that one was in the field then, and edited that it was changed since.
	initial, asked FormValue
	typed, edited  bool
	// date is the last valid value of a date field, and issue what is wrong with the text typed since.
	date  time.Time
	issue dateIssue
	// refused says that a save was refused over the text, so its problem shows in the focused field too.
	refused bool
	// pending says that the input was not handed to FormSpec.Apply yet, and confirmed that this need not wait until
	// the field is left.
	pending, confirmed bool
	// tags are the chips of a tag field; line holds what is still typed.
	tags []string
	// offer is the marked value of Offers counted from 1, 0 for none, and offerTop the first row of them shown.
	offer, offerTop int
	// top is the first row a text area shows and areaW the width its rows were wrapped to.
	top, areaW int
}

// Form is an open form: its fields, the focus, the values typed and chosen, an open list of values and
// the problems of the last refused save.
type Form struct {
	keys     FormKeys
	table    *Keymap
	text     Translator
	fields   []formField
	sections []FormSection
	buttons  []FormButton
	// enter is the button that enter gives from a field other than a date; empty for none.
	enter ActionID
	// bar are the buttons of the save bar.
	bar   []FormButton
	title TextID
	lead  TextID

	// focus is the field with the focus, or the one the focus left for a button; btn is the focused button as
	// button counts them, -1 while a field has the focus. It counts only while that button is on screen, see onButton.
	// focus is -1 where no field takes input; scroll is then the first block shown, maxScroll the last one it may
	// have and page the number of blocks shown, as the last drawing found them.
	focus     int
	btn       int
	scroll    int
	maxScroll int
	page      int
	focused   bool
	// explained says that the application shows an explanation beside the form, so no info sign is drawn.
	explained bool
	pinned    map[SectionID]bool
	problems  map[FieldID][]FormProblem
	other     []FormProblem
	warnings  map[FieldID][]FormWarning
	warnOther []FormWarning
	open      bool
	pick      int
	// values is the part of the open list in sight, which moves only as far as the mark needs, and listRows
	// how many it showed.
	values   wheelView
	listRows int
	// away says that the form was scrolled from the focused field and shows the lines from scroll on, wheeled that
	// the wheel or the scroll bar did it, which may start at any line; seen is what the last drawing showed.
	away    bool
	wheeled bool
	seen    formWindow
	// peek is a section without a field that takes input, shown while the focus stays in another one, and single
	// says that the last drawing showed only one section.
	peek   SectionID
	single bool
	// stops are, in a form in which no field takes input, the lines its scroll positions start on, and lastLine that
	// of the scroll bar at the end of the fields, as the last drawing found them.
	stops    []int
	lastLine int
	// hintGives lets the hint of the focused field give way to the height while a layout is drawn.
	hintGives bool
	// cal says that the calendar of the focused date field is open, on the day calDay.
	cal     bool
	calDay  time.Time
	capture bool
	// outside is FormSpec.CloseOutside, clickFocuses FormSpec.ClickFocuses.
	outside, clickFocuses bool
	// creates is FormSpec.Creates, buttonsBelow FormSpec.ButtonsBelow.
	creates, buttonsBelow bool
	own                   FieldLook // FormSpec.FieldLook, see look
	// lastEnter is FormSpec.Finish, above FormSpec.Above, scrolls FormSpec.Scrolls and compact FormSpec.Compact.
	lastEnter        ActionID
	above            func(Styles, int, int) []string
	scrolls, compact bool
	// brief leaves the notes and offers of the fields without the focus out while a layout is drawn.
	brief bool
	// apply is FormSpec.Apply, and reporting says that it runs.
	apply     func(FieldID, FormValue) []FormProblem
	reporting bool
	// saving are the sections of a form of Settings whose values wait for a save although apply is set, and shown is
	// the part of the form it shows, nil for all of it.
	saving map[SectionID]bool
	shown  *formShown
	// window says that the form stands in a window: a WindowStack holds it or Overlay drew it.
	window bool
	// beforeGives lets the last saved value below a changed one give way to the height while a layout is drawn.
	beforeGives bool
	// jumped is the field the last click on the number of changes went to, empty once the focus moved on.
	jumped FieldID
	// asked says that the fields hold the values of a reported save.
	asked bool
	// tokens numbers the requests of the path fields, load is the one the application has not taken yet.
	tokens uint64
	load   *PathLoad
	// areaRoom bounds the rows of the focused text area where it does not fit the height, 0 for no bound.
	areaRoom int
	// wide is the width View was asked for, of which settings take a part.
	wide int
	// docs hold the value each field shows, for the selection with the mouse.
	docs []selDoc
}

// NewForm checks spec and returns the form with the focus on its first field that takes input. Where no
// field takes input, the focus is on the first button, or nowhere without buttons, and the fields scroll. It
// rejects a form without a field, a field or section without ID or title, an ID with a control
// character or listed twice, an unknown kind, a label-less field, a value that does not fit its kind, a text
// with a control character, a masked field handed a value, a choice field without choices or with a value
// that is none of them, choices on another kind, a section that holds no field or that a field names without
// it being declared, a date field with a text, a choice, DateField members on another kind, bounds in the
// wrong order or a value outside them, a form that mixes fields with and without section, and a key that
// names no action of the key table or that two form keys share, and a button without label, with an action that
// is no action of the key table or that another button has, or with a key that moves in the form (every form
// key but save and back), and a status on a field of another kind, with another style or with a control
// character, and Apply together with Creates or a button for save. The fields stand in the order of their sections.
func NewForm(spec FormSpec, keys *Keymap, text Translator) (*Form, error) {
	if keys == nil || text == nil {
		return nil, errors.New("the form needs a key table and a translator")
	}
	if err := checkSpec(spec, keys); err != nil {
		return nil, err
	}
	k := spec.Keys
	f := &Form{keys: k, table: keys, text: text, sections: slices.Clone(spec.Sections),
		buttons: orderButtons(spec.Buttons, k), title: spec.Title, lead: spec.Lead, outside: spec.CloseOutside, clickFocuses: spec.ClickFocuses,
		creates: spec.Creates, buttonsBelow: spec.ButtonsBelow, own: spec.FieldLook, apply: spec.Apply,
		lastEnter: spec.Finish, above: spec.Above, scrolls: spec.Scrolls, compact: spec.Compact, bar: barButtons(spec), btn: -1, focused: true, pinned: map[SectionID]bool{}, problems: map[FieldID][]FormProblem{}, focus: -1}
	f.fields = newFields(spec)
	f.wirePaths()
	f.wireTags()
	f.focus = f.firstTaking()
	if f.focus < 0 {
		// Nothing takes input: the first button has the focus, and the fields scroll.
		f.maxScroll = len(f.fields)
		if len(f.buttons) > 0 {
			f.btn = f.buttonAt(spec.Buttons[0].Action)
		}
	}
	if l := f.pathLine(); l != nil {
		l.refresh()
	}
	return f, nil
}

// checkSpec is the check of NewForm and Rebuild: it joins every reason spec is no form under keys.
func checkSpec(spec FormSpec, keys *Keymap) error {
	var errs []error
	k := spec.Keys
	named := []struct {
		name string
		id   ActionID
	}{{"up", k.Up}, {"down", k.Down}, {"next", k.Next}, {"prev", k.Prev}, {"page up", k.PageUp},
		{"page down", k.PageDown}, {"left", k.Left}, {"right", k.Right}, {"first", k.First}, {"last", k.Last},
		{"enter", k.Enter}, {"toggle", k.Toggle}, {"save", k.Save}, {"back", k.Back}}
	if k.Info != "" {
		named = append(named, struct {
			name string
			id   ActionID
		}{"info", k.Info})
	}
	if err := spec.FieldLook.check(); err != nil {
		errs = append(errs, err)
	}
	if spec.Finish != "" && !keys.known(spec.Finish) {
		errs = append(errs, fmt.Errorf("finish %q is no action of the key table", spec.Finish))
	}
	toggles := slices.ContainsFunc(spec.Fields, func(f FormField) bool { return f.Kind == FieldChoice || f.Kind == FieldMultiple })
	used := map[ActionID]string{}
	for _, n := range named {
		if n.id == "" && (n.name == "save" && spec.Apply != nil || n.name == "toggle" && !toggles) {
			continue
		}
		if !keys.known(n.id) {
			errs = append(errs, fmt.Errorf("form key %s %q is no action of the key table", n.name, n.id))
		}
		if other, dup := used[n.id]; dup && n.id != "" {
			errs = append(errs, fmt.Errorf("form keys %s and %s are both %q", other, n.name, n.id))
		}
		used[n.id] = n.name
	}
	if spec.Apply != nil && spec.Creates {
		errs = append(errs, errors.New("a form for a new entry is saved as a whole, so it takes no Apply"))
	}
	badID := func(id string) bool { return id == "" || strings.IndexFunc(id, unicode.IsControl) >= 0 }
	order := map[SectionID]int{}
	for i, s := range spec.Sections {
		switch _, dup := order[s.ID]; {
		case badID(string(s.ID)):
			errs = append(errs, fmt.Errorf("section %q: an ID is not empty and holds no control character", s.ID))
		case dup:
			errs = append(errs, fmt.Errorf("section %q is listed twice", s.ID))
		}
		order[s.ID] = i
		switch {
		case s.Title == "" && s.TitleText == "":
			errs = append(errs, fmt.Errorf("section %q has no title", s.ID))
		case s.Title != "" && s.TitleText != "":
			errs = append(errs, fmt.Errorf("section %q has both a title and a title text", s.ID))
		}
	}
	moving := map[ActionID]bool{k.Up: true, k.Down: true, k.Next: true, k.Prev: true, k.PageUp: true, k.PageDown: true,
		k.Left: true, k.Right: true, k.First: true, k.Last: true, k.Enter: true, k.Toggle: true}
	pressed := map[ActionID]bool{}
	for i, b := range spec.Buttons {
		switch {
		case !keys.known(b.Action):
			errs = append(errs, fmt.Errorf("button %d: %q is no action of the key table", i, b.Action))
		case moving[b.Action]:
			errs = append(errs, fmt.Errorf("button %d: %q is a key that moves in the form", i, b.Action))
		case pressed[b.Action]:
			errs = append(errs, fmt.Errorf("button %d: action %q is on another button", i, b.Action))
		}
		if spec.Apply != nil && b.Action == k.Save {
			errs = append(errs, fmt.Errorf("button %d: a form with Apply has nothing to save", i))
		}
		if k.Info != "" && b.Action == k.Info {
			errs = append(errs, fmt.Errorf("button %d: %q is the info key of the form", i, b.Action))
		}
		pressed[b.Action] = true
		if b.Label == "" {
			errs = append(errs, fmt.Errorf("button %d has no label", i))
		}
	}
	if len(spec.Fields) == 0 {
		errs = append(errs, errors.New("the form has no field"))
	}
	seen := map[FieldID]bool{}
	filled := map[SectionID]bool{}
	for _, f := range spec.Fields {
		switch {
		case badID(string(f.ID)):
			errs = append(errs, fmt.Errorf("field %q: an ID is not empty and holds no control character", f.ID))
		case seen[f.ID]:
			errs = append(errs, fmt.Errorf("field %q is listed twice", f.ID))
		}
		seen[f.ID] = true
		if _, ok := order[f.Section]; f.Section != "" && !ok {
			errs = append(errs, fmt.Errorf("field %q: section %q is not declared", f.ID, f.Section))
		}
		if (f.Section == "") != (len(spec.Sections) == 0) {
			errs = append(errs, fmt.Errorf("field %q: either every field stands in a declared section or none does", f.ID))
		}
		filled[f.Section] = true
		switch {
		case f.Label == "" && f.LabelText == "":
			errs = append(errs, fmt.Errorf("field %q has no label", f.ID))
		case f.Label != "" && f.LabelText != "":
			errs = append(errs, fmt.Errorf("field %q has both a label and a label text", f.ID))
		}
		if f.More && f.Kind == FieldReadOnly {
			errs = append(errs, fmt.Errorf("field %q: a read-only field never has the focus, so it takes no More", f.ID))
		}
		errs = append(errs, fieldErrors(f, f.Value)...)
		errs = append(errs, statusErrors(f, f.Status)...)
	}
	for _, s := range spec.Sections {
		if !filled[s.ID] {
			errs = append(errs, fmt.Errorf("section %q holds no field", s.ID))
		}
	}
	return errors.Join(errs...)
}

// newFields are the fields of spec in the order of their sections, each holding its value as the first one.
func newFields(spec FormSpec) []formField {
	order := map[SectionID]int{}
	for i, s := range spec.Sections {
		order[s.ID] = i
	}
	fields := slices.Clone(spec.Fields)
	slices.SortStableFunc(fields, func(a, b FormField) int { return order[a.Section] - order[b.Section] })
	var out []formField
	for _, field := range fields {
		field.Choices = slices.Clone(field.Choices)
		field.Path.Priority = slices.Clone(field.Path.Priority)
		field.Offers = slices.Clone(field.Offers)
		ff := formField{FormField: field}
		ff.set(field.Value)
		ff.initial = ff.value()
		ff.asked = ff.initial
		out = append(out, ff)
	}
	return out
}

// fieldErrors are the reasons v cannot be the value of f.
func fieldErrors(f FormField, v FormValue) []error {
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("field %q: "+format, append([]any{f.ID}, args...)...))
	}
	if !f.Kind.known() {
		fail("unknown kind %q", f.Kind)
		return errs
	}
	choices := f.Kind == FieldChoice || f.Kind == FieldMultiple
	switch {
	case choices && len(f.Choices) == 0:
		fail("a choice field has choices")
	case !choices && len(f.Choices) > 0:
		fail("only a choice field has choices")
	case choices && v.Text != "":
		fail("a choice field holds no text")
	case f.Kind != FieldChoice && v.Choice != "":
		fail("only a choice field holds one choice")
	case f.Kind != FieldMultiple && len(v.Selected) > 0:
		fail("only a multiple choice field holds selected choices")
	case f.Kind.secret() && v.Text != "":
		// The form draws the field; a value it holds could reach the screen, so it never holds a stored one.
		fail("a masked field is handed no value; Stored says it has one")
	case !f.Kind.secret() && f.Stored:
		fail("only a masked field is stored")
	case f.Kind != FieldChoice && f.KeepOpen:
		fail("only a choice field keeps its list open")
	case f.Kind != FieldTags && len(v.Tags) > 0:
		fail("only a tag field holds tags")
	case f.Kind == FieldTags && v.Text != "":
		fail("a tag field holds entries, no text")
	case f.Kind != FieldTextArea && f.Rows != 0:
		fail("only a text area has rows")
	case f.Rows < 0:
		fail("rows are not negative")
	case f.Kind != FieldTags && f.Suggest != nil:
		fail("only a tag field has suggestions")
	case f.Kind != FieldDate && !v.Time.IsZero():
		fail("only a date field holds a time")
	case f.Kind != FieldDate && f.Date.set():
		fail("only a date field has date settings")
	case f.Kind == FieldDate && v.Text != "":
		fail("a date field holds a time, no text")
	case f.Kind != FieldTextArea && strings.IndexFunc(v.Text, unicode.IsControl) >= 0:
		fail("a one-line value holds no control character")
	}
	for i, tag := range v.Tags {
		if tag == "" || slices.Contains(v.Tags[:i], tag) {
			fail("tag %q is empty or listed twice", tag)
		}
	}
	for _, e := range pathErrors(f) {
		fail("%s", e)
	}
	for _, e := range offerErrors(f) {
		fail("%s", e)
	}
	if f.Kind == FieldDate {
		d := f.Date
		if !d.Min.IsZero() && !d.Max.IsZero() && d.norm(d.Min).After(d.norm(d.Max)) {
			fail("the earliest value is after the latest")
		}
		if !v.Time.IsZero() && d.bound(d.norm(v.Time)) != dateOK {
			fail("the value is outside the bounds of the field")
		}
	}
	ids := map[ChoiceID]bool{}
	for _, c := range f.Choices {
		switch {
		case c.ID == "" || strings.IndexFunc(string(c.ID), unicode.IsControl) >= 0:
			fail("choice %q: an ID is not empty and holds no control character", c.ID)
		case ids[c.ID]:
			fail("choice %q is listed twice", c.ID)
		}
		ids[c.ID] = true
		if p := c.problem(); p != "" {
			fail("choice %q %s", c.ID, p)
		}
	}
	if v.Choice != "" && !ids[v.Choice] {
		fail("value %q is no choice of the field", v.Choice)
	}
	picked := map[ChoiceID]bool{}
	for _, id := range v.Selected {
		switch {
		case !ids[id]:
			fail("selected %q is no choice of the field", id)
		case picked[id]:
			fail("selected %q is listed twice", id)
		}
		picked[id] = true
	}
	return errs
}

// set makes v the value of the field.
func (f *formField) set(v FormValue) {
	f.line.secret = f.Kind.secret()
	f.line.multiline, f.line.list = f.Kind == FieldTextArea, f.Kind == FieldTags
	f.line.reset(v.Text)
	f.tags, f.top, f.offer = slices.Clone(v.Tags), 0, 0
	if f.Kind == FieldDate {
		f.date, f.issue = time.Time{}, dateOK
		if !v.Time.IsZero() {
			f.date = f.Date.norm(v.Time)
			f.line.reset(f.Date.format(f.date))
		}
	}
	f.choice = 0
	for i, c := range f.Choices {
		if c.ID == v.Choice {
			f.choice = i
		}
	}
	f.ticked = make([]bool, len(f.Choices))
	for i, c := range f.Choices {
		f.ticked[i] = slices.Contains(v.Selected, c.ID)
	}
}

func (f *formField) value() FormValue {
	switch f.Kind {
	case FieldChoice:
		return FormValue{Choice: f.Choices[f.choice].ID}
	case FieldMultiple:
		var out []ChoiceID
		for i, on := range f.ticked {
			if on {
				out = append(out, f.Choices[i].ID)
			}
		}
		return FormValue{Selected: out}
	}
	if f.Kind == FieldDate {
		return FormValue{Time: f.date}
	}
	if f.Kind == FieldTags {
		return FormValue{Tags: f.entries()}
	}
	return FormValue{Text: f.line.String()}
}

// hasValue reports whether the field holds more than a fresh field: text, a stored or typed secret, a choice
// other than the first or a ticked value.
func (f *formField) hasValue() bool {
	switch f.Kind {
	case FieldChoice:
		return f.choice > 0
	case FieldMultiple:
		return slices.Contains(f.ticked, true)
	case FieldMasked, FieldMaskedBlock:
		return f.Stored || len(f.line.runes) > 0
	case FieldTags:
		return len(f.tags) > 0 || len(f.line.runes) > 0
	}
	return len(f.line.runes) > 0
}

func (f *Form) index(id FieldID) int {
	for i, field := range f.fields {
		if field.ID == id {
			return i
		}
	}
	return -1
}

func (f *Form) section(id SectionID) (FormSection, bool) {
	for _, s := range f.sections {
		if s.ID == id {
			return s, true
		}
	}
	return FormSection{}, false
}

// closed reports whether the fields of a section are folded away.
func (f *Form) closed(id SectionID) bool {
	s, ok := f.section(id)
	if !ok || !s.Advanced || f.pinned[id] {
		return false
	}
	for i := range f.fields {
		field := &f.fields[i]
		if field.Section == id && (i == f.focus || field.hasValue() || len(f.problems[field.ID]) > 0 || len(f.warnings[field.ID]) > 0 || field.issue != dateOK) {
			return false
		}
	}
	return true
}

// takes reports whether the field at i can have the focus.
func (f *Form) takes(i int) bool {
	return f.fields[i].Kind != FieldReadOnly && !f.closed(f.fields[i].Section) && !f.hides(i)
}

func (f *Form) firstTaking() int {
	for i := range f.fields {
		if f.takes(i) {
			return i
		}
	}
	for i := range f.fields {
		if f.fields[i].Kind != FieldReadOnly {
			return i
		}
	}
	return -1
}

// step moves the focus to the next field that takes input in direction by and reports whether there is one.
func (f *Form) step(by int) bool {
	for i := f.focus + by; i >= 0 && i < len(f.fields); i += by {
		if f.takes(i) {
			f.setFocus(i)
			return true
		}
	}
	return false
}

// wrap moves the focus like step but through the fields that take input and then the buttons, and continues at
// the other end, so tab and shift+tab cycle through all of them; a lone stop keeps the focus.
func (f *Form) wrap(by int) {
	stops, at := f.tabStops()
	if len(stops) < 2 || at < 0 {
		return
	}
	f.stopAt(stops[((at+by)%len(stops)+len(stops))%len(stops)])
}

// tabStops are the places tab leads to, a field index or -1-j for button j, and at is that of the focus, -1 for none.
func (f *Form) tabStops() (stops []int, at int) {
	at = -1
	for i := range f.fields {
		if f.takes(i) {
			if f.fieldFocused(i) {
				at = len(stops)
			}
			stops = append(stops, i)
		}
	}
	for _, j := range f.shownButtons() {
		if j == f.btn {
			at = len(stops)
		}
		stops = append(stops, -1-j)
	}
	return stops, at
}

// stopAt gives the focus to a stop of tabStops.
func (f *Form) stopAt(stop int) {
	if stop >= 0 {
		f.setFocus(stop)
		return
	}
	f.commitTags()
	f.open, f.capture, f.cal, f.btn = false, false, false, -1-stop
}

func (f *Form) setFocus(i int) {
	moved := i != f.focus || f.btn >= 0
	if moved {
		f.open, f.capture, f.cal, f.jumped = false, false, false, ""
	}
	if moved {
		f.seen = formWindow{}
	}
	f.unpeek()
	if moved {
		f.commitTags()
	}
	// A field left with a selection would have the next typed character replace it unseen.
	if moved && f.focus >= 0 && f.focus < len(f.fields) && i != f.focus {
		f.fields[f.focus].line.marked = false
	}
	if f.focus >= 0 && f.focus < len(f.fields) {
		f.fields[f.focus].offer = 0
	}
	f.focus, f.btn, f.away = i, -1, false
	if l := f.suggesting(); moved && l != nil {
		l.refresh()
	}
}

// onButton reports whether a button on screen has the focus.
func (f *Form) onButton() bool { return f.btn >= 0 && slices.Contains(f.shownButtons(), f.btn) }

// fieldFocused reports whether field i has the focus, which no field has while a button does.
func (f *Form) fieldFocused(i int) bool { return i == f.focus && !f.onButton() }

// SetFocused says whether the form has the focus. Without it View draws no sign of the focus: no marker,
// accent, frame, cursor or hint at the focused field, no mark at its section and no focus on a button, so
// only one focus shows on screen. The focused field or button stays, as do an open list of values, the calendar and what is typed,
// and the form takes keys, clicks and paste as before, unless FormSpec.ClickFocuses is set, where a click
// then only gives the form the focus. A click or key the form reports as handled, or with an action, is
// the application's cue to give the form the focus; the form never does it itself.
// Overlay always draws the focus. A new form has the focus. The application sets it when the focus enters or
// leaves the form. With FormSpec.Apply, SetFocused(false) also confirms a text typed into the focused field, so the
// application calls it too before it closes or replaces the form.
func (f *Form) SetFocused(on bool) {
	f.focused = on
	if !on {
		f.report(true)
	}
}

// SetExplained says that the application shows an explanation of the focused field beside the form. While it
// is on, the form draws no info sign. The default is off.
func (f *Form) SetExplained(on bool) { f.explained = on }

// showsFocus reports whether View draws field i as focused.
func (f *Form) showsFocus(i int) bool { return f.focused && f.fieldFocused(i) }

// FocusedButton is the action of the button with the focus; false while a field has it.
func (f *Form) FocusedButton() (ActionID, bool) {
	if !f.onButton() {
		return "", false
	}
	return f.button(f.btn).Action, true
}

// Focused is the ID of the field with the focus, empty where no field takes input.
func (f *Form) Focused() FieldID {
	if f.focus < 0 {
		return ""
	}
	return f.fields[f.focus].ID
}

// Focus gives the focus to the field id and opens its section; false for a field that cannot take it.
func (f *Form) Focus(id FieldID) bool {
	defer f.report(false)
	i := f.index(id)
	if i < 0 || f.fields[i].Kind == FieldReadOnly {
		return false
	}
	if s := f.fields[i].Section; f.closed(s) {
		f.pinned[s] = true
	}
	f.setFocus(i)
	return true
}

// Input is the input focus the form reads keys in: key capture while a key is taken, text in a text or masked
// field, navigation otherwise. The application switches the mouse off while a key is taken.
func (f *Form) Input() InputFocus {
	switch {
	case f.capture:
		return InputKeyCapture
	case !f.open && !f.cal && !f.onButton() && f.focus >= 0 && (f.fields[f.focus].Kind.typed() || f.fields[f.focus].Kind == FieldMaskedBlock):
		return InputText
	}
	return InputNavigation
}

// Capturing reports whether the key field with the focus waits for a key.
func (f *Form) Capturing() bool { return f.capture }

// Open reports whether the list of values of the focused choice field is open.
func (f *Form) Open() bool { return f.open }

// Unfolded reports whether the list of values or the calendar of the focused field is open. Either closes at a
// click beside it, so while it is open the application hands Click the result of every click before
// anything else reads it, wherever on the screen it lies and also where only MouseResult.Missed is set. A
// WindowStack does so for a form in a window.
func (f *Form) Unfolded() bool { return f.open || f.cal }

// foldAway closes the open list of values or calendar where r hit none of its own targets, and reports whether
// it did.
func (f *Form) foldAway(r MouseResult) bool {
	if !f.Unfolded() || slices.ContainsFunc([]string{formPanelRef, formOptionRef, formDayRef, formCalBtnRef},
		func(ref string) bool { return strings.HasPrefix(r.Item, ref) }) {
		return false
	}
	f.open, f.cal = false, false
	return true
}

// Values are the values of every field by ID, each a copy. A masked field holds what was typed; empty keeps
// a stored value. A date holds its last valid value while its text is not one, which the save key refuses.
func (f *Form) Values() map[FieldID]FormValue {
	out := make(map[FieldID]FormValue, len(f.fields))
	for i := range f.fields {
		out[f.fields[i].ID] = f.fields[i].value()
	}
	return out
}

// SecretBytes is the text of a masked or masked block field as UTF-8 in a new slice that the caller owns and
// may overwrite. It is nil for an unknown field and for one that is not masked.
func (f *Form) SecretBytes(id FieldID) []byte {
	i := f.index(id)
	if i < 0 || !f.fields[i].Kind.secret() {
		return nil
	}
	return f.fields[i].line.bytes()
}

// WipeSecrets overwrites the text of every masked and masked block field the form holds and empties them. Call
// it once the secrets are read. Stored stays as it was.
func (f *Form) WipeSecrets() {
	for i := range f.fields {
		if f.fields[i].Kind.secret() {
			f.fields[i].line.clear()
		}
	}
}

// SetValue gives the field id a new value, such as the summary of a list after its editor, under the rules of
// NewForm, and retires the problems of the field. With FormSpec.Apply it is the value in force, so it is not reported.
func (f *Form) SetValue(id FieldID, v FormValue) error {
	i := f.index(id)
	if i < 0 {
		return fmt.Errorf("field %q is no field of the form", id)
	}
	if err := errors.Join(fieldErrors(f.fields[i].FormField, v)...); err != nil {
		return err
	}
	f.fields[i].set(v.clone())
	f.changed(i)
	if !f.saves(i) {
		f.fields[i].inForce()
	}
	return nil
}

// Changed reports whether a value differs from the one the form opened with or MarkSaved took as saved, a masked
// field was typed in or a date holds a text that is no value; leaving a changed form asks first. A read-only field
// never counts, and nothing does with FormSpec.Apply, where no value waits for a save.
func (f *Form) Changed() bool {
	return len(f.changes()) > 0
}

// SetLead replaces the lead; values, focus and an open list of values stay.
func (f *Form) SetLead(id TextID) { f.lead = id }

// SetProblems shows the problems of a refused save: each under its field, one without a field above the
// form. A section with a problem opens, the focus goes to the first field with one, and a problem stays until
// its field changes. Every value stays as it was typed.
func (f *Form) SetProblems(problems []FormProblem) {
	f.problems, f.other = map[FieldID][]FormProblem{}, nil
	first := -1
	for _, p := range problems {
		i := f.index(p.Field)
		if i < 0 {
			f.other = append(f.other, p)
			continue
		}
		f.problems[p.Field] = append(f.problems[p.Field], p)
		if first < 0 && f.fields[i].Kind != FieldReadOnly {
			first = i
		}
	}
	if first >= 0 {
		f.setFocus(first)
	}
}

// SetWarnings replaces all warnings. A warning stands under its field until the application changes it: a
// change of the field, SetProblems, the focus and the save key leave it alone. A section with a warning stays
// open.
func (f *Form) SetWarnings(warnings []FormWarning) {
	f.warnings, f.warnOther = map[FieldID][]FormWarning{}, nil
	for _, w := range warnings {
		if f.index(w.Field) < 0 {
			f.warnOther = append(f.warnOther, w)
			continue
		}
		f.warnings[w.Field] = append(f.warnings[w.Field], w)
	}
}

func (f *Form) changed(i int) {
	f.unpeek()
	f.away = false
	f.fields[i].edited = true
	f.fields[i].pending, f.fields[i].confirmed = true, false
	delete(f.problems, f.fields[i].ID)
	if f.fields[i].Kind == FieldDate {
		f.fields[i].recheck()
	}
}

// Update handles a key while the form has the focus. act is Keys.Save where the save key was pressed, from any
// field, Keys.Enter where enter was pressed on a list field, whose editor the application opens, and the action of
// a button where its key or enter on the focused button was pressed. handled is false for a key the form leaves
// to the application: back, which leads to the leave question where Changed says so and is reported as act
// Keys.Back, up above the first field, which leads to the zone above, and every key it does not read. Tab and
// shift+tab cycle through the fields and the buttons and are always handled. The key of a button gives its
// action; while a button has the focus, typing changes no field and up and down stay on it.
func (f *Form) Update(msg tea.KeyPressMsg) (act ActionID, handled bool) {
	defer f.report(false)
	f.settle()
	if f.capture {
		f.capture = false
		if f.table.Is(msg, f.keys.Back, InputKeyCapture) {
			return "", true
		}
		if _, ok := f.table.Match(msg, InputKeyCapture); ok {
			return "", false
		}
		field := &f.fields[f.focus]
		field.line.reset(KeyName(msg))
		f.changed(f.focus)
		return "", true
	}
	focus := f.Input()
	k := f.keys
	for _, id := range []ActionID{k.Save, k.Back, k.Enter, k.Toggle, k.Up, k.Down, k.Next, k.Prev, k.Left, k.Right,
		k.First, k.Last, k.PageUp, k.PageDown} {
		if f.table.Is(msg, id, focus) {
			return f.Act(id)
		}
	}
	for _, b := range f.buttons {
		if f.table.Is(msg, b.Action, focus) {
			return f.Act(b.Action)
		}
	}
	if focus == InputText && f.hidden() && f.editsText(msg) {
		f.reveal()
		return "", true
	}
	if focus == InputText && f.fields[f.focus].Kind == FieldMaskedBlock && f.editBlock(msg) {
		return "", true
	}
	if focus == InputText && f.fields[f.focus].Kind != FieldMaskedBlock {
		field := &f.fields[f.focus]
		if field.Kind == FieldTags && f.removeLast(msg) {
			return "", true
		}
		handled, changed := field.line.edit(msg, field.Kind == FieldMasked, f.table)
		if handled {
			f.unpeek()
			f.away, field.offer = false, 0
		}
		if changed {
			f.changed(f.focus)
			f.splitTags()
		}
		if handled {
			return "", true
		}
	}
	// A key of the application on a field out of sight only brings it into sight.
	if id, ok := f.table.Match(msg, focus); ok && f.table.actsOnEntry(id) && f.hidden() {
		f.reveal()
		return "", true
	}
	return "", false
}

// editsText reports whether msg changes, selects or copies in the focused text other than by typing or pasting.
func (f *Form) editsText(msg tea.KeyPressMsg) bool {
	name := KeyName(msg)
	if _, _, selected := f.fields[f.focus].line.selection(); name == copyKey || name == cutKey {
		return selected
	}
	_, selects := lineSelects[name]
	_, edits := lineEditOf(msg)
	return selects || edits || name == selectAllKey || name == undoKey || name == redoKey
}

// editBlock applies a key press to the focused block field: backspace and delete clear it, typed text is
// appended.
func (f *Form) editBlock(msg tea.KeyPressMsg) bool {
	field := &f.fields[f.focus]
	switch {
	case (msg.Code == tea.KeyBackspace || msg.Code == tea.KeyDelete) && msg.Mod == 0:
		field.line.reset("")
		f.changed(f.focus)
		return true
	case msg.Text != "" && msg.Mod&^tea.ModShift == 0:
		f.addToBlock(msg.Text, false)
		return true
	}
	return false
}

// addToBlock puts text into the focused block field, replacing the value or appending to it. It is refused
// whole, with the reason under the field, for a character other than line break and tab or a value over
// the limit; the value then stays as it was. It reports whether the text changed the field.
func (f *Form) addToBlock(text string, replace bool) bool {
	f.away = false // the field comes into view, with the problem of a refused text
	field := &f.fields[f.focus]
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if !utf8.ValidString(text) || strings.IndexFunc(text, func(r rune) bool { return r != '\n' && r != '\t' && unicode.IsControl(r) }) >= 0 {
		f.problems[field.ID] = []FormProblem{{Cause: f.text.Lookup(TextFormBlockBadChar), NextStep: f.text.Lookup(TextFormBlockBadCharNext)}}
		return false
	}
	if text == "" {
		return false
	}
	size := len(text)
	if !replace {
		size += field.line.byteLen()
	}
	if size > maxBlockBytes {
		f.problems[field.ID] = []FormProblem{{Cause: f.text.Lookup(TextFormBlockTooLong, maxBlockBytes>>10), NextStep: f.text.Lookup(TextFormBlockTooLongNext)}}
		return false
	}
	// The block is edited in place, so no string of the whole secret is built.
	if replace {
		field.line.clear()
	}
	field.line.move(len(field.line.runes))
	field.line.put([]rune(text))
	f.changed(f.focus)
	return true
}

// Paste puts pasted text into the focused text or masked field at its cursor, cleaned as a text line cleans
// it. In a block field it replaces the whole value, or is refused whole, and reports true for both.
func (f *Form) Paste(text string) bool {
	f.settle()
	if f.focus < 0 {
		return false
	}
	field := &f.fields[f.focus]
	if field.Kind == FieldMaskedBlock {
		if f.btn >= 0 || f.open || f.cal || f.capture {
			return false
		}
		f.addToBlock(text, true)
		return true
	}
	if f.btn >= 0 || f.open || f.capture || !field.Kind.typed() || !field.line.insert(text) {
		return false
	}
	field.offer = 0
	f.changed(f.focus)
	f.splitTags()
	return true
}

// Act runs one of the form keys or the action of a button as its key does, for a click or a command that
// stands for the key, and reports as Update does. Enter on a focused button runs the action of that button and
// nothing more, back included: act is Keys.Back with handled false.
func (f *Form) Act(id ActionID) (act ActionID, handled bool) {
	// An action of the application and up above the first field lead away from what was typed.
	defer func() { f.report(act != "" || id == f.keys.Up && !handled) }()
	f.settle()
	k := f.keys
	if id == "" {
		return "", false
	}
	if f.focus < 0 {
		return f.actReadOnly(id)
	}
	if f.hidden() {
		// A key that acts on a field out of sight only brings it into sight, a key that moves goes on from it.
		switch marked := f.markedOffer(); {
		case id == k.Enter || id == k.Toggle || id == k.Next && (f.canComplete() || marked != nil && !marked.offerHeld()):
			f.reveal()
			return "", true
		case f.wheeled && slices.Contains([]ActionID{k.Up, k.Down, k.PageUp, k.PageDown, k.Next, k.Prev, k.Left, k.Right, k.First, k.Last}, id):
			f.reveal()
		}
	}
	field := &f.fields[f.focus]
	switch id {
	case k.Up, k.Down:
	case k.PageUp, k.PageDown:
		// The keys between sections go on from the one shown.
		f.away = f.away && f.peek != ""
	default:
		f.unpeek()
		f.away = false
	}
	if f.cal {
		return f.calendarAct(id)
	}
	if f.btn >= 0 {
		switch id {
		case k.Enter:
			id = f.button(f.btn).Action
		case k.Up, k.Down, k.PageUp, k.PageDown:
			return "", true
		case k.Left, k.Right, k.First, k.Last, k.Toggle:
			// These act on the value of a field, which a button has not got.
			return "", false
		}
	}
	if f.open {
		switch id {
		case k.Up:
			f.values.follow()
			f.pick = max(f.pick-1, 0)
		case k.Down:
			f.values.follow()
			f.pick = min(f.pick+1, len(field.Choices)-1)
		case k.Enter:
			if !f.values.reveal(f.pick, f.listRows) {
				f.choose(f.pick)
			}
		case k.Back:
			f.open = false
		}
		return "", true
	}
	switch id {
	case k.Save:
		f.commitTags()
		if f.apply != nil && (!f.confirm() || !f.Changed()) {
			return "", true
		}
		// A date with a text that is no value is not saved as the value before it.
		refused := false
		for i := range f.fields {
			if f.fields[i].issue != dateOK && f.saves(i) {
				if !refused {
					f.setFocus(i)
				}
				f.fields[i].refused, refused = true, true
			}
		}
		if refused {
			return "", true
		}
		f.noteSave()
		return k.Save, true
	case k.Back:
		return k.Back, false
	case k.Enter:
		if marked := f.markedOffer(); marked != nil {
			f.takeOffer(marked.offer - 1)
			return "", true
		}
		kind := field.Kind
		if f.lastEnter != "" && kind == FieldTextArea {
			kind = FieldText
		}
		switch kind {
		case FieldChoice:
			f.open, f.pick, f.values = true, field.choice, wheelView{}
		case FieldKey:
			f.capture = true
		case FieldList:
			return k.Enter, true
		case FieldDate:
			f.openCalendar()
		case FieldMaskedBlock:
			f.addToBlock("\n", false)
		case FieldTextArea:
			if field.line.insert("\n") {
				f.changed(f.focus)
			}
		case FieldTags:
			if f.addTyped() {
				return "", true
			}
			fallthrough
		default:
			if !f.confirm() {
				return "", true
			}
			if !f.step(1) && f.lastEnter != "" {
				return f.lastEnter, true
			}
		}
	case k.Toggle:
		if field.Kind == FieldChoice {
			return f.Act(k.Enter)
		}
		if field.Kind != FieldMultiple {
			return "", false
		}
		field.ticked[field.cursor] = !field.ticked[field.cursor]
		f.changed(f.focus)
	case k.Up:
		if f.peek == "" && (f.enterOffers(false) || f.areaMove(-1)) {
			return "", true
		}
		if f.peek == "" && f.pathMove(-1) {
			f.away = false
			return "", true
		}
		return "", f.scrollHidden(-1) || f.move(-1)
	case k.Prev:
		f.wrap(-1)
	case k.Down:
		if f.peek == "" && (f.markedOffer() == nil && f.areaMove(1) || f.enterOffers(true)) {
			return "", true
		}
		if f.peek == "" && f.pathMove(1) {
			f.away = false
		} else if !f.scrollHidden(1) {
			f.move(1)
		}
	case k.Next:
		if marked := f.markedOffer(); marked != nil && !marked.offerHeld() {
			f.takeOffer(marked.offer - 1)
		} else if !f.complete() {
			f.wrap(1)
		}
	case k.Left, k.Right:
		by := 1
		if id == k.Left {
			by = -1
		}
		if field.offer > 0 {
			field.offer = max(min(field.offer+by, len(field.Offers)), 1)
			return "", true
		}
		switch field.Kind {
		case FieldChoice:
			// Handled without effect, so a slip neither changes the value nor leaves the field.
		case FieldMultiple:
			field.cursor = wrap(field.cursor+by, len(field.Choices))
		case FieldText, FieldMasked, FieldDate, FieldPath, FieldTextArea, FieldTags:
			field.line.stepCursor(by)
		default:
			return "", false
		}
	case k.First, k.Last:
		if !field.Kind.typed() {
			return "", false
		}
		field.offer = 0
		op := editStart
		if id == k.Last {
			op = editEnd
		}
		field.line.move(field.line.target(op))
	case k.PageUp, k.PageDown:
		by := 1
		if id == k.PageUp {
			by = -1
		}
		return "", f.jumpSection(by)
	default:
		for _, b := range f.buttons {
			if b.Action == id {
				return id, true
			}
		}
		return "", false
	}
	return "", true
}

// actReadOnly is Act for a form in which no field takes input: up, down, page up and page down scroll the
// fields, up at the top is left to the application, and the buttons act as they do beside fields.
func (f *Form) actReadOnly(id ActionID) (ActionID, bool) {
	k := f.keys
	if f.onButton() && id == k.Enter {
		id = f.button(f.btn).Action
	}
	switch id {
	case k.Up:
		return "", f.scrollBy(-1)
	case k.Down:
		return "", f.scrollBy(1)
	case k.PageUp:
		return "", f.scrollBy(-max(f.page, 1))
	case k.PageDown:
		return "", f.scrollBy(max(f.page, 1))
	case k.Prev:
		f.wrap(-1)
		return "", true
	case k.Next:
		f.wrap(1)
		return "", true
	case k.Back:
		return k.Back, false
	}
	for _, b := range f.buttons {
		if b.Action == id {
			return id, true
		}
	}
	return "", false
}

// scrollBy moves the first shown field by n and stops at the ends; it is false only for a move up at the top.
func (f *Form) scrollBy(n int) bool {
	if n < 0 && f.scroll == 0 {
		return false
	}
	f.scroll = max(min(f.scroll+n, f.maxScroll), 0)
	return true
}

// choose gives the focused choice field its value j and closes the list, unless the field keeps it open. A refused
// value closes it in any case, because the list covers the problem below the field.
func (f *Form) choose(j int) {
	f.open = false
	field := &f.fields[f.focus]
	id := field.ID
	if field.choice != j {
		field.choice = j
		f.changed(f.focus)
	}
	taken := f.confirm()
	// Apply may have changed or rebuilt the form.
	if i := f.index(id); taken && i >= 0 && !f.saves(i) && i == f.focus && f.btn < 0 && f.fields[i].KeepOpen {
		f.open, f.pick = true, min(j, len(f.fields[i].Choices)-1)
		f.values.follow()
	}
}

// jumpSection goes to the section by places on from the one shown, as enterSection does.
func (f *Form) jumpSection(by int) bool {
	if len(f.sections) < 2 {
		return false
	}
	next := f.sectionAt(f.shownSection()) + by
	if next < 0 || next >= len(f.sections) {
		return true
	}
	return f.enterSection(f.sections[next].ID)
}

// enterSection opens the section id and gives the focus to its first field that takes input; a section without
// one is only shown.
func (f *Form) enterSection(id SectionID) bool {
	f.pinned[id] = true
	f.open = false // setFocus closes the list only on a move, and the first field may have the focus already
	for i := range f.fields {
		if f.fields[i].Section == id && f.fields[i].Kind != FieldReadOnly {
			f.setFocus(i)
			return true
		}
	}
	if f.focus >= 0 {
		f.peekAt(id, -1)
	}
	return true
}

// Click handles a click on a target the form drew, as the MouseMap of its targets reports it. A click on a
// field gives it the focus and types nothing; on a choice field it also opens the list of values, and on a
// list field it is enter. A double click on a key field starts taking a key, as enter does. A click on a tick
// box ticks its value, one on a value of the open list takes it, and one on a section goes to its first field.
// The calendar symbol of a date field gives the field the focus and opens its calendar, as enter does; a click
// on a day or a button of the open calendar does what its key does. While a list of values or the calendar is
// open, a click on none of its targets only closes it, on another field, a button, a section or outside the
// form alike: it takes no value and reports ("", true), which is no cue for the focus, and the next click acts; see Unfolded. A
// click on a button of the form gives its action, as its key does, and leaves the focus where it is. The info
// sign gives FormKeys.Info and changes nothing in the form. While the form lacks the focus a click acts as with it, which handled or an action tells the
// application to give the form the focus; with FormSpec.ClickFocuses it only moves the focus to the field,
// button or first field of the section clicked and reports ("", true), the info sign and the targets of the open
// list or calendar included.
func (f *Form) Click(r MouseResult) (act ActionID, handled bool) {
	defer f.report(false)
	if !r.Handled && !r.Missed || f.capture {
		return "", false
	}
	if f.foldAway(r) {
		return "", true
	}
	if !r.Handled {
		return "", false
	}
	if r.Zone == ZoneOutside {
		if !f.outside {
			return "", false
		}
		return f.Act(f.keys.Back)
	}
	if f.clickFocuses && !f.focused {
		return "", f.clickFocus(r.Item)
	}
	if f.cal {
		return f.calendarClick(r)
	}
	switch {
	case strings.HasPrefix(r.Item, formInfoRef):
		return f.keys.Info, f.keys.Info != ""
	case strings.HasPrefix(r.Item, formFieldRef):
		i := f.index(FieldID(strings.TrimPrefix(r.Item, formFieldRef)))
		if i < 0 || !f.takes(i) {
			return "", false
		}
		f.setFocus(i)
		switch kind := f.fields[i].Kind; {
		case kind == FieldChoice, kind == FieldList, kind == FieldKey && r.Double:
			return f.Act(f.keys.Enter)
		}
		return "", true
	case strings.HasPrefix(r.Item, formPathRef):
		return "", f.clickPath(r.Item)
	case strings.HasPrefix(r.Item, formChipRef):
		return "", f.clickChip(r.Item)
	case strings.HasPrefix(r.Item, formOfferRef):
		return "", f.clickOffer(r.Item)
	case strings.HasPrefix(r.Item, formTickRef):
		id, value, _ := strings.Cut(strings.TrimPrefix(r.Item, formTickRef), "\x00")
		i := f.index(FieldID(id))
		if i < 0 || !f.takes(i) {
			return "", false
		}
		for j, c := range f.fields[i].Choices {
			if string(c.ID) == value {
				f.setFocus(i)
				f.fields[i].cursor = j
				return f.Act(f.keys.Toggle)
			}
		}
	case strings.HasPrefix(r.Item, formPanelRef):
		return "", true
	case strings.HasPrefix(r.Item, formOptionRef):
		id, value, _ := strings.Cut(strings.TrimPrefix(r.Item, formOptionRef), "\x00")
		if !f.open || f.index(FieldID(id)) != f.focus {
			return "", false
		}
		for j, c := range f.fields[f.focus].Choices {
			if string(c.ID) == value {
				f.choose(j)
				return "", true
			}
		}
	case strings.HasPrefix(r.Item, formCalendarRef):
		i := f.index(FieldID(strings.TrimPrefix(r.Item, formCalendarRef)))
		if i < 0 || !f.takes(i) || f.fields[i].Kind != FieldDate {
			return "", false
		}
		f.setFocus(i)
		f.openCalendar()
		return "", true
	case strings.HasPrefix(r.Item, formButtonRef):
		j, err := strconv.Atoi(strings.TrimPrefix(r.Item, formButtonRef))
		if err != nil || j < 0 || j >= len(f.buttons)+len(f.bar) {
			return "", false
		}
		return f.Act(f.button(j).Action)
	case r.Item == formChangesRef:
		return "", f.nextChange()
	case strings.HasPrefix(r.Item, formSectionRef):
		id := SectionID(strings.TrimPrefix(r.Item, formSectionRef))
		if _, ok := f.section(id); ok {
			return "", f.enterSection(id)
		}
	}
	return "", false
}

// clickFocus is a click on item while the form lacks the focus and ClickFocuses is set: it moves the focus and
// does nothing else. A target of the open list or calendar, or the info sign, is the form's own, so it is
// handled with the focus left where it is.
func (f *Form) clickFocus(item string) bool {
	field := func(prefix string) bool {
		id, _, _ := strings.Cut(strings.TrimPrefix(item, prefix), "\x00")
		i := f.index(FieldID(id))
		if i >= 0 && f.takes(i) {
			f.setFocus(i)
			return true
		}
		return false
	}
	switch {
	case strings.HasPrefix(item, formFieldRef):
		return field(formFieldRef)
	case strings.HasPrefix(item, formTickRef):
		return field(formTickRef)
	case strings.HasPrefix(item, formCalendarRef):
		return field(formCalendarRef)
	case strings.HasPrefix(item, formChipRef):
		return field(formChipRef)
	case strings.HasPrefix(item, formOfferRef):
		return field(formOfferRef)
	case strings.HasPrefix(item, formButtonRef):
		j, err := strconv.Atoi(strings.TrimPrefix(item, formButtonRef))
		if err != nil || j < 0 || j >= len(f.buttons)+len(f.bar) {
			return false
		}
		f.commitTags()
		f.open, f.capture, f.cal, f.btn = false, false, false, j
		return true
	case item == formChangesRef:
		return f.nextChange()
	case strings.HasPrefix(item, formSectionRef):
		id := SectionID(strings.TrimPrefix(item, formSectionRef))
		_, ok := f.section(id)
		return ok && f.enterSection(id)
	case strings.HasPrefix(item, formInfoRef), strings.HasPrefix(item, formPanelRef), strings.HasPrefix(item, formOptionRef), strings.HasPrefix(item, formPathRef):
		return true
	}
	return false
}

// Wheel scrolls the form by WheelTextLines lines a notch, stops at both ends and leaves the focus where it is; where
// everything fits it does nothing. A form in which no field takes input scrolls by whole fields. An open list of values,
// and the entries under a path or tag field while they can move, it scrolls instead and leaves the mark. In the open
// calendar a notch moves by a week.
func (f *Form) Wheel(steps int) {
	defer f.report(false)
	f.settle()
	if f.capture {
		return
	}
	if f.focus < 0 {
		f.scroll = f.wheelBlock(steps)
		return
	}
	if f.open {
		f.values.wheel(len(f.fields[f.focus].Choices), f.listRows, steps)
		return
	}
	if l := f.suggesting(); l != nil && l.canWheel(steps) {
		l.wheel(steps)
		return
	}
	if f.cal {
		// A notch moves the day by a week, as down and up do.
		for range max(steps, -steps) {
			if steps > 0 {
				f.calendarAct(f.keys.Down)
			} else {
				f.calendarAct(f.keys.Up)
			}
		}
		return
	}
	f.scrollLine(f.seen.wheelTop(steps))
}

// CanWheel reports whether Wheel(steps) would scroll or move a week in the calendar, so that the application may
// scroll what surrounds a form that is at its end.
func (f *Form) CanWheel(steps int) bool {
	switch {
	case f.capture:
		return false
	case f.focus < 0:
		return f.wheelBlock(steps) != f.scroll
	case f.open:
		return f.values.can(len(f.fields[f.focus].Choices), f.listRows, steps)
	case f.cal:
		return steps != 0
	}
	if l := f.suggesting(); l != nil && l.canWheel(steps) {
		return true
	}
	return f.seen.wheelTop(steps) != f.seen.top
}

// wheelBlock is the first block steps notches lead to in a form in which no field takes input.
func (f *Form) wheelBlock(steps int) int {
	if len(f.stops) == 0 || steps == 0 {
		return f.scroll
	}
	at := min(f.scroll, len(f.stops)-1)
	i, found := slices.BinarySearch(f.stops, f.stops[at]+steps*WheelTextLines)
	if steps < 0 && !found {
		i--
	}
	return max(min(i, len(f.stops)-1), 0)
}

// scrollLine shows the form from line top on and leaves the focus.
func (f *Form) scrollLine(top int) {
	if f.seen.above == nil || top == f.seen.top {
		return
	}
	f.away, f.wheeled, f.scroll = true, true, top
	f.seen.top, f.seen.end = top, f.seen.cut(top)
}

// hidden reports whether the form was scrolled from the focused field so far that its value is out of sight.
func (f *Form) hidden() bool {
	w := f.seen
	return f.away && f.focus >= 0 && !f.onButton() && w.above != nil && (w.row < w.top || w.row >= w.top+w.height)
}

// reveal lets the form follow the focus again.
func (f *Form) reveal() {
	f.unpeek()
	f.away, f.seen = false, formWindow{}
}

// scrollTo shows the form from line at on, as the wheel does: the scroll bar leaves the focus.
func (f *Form) scrollTo(at int) {
	defer f.report(false)
	if f.Unfolded() || f.capture {
		return
	}
	if f.focus >= 0 {
		f.scrollLine(max(min(at, f.seen.maxTop()), 0))
		return
	}
	if len(f.stops) == 0 {
		return
	}
	if at >= f.lastLine {
		f.scroll = len(f.stops) - 1
		return
	}
	i, _ := slices.BinarySearch(f.stops, at)
	if i == len(f.stops) || i > 0 && at-f.stops[i-1] <= f.stops[i]-at {
		i--
	}
	f.scroll = max(i, 0)
}

// formValues is the scroll bar of the open list of values, apart from that of the form.
type formValues struct{ *Form }

// scrollTo makes value at the first one shown, as the wheel does.
func (f formValues) scrollTo(at int) {
	if f.open {
		f.values.to(at, len(f.fields[f.focus].Choices), f.listRows)
	}
}

// Hints are the keys of the focused field for FrameSpec.Footer: what enter does there, toggle on a multiple
// choice, the Buttons that are not on screen, and the moves between fields. Save and discard stand in the save bar,
// so they are never among them on a page. In a window save is, also beside its button, which gives way where the
// room is too small. In an open list of values its moves, enter and back; while a
// key is taken, back. In a path field with entries, up and down and tab as the key that takes the marked entry.
func (f *Form) Hints() []Hint {
	k := f.keys
	nav := []Hint{{Action: k.Next, Label: TextKeyNext, Kind: HintNavigation}, {Action: k.Prev, Label: TextKeyPrevious, Kind: HintNavigation}}
	switch {
	case f.capture:
		return []Hint{{Action: k.Back, Label: TextKeyBack, Kind: HintAlways}}
	case f.cal:
		return []Hint{{Action: k.Enter, Label: TextKeyChoose}, {Action: k.Back, Label: TextKeyBack},
			{Action: k.PageUp, Label: TextCalPrevMonth}, {Action: k.PageDown, Label: TextCalNextMonth},
			{Action: k.First, Label: TextCalToday},
			{Action: k.Up, Label: TextKeyUp, Kind: HintNavigation}, {Action: k.Down, Label: TextKeyDown, Kind: HintNavigation},
			{Action: k.Left, Label: TextKeyLeft, Kind: HintNavigation}, {Action: k.Right, Label: TextKeyRight, Kind: HintNavigation}}
	case f.open:
		return []Hint{{Action: k.Enter, Label: TextKeyChoose}, {Action: k.Back, Label: TextKeyBack},
			{Action: k.Up, Label: TextKeyUp, Kind: HintNavigation}, {Action: k.Down, Label: TextKeyDown, Kind: HintNavigation}}
	}
	if f.focus < 0 {
		return f.hintsReadOnly(nav)
	}
	if marked := f.markedOffer(); f.canComplete() || marked != nil && !marked.offerHeld() {
		nav[0].Label = TextKeyComplete
	}
	var hints []Hint
	switch {
	case !f.onButton():
		hints = append(hints, f.fieldHints()...)
	case f.window:
		hints = append(hints, Hint{Action: k.Enter, Label: f.button(f.btn).Label})
	}
	return append(append(hints, f.buttonHints()...), nav...)
}

// hintsReadOnly are the hints of a form in which no field takes input: the focused button or the buttons that are
// not on screen, no save, the moves of the scrolling where there is something to scroll, and tab where there are
// buttons on screen.
func (f *Form) hintsReadOnly(nav []Hint) []Hint {
	hints := f.buttonHints()
	if f.onButton() {
		hints = append(hints, Hint{Action: f.keys.Enter, Label: f.button(f.btn).Label})
	}
	if f.maxScroll > 0 {
		hints = append(hints, Hint{Action: f.keys.Up, Label: TextKeyUp, Kind: HintNavigation}, Hint{Action: f.keys.Down, Label: TextKeyDown, Kind: HintNavigation})
	}
	if len(f.shownButtons()) > 0 {
		hints = append(hints, nav...)
	}
	return hints
}

// fieldHints is what enter or toggle does in the focused field.
func (f *Form) fieldHints() []Hint {
	k := f.keys
	var hints []Hint
	if f.markedOffer() != nil {
		return []Hint{{Action: k.Enter, Label: TextKeyChoose}, {Action: k.Left, Label: TextKeyLeft, Kind: HintNavigation},
			{Action: k.Right, Label: TextKeyRight, Kind: HintNavigation}}
	} else if f.offering() != nil {
		hints = append(hints, Hint{Action: k.Down, Label: TextFormOffers})
	}
	switch f.fields[f.focus].Kind {
	case FieldChoice:
		hints = append(hints, Hint{Action: k.Enter, Label: TextKeyChoose})
	case FieldMultiple:
		hints = append(hints, Hint{Action: k.Toggle, Label: TextKeyToggle})
	case FieldKey, FieldList:
		hints = append(hints, Hint{Action: k.Enter, Label: TextKeyEdit})
	case FieldDate:
		hints = append(hints, Hint{Action: k.Enter, Label: TextKeyCalendar})
	case FieldMaskedBlock, FieldTextArea:
		if f.fields[f.focus].Kind == FieldMaskedBlock || f.lastEnter == "" {
			hints = append(hints, Hint{Action: k.Enter, Label: TextKeyNewLine})
		}
	case FieldPath, FieldTags:
		if f.fields[f.focus].Kind == FieldTags && len(f.fields[f.focus].line.runes) > 0 {
			hints = append(hints, Hint{Action: k.Enter, Label: TextKeyAddEntry})
		}
		if f.suggesting().shown() {
			hints = append(hints, Hint{Action: k.Up, Label: TextKeyUp, Kind: HintNavigation}, Hint{Action: k.Down, Label: TextKeyDown, Kind: HintNavigation})
		}
	}
	return hints
}
