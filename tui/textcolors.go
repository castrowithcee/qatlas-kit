package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// Recolor returns the command that runs TextViewSpec.HighlightParts over the text or waits for what it finds next. It is
// nil while a command waits and once the text is done. The application calls it after every message, hands the command
// to the runtime and its message to Handle.
func (v *TextView) Recolor() tea.Cmd {
	if v.colors.run != nil {
		return v.colors.next()
	}
	if v.source == "" {
		return nil
	}
	text, lines, masks := v.source, v.lines, v.masks
	v.source = ""
	return v.colors.start(colorJob{text: func() string { return text }, parts: v.spec.HighlightParts,
		lines: func(string) func([][]TextSpan) [][]textRun {
			at := 0
			return func(spans [][]TextSpan) [][]textRun {
				spans = spans[:min(len(spans), len(lines)-at)]
				out := make([][]textRun, len(spans))
				for i, found := range spans {
					if masked := masks[at+i]; masked != nil {
						found = append(slices.Clip(masked), found...)
					}
					out[i] = normalizeSpans(lines[at+i].text, found)
				}
				at += len(out)
				return out
			}
		}})
}

// Handle takes the message of a command of Recolor and reports whether msg was one of this view. The sections of a text
// that SetText replaced meanwhile are dropped.
func (v *TextView) Handle(msg tea.Msg) bool {
	m, ok := msg.(colorPart)
	if !ok || m.run != v.colors.run {
		return false
	}
	first, lines, _ := v.colors.take(m)
	masked := false
	for i, runs := range lines {
		line := &v.lines[first+i]
		masked = masked || maskedBytes(runs) != maskedBytes(line.runs)
		line.runs = runs
	}
	if masked {
		v.hasMasked, v.above, v.sel = true, nil, textRange{}
		v.queryChanged()
	}
	return true
}

// HighlightError is why TextViewSpec.HighlightParts left the text or a part of it without sections. It is nil until the
// text is done.
func (v *TextView) HighlightError() error { return v.colors.err }

// keepMasks keeps what is masked for the sections HighlightParts finds later.
func (v *TextView) keepMasks(line int, spans []TextSpan) {
	for _, s := range spans {
		if s.Masked && v.spec.HighlightParts != nil {
			if v.masks == nil {
				v.masks = map[int][]TextSpan{}
			}
			v.masks[line] = append(v.masks[line], s)
		}
	}
}

func maskedBytes(runs []textRun) int {
	n, from := 0, 0
	for _, r := range runs {
		if r.masked {
			n += r.end - from
		}
		from = r.end
	}
	return n
}
