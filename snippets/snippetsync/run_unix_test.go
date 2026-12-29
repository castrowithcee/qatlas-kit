//go:build !windows

package snippetsync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// cancelScript runs a shell script in the way of a call of Git, cancels it the given time after it wrote the file
// named by $1, and returns how long it took to end.
func cancelScript(ctx context.Context, script, started string, after time.Duration) (time.Duration, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cancelled := make(chan time.Time, 1)
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Lstat(started); err == nil {
				break
			}
			time.Sleep(50 * time.Microsecond)
		}
		time.Sleep(after)
		cancelled <- time.Now()
		cancel()
	}()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script, "sh", started)
	cmd.WaitDelay = killDelay
	cmd.Stdout = new(bytes.Buffer) // a pipe, which every process of the script keeps open
	err := runContained(cmd)
	return time.Since(<-cancelled), err
}

func TestCancelReachesAProcessThatIsStarting(t *testing.T) {
	const rounds, together = 400, 8
	dir := t.TempDir()
	slots := make(chan struct{}, together)
	var all sync.WaitGroup
	for i := range rounds {
		slots <- struct{}{}
		all.Go(func() {
			defer func() { <-slots }()
			// The delays spread over the moment in which the shell starts sleep.
			after := time.Duration(i%40) * 50 * time.Microsecond
			took, err := cancelScript(t.Context(), `: >"$1"; sleep 60; echo done`, filepath.Join(dir, fmt.Sprint(i)), after)
			if err == nil || took >= killDelay/2 {
				t.Errorf("cancelled %v after the start, a process stayed for %v: %v", after, took, err)
			}
		})
	}
	all.Wait()
}

func TestCancelLetsAProgramTidyUp(t *testing.T) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	// The shell writes the file itself: a program for it would get the next request to end.
	_, err := cancelScript(t.Context(), `trap ': >"$1.tidy"; exit 0' TERM; : >"$1"; while :; do sleep 0.01; done`, started, 0)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := os.Lstat(started + ".tidy"); err != nil {
		t.Errorf("the program could not tidy up: %v", err)
	}
}
