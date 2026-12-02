package hostmetrics

import (
	"encoding/binary"
	"errors"
)

// Parsers for binary structures that the macOS and Windows kernels return. The bytes are foreign data:
// nothing reads past the slice and a malformed structure is an error or ends the walk. All supported CPUs
// are little-endian. The parsers carry no build tag, so their tests run on every platform.

const (
	rtmIfinfo2    = 0x12 // RTM_IFINFO2 in a NET_RT_IFLIST2 message
	ifmFlagsAt    = 8    // if_msghdr2.ifm_flags
	ifmIndexAt    = 12   // if_msghdr2.ifm_index
	ifmBytesIn    = 96   // ifm_data (offset 32) .ifi_ibytes (offset 64), a 64-bit counter
	ifmBytesOut   = 104  // ifm_data .ifi_obytes
	ifmMinLen     = ifmBytesOut + 8
	iffLoopbackMc = 0x8 // IFF_LOOPBACK
)

// ifCounters is the traffic of one interface of a NET_RT_IFLIST2 dump.
type ifCounters struct {
	index          int
	loopback       bool
	received, sent uint64
}

// parseIfList2 returns the RTM_IFINFO2 messages of a NET_RT_IFLIST2 dump. Other messages are skipped.
func parseIfList2(b []byte) []ifCounters {
	var out []ifCounters
	for len(b) >= 4 {
		n := int(binary.LittleEndian.Uint16(b))
		if n < 4 || n > len(b) {
			break
		}
		if b[3] == rtmIfinfo2 && n >= ifmMinLen {
			out = append(out, ifCounters{
				index:    int(binary.LittleEndian.Uint16(b[ifmIndexAt:])),
				loopback: binary.LittleEndian.Uint32(b[ifmFlagsAt:])&iffLoopbackMc != 0,
				received: binary.LittleEndian.Uint64(b[ifmBytesIn:]),
				sent:     binary.LittleEndian.Uint64(b[ifmBytesOut:]),
			})
		}
		b = b[n:]
	}
	return out
}

// parseSwapUsage reads xsw_usage of vm.swapusage: total, available and used bytes as 64-bit numbers.
func parseSwapUsage(b []byte) (Usage, error) {
	if len(b) < 24 {
		return Usage{}, errors.New("hostmetrics: vm.swapusage is too short")
	}
	return usage(binary.LittleEndian.Uint64(b[16:]), binary.LittleEndian.Uint64(b[:8])), nil
}

// parsePageFiles sums SYSTEM_PAGEFILE_INFORMATION entries (TotalSize and TotalInUse, in pages). An empty
// buffer is a host without a page file.
func parsePageFiles(b []byte) (used, total uint64, err error) {
	for off := 0; len(b) > 0; {
		if off < 0 || off+12 > len(b) {
			return 0, 0, errors.New("hostmetrics: page file information is truncated")
		}
		total += uint64(binary.LittleEndian.Uint32(b[off+4:]))
		used += uint64(binary.LittleEndian.Uint32(b[off+8:]))
		next := int(binary.LittleEndian.Uint32(b[off:]))
		if next == 0 {
			break
		}
		off += next
	}
	return used, total, nil
}
