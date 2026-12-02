package hostmetrics

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// The listings are invented. They follow the shape of ioreg, with made-up names and numbers.
const (
	ioregSilicon = `+-o ExampleAcceleratorX1  <class ExampleAcceleratorX1, id 0x1, registered, matched, active, busy 0 (0 ms), retain 9>
    {
      "IOClass" = "ExampleAcceleratorX1"
      "model" = "Example Silicon One"
      "PerformanceStatistics" = {"Alloc system memory"=2000,"In use system memory"=1000,"Device Utilization %"=37,"Renderer Utilization %"=30}
    }

`
	ioregIntel = `+-o ExampleIntelAccel  <class ExampleIntelAccel, id 0x2, registered, matched, active, busy 0 (0 ms), retain 9>
    {
      "IOClass" = "ExampleIntelAccel"
      "PerformanceStatistics" = {"Device Utilization %"=5}
    }
`
	ioregAMD = `+-o ExampleAMDAccel  <class ExampleAMDAccel, id 0x3, registered, matched, active, busy 0 (0 ms), retain 9>
    {
      "model" = "Example Discrete, 8 GB"
      "PerformanceStatistics" = {"VRAM,totalMB"=8192,"vramUsedBytes"=1073741824,"vramFreeBytes"=3221225472,"Device Utilization %"=100}
    }
`
)

func ioregSource(c Commander) *gpuSource {
	return &gpuSource{ioregCmd: c, ioregProgram: ioregProgram, timeout: 50 * time.Millisecond, root: "/nonexistent"}
}

func TestIOReg(t *testing.T) {
	gpus, err := parseIOReg([]byte(ioregSilicon))
	if err != nil || len(gpus) != 1 {
		t.Fatal(gpus, err)
	}
	if g := gpus[0]; g.Name != "Example Silicon One" || !g.Utilization.Available || g.Utilization.Percent != 37 || g.Memory.Available {
		t.Errorf("silicon = %+v", g)
	}
	gpus, err = parseIOReg([]byte(ioregIntel))
	if err != nil || len(gpus) != 1 || gpus[0].Name != "ExampleIntelAccel" || gpus[0].Utilization.Percent != 5 {
		t.Errorf("intel = %+v, %v", gpus, err)
	}
	gpus, err = parseIOReg([]byte(ioregAMD))
	if err != nil || len(gpus) != 1 {
		t.Fatal(gpus, err)
	}
	g := gpus[0]
	if g.Name != "Example Discrete, 8 GB" || g.Utilization.Percent != 100 || !g.Memory.Available ||
		g.Memory.Used != 1<<30 || g.Memory.Total != 4<<30 || g.Memory.Percent != 25 {
		t.Errorf("amd = %+v", g)
	}
}

func TestIORegSeveralAcceleratorsAndMissingValue(t *testing.T) {
	noValue := strings.Replace(ioregIntel, `"Device Utilization %"=5`, `"Other"=1`, 1)
	noStats := "+-o Bare  <class Bare>\n    {\n      \"IOClass\" = \"Bare\"\n    }\n"
	gpus, err := parseIOReg([]byte(ioregIntel + noStats + ioregAMD + noValue))
	if err != nil || len(gpus) != 3 {
		t.Fatal(gpus, err)
	}
	if gpus[0].Utilization.Percent != 5 || gpus[1].Utilization.Percent != 100 || gpus[2].Utilization.Available {
		t.Errorf("gpus = %+v", gpus)
	}
}

func TestIORegUnavailable(t *testing.T) {
	for name, c := range map[string]Commander{
		"fails":       reply("", errors.New("exit status 1")),
		"empty":       reply("", nil),
		"nonsense":    reply("ioreg: unexpected thing\n\x00\xff", nil),
		"over 100":    reply(strings.Replace(ioregIntel, "=5}", "=101}", 1), nil),
		"negative":    reply(strings.Replace(ioregIntel, "=5}", "=-1}", 1), nil),
		"not number":  reply(strings.Replace(ioregIntel, "=5}", "=x}", 1), nil),
		"open dict":   reply(strings.Replace(ioregIntel, "=5}", "=5", 1), nil),
		"open quote":  reply(strings.Replace(ioregIntel, `"Device`, `"Device`+"\n"+`"PerformanceStatistics" = {"x`, 1), nil),
		"bad memory":  reply(strings.Replace(ioregAMD, "=1073741824", "=-4", 1), nil),
		"huge memory": reply(strings.Replace(ioregAMD, "=1073741824", "=18446744073709551615", 1), nil),
		"too long":    reply(ioregIntel+strings.Repeat(" ", maxGPUOutput), nil),
		"too many":    reply(strings.Repeat(ioregIntel, maxGPUs+1), nil),
	} {
		if gpus := ioregSource(c).read(context.Background()); len(gpus) != 0 {
			t.Errorf("%s: gpus = %+v", name, gpus)
		}
	}
}

func TestIORegCall(t *testing.T) {
	var gotName string
	var gotArgs []string
	g := ioregSource(fakeCmd(func(_ context.Context, name string, args ...string) ([]byte, error) {
		gotName, gotArgs = name, args
		return []byte(ioregSilicon), nil
	}))
	if gpus := g.read(context.Background()); len(gpus) != 1 {
		t.Fatalf("gpus = %+v", gpus)
	}
	if gotName != "ioreg" || strings.Join(gotArgs, " ") != "-r -d 1 -w 0 -c IOAccelerator" {
		t.Errorf("call = %q %q", gotName, gotArgs)
	}
}

func TestIORegHangStopsAtTimeLimit(t *testing.T) {
	g := ioregSource(fakeCmd(func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}))
	start := time.Now()
	if gpus := g.read(context.Background()); len(gpus) != 0 {
		t.Fatalf("gpus = %+v", gpus)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestIORegNameIsCleaned(t *testing.T) {
	in := strings.Replace(ioregSilicon, "Example Silicon One", "Ex\x1b[2Jample"+strings.Repeat("x", 500), 1)
	gpus, err := parseIOReg([]byte(in))
	if err != nil || len(gpus) != 1 || len([]rune(gpus[0].Name)) != maxGPUName || strings.ContainsRune(gpus[0].Name, 0x1b) {
		t.Fatalf("gpus = %+v, err = %v", gpus, err)
	}
}
