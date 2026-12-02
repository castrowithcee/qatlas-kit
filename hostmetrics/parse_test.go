package hostmetrics

import (
	"encoding/binary"
	"testing"
)

func ifInfo2(typ byte, index uint16, flags uint32, in, out uint64) []byte {
	b := make([]byte, ifmMinLen+8)
	binary.LittleEndian.PutUint16(b, uint16(len(b)))
	b[3] = typ
	binary.LittleEndian.PutUint32(b[ifmFlagsAt:], flags)
	binary.LittleEndian.PutUint16(b[ifmIndexAt:], index)
	binary.LittleEndian.PutUint64(b[ifmBytesIn:], in)
	binary.LittleEndian.PutUint64(b[ifmBytesOut:], out)
	return b
}

func TestParseIfList2(t *testing.T) {
	dump := append(ifInfo2(rtmIfinfo2, 1, iffLoopbackMc, 5, 6), ifInfo2(0x14, 2, 0, 9, 9)...)
	dump = append(dump, ifInfo2(rtmIfinfo2, 7, 0, 1000, 2000)...)
	got := parseIfList2(dump)
	want := []ifCounters{{1, true, 5, 6}, {7, false, 1000, 2000}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for _, bad := range [][]byte{nil, {1, 2}, {0xff, 0xff, 0, rtmIfinfo2}, dump[:50]} {
		if g := parseIfList2(bad); len(g) != 0 {
			t.Errorf("parseIfList2(%v) = %+v", bad, g)
		}
	}
}

func TestParseSwapUsage(t *testing.T) {
	b := make([]byte, 32)
	binary.LittleEndian.PutUint64(b, 4096)     // total
	binary.LittleEndian.PutUint64(b[8:], 1024) // available
	binary.LittleEndian.PutUint64(b[16:], 3072)
	u, err := parseSwapUsage(b)
	if err != nil || !u.Available || u.Used != 3072 || u.Total != 4096 || u.Percent != 75 {
		t.Fatalf("u = %+v, err = %v", u, err)
	}
	if _, err := parseSwapUsage(b[:10]); err == nil {
		t.Error("short input accepted")
	}
	if u, err := parseSwapUsage(make([]byte, 24)); err != nil || !u.Available || u.Total != 0 {
		t.Errorf("no swap: %+v, %v", u, err)
	}
}

func TestParsePageFiles(t *testing.T) {
	entry := func(next, size, inUse uint32) []byte {
		b := make([]byte, 24)
		binary.LittleEndian.PutUint32(b, next)
		binary.LittleEndian.PutUint32(b[4:], size)
		binary.LittleEndian.PutUint32(b[8:], inUse)
		return b
	}
	b := append(entry(24, 1000, 100), entry(0, 500, 50)...)
	if used, total, err := parsePageFiles(b); err != nil || used != 150 || total != 1500 {
		t.Fatalf("used %d total %d err %v", used, total, err)
	}
	if used, total, err := parsePageFiles(nil); err != nil || used != 0 || total != 0 {
		t.Fatalf("empty: %d %d %v", used, total, err)
	}
	for name, bad := range map[string][]byte{"short": make([]byte, 5), "next beyond": entry(999, 1, 1)} {
		if _, _, err := parsePageFiles(bad); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
