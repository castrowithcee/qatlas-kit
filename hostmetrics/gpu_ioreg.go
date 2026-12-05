package hostmetrics

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
)

const ioregProgram = "ioreg"

// ioregArgs are fixed. They list the graphics accelerators with their properties, on one line each.
var ioregArgs = []string{"-r", "-d", "1", "-w", "0", "-c", "IOAccelerator"}

// ioregEntry is one accelerator of the ioreg listing.
type ioregEntry struct {
	object, class, model string
	stats                map[string]string // nil when the entry has no PerformanceStatistics
}

// parseIOReg parses the listing of ioreg for the class IOAccelerator. An entry without
// PerformanceStatistics is no measurement and adds no GPU. A value that is present but not a number in
// range is an error for the whole output. A missing value is not available.
func parseIOReg(out []byte) ([]GPU, error) {
	if len(out) > maxGPUOutput {
		return nil, errors.New("hostmetrics: GPU output too long")
	}
	var entries []ioregEntry
	for _, line := range bytes.Split(out, []byte("\n")) {
		s := strings.TrimSpace(string(line))
		if rest, ok := strings.CutPrefix(s, "+-o "); ok {
			e := ioregEntry{}
			if f := strings.Fields(rest); len(f) > 0 {
				e.object = f[0]
			}
			entries = append(entries, e)
			continue
		}
		if len(entries) == 0 {
			continue
		}
		e := &entries[len(entries)-1]
		switch {
		case strings.HasPrefix(s, `"PerformanceStatistics" = {`):
			i := strings.IndexByte(s, '{')
			if !strings.HasSuffix(s, "}") {
				return nil, errors.New("hostmetrics: unexpected GPU statistics")
			}
			m, err := parseIOStats(s[i+1 : len(s)-1])
			if err != nil {
				return nil, err
			}
			e.stats = m
		case strings.HasPrefix(s, `"model" = "`):
			e.model = ioQuoted(s)
		case strings.HasPrefix(s, `"IOClass" = "`):
			e.class = ioQuoted(s)
		}
	}
	var gpus []GPU
	for _, e := range entries {
		if e.stats == nil {
			continue
		}
		if len(gpus) == maxGPUs {
			return nil, errors.New("hostmetrics: too many GPUs")
		}
		g := GPU{Name: gpuName(cmp3(e.model, e.class, e.object))}
		if v, ok := e.stats["Device Utilization %"]; ok {
			p, err := strconv.ParseUint(v, 10, 64)
			if err != nil || p > 100 {
				return nil, errors.New("hostmetrics: unexpected GPU utilization")
			}
			g.Utilization = Load{Percent: float64(p), Available: true}
		}
		// Only discrete GPUs report their own memory. Integrated ones share system memory and name no total.
		used, usedOK := e.stats["vramUsedBytes"]
		free, freeOK := e.stats["vramFreeBytes"]
		if usedOK && freeOK {
			u, err1 := strconv.ParseUint(used, 10, 64)
			f, err2 := strconv.ParseUint(free, 10, 64)
			if err1 != nil || err2 != nil || u > 1<<50 || f > 1<<50 {
				return nil, errors.New("hostmetrics: unexpected GPU memory")
			}
			g.Memory = usage(u, u+f)
		}
		gpus = append(gpus, g)
	}
	return gpus, nil
}

// ioQuoted returns the text between the first quote after "=" and the last quote of the line.
func ioQuoted(s string) string {
	i := strings.Index(s, `= "`)
	j := strings.LastIndexByte(s, '"')
	if i < 0 || j < i+3 {
		return ""
	}
	return s[i+3 : j]
}

func cmp3(a, b, c string) string {
	for _, s := range []string{a, b, c} {
		if s != "" {
			return s
		}
	}
	return ""
}

// parseIOStats parses `"key"=value,"key"=value`. Keys may contain commas, values are plain tokens or
// nested braces, which are kept as text.
func parseIOStats(s string) (map[string]string, error) {
	bad := errors.New("hostmetrics: unexpected GPU statistics")
	m := map[string]string{}
	s = strings.TrimSpace(s)
	for s != "" {
		if s[0] != '"' {
			return nil, bad
		}
		end := strings.IndexByte(s[1:], '"')
		if end < 0 || !strings.HasPrefix(s[end+2:], "=") {
			return nil, bad
		}
		key := s[1 : end+1]
		s = s[end+3:]
		i, depth, quoted := 0, 0, false
	scan:
		for ; i < len(s); i++ {
			switch c := s[i]; {
			case c == '"':
				quoted = !quoted
			case quoted:
			case c == '{':
				depth++
			case c == '}':
				depth--
			case c == ',' && depth == 0:
				break scan
			}
		}
		if quoted || depth != 0 {
			return nil, bad
		}
		m[key] = strings.TrimSpace(s[:i])
		s = strings.TrimPrefix(s[i:], ",")
		s = strings.TrimSpace(s)
	}
	return m, nil
}
