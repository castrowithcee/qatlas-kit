package doctorview

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// listShare is the part of the height below the summary the list takes at most while the details show.
const listShare = 2

// View draws the view with styles in width by height cells: the summary with the count of each severity, the
// line of the run under way or of the last result, the list of findings and below it the details of the
// marked one. It returns the targets of the list, counted from the top left.
func (v *View) View(styles tui.Styles, width, height int) (string, []tui.Target) {
	width, height = max(width, 0), max(height, 0)
	if width == 0 || height == 0 {
		return "", nil
	}
	if styles.Charset() != v.charset {
		v.charset = styles.Charset()
		v.refresh()
	}
	v.list.SetEmpty(v.emptyText())
	lines := v.summary(styles, width)
	if msg := v.message(); msg != nil {
		for _, l := range strings.Split(styles.Message(msg.Kind, msg.Text, max(width-2, 1)), "\n") {
			lines = append(lines, "  "+l)
		}
	}
	top := len(lines)
	rest := max(height-top, 0)
	f, marked := v.selected()
	listHeight := rest
	// The details need a frame and two lines at least; below that the list keeps the whole height.
	if marked && rest >= 8 {
		listHeight = max(min(len(v.shown)+3, rest/listShare), 3)
	}
	var targets []tui.Target
	if listHeight > 0 {
		body, ts := v.list.View(styles, width, listHeight)
		lines = append(lines, fit(strings.Split(body, "\n"), listHeight)...)
		targets = tui.OffsetTargets(ts, 0, top)
	}
	if detail := rest - listHeight; detail > 0 {
		lines = append(lines, styles.Panel(name(f), v.label(f.Severity), v.detail(styles, f, width-4), width, detail, false)...)
	}
	lines = fit(lines, height)
	for i, l := range lines {
		lines[i] = tui.Pad(tui.Clip(l, width), width)
	}
	return strings.Join(lines, "\n"), clipTargets(targets, height)
}

// fit cuts or fills lines to n.
func fit(lines []string, n int) []string {
	if len(lines) > n {
		return lines[:n]
	}
	return append(lines, make([]string, n-len(lines))...)
}

// clipTargets keeps the targets that start within height rows.
func clipTargets(targets []tui.Target, height int) []tui.Target {
	var out []tui.Target
	for _, t := range targets {
		if t.Rect.Y < height {
			t.Rect.Height = min(t.Rect.Height, height-t.Rect.Y)
			out = append(out, t)
		}
	}
	return out
}

// message is the line of the run under way, or else the result of the last one.
func (v *View) message() *tui.Message {
	switch {
	case v.busy && v.subject != "":
		return &tui.Message{Kind: tui.MessageBusy, Text: v.text.Lookup(TextRepairing, tui.Escape(v.subject))}
	case v.busy:
		return &tui.Message{Kind: tui.MessageBusy, Text: v.text.Lookup(TextChecking)}
	}
	return v.msg
}

// emptyText is the sentence of the empty list, with the next step in the key in force.
func (v *View) emptyText() string {
	key := v.keys.Label(v.spec.Keys.Recheck)
	switch {
	case v.ran:
		return v.text.Lookup(TextEmptyNone, key)
	case v.busy:
		return v.text.Lookup(TextEmptyRunning)
	}
	return v.text.Lookup(TextEmptyNotRun, key)
}

// summary is the count of the findings of each severity, those with findings in their style, in lines of
// width cells; none before the first run.
func (v *View) summary(styles tui.Styles, width int) []string {
	if !v.ran {
		return []string{""}
	}
	count := map[doctor.Severity]int{}
	for _, f := range v.findings {
		count[f.Severity]++
	}
	sep := styles.Glyph(tui.GlyphKeySeparator)
	room := max(width-2, 1)
	var lines []string
	line, used := "", 0
	for _, s := range order {
		style := tui.StyleHint
		if count[s] > 0 {
			style = severityOf(s).style
		}
		text := v.label(s) + " " + strconv.Itoa(count[s])
		part := styles.Render(style, v.label(s)) + " " + strconv.Itoa(count[s])
		w := lipgloss.Width(text)
		switch {
		case used == 0:
			line, used = part, w
		case used+lipgloss.Width(sep)+w <= room:
			line, used = line+styles.Render(tui.StyleHint, sep)+part, used+lipgloss.Width(sep)+w
		default:
			lines, line, used = append(lines, "  "+line), part, w
		}
	}
	return append(lines, "  "+line)
}

// detail is the text of the marked finding in width cells: its ID and area, the cause, the next step, the
// reason it was not checked and the plan of its repair.
func (v *View) detail(styles tui.Styles, f doctor.Finding, width int) []string {
	var out []string
	field := func(label tui.TextID, text string) {
		if text == "" {
			return
		}
		head := tui.Escape(v.text.Lookup(label)) + ": "
		for i, l := range tui.Wrap(head+tui.Escape(text), max(width, 1)) {
			if i == 0 && strings.HasPrefix(l, head) {
				l = styles.Render(tui.StyleTitle, head) + l[len(head):]
			}
			out = append(out, l)
		}
	}
	field(TextDetailID, f.ID)
	field(TextDetailArea, f.Area)
	field(TextDetailCause, f.Cause)
	field(TextDetailNext, f.NextStep)
	field(TextDetailReason, f.Reason)
	if r := f.Repair; r != nil {
		field(TextDetailRepair, r.Summary)
		for _, step := range r.Display {
			for i, l := range tui.Wrap(tui.Escape(step), max(width-4, 1)) {
				lead := "    "
				if i == 0 {
					lead = "  - "
				}
				out = append(out, lead+l)
			}
		}
		root := TextDetailNoRoot
		if r.NeedsRoot {
			root = TextDetailRoot
		}
		out = append(out, styles.Render(tui.StyleHint, tui.Escape(v.text.Lookup(root))))
	}
	// shortcut: details longer than the panel are cut; the question of a repair shows its whole plan and
	// scrolls. Upgrade to a scrolling text view when findings carry longer texts.
	return out
}
