package hostusage

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

func load(p float64) hostmetrics.Load { return hostmetrics.Load{Percent: p, Available: true} }
func usage(p float64) hostmetrics.Usage {
	return hostmetrics.Usage{Total: 100, Used: uint64(p), Percent: p, Available: true}
}

func snapshot() hostmetrics.Snapshot {
	return hostmetrics.Snapshot{
		CPU:    load(42.4),
		Memory: usage(80),
		Swap:   usage(95),
		Filesystems: []hostmetrics.Filesystem{
			{Path: "/a", Usage: usage(10)}, {Path: "/b", Usage: usage(60)}, {Path: "/c"},
		},
		Network: hostmetrics.Network{ReceivedPerSecond: 1.2 * 1024 * 1024, SentPerSecond: 80 * 1024, Available: true},
		GPUs:    []hostmetrics.GPU{{Utilization: load(5)}, {Utilization: load(70)}, {}},
	}
}

func byID(t *testing.T, s hostmetrics.Snapshot, o Options) map[string]tui.UsageValue {
	t.Helper()
	vs, err := Values(s, o)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]tui.UsageValue{}
	for _, v := range vs {
		m[v.ID] = v
	}
	if len(m) != len(vs) {
		t.Fatalf("repeated ID in %v", vs)
	}
	return m
}

func TestValuesBuildPercentagesAndLevels(t *testing.T) {
	vs, err := Values(snapshot(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, v := range vs {
		ids = append(ids, v.ID)
	}
	if got := strings.Join(ids, " "); got != "cpu memory swap disk gpu network" {
		t.Fatalf("order %q", got)
	}
	m := byID(t, snapshot(), Options{})
	for id, want := range map[string]struct {
		text  string
		level tui.UsageLevel
	}{
		"cpu": {"42%", tui.UsageNormal}, "memory": {"80%", tui.UsageWarn}, "swap": {"95%", tui.UsageFail},
		"disk": {"60%", tui.UsageNormal}, "gpu": {"70%", tui.UsageNormal},
	} {
		if v := m[id]; v.Text != want.text || v.Level != want.level {
			t.Errorf("%s: %q level %d, want %v", id, v.Text, v.Level, want)
		}
	}
}

func TestNetworkIsARateWithUnit(t *testing.T) {
	if got := byID(t, snapshot(), Options{})["network"].Text; got != "v1.2M ^80K" {
		t.Errorf("ascii: %q", got)
	}
	if got := byID(t, snapshot(), Options{Charset: tui.CharsetUnicode})["network"].Text; got != "↓1.2M ↑80K" {
		t.Errorf("unicode: %q", got)
	}
	for in, want := range map[float64]string{0: "0B", 999: "999B", 1000: "1.0K", 999.7: "1.0K", 10188: "9.9K", 10 * 1024: "10K", 2000 * 1024 * 1024: "2.0G", -1: "0B", 1e18: "999G"} {
		if got := rate(in); got != want {
			t.Errorf("rate(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestUnavailableValuesAreLeftOut(t *testing.T) {
	s := hostmetrics.Snapshot{CPU: hostmetrics.Load{Percent: 50}, Swap: hostmetrics.Usage{Available: true},
		Filesystems: []hostmetrics.Filesystem{{Path: "/"}}, GPUs: []hostmetrics.GPU{{}}}
	if vs, err := Values(s, Options{}); err != nil || len(vs) != 0 {
		t.Errorf("%v %v", vs, err)
	}
	s.Memory = usage(1)
	if m := byID(t, s, Options{}); len(m) != 1 || m["memory"].Text != "1%" {
		t.Errorf("%v", m)
	}
}

func TestThresholdsAreOptions(t *testing.T) {
	m := byID(t, snapshot(), Options{Warn: 50, Fail: 90})
	if m["disk"].Level != tui.UsageWarn || m["memory"].Level != tui.UsageWarn || m["swap"].Level != tui.UsageFail || m["cpu"].Level != tui.UsageNormal {
		t.Errorf("levels %v", m)
	}
	for _, o := range []Options{{Warn: -1}, {Warn: 101}, {Fail: 101}, {Warn: 90, Fail: 80}, {Fail: 50}} {
		if vs, err := Values(snapshot(), o); err == nil || vs != nil {
			t.Errorf("%+v accepted", o)
		}
	}
}

// The values pass the frame's own check and fit its fixed widths.
func TestValuesPassCheckFrame(t *testing.T) {
	vs, _ := Values(snapshot(), Options{Charset: tui.CharsetUnicode})
	if err := tui.CheckFrame(tui.FrameSpec{Usage: vs}); err != nil {
		t.Error(err)
	}
}

func TestCardSaysTheAmounts(t *testing.T) {
	const gb = 1 << 30
	s := snapshot()
	s.Memory = hostmetrics.Usage{Used: 83 * gb / 10, Total: 16 * gb, Percent: 52, Available: true}
	s.Filesystems = []hostmetrics.Filesystem{{Path: "/b", Usage: s.Memory}}
	s.GPUs[1].Memory = s.Memory
	text, err := tui.NewTranslator(i18n.German, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := byID(t, s, Options{Charset: tui.CharsetUnicode, Text: text})
	for id, want := range map[string]string{
		"cpu": "", "memory": " 52% ·  8.3 von 16 GB", "disk": " 52% ·  8.3 von 16 GB · /b", "gpu": " 70% ·  8.3 von 16 GB",
		"network": "↓  1.2 MB/s ↑   80 KB/s",
	} {
		if got := m[id].Card; got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
	if got := byID(t, s, Options{})["memory"].Card; got != " 52% -  8.3 of 16 GB" {
		t.Errorf("default: %q", got)
	}
}
