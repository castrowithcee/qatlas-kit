package snippetpick

import (
	"cmp"
	"errors"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// ShellRows is the number of rows the picker takes under the input line where ShellSpec.Rows is zero, the key line
// included. A terminal with fewer rows leaves one for the input line and takes the rest.
const ShellRows = 12

// ShellSpec is what the shell program shows: the picker and how it draws.
type ShellSpec struct {
	Spec
	// Styles draw the list. Without colour, as in a terminal that has none, nothing is lost.
	Styles tui.Styles
	// Rows is the most rows the list takes under the input line, its key line included. Zero takes ShellRows.
	Rows int
}

// Shell runs the picker under the input line of a shell, without taking the screen: it draws below the cursor, and once
// it ends the rows are gone and what stood above them is as it was. Spec.Filter is the start filter, the search words
// of the call. A command whose comments an interactive shell may read as code before a value is not given, see
// snippets.CheckTyped. The keys of the form do nothing here. After the choice, the values and the question of the
// entry, the finished line stands there to edit, with the cursor at Result.ListAt where it has a {}; a text longer than
// the terminal is wrapped, and enter hands it over only once every row of it was on screen, and until then shows the
// next rows instead. In the list and in the line of the choice the back key ends the picker without a result. Shell
// returns the line, as typed or edited, and chosen true, or chosen false where the person cancelled. It never runs the
// line.
//
// in and out are the terminal: out is where the rows are drawn, which is not the standard output of a program
// whose output a shell captures, and environ is what Bubble Tea reads the terminal from, such as os.Environ(). The
// size is that of the terminal behind out, and the mouse is not read.
func Shell(in io.Reader, out io.Writer, environ []string, spec ShellSpec, keys *tui.Keymap, text tui.Translator) (line string, chosen bool, err error) {
	m, err := newShellModel(spec, keys, text)
	if err != nil {
		return "", false, err
	}
	filter := tui.NewInputFilter(nil)
	program := tea.NewProgram(m, tea.WithInput(in), tea.WithOutput(out), tea.WithEnvironment(environ),
		tea.WithFilter(filter.Filter))
	filter.Attach(program.Send)
	if _, err := program.Run(); err != nil {
		return "", false, err
	}
	return m.line, m.chosen, nil
}

// shellModel is the Bubble Tea model of Shell.
type shellModel struct {
	picker *Picker
	keys   *tui.Keymap
	text   tui.Translator
	styles tui.Styles
	rows   int

	width, height int
	edit          *lineEdit
	// unread says that enter was refused since the line was not all on screen, and showed more of it.
	unread bool

	done   bool
	chosen bool
	line   string
}

func newShellModel(spec ShellSpec, keys *tui.Keymap, text tui.Translator) (*shellModel, error) {
	// The form needs more room than there is under an input line.
	k := &spec.Keys
	k.New, k.Edit, k.Save, k.Toggle = "", "", "", ""
	p, err := New(spec.Spec, keys, text)
	if err != nil {
		return nil, err
	}
	if spec.Rows < 0 {
		return nil, errors.New("the rows of the shell picker must not be negative")
	}
	p.inShell = true
	return &shellModel{picker: p, keys: keys, text: text, styles: spec.Styles, rows: cmp.Or(spec.Rows, ShellRows)}, nil
}

func (m *shellModel) Init() tea.Cmd { return nil }

func (m *shellModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tui.InputBatch:
		var cmds []tea.Cmd
		for _, one := range msg {
			if _, cmd := m.Update(one); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return m, tea.Batch(cmds...)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.fit()
	case tea.InterruptMsg:
		return m, m.finish("", false)
	case tea.PasteMsg:
		switch {
		case m.edit != nil:
			m.edit.insert(msg.Content)
			m.unread = false
			m.fit()
		default:
			m.picker.Paste(msg.Content)
		}
	case tea.KeyPressMsg:
		return m, m.key(msg)
	}
	return m, nil
}

// finish ends the program with the line, or without one.
func (m *shellModel) finish(line string, chosen bool) tea.Cmd {
	m.done, m.line, m.chosen = true, line, chosen
	return tea.Quit
}

func (m *shellModel) key(msg tea.KeyPressMsg) tea.Cmd {
	k := m.picker.spec.Keys.List
	if msg.String() == "ctrl+c" || m.keys.Is(msg, tui.ActionForceQuit, tui.InputText) {
		return m.finish("", false)
	}
	if m.edit == nil {
		act, _ := m.picker.Update(msg)
		switch {
		case act == k.Back:
			return m.finish("", false)
		case act == k.Enter && m.picker.Done():
			res, _ := m.picker.Result()
			m.edit = newLineEdit(res.Line, res.ListAt)
			m.fit()
		}
		return nil
	}
	m.unread = false
	switch {
	case m.keys.Is(msg, k.Back, tui.InputText):
		return m.finish("", false)
	case m.keys.Is(msg, k.Enter, tui.InputText):
		if !m.edit.complete() {
			m.unread = true
			m.edit.more()
			return nil
		}
		if !m.picker.recheck() {
			m.edit = nil
			return nil
		}
		m.picker.remember()
		return m.finish(m.edit.String(), true)
	}
	m.edit.update(msg)
	m.fit()
	return nil
}

// total is the number of rows the program takes: the room of the terminal below the input line, up to Rows.
func (m *shellModel) total() int { return max(min(m.rows, m.height-1), 2) }

// fit lays the line out for the size, so what was on screen is known after every message.
func (m *shellModel) fit() {
	if m.edit != nil && m.width > 0 {
		m.edit.layout(m.width-len(linePrefix), m.total()-2)
		m.edit.follow()
	}
}

// linePrefix stands before the first row of the line, and blanks of its width before the others.
const linePrefix = "$ "

// View draws the list, the values, the open question or the line, and under it one row of keys. Once done it is empty,
// so the rows go and the screen above them stays.
func (m *shellModel) View() tea.View {
	if m.done || m.width == 0 {
		return tea.NewView("")
	}
	var body []string
	var cursor *tea.Cursor
	if m.edit == nil {
		view, _ := m.picker.View(m.styles, m.width, m.total()-1)
		body = strings.Split(view, "\n")
	} else {
		body, cursor = m.lineRows()
	}
	body = body[:min(len(body), m.total()-1)]
	lines := make([]string, 0, len(body)+1)
	for _, l := range body {
		lines = append(lines, ansi.Truncate(l, m.width, ""))
	}
	lines = append(lines, m.keyLine())
	v := tea.NewView(strings.Join(lines, "\n"))
	v.Cursor = cursor
	return v
}

// lineRows are the title row and the rows of the line, with the cursor in them. Where enter was refused for a
// line not yet seen whole, the title row says to read on.
func (m *shellModel) lineRows() ([]string, *tea.Cursor) {
	title := m.styles.Render(tui.StyleTitle, tui.Escape(m.text.Lookup(TextLineTitle)))
	if m.unread {
		title = m.styles.Render(tui.StyleWarn, tui.Escape(m.text.Lookup(TextLineUnread)))
	}
	rows, row, col := m.edit.view()
	out := []string{title}
	for i, r := range rows {
		prefix := strings.Repeat(" ", len(linePrefix))
		if m.edit.top+i == 0 {
			prefix = linePrefix
		}
		out = append(out, m.styles.Render(tui.StyleText, prefix+r))
	}
	if !m.edit.onScreen() {
		return out, nil
	}
	return out, tea.NewCursor(len(linePrefix)+col, row+1)
}

// keyLine is the keys of the list, the values, the question or the line in one row. Where they do not fit, the hints
// with the highest priority number go first, and the hints that answer a question or stay always go last.
func (m *shellModel) keyLine() string {
	hints := m.picker.Hints()
	if m.edit != nil {
		hints = []tui.Hint{{Action: m.picker.spec.Keys.List.Enter, Label: TextLineUse},
			{Action: m.picker.spec.Keys.List.Back, Label: TextLineCancel, Priority: 1}}
	}
	focus := m.picker.Input()
	if m.edit != nil {
		focus = tui.InputText
	}
	groups := m.keys.Hints(hints, focus, m.text)
	text := func(gs []tui.HintGroup) string {
		parts := make([]string, len(gs))
		for i, g := range gs {
			parts[i] = g.Text()
		}
		return strings.Join(parts, "  ")
	}
	for ansi.StringWidth(text(groups)) > m.width {
		drop := -1
		for i, g := range groups {
			if g.Kind != tui.HintAlways && g.Kind != tui.HintAnswer && (drop < 0 || g.Priority >= groups[drop].Priority) {
				drop = i
			}
		}
		if drop < 0 {
			break
		}
		groups = append(groups[:drop:drop], groups[drop+1:]...)
	}
	styled := make([]string, len(groups))
	for i, g := range groups {
		styled[i] = m.styles.Render(tui.StyleHint, g.Text())
	}
	return ansi.Truncate(strings.Join(styled, "  "), m.width, "")
}
