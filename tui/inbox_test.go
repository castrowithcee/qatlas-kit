package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

func inboxAt(minute int) time.Time { return time.Date(2030, 1, 2, 9, minute, 0, 0, time.UTC) }

func sampleInbox(t *testing.T) *Inbox {
	t.Helper()
	b := &Inbox{}
	for _, e := range []InboxEntry{
		{ID: "cert", Kind: MessageWarning, Title: "Certificate expires in 5 days", Time: inboxAt(15)},
		{ID: "backup", Kind: MessageError, Title: "Backup failed", Details: "Target backup-01 is not reachable.",
			Time: inboxAt(42), Action: actPage},
		{ID: "note", Kind: MessageStatus, Title: "New version", Time: inboxAt(1)},
	} {
		if err := b.Put(e); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func inboxIDs(b *Inbox) string {
	var ids []string
	for _, e := range b.Entries() {
		ids = append(ids, e.ID)
	}
	return strings.Join(ids, " ")
}

func TestInboxKeepsOrderReplacesRemovesAndIsBounded(t *testing.T) {
	b := sampleInbox(t)
	if got := inboxIDs(b); got != "backup cert note" {
		t.Errorf("order %q", got)
	}
	if err := b.Put(InboxEntry{ID: "note", Title: "Newer version", Time: inboxAt(50)}); err != nil {
		t.Fatal(err)
	}
	if got := inboxIDs(b); got != "note backup cert" {
		t.Errorf("replaced by ID: %q", got)
	}
	if b.Put(InboxEntry{Title: "x"}) == nil || b.Put(InboxEntry{ID: "x"}) == nil {
		t.Error("a message without ID or title was taken")
	}
	b.Remove("backup")
	b.Remove("unknown")
	if got := inboxIDs(b); got != "note cert" {
		t.Errorf("after remove: %q", got)
	}
	b.Clear()
	if len(b.Entries()) != 0 {
		t.Error("Clear left messages")
	}
	for i := range InboxLimit + 5 {
		_ = b.Put(InboxEntry{ID: fmt.Sprintf("m%02d", i), Title: "t", Time: inboxAt(i % 60).Add(time.Duration(i) * time.Hour)})
	}
	es := b.Entries()
	if len(es) != InboxLimit || es[len(es)-1].ID != "m05" {
		t.Errorf("limit: %d, oldest %s", len(es), es[len(es)-1].ID)
	}
}

func TestInboxMarkInTheHeader(t *testing.T) {
	for name, st := range looks(t) {
		f, keys := sampleFrame(t, st, i18n.English)
		text := newTranslator(t, i18n.English, frameCatalogs(), keys)
		head := func(b *Inbox) (string, []Target) {
			spec := sampleSpec(80, 20)
			if m, ok := b.Mark(text); ok {
				spec.Status = []StatusMark{m}
			}
			view, targets := f.Render(spec)
			return plainRows(view)[0], targets
		}
		b := &Inbox{}
		if line, _ := head(b); strings.Contains(line, "message") {
			t.Errorf("%s: a mark without messages: %q", name, line)
		}
		for _, c := range []struct {
			kind  MessageKind
			id    string
			glyph Glyph
			want  string
		}{{MessageStatus, "a", GlyphStatus, "1 message"}, {MessageWarning, "b", GlyphWarning, "2 messages"},
			{MessageError, "c", GlyphFail, "3 messages"}, {MessageWarning, "d", GlyphFail, "4 messages"}} {
			_ = b.Put(InboxEntry{ID: c.id, Kind: c.kind, Title: "t"})
			line, targets := head(b)
			if !strings.HasSuffix(strings.TrimRight(line, " "), st.Glyph(c.glyph)+" "+c.want) {
				t.Errorf("%s: %q, want %q", name, line, c.want)
			}
			if !slices.ContainsFunc(targets, func(t Target) bool { return t.Action == ActionInbox }) {
				t.Errorf("%s: the mark is no click target", name)
			}
		}
	}
}

func inboxKeys() InboxKeys {
	return InboxKeys{Back: ActionBack, Up: "up", Down: "down", Enter: "enter", Remove: ActionDelete, RemoveAll: "close.tab",
		PageUp: "pageup", PageDown: "pagedown", First: "first", Last: "last"}
}

func openInbox(t *testing.T, a *windowApp, b *Inbox) *InboxView {
	t.Helper()
	v, err := NewInboxView(b, InboxViewSpec{Keys: inboxKeys(), CloseOutside: true}, a.keys, a.text)
	if err != nil {
		t.Fatal(err)
	}
	a.stack.Open(v, func(act ActionID) (tea.Cmd, bool) {
		a.log = append(a.log, string(act))
		return nil, true
	})
	a.draw()
	return v
}

func (a *windowApp) plain() string { return ansi.Strip(a.view) }

// clickText clicks the first cell of want on the drawn screen.
func (a *windowApp) clickText(want string) {
	a.t.Helper()
	for y, row := range plainRows(a.view) {
		if at := strings.Index(row, want); at >= 0 {
			a.send(tea.MouseClickMsg{X: lipgloss.Width(row[:at]), Y: y, Button: tea.MouseLeft})
			return
		}
	}
	a.t.Fatalf("%q is not on screen:\n%s", want, a.plain())
}

func TestInboxWindowByKeyboard(t *testing.T) {
	b := sampleInbox(t)
	a := newWindowApp(t, 70, 24)
	v := openInbox(t, a, b)
	for _, want := range []string{"Backup failed", "Target backup-01 is not reachable.", "error  09:42", "warning  09:15", "info  09:01"} {
		if !strings.Contains(a.plain(), want) {
			t.Errorf("window lacks %q:\n%s", want, a.plain())
		}
	}
	a.press("down")
	if s, _ := v.Selected(); s.ID != "cert" {
		t.Fatalf("down marked %q", s.ID)
	}
	// What the application reports or takes back shows, and the mark stays on its message.
	_ = b.Put(InboxEntry{ID: "disk", Kind: MessageError, Title: "Disk almost full", Time: inboxAt(55)})
	b.Remove("note")
	a.draw()
	if s, _ := v.Selected(); s.ID != "cert" || !strings.Contains(a.plain(), "Disk almost full") || strings.Contains(a.plain(), "New version") {
		t.Errorf("mark %q:\n%s", s.ID, a.plain())
	}
	a.press("d")
	if got := inboxIDs(b); got != "disk backup" {
		t.Errorf("after d: %q", got)
	}
	a.press("up")
	a.press("up")
	a.press("down")
	a.press("enter")
	if a.stack.Active() || !slices.Equal(a.log, []string{string(actPage)}) {
		t.Errorf("enter on an action: %v, open %v", a.log, a.stack.Active())
	}
	openInbox(t, a, b)
	a.press("f7")
	if len(b.Entries()) != 0 || !strings.Contains(a.plain(), "No messages.") {
		t.Errorf("remove all:\n%s", a.plain())
	}
	a.press("esc")
	if a.stack.Active() {
		t.Error("esc did not close")
	}
}

func TestInboxWindowByMouse(t *testing.T) {
	b := sampleInbox(t)
	a := newWindowApp(t, 70, 24)
	v := openInbox(t, a, b)
	a.clickText("Certificate")
	if s, _ := v.Selected(); s.ID != "cert" {
		t.Fatalf("click marked %q", s.ID)
	}
	a.clickText("d remove")
	if got := inboxIDs(b); got != "backup note" {
		t.Errorf("after the remove button: %q", got)
	}
	a.clickText("Backup failed")
	a.clickText("enter open")
	if !slices.Equal(a.log, []string{string(actPage)}) {
		t.Errorf("open button: %v", a.log)
	}
	openInbox(t, a, b)
	if act, handled := v.Click(MouseResult{Handled: true, Item: inboxRef + "backup", Double: true}); act != actPage || !handled {
		t.Errorf("a double click gives %q, %v", act, handled)
	}
	a.press("esc")
	openInbox(t, a, b)
	a.clickText("remove all")
	if len(b.Entries()) != 0 {
		t.Errorf("after remove all: %q", inboxIDs(b))
	}
	a.clickText("esc close")
	if a.stack.Active() {
		t.Error("the close button left the window open")
	}
}

func TestInboxLongDetailsAreReadableAndEscaped(t *testing.T) {
	b := &Inbox{}
	var lines []string
	for i := range 40 {
		lines = append(lines, fmt.Sprintf("line %02d", i))
	}
	lines = append(lines, "evil \x1b[31m end "+strings.Repeat("x", 200))
	_ = b.Put(InboxEntry{ID: "long", Kind: MessageError, Title: "bad\x1b]0;t\a title", Details: strings.Join(lines, "\n")})
	_ = b.Put(InboxEntry{ID: "older", Title: "Older", Time: time.Time{}})
	for _, size := range [][2]int{{70, 24}, {40, 12}} {
		a := newWindowApp(t, size[0], size[1])
		v := openInbox(t, a, b)
		a.press("home")
		if _, targets := a.stack.Draw(looks(t)["dark"], a.frame, a.spec); !hasBar(targets) {
			t.Errorf("%v: no scroll bar", size)
		}
		seen := a.plain()
		for range 80 {
			a.press("down")
			seen += a.plain()
			if s, _ := v.Selected(); s.ID == "older" && strings.Contains(a.plain(), "Older") {
				break
			}
		}
		for i := range 40 {
			if !strings.Contains(seen, fmt.Sprintf("line %02d", i)) {
				t.Errorf("%v: line %d never shown", size, i)
			}
		}
		if strings.Contains(a.view, "\x1b]0;") || strings.Contains(a.view, "\x1b[31m end") || !strings.Contains(seen, `\x1b[31m end`) {
			t.Errorf("%v: control characters are not escaped", size)
		}
		if !strings.Contains(seen, "xxxxxxxx") || !strings.Contains(seen, "Older") {
			t.Errorf("%v: the end was never reached:\n%s", size, a.plain())
		}
		a.stack.windows = nil
	}
}

func TestInboxWindowInEveryLook(t *testing.T) {
	for name, st := range looks(t) {
		a := newWindowApp(t, 70, 24)
		v := openInbox(t, a, sampleInbox(t))
		view, targets := a.stack.Draw(st, a.frame, a.spec)
		plain := ansi.Strip(view)
		for _, want := range []string{st.Glyph(GlyphFail) + " Backup failed", st.Glyph(GlyphWarning) + " Certificate", "remove all"} {
			if !strings.Contains(plain, want) {
				t.Errorf("%s: lacks %q:\n%s", name, want, plain)
			}
		}
		if len(targets) == 0 {
			t.Errorf("%s: no targets", name)
		}
		_ = v
		if st.Profile() == ProfileNone {
			noColorSequence(t, name, view)
		}
		assertSize(t, view, 70, 24)
	}
}
