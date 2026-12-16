package main

import (
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// releaseName is the invented release with the number n; the program has no version of its own and asks no network.
func releaseName(n int) string { return fmt.Sprintf("v1.%d.0", n) }

// releaseMarks are the running version, which stands at every width, and beside it the newer release once one was
// found, whose click installs it.
func (m *model) releaseMarks() []tui.StatusMark {
	running := releaseName(m.release)
	marks := []tui.StatusMark{{Text: running, Short: []string{strings.TrimPrefix(running, "v")}, Rank: tui.MarkAlways}}
	if m.newer {
		next := releaseName(m.release + 1)
		marks = append(marks, tui.StatusMark{Kind: tui.StatusOK, Text: m.text.Lookup(textReleaseNewer, next),
			Short: []string{next}, Rank: tui.MarkBeforeBack, Action: tui.ActionUpdate})
	}
	return marks
}

// update pretends to install the newer release, or to find one where none is known.
func (m *model) update() {
	text := textReleaseFound
	if m.newer {
		m.release++
		text = textReleaseInstalled
	}
	m.newer = !m.newer
	shown := m.release
	if m.newer {
		shown++
	}
	m.message = &tui.Message{Kind: tui.MessageResult, Text: m.text.Lookup(text, releaseName(shown))}
}
