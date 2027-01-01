package filesearch

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/memfs"
	"github.com/castrowithcee/qatlas-kit/internal/lowpriority"
)

// TestReadingGivesWay asks the system for the priority of every thread that reads.
func TestReadingGivesWay(t *testing.T) {
	usual, err := lowpriority.Level()
	check(t, err)
	f := memfs.New()
	for i := range 40 {
		check(t, f.Mkdir(t.Context(), fmt.Sprintf("/home/user/%d", i), 0o755))
		check(t, f.Mkdir(t.Context(), fmt.Sprintf("/home/user/%d/.git", i), 0o755))
	}
	var mu sync.Mutex
	var levels []int
	note := func() {
		level, err := lowpriority.Level()
		mu.Lock()
		defer mu.Unlock()
		if levels = append(levels, level); err != nil {
			t.Error(err)
		}
	}
	f.Before = func(context.Context, fsys.Op, string) error { note(); return nil }
	for _, low := range []bool{false, true} {
		for _, find := range []bool{false, true} {
			levels = nil
			f.Command = func(_ context.Context, cmd fsys.Command) (int, error) {
				if note(); cmd.LowPriority != low {
					t.Errorf("%q with the priority low: %v", cmd.Args, cmd.LowPriority)
				}
				return 0, nil
			}
			if s := Read(t.Context(), Tree{Files: f, Root: memfs.HomeDir, UseGit: true, UseFind: find, LowPriority: low}).Wait(); s.Err != nil {
				t.Fatal(s.Err)
			}
			if len(levels) == 0 || low && slices.Min(levels) <= usual || !low && (slices.Min(levels) != usual || slices.Max(levels) != usual) {
				t.Errorf("low %v, find %v: the levels are %v, usual is %d", low, find, levels, usual)
			}
		}
	}
	if level, err := lowpriority.Level(); err != nil || level != usual {
		t.Errorf("the level of the caller went from %d to %d, %v", usual, level, err)
	}
}
