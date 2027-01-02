package codemetrics

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// countChanges fills in FileResult.Changes from the commits since since.
func (s *selection) countChanges(since time.Time) error {
	// Before the first commit there is no history.
	_, said, code, err := s.git("rev-parse", "--quiet", "--verify", "HEAD")
	if err == nil && code > 1 {
		err = refusal(said, code)
	}
	if err != nil {
		return err
	}
	s.result.ChangedDays = s.ChangedDays
	if code == 1 {
		return nil
	}
	out, said, code, err := s.git("log", "-z", "--name-status", "--format=", "--topo-order", "--no-merges", "--find-renames",
		"--relative", "--no-show-signature", "--no-ext-diff", "--no-textconv", "--ignore-submodules=all",
		"--max-age="+strconv.FormatInt(since.Unix(), 10), "HEAD", "--")
	switch {
	case errors.Is(err, errCut):
		s.result.ChangesCut = true
	case err != nil:
		return err
	case code != 0:
		return refusal(said, code)
	}
	counts := changeCounts(string(out))
	for i := range s.result.Files {
		s.result.Files[i].Changes = counts[s.result.Files[i].Path]
	}
	return nil
}

// changeCounts reads the log, newest commit first, and counts the changes of every file under the name it has
// now.
func changeCounts(log string) map[string]int {
	counts := map[string]int{}
	// names maps an older name to the one of today, "" for a name that belonged to another file.
	names := map[string]string{}
	today := func(name string) string {
		if now, ok := names[name]; ok {
			return now
		}
		return name
	}
	fields := strings.Split(log, "\x00")
	// What follows the last NUL is no whole field.
	fields = fields[:len(fields)-1]
	for i := 0; i+1 < len(fields); i += 2 {
		status := strings.TrimLeft(fields[i], "\n")
		if strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C") {
			if i+2 >= len(fields) {
				break
			}
			from, to := fields[i+1], fields[i+2]
			now := today(to)
			counts[now]++
			if strings.HasPrefix(status, "R") {
				names[to], names[from] = "", now
			}
			i++
			continue
		}
		counts[today(fields[i+1])]++
	}
	delete(counts, "")
	return counts
}
