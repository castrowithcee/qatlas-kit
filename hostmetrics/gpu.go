package hostmetrics

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	nvidiaProgram = "nvidia-smi"
	// gpuTimeout bounds one program run. Sample is blocked by the GPU measurement for at most this long.
	gpuTimeout = 2 * time.Second
	// maxGPUOutput and maxGPUs bound what is accepted from the program, which is foreign data.
	maxGPUOutput = 64 << 10
	maxGPUs      = 64
	maxGPUName   = 128 // runes
)

// nvidiaArgs are fixed. The values are the name, the utilization in percent and memory in MiB.
var nvidiaArgs = []string{"--query-gpu=name,utilization.gpu,memory.used,memory.total", "--format=csv,noheader,nounits"}

// gpuSource reads the GPUs. It looks the program up once, in newGPUSource.
type gpuSource struct {
	cmd     Commander // nil when the program is not present
	program string
	timeout time.Duration
	root    string
	// ioregCmd is set on macOS only, when ioreg is present.
	ioregCmd     Commander
	ioregProgram string
	// pdh is set on Windows when no Commander is injected, so a test with a fake Commander stays isolated.
	pdh bool
	// pmu is set where the platform has perf events (Linux).
	pmu *intelPMU
}

// newGPUSource returns nil when the GPU measurement is disabled. An injected Commander is used as is,
// without a lookup, and a failing program is handled per run.
func newGPUSource(o Options, root string) *gpuSource {
	if o.DisableGPU {
		return nil
	}
	g := &gpuSource{cmd: o.Commander, program: nvidiaProgram, timeout: gpuTimeout, root: root}
	if g.cmd == nil {
		if p, err := exec.LookPath(nvidiaProgram); err == nil {
			g.cmd, g.program = execCommander{}, p
		}
	}
	g.pmu = newIntelPMU(root)
	g.pdh = runtime.GOOS == "windows" && o.Commander == nil
	if runtime.GOOS == "darwin" {
		g.ioregCmd, g.ioregProgram = o.Commander, ioregProgram
		if g.ioregCmd == nil {
			if p, err := exec.LookPath(ioregProgram); err == nil {
				g.ioregCmd, g.ioregProgram = execCommander{}, p
			}
		}
	}
	return g
}

// read returns the GPUs of all sources. A source that is missing, fails, hangs past the time limit or
// returns nonsense adds none.
func (g *gpuSource) read(ctx context.Context) []GPU {
	// One time limit covers all programs, so Sample waits for them at most this long together.
	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	var gpus []GPU
	nvidia := 0
	if g.cmd != nil {
		if out, err := g.cmd.Output(ctx, g.program, nvidiaArgs...); err == nil {
			if list, err := parseNVIDIA(out); err == nil {
				gpus = list
				nvidia = len(list)
			}
		}
	}
	if g.pdh {
		// nvidia-smi comes first, the counters add the other adapters.
		gpus = append(gpus, windowsGPUs(ctx, nvidia > 0)...)
	}
	if g.ioregCmd != nil {
		if out, err := g.ioregCmd.Output(ctx, g.ioregProgram, ioregArgs...); err == nil {
			if list, err := parseIOReg(out); err == nil {
				gpus = append(gpus, list...)
			}
		}
	}
	gpus = append(gpus, amdGPUs(g.root)...)
	if g.pmu != nil {
		// Only Intel cards, so none of the GPUs above is counted again.
		gpus = append(gpus, g.pmu.intelGPUs(ctx)...)
	}
	return gpus
}

// parseNVIDIA parses "name, utilization, used MiB, total MiB" lines. A value the driver reports as
// "[N/A]" is not available. Anything else that is not a number is an error for the whole output.
func parseNVIDIA(out []byte) ([]GPU, error) {
	if len(out) > maxGPUOutput {
		return nil, errors.New("hostmetrics: GPU output too long")
	}
	var gpus []GPU
	for _, line := range bytes.Split(out, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		if len(gpus) == maxGPUs {
			return nil, errors.New("hostmetrics: too many GPUs")
		}
		f := strings.Split(string(line), ",")
		if len(f) < 4 {
			return nil, errors.New("hostmetrics: unexpected GPU line")
		}
		n := len(f)
		util, err := gpuPercent(f[n-3])
		if err != nil {
			return nil, err
		}
		used, err := gpuMiB(f[n-2])
		if err != nil {
			return nil, err
		}
		total, err := gpuMiB(f[n-1])
		if err != nil {
			return nil, err
		}
		g := GPU{Name: gpuName(strings.Join(f[:n-3], ",")), Utilization: util}
		if used.ok && total.ok {
			g.Memory = usage(used.v<<20, total.v<<20)
		}
		gpus = append(gpus, g)
	}
	return gpus, nil
}

type mib struct {
	v  uint64
	ok bool
}

func gpuPercent(s string) (Load, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") {
		return Load{}, nil
	}
	p, err := strconv.ParseFloat(s, 64)
	if err != nil || p < 0 || p > 100 {
		return Load{}, errors.New("hostmetrics: unexpected GPU utilization")
	}
	return Load{Percent: p, Available: true}, nil
}

func gpuMiB(s string) (mib, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") {
		return mib{}, nil
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil || v > 1<<40 { // the bound keeps v<<20 from overflowing
		return mib{}, errors.New("hostmetrics: unexpected GPU memory")
	}
	return mib{v, true}, nil
}

func gpuName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > maxGPUName {
		s = string(r[:maxGPUName])
	}
	return s
}

// execCommander runs the program directly, without a shell, and keeps at most maxGPUOutput bytes.
type execCommander struct{}

func (execCommander) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	var w capWriter
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = &w
	cmd.WaitDelay = 100 * time.Millisecond // do not wait for pipes that a child keeps open
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	if w.over {
		return nil, errors.New("hostmetrics: GPU output too long")
	}
	return w.buf, nil
}

// capWriter drops what exceeds maxGPUOutput and notes it, so the program is never blocked by a full pipe.
type capWriter struct {
	buf  []byte
	over bool
}

func (w *capWriter) Write(p []byte) (int, error) {
	if room := maxGPUOutput - len(w.buf); len(p) > room {
		w.buf = append(w.buf, p[:room]...)
		w.over = true
	} else {
		w.buf = append(w.buf, p...)
	}
	return len(p), nil
}
