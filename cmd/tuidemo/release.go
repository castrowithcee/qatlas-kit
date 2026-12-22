package main

import (
	"fmt"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// releaseName is the invented release with the number n; the program has no version of its own and asks no network.
func releaseName(n int) string { return fmt.Sprintf("v1.%d.0", n) }

// headerVersion is the running version and, once one was found, the newer release, whose click installs it.
func (m *model) headerVersion() tui.HeaderVersion {
	v := tui.HeaderVersion{Running: releaseName(m.release), Action: tui.ActionUpdate}
	if m.newer {
		v.Newer = releaseName(m.release + 1)
	}
	return v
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
