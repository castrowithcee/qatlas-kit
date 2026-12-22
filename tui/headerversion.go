package tui

import "charm.land/lipgloss/v2"

// HeaderVersion is the running version the header shows right after the product name, and the newer release
// once one is known. The zero value shows nothing.
type HeaderVersion struct {
	// Running is the running version, dimmed; empty shows nothing, Newer included.
	Running string
	// Newer is a newer release. When set, a highlighted "Update Running → Newer" stands in place of the
	// running version; empty shows the running version alone.
	Newer string
	// Action is what a click on the note about Newer triggers, usually ActionUpdate; empty makes it no click
	// target. It has no effect without Newer.
	Action ActionID
}

// versionNote is the version as the header draws it; styled is empty where there is none.
type versionNote struct {
	styled string
	action ActionID
}

// versionNote draws v; word puts "Update" before the step to a newer release.
func (f *frameRun) versionNote(v HeaderVersion, word bool) versionNote {
	switch {
	case v.Running == "":
		return versionNote{}
	case v.Newer == "":
		return versionNote{styled: f.styles.Render(StyleHint, Escape(v.Running))}
	}
	arrow := " → "
	if f.styles.charset != CharsetUnicode {
		arrow = " -> "
	}
	text := Escape(v.Running) + arrow + Escape(v.Newer)
	if word {
		text = Escape(lookup(f.text, TextHeaderUpdate)) + " " + text
	}
	return versionNote{styled: f.styles.Render(statusStyle(StatusOK), text), action: v.Action}
}

// headerHead is the product name and the version beside it.
func (f *frameRun) headerHead(product string, note versionNote) string {
	head := f.styles.Render(StyleActive, product)
	switch {
	case note.styled == "":
		return head
	case product == "":
		return note.styled
	}
	return head + headerGap + note.styled
}

// noteTargets is the click target over the note after product, where all of it ends within limit cells.
func noteTargets(product string, note versionNote, limit int) []Target {
	x, w := 0, lipgloss.Width(note.styled)
	if product != "" {
		x = lipgloss.Width(product) + len(headerGap)
	}
	if note.action == "" || w == 0 || x+w > limit {
		return nil
	}
	return []Target{{Rect: Rect{X: x, Width: w, Height: 1}, Action: note.action}}
}
