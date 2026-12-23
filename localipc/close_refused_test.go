//go:build linux || darwin || windows

package localipc

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

func TestRefusedMayCloseTheListener(t *testing.T) {
	e := crossEndpoint(t)
	var l net.Listener
	var closeOnce sync.Once
	closed := make(chan error, 1)
	l, err := e.ListenWith(ListenOptions{CrossVersion: &CrossVersion{Secret: testSecret(1)},
		Refused: func(net.Conn, error) { closeOnce.Do(func() { closed <- l.Close() }) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })

	// One Accept refuses the client while the other one waits for the next.
	const accepts = 2
	ended := make(chan error, accepts)
	for range accepts {
		go func() {
			for {
				conn, err := l.Accept()
				if conn != nil {
					_ = conn.Close()
				}
				var peer *PeerError
				if err != nil && !errors.As(err, &peer) {
					ended <- err
					return
				}
			}
		}()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = e.DialWith(ctx, DialOptions{CrossVersion: &CrossVersion{Secret: testSecret(2)}})
	requireRefusal(t, err, RefusedVersionCheck)

	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("Close() from Refused = %v", err)
		}
	case <-ctx.Done():
		t.Fatal("Close did not return from Refused")
	}
	for range accepts {
		select {
		case err := <-ended:
			if !errors.Is(err, net.ErrClosed) {
				t.Fatalf("Accept() after Close = %v, want net.ErrClosed", err)
			}
		case <-ctx.Done():
			t.Fatal("Accept did not end after Close")
		}
	}
}
