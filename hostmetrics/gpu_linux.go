//go:build linux

package hostmetrics

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// amdGPUs lists the cards of the amdgpu driver. It reads one directory, /sys/class/drm, and a few files of
// each card entry, which is cheap. Only entries with gpu_busy_percent count, a file the AMD driver writes,
// so a card that another source reports is not counted twice.
func amdGPUs(root string) []GPU {
	dir := filepath.Join(root, "sys", "class", "drm")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var gpus []GPU
	for _, e := range entries {
		name := e.Name()
		if !isCard(name) {
			continue
		}
		dev := filepath.Join(dir, name, "device")
		busy, ok := readUint(filepath.Join(dev, "gpu_busy_percent"))
		if !ok {
			continue
		}
		if len(gpus) == maxGPUs {
			break
		}
		g := GPU{Name: gpuName(name), Utilization: Load{Percent: clampPercent(float64(busy)), Available: busy <= 100}}
		used, ok1 := readUint(filepath.Join(dev, "mem_info_vram_used"))
		total, ok2 := readUint(filepath.Join(dev, "mem_info_vram_total"))
		if ok1 && ok2 {
			g.Memory = usage(used, total)
		}
		gpus = append(gpus, g)
	}
	return gpus
}

// isCard matches "card<digits>" and not connector entries such as "card0-DP-1".
func isCard(name string) bool {
	n, ok := strings.CutPrefix(name, "card")
	if !ok || n == "" {
		return false
	}
	_, err := strconv.ParseUint(n, 10, 32)
	return err == nil
}

func readUint(path string) (uint64, bool) {
	s, err := readFile(path)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 10, 64)
	return v, err == nil
}
