package local

import (
	"bytes"
	"path"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/internal/lowpriority"
)

// levels is a writer that notes the level of the threads that use it.
type levels struct {
	bytes.Buffer
	seen []int
}

func (l *levels) Write(p []byte) (int, error) {
	level, err := lowpriority.Level()
	if err != nil {
		return 0, err
	}
	l.seen = append(l.seen, level)
	return l.Buffer.Write(p)
}

func TestLowPriority(t *testing.T) {
	// The input comes only after the start, when the priority is set.
	args := []string{"sh", "-c", "read x; ps -o nice= -p $$"}
	if runtime.GOOS == "windows" {
		args = []string{fsys.PowerShell, "-NoProfile", "-Command", "(Get-Process -Id $PID).PriorityClass"}
	}
	says := func(low bool) (string, int) {
		var out levels
		code, err := newFS(t).Run(t.Context(), fsys.Command{Args: args, Stdin: strings.NewReader("\n"), Stdout: &out, LowPriority: low})
		if err != nil || code != 0 || len(out.seen) == 0 {
			t.Fatalf("%d, %v, %q", code, err, out.String())
		}
		return strings.TrimSpace(out.String()), out.seen[0]
	}
	usual, taker := says(false)
	low, lowTaker := says(true)
	if here, err := lowpriority.Level(); err != nil || taker != here || lowTaker <= here {
		t.Errorf("the output is taken at level %d and with the option %d, here it is %d, %v", taker, lowTaker, here, err)
	}
	if runtime.GOOS == "windows" {
		if usual == "BelowNormal" || low != "BelowNormal" {
			t.Errorf("got %q and with the option %q", usual, low)
		}
		return
	}
	before, err1 := strconv.Atoi(usual)
	after, err2 := strconv.Atoi(low)
	if err1 != nil || err2 != nil || after != max(before, 10) {
		t.Errorf("got %q and with the option %q", usual, low)
	}
}

// TestListingAsksNotAboutAll keeps a listing from a folder whose file system may not answer.
func TestListingAsksNotAboutAll(t *testing.T) {
	files, dir := newFS(t), fsys.ParsePath(t.TempDir())
	for _, name := range []string{"nas", "disk"} {
		if err := files.Mkdir(t.Context(), path.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	all, err := fsys.Entries(fsys.NameOnly(t.Context(), path.Join(dir, "nas")), files, dir)
	if err != nil {
		t.Fatal(err)
	}
	if nas, disk := all["nas"], all["disk"]; !nas.NameOnly || !nas.Mode.IsDir() || !nas.ModTime.IsZero() || disk.NameOnly || disk.ModTime.IsZero() {
		t.Errorf("got %+v and %+v", nas, disk)
	}
}
