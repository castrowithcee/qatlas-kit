package auditlog

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// failRemoving makes log fail to remove the day file of day d.
func failRemoving(log *testLog, d int, cause error) {
	blocked := dayPath(log, d)
	log.remove = func(path string) error {
		if path == blocked {
			return cause
		}
		return os.Remove(path)
	}
}

func TestAppendWritesTheEntryWhenRetentionFails(t *testing.T) {
	cause := errors.New("removal refused")
	for name, tc := range map[string]struct {
		blocked int
		left    int    // day files left beside the one of the new entry
		through uint64 // zero: no cut marker
	}{
		"oldest day": {blocked: 1, left: 3},
		"middle day": {blocked: 2, left: 2, through: 2},
		"newest day": {blocked: 3, left: 1, through: 3},
	} {
		t.Run(name, func(t *testing.T) {
			log := newTestLog(t, day(1), Options[testEntry]{RetentionDays: 2})
			mustAppend(t, log, "example.a")
			mustAppend(t, log, "example.b")
			log.setNow(day(2))
			mustAppend(t, log, "example.c")
			log.setNow(day(3))
			mustAppend(t, log, "example.d")

			log.setNow(day(20))
			failRemoving(log, tc.blocked, cause)
			err := log.Append(testEntry{Action: "example.e"})
			var retention *RetentionError
			if !errors.As(err, &retention) || !errors.Is(err, cause) {
				t.Fatalf("Append() error = %v, want a RetentionError with the cause", err)
			}

			files, err := dayFiles(log.Dir())
			if err != nil || len(files) != tc.left+1 {
				t.Fatalf("day files = %v (%v), want %d expired ones left", files, err, tc.left)
			}
			lines := readLines(t, dayPath(log, 20))
			if last := parseLine[testEntry](lines[len(lines)-1]); last.rec.Entry.Action != "example.e" {
				t.Fatalf("last line = %s, want the new entry", lines[len(lines)-1])
			}
			first := parseLine[testEntry](lines[0])
			if tc.through == 0 && (len(lines) != 1 || first.rec.Kind != "") {
				t.Fatalf("lines = %q, want no cut when nothing was removed", lines)
			}
			if tc.through != 0 && (len(lines) != 2 || first.rec.Kind != KindCut || first.rec.Cut.ThroughSeq != tc.through) {
				t.Fatalf("lines = %q, want a cut through %d before the entry", lines, tc.through)
			}
			if report := verify(t, log.Log, nil); report.Broken {
				t.Fatalf("report = %+v, want an intact chain", report)
			}

			log.remove = nil
			mustAppend(t, log, "example.f")
			if files, err := dayFiles(log.Dir()); err != nil || len(files) != 1 {
				t.Fatalf("day files = %v (%v), want the next Append to remove the rest", files, err)
			}
			if report := verify(t, log.Log, nil); report.Broken {
				t.Fatalf("report after the retry = %+v, want an intact chain", report)
			}
		})
	}
}

func TestFailedWriteIsNoRetentionError(t *testing.T) {
	log := newTestLog(t, day(1), Options[testEntry]{RetentionDays: 2})
	mustAppend(t, log, "example.a")
	if err := os.WriteFile(filepath.Join(log.Dir(), "2026-03-01.jsonl"), []byte("torn"), fileMode); err != nil {
		t.Fatal(err)
	}
	log.setNow(day(20))
	err := log.Append(testEntry{Action: "example.b"})
	var retention *RetentionError
	if err == nil || errors.As(err, &retention) {
		t.Fatalf("Append() error = %v, want one that does not claim the entry was written", err)
	}
}
