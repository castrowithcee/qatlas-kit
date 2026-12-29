//go:build darwin || linux

package background

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-kit/localipc"
)

func noteTo(file string) func(string) {
	return func(text string) {
		f, err := os.OpenFile(file, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
		if err == nil {
			fmt.Fprintf(f, "%s %s\n", time.Now().Format("05.000000"), text)
			f.Close()
		}
	}
}

func TestStressHelper(t *testing.T) {
	file := os.Getenv("STRESS_FILE")
	if file == "" {
		return
	}
	note := noteTo(file)
	child, ok := Inherit()
	if !ok {
		os.Exit(2)
	}
	if os.Getenv("STRESS_HARDEN") != "" {
		if err := localipc.Harden(); err != nil {
			os.Exit(2)
		}
	}
	fd := int(child.handover.Fd())
	go func() {
		for range 3 {
			time.Sleep(2 * time.Second)
			var b [1]byte
			n, _, err := unix.Recvfrom(fd, b[:], unix.MSG_PEEK|unix.MSG_DONTWAIT)
			p := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
			r, perr := unix.Poll(p, 0)
			note(fmt.Sprintf("child: peek %d %v, poll %d %#x %v", n, err, r, p[0].Revents, perr))
		}
	}()
	note("child: reads")
	_, err := child.ReadHandover(1 << 20)
	if err != nil {
		note("child: " + err.Error())
		os.Exit(2)
	}
	child.Ready()
	os.Exit(0)
}

func TestStressStart(t *testing.T) {
	span, err := time.ParseDuration(os.Getenv("STRESS_SPAN"))
	if err != nil {
		t.Skip()
	}
	end := time.Now().Add(span)
	payload := []byte(strings.Repeat("x", 600))
	var count, failed atomic.Int64
	var all sync.WaitGroup
	for w := range 4 {
		all.Go(func() {
			for i := 0; time.Now().Before(end); i++ {
				file := fmt.Sprintf("%s/%d-%d", os.TempDir(), w, i)
				cmd := Command{Args: []string{"-test.run=^TestStressHelper$"}, Env: append(os.Environ(), "STRESS_FILE="+file)}
				ctx := context.WithValue(context.Background(), traceKey{}, noteTo(file))
				_, err := Start(ctx, cmd, payload, Options{Timeout: 9 * time.Second})
				count.Add(1)
				if err != nil {
					failed.Add(1)
					data, _ := os.ReadFile(file)
					t.Errorf("start %d-%d: %v\n%s", w, i, err, data)
				}
				_ = os.Remove(file)
			}
		})
	}
	all.Wait()
	t.Logf("%d starts, %d failed", count.Load(), failed.Load())
}

var _ = io.EOF
