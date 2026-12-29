//go:build linux || darwin

package background

import (
	"context"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The end of the handover often comes just as the process is about to wait for it, and must not be missed then.
func TestTheEndOfTheHandoverIsNeverMissed(t *testing.T) {
	for i := range 20000 {
		conn, handover, err := socketPair()
		if err != nil {
			t.Fatal(err)
		}
		fd, err := unix.FcntlInt(handover.Fd(), unix.F_DUPFD_CLOEXEC, 0)
		if err != nil {
			t.Fatal(err)
		}
		child := &Child{handover: handover, report: os.NewFile(uintptr(fd), "report")}
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		go func() {
			if data, err := child.ReadHandover(100); err == nil && string(data) == "payload" {
				child.Ready()
			} else {
				child.Fail("unexpected handover")
			}
		}()
		report, err := converse(context.Background(), conn, conn, conn.CloseWrite, []byte("payload"))
		_ = conn.Close()
		if err != nil || report != ReportReady {
			t.Fatalf("start %d: %q, %v", i, report, err)
		}
	}
}
