package auditlog

import (
	"os"
	"testing"
)

func TestClockBackOverMidnightKeepsTheChain(t *testing.T) {
	log := newTestLog(t, day(2), Options[testEntry]{})
	mustAppend(t, log, "example.a")
	mustAppend(t, log, "example.b")
	log.setNow(day(1))
	mustAppend(t, log, "example.c")
	log.setNow(day(3))
	mustAppend(t, log, "example.d")

	if _, err := os.Stat(dayPath(log, 1)); !os.IsNotExist(err) {
		t.Fatalf("a day file behind the newest one is written, stat error = %v", err)
	}
	lines := readLines(t, dayPath(log, 2))
	if len(lines) != 3 {
		t.Fatalf("day 2 holds %d lines, want 3", len(lines))
	}
	if back := parseLine[testEntry](lines[2]); !back.ok || !back.rec.Time.Equal(day(1)) {
		t.Fatalf("the line written with the clock back = %q, want the time of the clock", lines[2])
	}
	if report := verify(t, log.Log, nil); report.Broken {
		t.Fatalf("report = %+v, want an intact chain", report)
	}
}

func TestRetentionWithAFutureFileRemovesOnlyExpiredDays(t *testing.T) {
	log := newTestLog(t, day(1), Options[testEntry]{})
	mustAppend(t, log, "example.a")
	log.setNow(day(3))
	mustAppend(t, log, "example.b")
	// The clock once stood far ahead, before the log kept days, and is right again.
	log.setNow(day(25))
	mustAppend(t, log, "example.c")
	log.setNow(day(4))
	kept, err := log.WithRetention(2)
	if err != nil {
		t.Fatal(err)
	}
	mustAppend(t, log.with(kept), "example.d")

	files, err := dayFiles(log.Dir())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{day(3).Format(DateLayout) + ".jsonl", day(25).Format(DateLayout) + ".jsonl"}
	if len(files) != 2 || files[0] != want[0] || files[1] != want[1] {
		t.Fatalf("day files = %v, want %v", files, want)
	}
	if lines := readLines(t, dayPath(log, 25)); len(lines) != 3 {
		t.Fatalf("the future day file holds %d lines, want its entry, the cut and the new entry", len(lines))
	}
	if report := verify(t, log.Log, nil); report.Broken {
		t.Fatalf("report = %+v, want an intact chain", report)
	}
}
