//go:build linux

package hostmetrics

import (
	"context"
	"testing"
)

// TestRealHostIsPlausible runs against the host the test runs on. It checks bounds, not values.
func TestRealHostIsPlausible(t *testing.T) {
	s, err := New(Options{DisableGPU: true, Filesystems: []string{"/", t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s.Sample(ctx)
	snap, err := s.Sample(ctx)
	if err != nil {
		t.Fatal(err)
	}
	usages := map[string]Usage{"memory": snap.Memory, "swap": snap.Swap}
	for _, f := range snap.Filesystems {
		usages["fs "+f.Path] = f.Usage
	}
	for name, u := range usages {
		if !u.Available {
			t.Errorf("%s not available", name)
			continue
		}
		if u.Used > u.Total || u.Percent < 0 || u.Percent > 100 {
			t.Errorf("%s implausible: %+v", name, u)
		}
	}
	if snap.Memory.Total == 0 {
		t.Error("memory total is zero")
	}
	if snap.CPU.Available && (snap.CPU.Percent < 0 || snap.CPU.Percent > 100) {
		t.Errorf("cpu: %+v", snap.CPU)
	}
	if n := snap.Network; n.Available && (n.ReceivedPerSecond < 0 || n.SentPerSecond < 0) {
		t.Errorf("network: %+v", n)
	}
}
