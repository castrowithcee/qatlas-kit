//go:build linux

package hostmetrics

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// The limits are read from the cgroup tree mounted at <root>/sys/fs/cgroup, which a container sees as its
// own. shortcut: the cgroup of the process itself is not resolved through /proc/self/cgroup, so a limit of
// a parent group is not seen outside a container; resolve it if a tool needs limits of a service unit.

func (h *linuxHost) cgroupDir() string { return h.path("sys/fs/cgroup") }

func (h *linuxHost) cgroupV2() bool {
	_, err := os.Stat(h.path("sys/fs/cgroup/cgroup.controllers"))
	return err == nil
}

// firstFile returns the content of the first readable file of paths below the cgroup tree.
func (h *linuxHost) firstFile(paths ...string) (string, bool) {
	for _, p := range paths {
		if s, err := readFile(h.path("sys/fs/cgroup", p)); err == nil {
			return s, true
		}
	}
	return "", false
}

// cgroupCPU returns a reading relative to the CPU limit; ok is false without a limit.
func (h *linuxHost) cgroupCPU(now time.Time) (cpuReading, bool) {
	var quota, period, usedMicros float64
	if h.cgroupV2() {
		max, ok := h.firstFile("cpu.max")
		f := strings.Fields(max)
		if !ok || len(f) != 2 || f[0] == "max" {
			return cpuReading{}, false
		}
		quota, _ = strconv.ParseFloat(f[0], 64)
		period, _ = strconv.ParseFloat(f[1], 64)
		stat, ok := h.firstFile("cpu.stat")
		if !ok {
			return cpuReading{}, false
		}
		usedMicros = float64(keyed(stat)["usage_usec"])
	} else {
		q, ok1 := h.firstFile("cpu/cpu.cfs_quota_us", "cpu,cpuacct/cpu.cfs_quota_us")
		p, ok2 := h.firstFile("cpu/cpu.cfs_period_us", "cpu,cpuacct/cpu.cfs_period_us")
		u, ok3 := h.firstFile("cpuacct/cpuacct.usage", "cpu,cpuacct/cpuacct.usage", "cpu/cpuacct.usage")
		if !ok1 || !ok2 || !ok3 {
			return cpuReading{}, false
		}
		quota, _ = strconv.ParseFloat(q, 64)
		period, _ = strconv.ParseFloat(p, 64)
		ns, _ := strconv.ParseFloat(u, 64)
		usedMicros = ns / 1000
	}
	if quota <= 0 || period <= 0 {
		return cpuReading{}, false
	}
	return cpuReading{busy: usedMicros, limited: true, cpus: quota / period, at: now}, true
}

// cgroupMemory returns the memory within the limit; ok is false without a limit. Inactive file cache does
// not count as used, as the container engines do not count it either.
func (h *linuxHost) cgroupMemory() (Usage, bool) {
	var limitS, curS, statS string
	var ok1, ok2, ok3 bool
	inactive := "inactive_file"
	if h.cgroupV2() {
		limitS, ok1 = h.firstFile("memory.max")
		curS, ok2 = h.firstFile("memory.current")
		statS, ok3 = h.firstFile("memory.stat")
	} else {
		limitS, ok1 = h.firstFile("memory/memory.limit_in_bytes")
		curS, ok2 = h.firstFile("memory/memory.usage_in_bytes")
		statS, ok3 = h.firstFile("memory/memory.stat")
		inactive = "total_inactive_file"
	}
	if !ok1 || !ok2 {
		return Usage{}, false
	}
	limit, err1 := strconv.ParseUint(limitS, 10, 64)
	cur, err2 := strconv.ParseUint(curS, 10, 64)
	if err1 != nil || err2 != nil || limit == 0 {
		return Usage{}, false // "max" or garbage
	}
	// A v1 group without a limit reports a huge number; a limit above the host's memory limits nothing.
	if m, err := h.meminfo(); err == nil && limit >= m["MemTotal"]*1024 {
		return Usage{}, false
	}
	if ok3 {
		cur -= min(cur, keyed(statS)[inactive])
	}
	return usage(cur, limit), true
}
