package git

import "time"

// ShortDelay shortens the time a git that has ended gets to close its output.
func ShortDelay(h Host, d time.Duration) {
	switch h := h.(type) {
	case *localHost:
		h.held = d
	case *overHost:
		h.held = d
	}
}
