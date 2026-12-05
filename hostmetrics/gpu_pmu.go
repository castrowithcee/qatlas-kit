package hostmetrics

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	pmuDevices = "sys/bus/event_source/devices"
	// pmuInterval separates the two reads that a rate needs. It is the time a Sample on Linux adds when an
	// Intel GPU is present.
	pmuInterval = 250 * time.Millisecond
	maxPMUFile  = 4 << 10
	// maxPMUMeters bounds the counters that stay open per card. xe has no list of engines, so it is
	// probed over a fixed range of tiles, classes and instances.
	maxPMUMeters = 32
)

// perfOpener opens one system-wide counter of a PMU. The system calls sit behind it, so tests run with
// invented counters and a refused permission.
type perfOpener interface {
	Open(e pmuEvent, cpu int) (perfCounter, error)
}

type perfCounter interface {
	Read() (uint64, error)
	Close() error
}

// pmuEvent is the perf_event_attr of a counter: the PMU type from sysfs and the config words.
type pmuEvent struct {
	Type                     uint32
	Config, Config1, Config2 uint64
}

// intelPMU measures Intel GPUs through the PMU of the drivers i915 and xe. It holds no counter between calls.
type intelPMU struct {
	root     string
	open     perfOpener
	interval time.Duration
	now      func() time.Time
}

// newIntelPMU returns nil where the platform has no perf events.
func newIntelPMU(root string) *intelPMU {
	o := newPerfOpener()
	if o == nil {
		return nil
	}
	return &intelPMU{root: root, open: o, interval: pmuInterval, now: time.Now}
}

// meter is one rate: busy time in ns of an i915 engine (b unused), or active and total ticks of an xe engine.
type meter struct {
	a, b   pmuEvent
	ticks  bool
	ca, cb perfCounter
	a0, b0 uint64
	ok     bool
}

type pmuCard struct {
	name   string
	meters []*meter
	denied bool
	util   Load
}

// intelGPUs lists the cards of the drivers i915 and xe, found by the name of their PMU directory. Only
// these two drivers are read, so a card of another vendor is never counted here and no card is counted
// twice. A refused permission, a failing counter or the end of ctx leaves the utilization not available.
// Both reads happen inside this call and every counter is closed before it returns.
func (p *intelPMU) intelGPUs(ctx context.Context) []GPU {
	dir := filepath.Join(p.root, pmuDevices)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var cards []*pmuCard
	for _, e := range entries {
		if n := e.Name(); isIntelPMU(n) && len(cards) < maxGPUs {
			cards = append(cards, &pmuCard{name: n})
		}
	}
	for _, c := range cards {
		defer closeMeters(c)
		p.openCard(filepath.Join(dir, c.name), c)
	}
	p.measure(ctx, cards)
	gpus := make([]GPU, len(cards))
	for i, c := range cards {
		gpus[i] = GPU{Name: gpuName(c.name), Utilization: c.util}
	}
	return gpus
}

// isIntelPMU matches "i915", "xe" and their per-card forms "i915_<pci>" and "xe_<pci>".
func isIntelPMU(name string) bool {
	for _, d := range []string{"i915", "xe"} {
		if name == d || strings.HasPrefix(name, d+"_") {
			return true
		}
	}
	return false
}

func closeMeters(c *pmuCard) {
	for _, m := range c.meters {
		for _, x := range []perfCounter{m.ca, m.cb} {
			if x != nil {
				x.Close()
			}
		}
	}
}

// openCard fills the meters of a card. It stops at the first refused permission.
func (p *intelPMU) openCard(dir string, c *pmuCard) {
	typ, ok := sysfsUint(filepath.Join(dir, "type"))
	if !ok || typ > 1<<32-1 {
		return
	}
	cpu := firstCPU(filepath.Join(dir, "cpumask"))
	ev := func(name string, extra map[string]uint64) (pmuEvent, bool) {
		e, ok := parsePMUEvent(dir, name, extra)
		e.Type = uint32(typ)
		return e, ok
	}
	if strings.HasPrefix(c.name, "xe") {
		p.openXe(c, cpu, ev)
		return
	}
	names, _ := os.ReadDir(filepath.Join(dir, "events"))
	for _, n := range names {
		name := n.Name()
		if !strings.HasSuffix(name, "-busy") || len(c.meters) == maxPMUMeters {
			continue
		}
		if e, ok := ev(name, nil); ok && p.add(c, &meter{a: e}, cpu) {
			return
		}
	}
}

// openXe probes tile, engine class and engine instance, because sysfs lists no engines. A combination that
// does not exist fails to open and is skipped.
func (p *intelPMU) openXe(c *pmuCard, cpu int, ev func(string, map[string]uint64) (pmuEvent, bool)) {
	for gt := uint64(0); gt < 2; gt++ {
		for class := uint64(0); class < 5; class++ {
			for inst := uint64(0); inst < 4; inst++ {
				x := map[string]uint64{"gt": gt, "engine_class": class, "engine_instance": inst}
				a, ok1 := ev("engine-active-ticks", x)
				b, ok2 := ev("engine-total-ticks", x)
				if !ok1 || !ok2 || len(c.meters) == maxPMUMeters {
					return
				}
				if p.add(c, &meter{a: a, b: b, ticks: true}, cpu) {
					return
				}
			}
		}
	}
}

// add opens the counters of m and keeps m when they open. It reports a refused permission.
func (p *intelPMU) add(c *pmuCard, m *meter, cpu int) (denied bool) {
	var err error
	if m.ca, err = p.open.Open(m.a, cpu); err != nil {
		c.denied = errors.Is(err, fs.ErrPermission)
		return c.denied
	}
	if m.ticks {
		if m.cb, err = p.open.Open(m.b, cpu); err != nil {
			m.ca.Close()
			m.ca = nil
			c.denied = errors.Is(err, fs.ErrPermission)
			return c.denied
		}
	}
	c.meters = append(c.meters, m)
	return false
}

// measure reads all counters, waits and reads again. The wait ends with ctx. A counter that cannot be
// read, did not advance or went backwards adds no rate. The utilization of a card is its highest engine.
func (p *intelPMU) measure(ctx context.Context, cards []*pmuCard) {
	opened := false
	for _, c := range cards {
		for _, m := range c.meters {
			m.ok = m.read(&m.a0, &m.b0)
			opened = true
		}
	}
	if !opened {
		return
	}
	t0 := p.now()
	select {
	case <-time.After(p.interval):
	case <-ctx.Done():
		return
	}
	var a1, b1 uint64
	for _, c := range cards {
		for _, m := range c.meters {
			if !m.ok || !m.read(&a1, &b1) || a1 < m.a0 || b1 < m.b0 {
				continue
			}
			// i915 counts busy nanoseconds, xe counts active against total ticks.
			var busy, span float64 = float64(a1 - m.a0), float64(b1 - m.b0)
			if !m.ticks {
				span = float64(p.now().Sub(t0) + p.interval)
			}
			if span <= 0 {
				continue
			}
			if r := clampPercent(100 * busy / span); !c.util.Available || r > c.util.Percent {
				c.util = Load{Percent: r, Available: true}
			}
		}
	}
}

func (m *meter) read(a, b *uint64) bool {
	var err error
	if *a, err = m.ca.Read(); err != nil {
		return false
	}
	if m.ticks {
		if *b, err = m.cb.Read(); err != nil {
			return false
		}
	}
	return true
}

// parsePMUEvent reads events/<name>, a list such as "config=0x2" or "event=0x2", and puts each field into
// the config word that format/<field> names. extra sets further fields the same way.
func parsePMUEvent(dir, name string, extra map[string]uint64) (pmuEvent, bool) {
	text, ok := sysfsText(filepath.Join(dir, "events", name))
	if !ok {
		return pmuEvent{}, false
	}
	var e pmuEvent
	fields := map[string]uint64{}
	for _, kv := range strings.Split(text, ",") {
		k, v, found := strings.Cut(strings.TrimSpace(kv), "=")
		n, err := strconv.ParseUint(v, 0, 64)
		if !found || err != nil {
			return pmuEvent{}, false
		}
		fields[k] = n
	}
	for k, v := range extra {
		fields[k] = v
	}
	for k, v := range fields {
		if k == "config" || k == "config1" || k == "config2" {
			e.set(k, 0, 63, v)
			continue
		}
		spec, ok := sysfsText(filepath.Join(dir, "format", k))
		if !ok {
			return pmuEvent{}, false
		}
		word, lo, hi, ok := parseFormat(spec)
		if !ok || (hi-lo < 63 && v>>(hi-lo+1) != 0) {
			return pmuEvent{}, false
		}
		e.set(word, lo, hi, v)
	}
	return e, true
}

func (e *pmuEvent) set(word string, lo, hi uint, v uint64) {
	v <<= lo
	switch word {
	case "config":
		e.Config |= v
	case "config1":
		e.Config1 |= v
	case "config2":
		e.Config2 |= v
	}
}

// parseFormat parses "config:0-7", "config1:60-63" or "config:12".
func parseFormat(s string) (word string, lo, hi uint, ok bool) {
	word, bits, found := strings.Cut(strings.TrimSpace(s), ":")
	if !found || (word != "config" && word != "config1" && word != "config2") {
		return "", 0, 0, false
	}
	a, b, isRange := strings.Cut(bits, "-")
	l, err1 := strconv.ParseUint(a, 10, 8)
	h := l
	var err2 error
	if isRange {
		h, err2 = strconv.ParseUint(b, 10, 8)
	}
	if err1 != nil || err2 != nil || l > h || h > 63 {
		return "", 0, 0, false
	}
	return word, uint(l), uint(h), true
}

// firstCPU returns the first CPU of the cpumask, such as "0" or "2-3,6", and 0 when it is missing.
func firstCPU(path string) int {
	s, _ := sysfsText(path)
	end := strings.IndexAny(s, "-,")
	if end < 0 {
		end = len(s)
	}
	n, err := strconv.ParseUint(s[:end], 10, 16)
	if err != nil {
		return 0
	}
	return int(n)
}

func sysfsText(path string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxPMUFile))
	return strings.TrimSpace(string(b)), err == nil
}

func sysfsUint(path string) (uint64, bool) {
	s, ok := sysfsText(path)
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 10, 64)
	return v, err == nil
}
