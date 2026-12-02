package hostusage

import (
	"errors"
	"fmt"
	"math"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The IDs of the values; a click on one reports it in tui.Target.Item.
const (
	CPU     = "cpu"
	Memory  = "memory"
	Swap    = "swap"
	Disk    = "disk"
	GPU     = "gpu"
	Network = "network"
)

// Options configures Values. The zero value takes the defaults named per field.
type Options struct {
	// Warn and Fail are the percentages from which a value is a warning or a failure. Zero means 80 and 95.
	Warn, Fail float64
	// Charset selects the arrows of the network value; the zero value is ASCII.
	Charset tui.CharsetMode
}

func (o Options) thresholds() (warn, fail float64, err error) {
	warn, fail = o.Warn, o.Fail
	if warn == 0 {
		warn = 80
	}
	if fail == 0 {
		fail = 95
	}
	if !(warn > 0 && warn <= 100 && fail > 0 && fail <= 100) || fail < warn {
		return 0, 0, errors.New("hostusage: thresholds must lie in 0 to 100, the failure threshold not below the warning one")
	}
	return warn, fail, nil
}

// Values returns the values of s for FrameSpec.Usage, in the order named in the package comment.
func Values(s hostmetrics.Snapshot, o Options) ([]tui.UsageValue, error) {
	warn, fail, err := o.thresholds()
	if err != nil {
		return nil, err
	}
	var out []tui.UsageValue
	percent := func(id, label, short string, rank int, p float64) {
		level := tui.UsageNormal
		switch {
		case p >= fail:
			level = tui.UsageFail
		case p >= warn:
			level = tui.UsageWarn
		}
		out = append(out, tui.UsageValue{ID: id, Label: label, Short: short, Text: fmt.Sprintf("%.0f%%", math.Min(math.Max(p, 0), 100)), Level: level, Rank: rank})
	}
	if s.CPU.Available {
		percent(CPU, "CPU", "C", 6, s.CPU.Percent)
	}
	if s.Memory.Available {
		percent(Memory, "RAM", "R", 5, s.Memory.Percent)
	}
	if s.Swap.Available && s.Swap.Total > 0 {
		percent(Swap, "Swap", "S", 1, s.Swap.Percent)
	}
	var disk *hostmetrics.Filesystem
	for i, f := range s.Filesystems {
		if f.Available && (disk == nil || f.Percent > disk.Percent) {
			disk = &s.Filesystems[i]
		}
	}
	if disk != nil {
		percent(Disk, "Disk", "D", 2, disk.Percent)
	}
	busiest, found := 0.0, false
	for _, g := range s.GPUs {
		if g.Utilization.Available && (!found || g.Utilization.Percent > busiest) {
			busiest, found = g.Utilization.Percent, true
		}
	}
	if found {
		percent(GPU, "GPU", "G", 3, busiest)
	}
	if s.Network.Available {
		down, up := "↓", "↑"
		if o.Charset != tui.CharsetUnicode {
			down, up = "v", "^"
		}
		out = append(out, tui.UsageValue{ID: Network, Label: "Net", Short: "N", Text: down + rate(s.Network.ReceivedPerSecond) + " " + up + rate(s.Network.SentPerSecond), Width: 11, Rank: 4})
	}
	return out, nil
}

// rate is bytes per second in at most four cells with a unit of 1024: "0B", "80K", "1.2M".
func rate(bytesPerSecond float64) string {
	v := bytesPerSecond
	if math.IsNaN(v) || v < 0 {
		v = 0
	}
	unit := "B"
	for _, u := range []string{"K", "M", "G"} {
		if v < 999.5 {
			break
		}
		v /= 1024
		unit = u
	}
	if v < 9.95 && unit != "B" {
		return fmt.Sprintf("%.1f%s", v, unit)
	}
	return fmt.Sprintf("%.0f%s", math.Min(v, 999), unit)
}
