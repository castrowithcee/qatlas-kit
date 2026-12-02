//go:build darwin

package hostmetrics

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const defaultFilesystem = "/"

// darwinHost reads sysctl and the routing socket dump. Options.Root does not apply.
type darwinHost struct {
	ifaces map[string]bool // empty selects all interfaces but loopback
}

func newPlatform(o Options) (platform, error) {
	h := &darwinHost{ifaces: map[string]bool{}}
	for _, n := range o.Interfaces {
		h.ifaces[n] = true
	}
	return h, nil
}

// cpu is not available: the tick counters of macOS need Mach calls, which need cgo.
func (h *darwinHost) cpu(time.Time) (cpuReading, error) {
	return cpuReading{}, fmt.Errorf("hostmetrics: CPU load on macOS: %w", errors.ErrUnsupported)
}

// sysctlNumber reads an integer sysctl of 4 or 8 bytes.
func sysctlNumber(name string) (uint64, error) {
	b, err := unix.SysctlRaw(name)
	if err != nil {
		return 0, err
	}
	switch len(b) {
	case 4:
		return uint64(binary.LittleEndian.Uint32(b)), nil
	case 8:
		return binary.LittleEndian.Uint64(b), nil
	}
	return 0, fmt.Errorf("hostmetrics: sysctl %s has %d bytes", name, len(b))
}

// memory counts free, speculative, file-backed (external) and purgeable pages as available. Wired and
// compressed memory counts as used.
func (h *darwinHost) memory() (Usage, error) {
	total, err := sysctlNumber("hw.memsize")
	if err != nil {
		return Usage{}, err
	}
	var pages uint64
	for _, name := range []string{"vm.page_free_count", "vm.page_speculative_count", "vm.page_pageable_external_count", "vm.page_purgeable_count"} {
		n, err := sysctlNumber(name)
		if err != nil {
			return Usage{}, err
		}
		pages += n
	}
	avail := min(pages*uint64(unix.Getpagesize()), total)
	return usage(total-avail, total), nil
}

func (h *darwinHost) swap() (Usage, error) {
	b, err := unix.SysctlRaw("vm.swapusage")
	if err != nil {
		return Usage{}, err
	}
	return parseSwapUsage(b)
}

func (h *darwinHost) filesystem(path string) (Usage, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return Usage{}, err
	}
	return diskUsage(uint64(st.Bsize), st.Blocks, st.Bfree, st.Bavail)
}

func (h *darwinHost) network(now time.Time) (netReading, error) {
	rib, err := syscall.RouteRIB(syscall.NET_RT_IFLIST2, 0)
	if err != nil {
		return netReading{}, err
	}
	ifs, err := net.Interfaces()
	if err != nil {
		return netReading{}, err
	}
	names := make(map[int]string, len(ifs))
	for _, i := range ifs {
		names[i.Index] = i.Name
	}
	r := netReading{at: now}
	n := 0
	for _, c := range parseIfList2(rib) {
		name := names[c.index]
		if c.loopback || name == "" || (len(h.ifaces) > 0 && !h.ifaces[name]) {
			continue
		}
		r.received += c.received
		r.sent += c.sent
		n++
	}
	if n == 0 {
		return netReading{}, errors.New("hostmetrics: no network interface selected")
	}
	return r, nil
}
