package hostmetrics

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeCmd func(ctx context.Context, name string, args ...string) ([]byte, error)

func (f fakeCmd) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	return f(ctx, name, args...)
}

func reply(out string, err error) fakeCmd {
	return func(context.Context, string, ...string) ([]byte, error) { return []byte(out), err }
}

func testSource(c Commander) *gpuSource {
	g := newGPUSource(Options{Commander: c}, "/nonexistent")
	g.timeout = 50 * time.Millisecond
	// These tests cover nvidia-smi alone; on macOS the commander would also be asked for ioreg.
	g.ioregCmd = nil
	return g
}

func TestNVIDIAValidOutputWithSeveralGPUs(t *testing.T) {
	var gotName string
	var gotArgs []string
	g := testSource(fakeCmd(func(_ context.Context, name string, args ...string) ([]byte, error) {
		gotName, gotArgs = name, args
		return []byte("Example Card A, 35, 1024, 4096\nExample, Card B, 100, 2048, 2048\nCard C, [N/A], [N/A], 512\n\n"), nil
	}))
	gpus := g.read(context.Background())
	if gotName != "nvidia-smi" || len(gotArgs) != 2 || !strings.HasPrefix(gotArgs[0], "--query-gpu=") || gotArgs[1] != "--format=csv,noheader,nounits" {
		t.Fatalf("call = %q %q", gotName, gotArgs)
	}
	if len(gpus) != 3 {
		t.Fatalf("gpus = %+v", gpus)
	}
	a := gpus[0]
	if a.Name != "Example Card A" || !a.Utilization.Available || a.Utilization.Percent != 35 ||
		!a.Memory.Available || a.Memory.Used != 1024<<20 || a.Memory.Total != 4096<<20 || a.Memory.Percent != 25 {
		t.Errorf("a = %+v", a)
	}
	if gpus[1].Name != "Example, Card B" || gpus[1].Memory.Percent != 100 {
		t.Errorf("b = %+v", gpus[1])
	}
	if c := gpus[2]; c.Utilization.Available || c.Memory.Available {
		t.Errorf("c = %+v", c)
	}
}

func TestNVIDIAUnavailable(t *testing.T) {
	for name, c := range map[string]Commander{
		"fails":               reply("", errors.New("exit status 9")),
		"failure with output": reply("Card, 1, 1, 1\n", errors.New("exit status 9")),
		"empty":               reply("", nil),
		"nonsense":            reply("NVIDIA-SMI has failed because it couldn't communicate\n", nil),
		"not a number":        reply("Card, x, 1, 1\n", nil),
		"over 100":            reply("Card, 101, 1, 1\n", nil),
		"negative":            reply("Card, -1, 1, 1\n", nil),
		"huge memory":         reply("Card, 1, 1, 18446744073709551615\n", nil),
		"too long":            reply(strings.Repeat("Card, 1, 1, 1\n", maxGPUOutput), nil),
		"too many":            reply(strings.Repeat("Card, 1, 1, 1\n", maxGPUs+1), nil),
	} {
		if gpus := testSource(c).read(context.Background()); len(gpus) != 0 {
			t.Errorf("%s: gpus = %+v", name, gpus)
		}
	}
}

func TestNVIDIAHangStopsAtTimeLimit(t *testing.T) {
	g := testSource(fakeCmd(func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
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

func TestNVIDIANameIsCleaned(t *testing.T) {
	long := strings.Repeat("x", 500)
	gpus, err := parseNVIDIA([]byte("Ca\x1b[2Jrd\t" + long + ", 1, 1, 1\n"))
	if err != nil || len(gpus) != 1 {
		t.Fatal(gpus, err)
	}
	if n := []rune(gpus[0].Name); len(n) != maxGPUName || strings.ContainsAny(gpus[0].Name, "\x1b\t") {
		t.Errorf("name = %q", gpus[0].Name)
	}
}

func TestDisableGPU(t *testing.T) {
	called := false
	if g := newGPUSource(Options{DisableGPU: true, Commander: fakeCmd(func(context.Context, string, ...string) ([]byte, error) {
		called = true
		return nil, nil
	})}, "/"); g != nil || called {
		t.Fatalf("g = %v, called = %v", g, called)
	}
}

func TestExecCommanderLimitsOutput(t *testing.T) {
	var w capWriter
	if n, err := w.Write(make([]byte, maxGPUOutput+10)); n != maxGPUOutput+10 || err != nil || !w.over || len(w.buf) != maxGPUOutput {
		t.Fatalf("n = %d, err = %v, over = %v, len = %d", n, err, w.over, len(w.buf))
	}
	if _, err := (execCommander{}).Output(context.Background(), "hostmetrics-no-such-program"); err == nil {
		t.Fatal("want an error for a missing program")
	}
}
