//go:build linux

package hostmetrics

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// tree writes invented files below a fresh root and returns the root.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// clock returns a sampler clock that advances by step per call.
func clock(step time.Duration) func() time.Time {
	t := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC).Add(-step)
	return func() time.Time { t = t.Add(step); return t }
}

func newTest(t *testing.T, root string, o Options) *Sampler {
	t.Helper()
	o.Root = root
	s, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	s.now = clock(2 * time.Second)
	return s
}

const meminfo = `MemTotal:       8000000 kB
MemFree:         500000 kB
MemAvailable:   6000000 kB
Cached:         4000000 kB
SwapTotal:      2000000 kB
SwapFree:        500000 kB
`

func procStat(user, idle int) string {
	return fmt.Sprintf("cpu  %d 0 0 %d 0 0 0 0 0 0\ncpu0 1 2 3 4 5\n", user, idle)
}

func netDev(rx, tx int) string {
	return fmt.Sprintf(`Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 999999 1 0 0 0 0 0 0 999999 1 0 0 0 0 0 0
  eth0: %[1]d 1 0 0 0 0 0 0 %[2]d 1 0 0 0 0 0 0
 wlan0: %[1]d 1 0 0 0 0 0 0 %[2]d 1 0 0 0 0 0 0
docker0: 5000 1 0 0 0 0 0 0 5000 1 0 0 0 0 0 0
veth1a: 7000 1 0 0 0 0 0 0 7000 1 0 0 0 0 0 0
`, rx, tx)
}
