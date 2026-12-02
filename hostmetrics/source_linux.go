//go:build linux

package hostmetrics

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const defaultFilesystem = "/"

// maxFile bounds what is read from a file of /proc, /sys or the cgroup tree.
const maxFile = 1 << 20

const loopbackType = "772" // ARPHRD_LOOPBACK in /sys/class/net/<name>/type

type linuxHost struct {
	root   string
	ifaces map[string]bool // empty selects the interfaces that have a device
}

func newPlatform(o Options) (platform, error) {
	h := &linuxHost{root: o.Root, ifaces: map[string]bool{}}
	if h.root == "" {
		h.root = "/"
	}
	for _, n := range o.Interfaces {
		h.ifaces[n] = true
	}
	return h, nil
}

func (h *linuxHost) path(elem ...string) string {
	return filepath.Join(append([]string{h.root}, elem...)...)
}

func readFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFile))
	return strings.TrimSpace(string(b)), err
}

// keyed parses "key: value ..." or "key value" lines into the first number after the key.
func keyed(text string) map[string]uint64 {
	m := map[string]uint64{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(strings.Replace(line, ":", " ", 1))
		if len(f) >= 2 {
			if v, err := strconv.ParseUint(f[1], 10, 64); err == nil {
				m[f[0]] = v
			}
		}
	}
	return m
}

func (h *linuxHost) cpu(now time.Time) (cpuReading, error) {
	if r, ok := h.cgroupCPU(now); ok {
		return r, nil
	}
	text, err := readFile(h.path("proc/stat"))
	if err != nil {
		return cpuReading{}, err
	}
	line, _, _ := strings.Cut(text, "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return cpuReading{}, errors.New("hostmetrics: unexpected /proc/stat")
	}
	var total, idle float64
	for i, s := range f[1:] {
		if i >= 8 { // guest time is already part of user time
			break
		}
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return cpuReading{}, fmt.Errorf("hostmetrics: /proc/stat: %w", err)
		}
		total += float64(v)
		if i == 3 || i == 4 { // idle, iowait
			idle += float64(v)
		}
	}
	return cpuReading{busy: total - idle, total: total}, nil
}

func (h *linuxHost) memory() (Usage, error) {
	if u, ok := h.cgroupMemory(); ok {
		return u, nil
	}
	m, err := h.meminfo()
	if err != nil {
		return Usage{}, err
	}
	total, avail := m["MemTotal"], m["MemAvailable"]
	if total == 0 || !hasKey(m, "MemAvailable") {
		return Usage{}, errors.New("hostmetrics: /proc/meminfo has no MemTotal or MemAvailable")
	}
	return usage((total-min(avail, total))*1024, total*1024), nil
}

func hasKey(m map[string]uint64, k string) bool { _, ok := m[k]; return ok }

func (h *linuxHost) swap() (Usage, error) {
	m, err := h.meminfo()
	if err != nil {
		return Usage{}, err
	}
	if !hasKey(m, "SwapTotal") || !hasKey(m, "SwapFree") {
		return Usage{}, errors.New("hostmetrics: /proc/meminfo has no swap lines")
	}
	total := m["SwapTotal"]
	return usage((total-min(m["SwapFree"], total))*1024, total*1024), nil
}

func (h *linuxHost) meminfo() (map[string]uint64, error) {
	text, err := readFile(h.path("proc/meminfo"))
	if err != nil {
		return nil, err
	}
	return keyed(text), nil
}

func (h *linuxHost) filesystem(path string) (Usage, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return Usage{}, err
	}
	bs := uint64(st.Bsize)
	total := st.Blocks * bs
	used := (st.Blocks - st.Bfree) * bs
	// Like df: the percentage is of what an unprivileged user can use, so it reaches 100 when it is full.
	if usable := used + st.Bavail*bs; usable > 0 {
		u := usage(used, total)
		u.Percent = clampPercent(float64(used) / float64(usable) * 100)
		return u, nil
	}
	return Usage{}, errors.New("hostmetrics: file system reports no blocks")
}

func (h *linuxHost) network(now time.Time) (netReading, error) {
	text, err := readFile(h.path("proc/net/dev"))
	if err != nil {
		return netReading{}, err
	}
	r := netReading{at: now}
	n := 0
	for _, line := range strings.Split(text, "\n") {
		name, rest, ok := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		if !ok || !h.wanted(name) {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 9 {
			continue
		}
		rx, err1 := strconv.ParseUint(f[0], 10, 64)
		tx, err2 := strconv.ParseUint(f[8], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		r.received += rx
		r.sent += tx
		n++
	}
	if n == 0 {
		return netReading{}, errors.New("hostmetrics: no network interface selected")
	}
	return r, nil
}

func (h *linuxHost) wanted(name string) bool {
	if name == "" || name == "lo" || strings.ContainsAny(name, "/\\") {
		return false
	}
	if t, err := readFile(h.path("sys/class/net", name, "type")); err == nil && t == loopbackType {
		return false
	}
	if len(h.ifaces) > 0 {
		return h.ifaces[name]
	}
	_, err := os.Stat(h.path("sys/class/net", name, "device"))
	return err == nil
}
