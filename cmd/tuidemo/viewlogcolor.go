package main

import (
	"time"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// withProtocol puts the protocol in the place of the newest of lines, so the view starts on it.
func withProtocol(lines []tui.LogLine) []tui.LogLine {
	protocol := sampleProtocol()
	return append(lines[:len(lines)-len(protocol)], protocol...)
}

// sampleProtocol returns the invented protocol of an update, one line of every level, for the colours of the log
// view. It ends at the time of sampleToday.
func sampleProtocol() []tui.LogLine {
	lines := []struct{ source, text string }{
		{"update", "INFO Looking for a new version"},
		{"update", "INFO v1.3.0 found, 12.4 MB"},
		{"update", "INFO Loading https://example.org/beebook/v1.3.0.tar.gz"},
		{"update", "OK Signature checked"},
		{"scale", `WARN Scale "Linden" does not answer, try 2 of 3`},
		{"backup", "DEBUG Writing ~/beebook/2026-12-27.zip"},
		{"scale", "ERROR Connection to 192.0.2.17:8080 lost: timeout after 5s"},
		{"backup", "OK 214 files saved in 3.8s"},
		{"update", "INFO Restart in 10s"},
		{"update", "OK v1.3.0 is running"},
	}
	out := make([]tui.LogLine, len(lines))
	for i, l := range lines {
		out[i] = tui.LogLine{Time: sampleToday().Add(time.Duration(i-len(lines)+1) * time.Second), Source: l.source, Text: l.text}
	}
	return out
}
