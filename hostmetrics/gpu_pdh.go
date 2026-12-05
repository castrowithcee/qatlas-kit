package hostmetrics

import (
	"sort"
	"strconv"
	"strings"
)

const (
	vendorNVIDIA    = 0x10DE
	vendorMicrosoft = 0x1414 // the software renderer, which is no GPU
	maxPDHItems     = 4096
)

// pdhCounter is one instance of a performance counter, like "pid_42_luid_0x00000000_0x0000A1B2_phys_0_eng_0_engtype_3D".
type pdhCounter struct {
	Instance string
	Value    float64
}

// adapterInfo describes a graphics adapter by its LUID, from the registry. Vendor 0 is unknown. Memory is
// the dedicated video memory in bytes, 0 when unknown.
type adapterInfo struct {
	Name   string
	Vendor uint32
	Memory uint64
}

// pdhLUID returns the adapter part of an instance name ("0x00000000_0x0000a1b2", lower case) and the
// rest of the name behind it.
func pdhLUID(instance string) (luid, rest string, ok bool) {
	_, s, found := strings.Cut(instance, "luid_")
	if !found {
		return "", "", false
	}
	f := strings.SplitN(s, "_", 3)
	if len(f) < 2 {
		return "", "", false
	}
	for _, p := range f[:2] {
		if h, ok := strings.CutPrefix(p, "0x"); !ok || len(h) == 0 || len(h) > 8 {
			return "", "", false
		} else if _, err := strconv.ParseUint(h, 16, 32); err != nil {
			return "", "", false
		}
	}
	if len(f) == 3 {
		rest = f[2]
	}
	return strings.ToLower(f[0] + "_" + f[1]), rest, true
}

// pdhGPUs combines the engine utilization and the dedicated memory of the counters into GPUs. The
// instances of an engine are per process, so they are summed per engine, and the utilization of an adapter
// is the highest of its engines. Memory is available only where the registry names the dedicated video
// memory. Instances that do not parse and values that are not numbers in range are ignored.
//
// Cards that nvidia-smi already measured are not counted again: counters carry no vendor, so when
// haveNVIDIA is set, only adapters whose registry entry names another vendor than NVIDIA are taken, and an
// adapter of unknown vendor is left out. Without NVIDIA GPUs all adapters count.
func pdhGPUs(engines, memory []pdhCounter, adapters map[string]adapterInfo, haveNVIDIA bool) []GPU {
	engine := map[string]float64{} // luid + engine
	util := map[string]float64{}   // luid
	for _, c := range engines {
		luid, rest, ok := pdhLUID(c.Instance)
		if !ok || !validPercent(c.Value) {
			continue
		}
		// The engine is named by "phys_<n>_eng_<n>"; the part behind "_engtype_" is its kind.
		eng, _, _ := strings.Cut(rest, "_engtype_")
		engine[luid+"/"+eng] += c.Value
		util[luid] = 0
	}
	for k, v := range engine {
		luid, _, _ := strings.Cut(k, "/")
		util[luid] = max(util[luid], clampPercent(v))
	}
	used := map[string]float64{}
	for _, c := range memory {
		if luid, _, ok := pdhLUID(c.Instance); ok && c.Value >= 0 && c.Value < 1<<50 {
			used[luid] += c.Value
		}
	}
	luids := make([]string, 0, len(util))
	for l := range util {
		luids = append(luids, l)
	}
	sort.Strings(luids)
	var gpus []GPU
	for _, l := range luids {
		a := adapters[l]
		if a.Vendor == vendorMicrosoft || haveNVIDIA && (a.Vendor == 0 || a.Vendor == vendorNVIDIA) {
			continue
		}
		if len(gpus) == maxGPUs {
			break
		}
		g := GPU{Name: gpuName(a.Name), Utilization: Load{Percent: util[l], Available: true}}
		if g.Name == "" {
			g.Name = "GPU"
		}
		if u, ok := used[l]; ok && a.Memory > 0 {
			g.Memory = usage(uint64(u), a.Memory)
		}
		gpus = append(gpus, g)
	}
	return gpus
}

func validPercent(v float64) bool { return v >= 0 && v <= 1e6 } // false for NaN
