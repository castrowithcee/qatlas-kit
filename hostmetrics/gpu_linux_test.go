//go:build linux

package hostmetrics

import (
	"context"
	"testing"
	"time"
)

func TestAMDSysfsTree(t *testing.T) {
	root := tree(t, map[string]string{
		"sys/class/drm/card0/device/gpu_busy_percent":    "42\n",
		"sys/class/drm/card0/device/mem_info_vram_used":  "1000\n",
		"sys/class/drm/card0/device/mem_info_vram_total": "4000\n",
		// busy value only: memory not available
		"sys/class/drm/card1/device/gpu_busy_percent": "7\n",
		// a card of another driver has no gpu_busy_percent and is not counted
		"sys/class/drm/card2/device/mem_info_vram_total": "9000\n",
		// connector entries and unrelated names are skipped
		"sys/class/drm/card0-DP-1/device/gpu_busy_percent": "99\n",
		"sys/class/drm/renderD128/device/gpu_busy_percent": "99\n",
		// unreadable values
		"sys/class/drm/card3/device/gpu_busy_percent": "lots\n",
	})
	gpus := amdGPUs(root)
	if len(gpus) != 2 {
		t.Fatalf("gpus = %+v", gpus)
	}
	if g := gpus[0]; g.Name != "card0" || g.Utilization.Percent != 42 || !g.Memory.Available || g.Memory.Percent != 25 {
		t.Errorf("card0 = %+v", g)
	}
	if g := gpus[1]; g.Name != "card1" || !g.Utilization.Available || g.Memory.Available {
		t.Errorf("card1 = %+v", g)
	}
}

func TestAMDNoDirectory(t *testing.T) {
	if gpus := amdGPUs(t.TempDir()); len(gpus) != 0 {
		t.Fatalf("gpus = %+v", gpus)
	}
}

func TestSampleGPUs(t *testing.T) {
	files := map[string]string{
		"proc/stat":    procStat(10, 90),
		"proc/meminfo": meminfo,
		"sys/class/drm/card0/device/gpu_busy_percent": "5\n",
	}
	cmd := reply("Example Card, 50, 100, 200\n", nil)

	s := newTest(t, tree(t, files), Options{Commander: cmd})
	s.gpu.timeout = gpuTimeout
	snap, err := s.Sample(context.Background())
	if err != nil || len(snap.GPUs) != 2 || snap.GPUs[0].Name != "Example Card" || snap.GPUs[1].Name != "card0" {
		t.Fatalf("snap = %+v, err = %v", snap.GPUs, err)
	}

	s = newTest(t, tree(t, files), Options{Commander: cmd, DisableGPU: true})
	if snap, err = s.Sample(context.Background()); err != nil || len(snap.GPUs) != 0 {
		t.Fatalf("disabled: %+v, %v", snap.GPUs, err)
	}

	hang := fakeCmd(func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	s = newTest(t, tree(t, files), Options{Commander: hang})
	s.gpu.timeout = 50 * time.Millisecond
	if snap, err = s.Sample(context.Background()); err != nil || len(snap.GPUs) != 1 || !snap.Memory.Available {
		t.Fatalf("hang: %+v, %v", snap, err)
	}
}
