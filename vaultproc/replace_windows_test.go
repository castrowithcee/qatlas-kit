package vaultproc

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/selfupdate"
)

// Windows has no handover: an update locks the process, and a Drain gives a running operation no more time.
func TestUpdateLocksOnWindows(t *testing.T) {
	started := make(chan struct{}, 1)
	r := serveLongs(t, LongGroup{MaxDuration: time.Hour, Drain: time.Hour}, map[string]LongFunc{
		"op": func(ctx context.Context, _ *LongSession, _ []byte) error {
			started <- struct{}{}
			<-ctx.Done()
			return ctx.Err()
		}})
	call := callLong(t, r, "op", nil)
	await(t, "the operation", started)
	replacement := NewReplacement(r.client)
	if err := replacement.BeforeReplace(testContext(t), selfupdate.ReleaseFiles{}); err != nil {
		t.Fatal(err)
	}
	replacement.AfterReplace(testContext(t), selfupdate.ReleaseFiles{})
	if result := replacement.Finish(); result != (ReplacementResult{Outcome: OutcomeLocked, Reason: HandoverUnsupported}) {
		t.Errorf("the update = %+v", result)
	}
	if _, err := outcome(call); !errors.Is(err, ErrOutcomeUnknown) || !errors.Is(err, ErrNotRunning) {
		t.Errorf("the operation = %v, want the lock", err)
	}
	awaitStopped(t, r)
	if _, err := r.client.Status(testContext(t)); !errors.Is(err, ErrNotRunning) {
		t.Errorf("status after the update = %v", err)
	}
}
