package hostmetrics

import (
	"context"
	"runtime"
	"testing"
	"time"
)

// TestRealHostIsPlausible runs against the host the test runs on. It checks bounds, not values.
func TestRealHostIsPlausible(t *testing.T) {
	s, err := New(Options{Filesystems: []string{defaultFilesystem, t.TempDir()}})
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
	// Two Samples a moment apart can share a tick of the CPU counters, so the CPU gets a pause between
	// them. Every platform must deliver network, and CPU except macOS, which has no source without cgo.
	// GPUs are logged, not required: most CI hosts have none. Run with -v to see them.
	for _, g := range snap.GPUs {
		t.Logf("gpu %q: utilization %+v, memory %+v", g.Name, g.Utilization, g.Memory)
	}
	if len(snap.GPUs) == 0 {
		t.Log("no GPU measured")
	}
	time.Sleep(300 * time.Millisecond)
	snap, err = s.Sample(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if c := snap.CPU; (!c.Available && runtime.GOOS != "darwin") || c.Percent < 0 || c.Percent > 100 {
		t.Errorf("cpu: %+v", c)
	}
	if n := snap.Network; !n.Available || n.ReceivedPerSecond < 0 || n.SentPerSecond < 0 {
		t.Errorf("network: %+v", n)
	}
}
