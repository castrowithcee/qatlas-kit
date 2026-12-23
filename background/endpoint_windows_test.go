//go:build windows

package background

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/localipc"
)

func testEndpoint(t *testing.T) localipc.Endpoint {
	t.Helper()
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	return localipc.Endpoint{PipePrefix: "example-", SocketBase: hex.EncodeToString(nonce[:]), ErrorName: "example"}
}

func processAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	event, err := windows.WaitForSingleObject(h, 0)
	return err == nil && event == uint32(windows.WAIT_TIMEOUT)
}

// ownSession has no Windows counterpart; the process has no console instead.
func ownSession(int) bool { return true }

// passPipes gives cmd the two pipes as a starter of an earlier version did.
func passPipes(cmd *exec.Cmd, handover, report *os.File) {
	cmd.Stdin, cmd.Stdout = handover, report
}

// earlierChild reads its handover to the end as an earlier version did, and then reports ready.
func earlierChild() {
	_, _ = io.ReadAll(os.Stdin)
	_, _ = os.Stdout.WriteString("ready\n")
}

// An earlier version waits for the end of a handover that is never sent.
var errEarlierChild = ErrTimeout

const earlierTimeout = 700 * time.Millisecond
