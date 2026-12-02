package hostmetrics

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// platform reads the raw values of one operating system.
type platform interface {
	cpu(now time.Time) (cpuReading, error)
	memory() (Usage, error)
	swap() (Usage, error)
	filesystem(path string) (Usage, error)
	network(now time.Time) (netReading, error)
}

// cpuReading is a CPU counter. On the host busy and total are tick counts of all cores. Within a limit,
// busy is CPU time in microseconds, cpus the limit and at the time of reading.
type cpuReading struct {
	busy, total float64
	limited     bool
	cpus        float64
	at          time.Time
}

type netReading struct {
	received, sent uint64
	at             time.Time
}

// Sampler measures the host. It keeps only the previous counters for the rates.
type Sampler struct {
	p     platform
	paths []string
	gpu   *gpuSource // nil when disabled
	now   func() time.Time

	mu     sync.Mutex
	cpu    cpuReading
	hasCPU bool
	net    netReading
	hasNet bool
}

// New returns a Sampler. It fails on an invalid option, and on a platform without a source with an error
// that wraps errors.ErrUnsupported.
func New(o Options) (*Sampler, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	p, err := newPlatform(o)
	if err != nil {
		return nil, err
	}
	paths := slices.Clone(o.Filesystems)
	if len(paths) == 0 {
		paths = []string{defaultFilesystem}
	}
	root := o.Root
	if root == "" {
		root = string(filepath.Separator)
	}
	return &Sampler{p: p, paths: paths, gpu: newGPUSource(o, root), now: time.Now}, nil
}

// Sample measures once. A missing or failing source makes its value not available and does not fail
// Sample. It fails only when ctx is done. Rates refer to the previous call.
func (s *Sampler) Sample(ctx context.Context) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	// The GPU runs before the lock, so a slow program never holds it.
	var gpus []GPU
	if s.gpu != nil {
		gpus = s.gpu.read(ctx)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	snap := Snapshot{At: now, GPUs: gpus}

	if cur, err := s.p.cpu(now); err != nil {
		s.hasCPU = false
	} else {
		if s.hasCPU {
			if pct, ok := cpuPercent(s.cpu, cur); ok {
				snap.CPU = Load{Percent: pct, Available: true}
			}
		}
		s.cpu, s.hasCPU = cur, true
	}

	if u, err := s.p.memory(); err == nil {
		snap.Memory = u
	}
	if u, err := s.p.swap(); err == nil {
		snap.Swap = u
	}
	for _, path := range s.paths {
		fs := Filesystem{Path: path}
		if u, err := s.p.filesystem(path); err == nil {
			fs.Usage = u
		}
		snap.Filesystems = append(snap.Filesystems, fs)
	}

	if cur, err := s.p.network(now); err != nil {
		s.hasNet = false
	} else {
		if s.hasNet {
			snap.Network = netRate(s.net, cur)
		}
		s.net, s.hasNet = cur, true
	}
	return snap, nil
}

func cpuPercent(prev, cur cpuReading) (float64, bool) {
	if prev.limited != cur.limited || prev.cpus != cur.cpus {
		return 0, false
	}
	busy := cur.busy - prev.busy
	if busy < 0 {
		return 0, false
	}
	total := cur.total - prev.total
	if cur.limited {
		total = float64(cur.at.Sub(prev.at).Microseconds()) * cur.cpus
	}
	if total <= 0 {
		return 0, false
	}
	return clampPercent(busy / total * 100), true
}

func netRate(prev, cur netReading) Network {
	secs := cur.at.Sub(prev.at).Seconds()
	if secs <= 0 || cur.received < prev.received || cur.sent < prev.sent {
		return Network{}
	}
	return Network{
		ReceivedPerSecond: float64(cur.received-prev.received) / secs,
		SentPerSecond:     float64(cur.sent-prev.sent) / secs,
		Available:         true,
	}
}

func clampPercent(p float64) float64 { return min(max(p, 0), 100) }

func usage(used, total uint64) Usage {
	if total == 0 {
		return Usage{Available: true}
	}
	used = min(used, total)
	return Usage{Used: used, Total: total, Percent: float64(used) / float64(total) * 100, Available: true}
}

// diskUsage turns file system counters into a Usage. Like df, the percentage is of what an unprivileged
// user can use, so it reaches 100 when the file system is full for them. Sizes are in units of bsize.
func diskUsage(bsize, blocks, free, avail uint64) (Usage, error) {
	used := (blocks - min(free, blocks)) * bsize
	usable := used + avail*bsize
	if usable == 0 {
		return Usage{}, errors.New("hostmetrics: file system reports no blocks")
	}
	u := usage(used, blocks*bsize)
	u.Percent = clampPercent(float64(used) / float64(usable) * 100)
	return u, nil
}
