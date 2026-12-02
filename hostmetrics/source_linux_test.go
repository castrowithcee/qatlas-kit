//go:build linux

package hostmetrics

import (
	"context"
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func baseTree() map[string]string {
	return map[string]string{
		"proc/stat":                    procStat(100, 900),
		"proc/meminfo":                 meminfo,
		"proc/net/dev":                 netDev(1000, 2000),
		"sys/class/net/eth0/device/x":  "",
		"sys/class/net/eth0/type":      "1",
		"sys/class/net/wlan0/device/x": "",
		"sys/class/net/lo/type":        "772",
		"sys/class/net/docker0/type":   "1",
		"sys/class/net/veth1a/type":    "1",
	}
}

func TestCPUMemorySwapNetworkRates(t *testing.T) {
	root := tree(t, baseTree())
	s := newTest(t, root, Options{DisableGPU: true})
	ctx := context.Background()

	first, err := s.Sample(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if first.CPU.Available || first.Network.Available {
		t.Fatalf("first snapshot has rates: %+v %+v", first.CPU, first.Network)
	}
	if !first.Memory.Available || first.Memory.Total != 8000000*1024 || first.Memory.Used != 2000000*1024 || !near(first.Memory.Percent, 25) {
		t.Errorf("memory: %+v", first.Memory)
	}
	if first.Swap.Total != 2000000*1024 || first.Swap.Used != 1500000*1024 || !near(first.Swap.Percent, 75) {
		t.Errorf("swap: %+v", first.Swap)
	}

	// 200 busy of 1000 ticks, over two seconds; only eth0 and wlan0 have a device.
	write(t, root, "proc/stat", procStat(300, 1700))
	write(t, root, "proc/net/dev", netDev(5000, 6000))
	second, err := s.Sample(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !second.CPU.Available || !near(second.CPU.Percent, 20) {
		t.Errorf("cpu: %+v", second.CPU)
	}
	if n := second.Network; !n.Available || !near(n.ReceivedPerSecond, 2*4000/2.0) || !near(n.SentPerSecond, 2*4000/2.0) {
		t.Errorf("network: %+v", n)
	}
}

func TestNetworkSelectionByName(t *testing.T) {
	files := baseTree()
	files["sys/class/net/lo/device/x"] = "" // a loopback with a device is still never counted
	root := tree(t, files)
	s := newTest(t, root, Options{DisableGPU: true, Interfaces: []string{"veth1a", "lo", "missing"}})
	ctx := context.Background()
	if _, err := s.Sample(ctx); err != nil {
		t.Fatal(err)
	}
	write(t, root, "proc/net/dev", netDev(1000, 2000)+" veth1a: 9000 1 0 0 0 0 0 0 11000 1 0 0 0 0 0 0\n")
	got, _ := s.Sample(ctx)
	// Only veth1a counts: 7000 + 9000 received and 7000 + 11000 sent, against 7000 each before.
	if n := got.Network; !n.Available || !near(n.ReceivedPerSecond, 4500) || !near(n.SentPerSecond, 5500) {
		t.Fatalf("network: %+v", n)
	}
}

func TestNetworkNoInterfaceIsUnavailable(t *testing.T) {
	files := baseTree()
	delete(files, "sys/class/net/eth0/device/x")
	delete(files, "sys/class/net/wlan0/device/x")
	s := newTest(t, tree(t, files), Options{DisableGPU: true})
	ctx := context.Background()
	for range 2 {
		snap, _ := s.Sample(ctx)
		if snap.Network.Available {
			t.Fatalf("network without device interfaces: %+v", snap.Network)
		}
	}
}

func TestNetworkCounterResetHasNoRate(t *testing.T) {
	root := tree(t, baseTree())
	s := newTest(t, root, Options{DisableGPU: true})
	ctx := context.Background()
	s.Sample(ctx)
	write(t, root, "proc/net/dev", netDev(10, 10))
	if snap, _ := s.Sample(ctx); snap.Network.Available {
		t.Fatalf("rate from a reset counter: %+v", snap.Network)
	}
}

func TestMissingSourcesAreUnavailable(t *testing.T) {
	s := newTest(t, t.TempDir(), Options{DisableGPU: true})
	snap, err := s.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snap.CPU.Available || snap.Memory.Available || snap.Swap.Available || snap.Network.Available {
		t.Fatalf("values of a missing source are available: %+v", snap)
	}
}

func TestMemoryWithoutMemAvailableIsUnavailable(t *testing.T) {
	files := baseTree()
	files["proc/meminfo"] = "MemTotal: 100 kB\nMemFree: 50 kB\n"
	snap, _ := newTest(t, tree(t, files), Options{}).Sample(context.Background())
	if snap.Memory.Available {
		t.Fatalf("memory: %+v", snap.Memory)
	}
}

func TestCgroupV2(t *testing.T) {
	files := baseTree()
	files["sys/fs/cgroup/cgroup.controllers"] = "cpu memory"
	files["sys/fs/cgroup/cpu.max"] = "50000 100000"
	files["sys/fs/cgroup/cpu.stat"] = "usage_usec 1000000\nuser_usec 1\n"
	files["sys/fs/cgroup/memory.max"] = "1073741824"
	files["sys/fs/cgroup/memory.current"] = "536870912"
	files["sys/fs/cgroup/memory.stat"] = "anon 1\ninactive_file 268435456\n"
	root := tree(t, files)
	s := newTest(t, root, Options{DisableGPU: true})
	ctx := context.Background()
	s.Sample(ctx)
	// 0.5 CPU-seconds used in 2 wall seconds with a limit of half a CPU: 50 percent.
	write(t, root, "sys/fs/cgroup/cpu.stat", "usage_usec 1500000\n")
	snap, _ := s.Sample(ctx)
	if !snap.CPU.Available || !near(snap.CPU.Percent, 50) {
		t.Errorf("cpu: %+v", snap.CPU)
	}
	m := snap.Memory
	if m.Total != 1<<30 || m.Used != 268435456 || !near(m.Percent, 25) {
		t.Errorf("memory: %+v", m)
	}
}

func TestCgroupV2WithoutLimitUsesHost(t *testing.T) {
	files := baseTree()
	files["sys/fs/cgroup/cgroup.controllers"] = "cpu memory"
	files["sys/fs/cgroup/cpu.max"] = "max 100000"
	files["sys/fs/cgroup/memory.max"] = "max"
	files["sys/fs/cgroup/memory.current"] = "1"
	snap, _ := newTest(t, tree(t, files), Options{}).Sample(context.Background())
	if snap.Memory.Total != 8000000*1024 {
		t.Errorf("memory: %+v", snap.Memory)
	}
}

func TestCgroupV1(t *testing.T) {
	files := baseTree()
	files["sys/fs/cgroup/cpu/cpu.cfs_quota_us"] = "200000"
	files["sys/fs/cgroup/cpu/cpu.cfs_period_us"] = "100000"
	files["sys/fs/cgroup/cpuacct/cpuacct.usage"] = "1000000000"
	files["sys/fs/cgroup/memory/memory.limit_in_bytes"] = "2147483648"
	files["sys/fs/cgroup/memory/memory.usage_in_bytes"] = "1073741824"
	files["sys/fs/cgroup/memory/memory.stat"] = "cache 1\ntotal_inactive_file 536870912\n"
	root := tree(t, files)
	s := newTest(t, root, Options{DisableGPU: true})
	ctx := context.Background()
	s.Sample(ctx)
	// 2 CPU-seconds in 2 wall seconds of a 2 CPU limit: 50 percent.
	write(t, root, "sys/fs/cgroup/cpuacct/cpuacct.usage", "3000000000")
	snap, _ := s.Sample(ctx)
	if !snap.CPU.Available || !near(snap.CPU.Percent, 50) {
		t.Errorf("cpu: %+v", snap.CPU)
	}
	if m := snap.Memory; m.Total != 2<<30 || m.Used != 536870912 || !near(m.Percent, 25) {
		t.Errorf("memory: %+v", m)
	}
}

func TestCgroupV1WithoutLimitUsesHost(t *testing.T) {
	files := baseTree()
	files["sys/fs/cgroup/cpu/cpu.cfs_quota_us"] = "-1"
	files["sys/fs/cgroup/cpu/cpu.cfs_period_us"] = "100000"
	files["sys/fs/cgroup/cpuacct/cpuacct.usage"] = "1"
	files["sys/fs/cgroup/memory/memory.limit_in_bytes"] = "9223372036854771712"
	files["sys/fs/cgroup/memory/memory.usage_in_bytes"] = "1"
	root := tree(t, files)
	s := newTest(t, root, Options{DisableGPU: true})
	ctx := context.Background()
	s.Sample(ctx)
	write(t, root, "proc/stat", procStat(300, 1700))
	snap, _ := s.Sample(ctx)
	if !near(snap.CPU.Percent, 20) || snap.Memory.Total != 8000000*1024 {
		t.Errorf("host values expected: %+v %+v", snap.CPU, snap.Memory)
	}
}
