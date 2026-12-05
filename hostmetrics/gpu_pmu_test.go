//go:build linux

package hostmetrics

import (
	"context"
	"errors"
	"syscall"
	"testing"
	"time"
)

// fakePerf serves invented counter values per event: the first read, then the second.
type fakePerf struct {
	values map[pmuEvent][2]uint64
	err    error
	opened int
	closed int
}

type fakeCounter struct {
	f *fakePerf
	v [2]uint64
	n int
}

func (f *fakePerf) Open(e pmuEvent, cpu int) (perfCounter, error) {
	if f.err != nil {
		return nil, f.err
	}
	v, ok := f.values[e]
	if !ok {
		return nil, syscall.ENOENT
	}
	f.opened++
	return &fakeCounter{f: f, v: v}, nil
}

func (c *fakeCounter) Read() (uint64, error) { c.n++; return c.v[c.n-1], nil }
func (c *fakeCounter) Close() error          { c.f.closed++; return nil }

func testPMU(root string, f *fakePerf) *intelPMU {
	return &intelPMU{root: root, open: f, interval: time.Millisecond, now: clock(time.Second)}
}

var pmuFiles = map[string]string{
	// i915 with two engines. Busy time is in ns, the invented clock advances 1 s per call.
	"sys/bus/event_source/devices/i915/type":                    "20\n",
	"sys/bus/event_source/devices/i915/cpumask":                 "0\n",
	"sys/bus/event_source/devices/i915/events/rcs0-busy":        "config=0x2\n",
	"sys/bus/event_source/devices/i915/events/vcs0-busy":        "config=0x4\n",
	"sys/bus/event_source/devices/i915/events/rcs0-busy.unit":   "ns\n",
	"sys/bus/event_source/devices/i915/events/actual-frequency": "config=0x9\n",
	// xe card with engine selectors in the format directory
	"sys/bus/event_source/devices/xe_0000_03_00.0/type":                       "21\n",
	"sys/bus/event_source/devices/xe_0000_03_00.0/cpumask":                    "2-3\n",
	"sys/bus/event_source/devices/xe_0000_03_00.0/events/engine-active-ticks": "event=0x2\n",
	"sys/bus/event_source/devices/xe_0000_03_00.0/events/engine-total-ticks":  "event=0x3\n",
	"sys/bus/event_source/devices/xe_0000_03_00.0/format/event":               "config:0-11\n",
	"sys/bus/event_source/devices/xe_0000_03_00.0/format/gt":                  "config:60-63\n",
	"sys/bus/event_source/devices/xe_0000_03_00.0/format/engine_class":        "config:20-27\n",
	"sys/bus/event_source/devices/xe_0000_03_00.0/format/engine_instance":     "config:12-19\n",
	// other PMUs are ignored
	"sys/bus/event_source/devices/amd_iommu_0/type": "9\n",
	"sys/bus/event_source/devices/cpu/type":         "4\n",
}

func TestIntelPMURates(t *testing.T) {
	root := tree(t, pmuFiles)
	xe := func(class, inst uint64, ev uint64) pmuEvent {
		return pmuEvent{Type: 21, Config: ev | inst<<12 | class<<20}
	}
	f := &fakePerf{values: map[pmuEvent][2]uint64{
		{Type: 20, Config: 2}: {100, 100 + 250_000_000}, // render engine
		{Type: 20, Config: 4}: {0, 0},                   // idle
		xe(0, 0, 2):           {10, 70},
		xe(0, 0, 3):           {100, 200}, // 60 %
		xe(2, 1, 2):           {0, 10},
		xe(2, 1, 3):           {0, 100}, // 10 %
	}}
	gpus := testPMU(root, f).intelGPUs(context.Background())
	if len(gpus) != 2 {
		t.Fatalf("gpus = %+v", gpus)
	}
	span := float64(time.Second + time.Millisecond)
	want := 100 * 250_000_000 / span
	if g := gpus[0]; g.Name != "i915" || !g.Utilization.Available || g.Utilization.Percent < want-0.001 || g.Utilization.Percent > want+0.001 || g.Memory.Available {
		t.Errorf("i915 = %+v, want %v", g, want)
	}
	if g := gpus[1]; g.Name != "xe_0000_03_00.0" || g.Utilization.Percent != 60 {
		t.Errorf("xe = %+v", g)
	}
	if f.opened != 2+4 || f.closed != f.opened {
		t.Errorf("opened %d, closed %d", f.opened, f.closed)
	}
}

func TestIntelPMUDenied(t *testing.T) {
	for _, e := range []error{syscall.EACCES, syscall.EPERM} {
		f := &fakePerf{err: e}
		gpus := testPMU(tree(t, pmuFiles), f).intelGPUs(context.Background())
		if len(gpus) != 2 || gpus[0].Utilization.Available || gpus[1].Utilization.Available {
			t.Fatalf("%v: gpus = %+v", e, gpus)
		}
	}
}

func TestIntelPMUUnusable(t *testing.T) {
	root := tree(t, pmuFiles)
	// counter went backwards: no rate
	f := &fakePerf{values: map[pmuEvent][2]uint64{{Type: 20, Config: 2}: {500, 100}}}
	if gpus := testPMU(root, f).intelGPUs(context.Background()); gpus[0].Utilization.Available {
		t.Errorf("backwards: %+v", gpus[0])
	}
	// other failure than permission: not available, no error
	f = &fakePerf{err: errors.New("invented failure")}
	if gpus := testPMU(root, f).intelGPUs(context.Background()); len(gpus) != 2 || gpus[0].Utilization.Available {
		t.Errorf("failure: %+v", gpus)
	}
	// no tree
	if gpus := testPMU(t.TempDir(), f).intelGPUs(context.Background()); len(gpus) != 0 {
		t.Errorf("empty: %+v", gpus)
	}
}

func TestIntelPMUContext(t *testing.T) {
	f := &fakePerf{values: map[pmuEvent][2]uint64{{Type: 20, Config: 2}: {0, 1}}}
	p := testPMU(tree(t, pmuFiles), f)
	p.interval = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	gpus := p.intelGPUs(ctx)
	if time.Since(start) > time.Second || gpus[0].Utilization.Available || f.closed != f.opened {
		t.Errorf("gpus = %+v, opened %d, closed %d", gpus, f.opened, f.closed)
	}
}

func TestParseFormat(t *testing.T) {
	for in, ok := range map[string]bool{"config:0-7": true, "config1:60-63": true, "config:12": true, "config:7-0": false, "config:0-64": false, "other:0-1": false, "config": false, "config:x": false} {
		if _, _, _, got := parseFormat(in); got != ok {
			t.Errorf("%q: %v", in, got)
		}
	}
}

func TestFirstCPU(t *testing.T) {
	for in, want := range map[string]int{"0": 0, "2-3": 2, "5,7": 5, "": 0, "junk": 0} {
		root := tree(t, map[string]string{"m": in})
		if got := firstCPU(root + "/m"); got != want {
			t.Errorf("%q: %d", in, got)
		}
	}
}

func TestSampleAllGPUSources(t *testing.T) {
	files := map[string]string{
		"proc/stat":    procStat(10, 90),
		"proc/meminfo": meminfo,
		"sys/class/drm/card0/device/gpu_busy_percent": "5\n",
	}
	for k, v := range pmuFiles {
		files[k] = v
	}
	s := newTest(t, tree(t, files), Options{Commander: reply("Example Card, 50, 100, 200\n", nil)})
	s.gpu.pmu = testPMU(s.gpu.root, &fakePerf{err: syscall.EACCES})
	snap, err := s.Sample(context.Background())
	if err != nil || len(snap.GPUs) != 4 {
		t.Fatalf("snap = %+v, err = %v", snap.GPUs, err)
	}
	// nvidia-smi, amdgpu, then one entry per Intel card, each card once
	if n := []string{snap.GPUs[0].Name, snap.GPUs[1].Name, snap.GPUs[2].Name, snap.GPUs[3].Name}; n[0] != "Example Card" || n[1] != "card0" || n[2] != "i915" || n[3] != "xe_0000_03_00.0" {
		t.Errorf("names = %v", n)
	}
}
