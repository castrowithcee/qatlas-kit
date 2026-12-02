package hostmetrics

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// Load is a utilization in percent of its capacity, 0 to 100. Percent is meaningful only when Available.
type Load struct {
	Percent   float64
	Available bool
}

// Usage is a used amount of a bounded resource in bytes. Percent is Used of Total, 0 to 100. The fields are
// meaningful only when Available.
type Usage struct {
	Used      uint64
	Total     uint64
	Percent   float64
	Available bool
}

// Filesystem is the usage of the file system that holds Path.
type Filesystem struct {
	Path string
	Usage
}

// Network is the traffic of the selected interfaces in bytes per second since the previous Snapshot. It is
// not available in the first Snapshot of a Sampler.
type Network struct {
	ReceivedPerSecond float64
	SentPerSecond     float64
	Available         bool
}

// GPU is one graphics processor with its utilization and memory. Each value is available on its own.
type GPU struct {
	Name        string
	Utilization Load
	Memory      Usage
}

// Snapshot is one measurement. A value whose source is missing or failed is not available, never zero.
type Snapshot struct {
	At time.Time
	// CPU is the utilization of all cores since the previous Snapshot, or of the container's CPU limit. It
	// is not available in the first Snapshot of a Sampler.
	CPU Load
	// Memory counts memory that can be freed (caches) as not used. Within a container with a memory
	// limit it refers to that limit.
	Memory Usage
	// Swap is available with Total zero when the host has no swap.
	Swap Usage
	// Filesystems has one entry per path of Options.Filesystems, in that order.
	Filesystems []Filesystem
	Network     Network
	// GPUs is empty when no GPU source is present.
	GPUs []GPU
}

// Commander runs a program with fixed arguments, never through a shell, and returns its standard output.
type Commander interface {
	Output(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Options configures a Sampler. The zero value is safe and measures the defaults named per field.
type Options struct {
	// Filesystems are the absolute paths whose file systems are measured. Empty means the root file system.
	Filesystems []string
	// Interfaces selects the network interfaces by name. Loopback is never counted, also when named. Empty
	// means, on Linux, the interfaces that have a device (/sys/class/net/<name>/device), so virtual
	// interfaces of containers and bridges do not count traffic twice.
	Interfaces []string
	// DisableGPU turns the GPU measurement off. Default: GPUs are measured where a source is present.
	DisableGPU bool
	// Root is the prefix of /proc, /sys and the cgroup tree. Empty means the file system root.
	Root string
	// Commander runs the programs of the GPU measurement. Nil runs them directly.
	Commander Commander
}

func (o Options) validate() error {
	for _, p := range o.Filesystems {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("hostmetrics: file system path %q is not absolute", p)
		}
	}
	for _, n := range o.Interfaces {
		if n == "" || n == "." || n == ".." || strings.ContainsAny(n, `/\:`) || strings.ContainsFunc(n, func(r rune) bool { return r <= ' ' }) {
			return fmt.Errorf("hostmetrics: %q is not an interface name", n)
		}
	}
	if o.Root != "" && !filepath.IsAbs(o.Root) {
		return errors.New("hostmetrics: Root is not an absolute path")
	}
	return nil
}
