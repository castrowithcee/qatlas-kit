package codemetrics

import "testing"

// BoundGitOutput sets maxGitOutput for one test.
func BoundGitOutput(t *testing.T, n int) {
	old := maxGitOutput
	maxGitOutput = n
	t.Cleanup(func() { maxGitOutput = old })
}
