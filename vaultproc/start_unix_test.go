//go:build linux || darwin

package vaultproc

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"
)

// TestClientAsksWhileTheProcessStarts repeats the start, because the client has to hit the moment in which
// the socket is set up.
func TestClientAsksWhileTheProcessStarts(t *testing.T) {
	cfg := testConfig(t)
	id := newIdentity(t)
	client := &Client{Endpoint: cfg.Endpoint, Recipient: id.Recipient().String(), Version: cfg.Version, ProofLabel: cfg.ProofLabel}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const askers = 4
	for range 100 {
		server, err := NewServer(cfg, State{Identity: id, Document: []byte(testDocument)}, false)
		if err != nil {
			t.Fatal(err)
		}
		answered := make(chan error, askers)
		var asked sync.WaitGroup
		asked.Add(askers)
		for range askers {
			go func() {
				_, err := client.Status(ctx)
				asked.Done()
				for errors.Is(err, ErrNotRunning) && ctx.Err() == nil {
					_, err = client.Status(ctx)
				}
				answered <- err
			}()
		}
		asked.Wait()
		l, err := cfg.Endpoint.ListenWith(localipc.ListenOptions{Refused: server.Refused})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- server.Serve(l) }()
		for range askers {
			err = errors.Join(err, <-answered)
		}
		_ = server.Close()
		<-done
		if err != nil {
			t.Fatalf("status while the process starts = %v; want ErrNotRunning or an answer", err)
		}
	}
}
