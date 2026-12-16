package main

import "testing"

var probeRuns int

// TestProbe fails on every second run in one process, so a single run passes.
func TestProbe(t *testing.T) {
	if probeRuns++; probeRuns%2 == 0 {
		t.Fatalf("run %d fails on purpose", probeRuns)
	}
}
