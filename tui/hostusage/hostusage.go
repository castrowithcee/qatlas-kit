package hostusage

import (
	"errors"
	"fmt"
	"math"
	"strings"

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
	// Charset selects the arrows of the network value and the separator on the card; the zero value is ASCII.
	Charset tui.CharsetMode
	// Text translates the words of the card; nil is English.
	Text tui.Translator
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
	sep := " - "
	if o.Charset == tui.CharsetUnicode {
		sep = " · "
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
		o.card(&out[len(out)-1], sep, s.Memory)
	}
	if s.Swap.Available && s.Swap.Total > 0 {
		percent(Swap, "Swap", "S", 1, s.Swap.Percent)
		o.card(&out[len(out)-1], sep, s.Swap)
	}
	var disk *hostmetrics.Filesystem
	for i, f := range s.Filesystems {
		if f.Available && (disk == nil || f.Percent > disk.Percent) {
			disk = &s.Filesystems[i]
		}
	}
	if disk != nil {
		percent(Disk, "Disk", "D", 2, disk.Percent)
		o.card(&out[len(out)-1], sep, disk.Usage, disk.Path)
	}
	var gpu *hostmetrics.GPU
	for i, g := range s.GPUs {
		if g.Utilization.Available && (gpu == nil || g.Utilization.Percent > gpu.Utilization.Percent) {
			gpu = &s.GPUs[i]
		}
	}
	if gpu != nil {
		percent(GPU, "GPU", "G", 3, gpu.Utilization.Percent)
		o.card(&out[len(out)-1], sep, gpu.Memory)
	}
	if s.Network.Available {
		down, up := "↓", "↑"
		if o.Charset != tui.CharsetUnicode {
			down, up = "v", "^"
		}
		received, sent := rate(s.Network.ReceivedPerSecond), rate(s.Network.SentPerSecond)
		out = append(out, tui.UsageValue{ID: Network, Label: "Net", Short: "N", Text: down + received + " " + up + sent, Card: down + " " + perSecond(received) + " " + up + " " + perSecond(sent), Width: 11, Rank: 4})
	}
	return out, nil
}

// card sets what the card says of v: its percentage, the used and the whole amount of u and then rest. An amount
// that is not known leaves the card to the percentage.
func (o Options) card(v *tui.UsageValue, sep string, u hostmetrics.Usage, rest ...string) {
	if !u.Available || u.Total == 0 {
		return
	}
	units := []string{"B", "KB", "MB", "GB", "TB", "PB", "EB"}
	total, unit, scale := float64(u.Total), 0, 1.0
	for ; total >= 1024 && unit < len(units)-1; unit++ {
		total, scale = total/1024, scale*1024
	}
	whole := fmt.Sprintf("%.1f", total)
	// Padded to the width of the whole, so the card keeps its size as the used amount changes.
	used := fmt.Sprintf("%*.1f", len(whole), float64(u.Used)/scale)
	whole = strings.TrimSuffix(whole, ".0") + " " + units[unit]
	of := fmt.Sprintf("%s of %s", used, whole)
	if o.Text != nil {
		of = o.Text.Lookup(tui.TextUsageOf, used, whole)
	}
	v.Card = strings.Join(append([]string{fmt.Sprintf("%4s", v.Text), of}, rest...), sep)
}

// perSecond is a rate of rate with its unit in full, in a fixed width: "1.2 MB/s".
func perSecond(r string) string {
	number, unit := r[:len(r)-1], r[len(r)-1:]
	if unit != "B" {
		unit += "B"
	}
	return fmt.Sprintf("%4s %-4s", number, unit+"/s")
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
