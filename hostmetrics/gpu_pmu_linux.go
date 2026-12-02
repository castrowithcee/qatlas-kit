//go:build linux

package hostmetrics

import (
	"encoding/binary"
	"errors"
	"unsafe"

	"golang.org/x/sys/unix"
)

func newPerfOpener() perfOpener { return sysPerf{} }

// sysPerf opens counters with perf_event_open. They count for the whole system (pid -1) on one CPU.
type sysPerf struct{}

func (sysPerf) Open(e pmuEvent, cpu int) (perfCounter, error) {
	attr := unix.PerfEventAttr{Type: e.Type, Config: e.Config, Ext1: e.Config1, Ext2: e.Config2}
	attr.Size = uint32(unsafe.Sizeof(attr))
	fd, err := unix.PerfEventOpen(&attr, -1, cpu, -1, unix.PERF_FLAG_FD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	return sysCounter(fd), nil
}

type sysCounter int

func (c sysCounter) Read() (uint64, error) {
	var b [8]byte
	if n, err := unix.Read(int(c), b[:]); err != nil || n != len(b) {
		return 0, errors.New("hostmetrics: short counter read")
	}
	return binary.NativeEndian.Uint64(b[:]), nil
}

func (c sysCounter) Close() error { return unix.Close(int(c)) }
