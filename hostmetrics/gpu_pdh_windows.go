//go:build windows

package hostmetrics

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	pdhEngineCounter = `\GPU Engine(*)\Utilization Percentage`
	pdhMemoryCounter = `\GPU Adapter Memory(*)\Dedicated Usage`
	// pdhInterval separates the two collections that a rate needs. It is the time a Sample on Windows adds.
	pdhInterval = 250 * time.Millisecond

	pdhFmtDouble   = 0x200
	pdhMoreData    = 0x800007D2
	pdhMaxBuffer   = 4 << 20
	directXKey     = `SOFTWARE\Microsoft\DirectX`
	maxAdapterKeys = 64
)

var (
	pdh                   = windows.NewLazySystemDLL("pdh.dll")
	procOpenQuery         = pdh.NewProc("PdhOpenQueryW")
	procAddEnglishCounter = pdh.NewProc("PdhAddEnglishCounterW")
	procCollectQueryData  = pdh.NewProc("PdhCollectQueryData")
	procGetFormattedArray = pdh.NewProc("PdhGetFormattedCounterArrayW")
	procCloseQuery        = pdh.NewProc("PdhCloseQuery")
)

// pdhItem is PDH_FMT_COUNTERVALUE_ITEM_W for the format double: the value starts at offset 8 in the C
// layout on 32 and 64 bit.
type pdhItem struct {
	Name   *uint16
	_      [8 - unsafe.Sizeof(uintptr(0))]byte
	Status uint32
	_      uint32
	Value  float64
}

// windowsGPUs reads the adapters that the performance counters name. The counters are rates, and a Sampler
// has no Close to release a query between calls, so one call opens the query, collects twice
// pdhInterval apart and closes it. No handle outlives the call. Anything that fails adds no GPU.
func windowsGPUs(ctx context.Context, haveNVIDIA bool) []GPU {
	engines, memory, err := collectPDH(ctx)
	if err != nil || len(engines) == 0 {
		return nil
	}
	return pdhGPUs(engines, memory, readAdapters(), haveNVIDIA)
}

func collectPDH(ctx context.Context) (engines, memory []pdhCounter, err error) {
	if err := pdh.Load(); err != nil {
		return nil, nil, err
	}
	var q uintptr
	if r, _, _ := procOpenQuery.Call(0, 0, uintptr(unsafe.Pointer(&q))); r != 0 {
		return nil, nil, fmt.Errorf("hostmetrics: PdhOpenQuery: %#x", r)
	}
	defer procCloseQuery.Call(q)
	ce, err := addCounter(q, pdhEngineCounter)
	if err != nil {
		return nil, nil, err
	}
	cm, _ := addCounter(q, pdhMemoryCounter) // without it memory is not available
	if r, _, _ := procCollectQueryData.Call(q); r != 0 {
		return nil, nil, fmt.Errorf("hostmetrics: PdhCollectQueryData: %#x", r)
	}
	select {
	case <-time.After(pdhInterval):
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	if r, _, _ := procCollectQueryData.Call(q); r != 0 {
		return nil, nil, fmt.Errorf("hostmetrics: PdhCollectQueryData: %#x", r)
	}
	if engines, err = counterArray(ce); err != nil {
		return nil, nil, err
	}
	if cm != 0 {
		memory, _ = counterArray(cm)
	}
	return engines, memory, nil
}

func addCounter(q uintptr, path string) (uintptr, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var c uintptr
	if r, _, _ := procAddEnglishCounter.Call(q, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&c))); r != 0 {
		return 0, fmt.Errorf("hostmetrics: PdhAddEnglishCounter: %#x", r)
	}
	return c, nil
}

// counterArray returns the valid instances of a wildcard counter.
func counterArray(c uintptr) ([]pdhCounter, error) {
	var size, count uint32
	r, _, _ := procGetFormattedArray.Call(c, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if r != pdhMoreData || size == 0 || size > pdhMaxBuffer {
		return nil, errors.New("hostmetrics: unexpected counter array size")
	}
	// The names follow the items in the same buffer, which is why it is sized by bytes, in items for alignment.
	buf := make([]pdhItem, size/uint32(unsafe.Sizeof(pdhItem{}))+1)
	size = uint32(len(buf)) * uint32(unsafe.Sizeof(pdhItem{}))
	if r, _, _ := procGetFormattedArray.Call(c, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return nil, fmt.Errorf("hostmetrics: PdhGetFormattedCounterArray: %#x", r)
	}
	if count > maxPDHItems || int(count) > len(buf) {
		return nil, errors.New("hostmetrics: too many counter instances")
	}
	out := make([]pdhCounter, 0, count)
	for _, it := range buf[:count] {
		if it.Name != nil && it.Status <= 1 { // valid data, or new data
			out = append(out, pdhCounter{Instance: windows.UTF16PtrToString(it.Name), Value: it.Value})
		}
	}
	return out, nil
}

// readAdapters maps the LUID of each adapter to its registry entry. A missing key gives no entries.
func readAdapters() map[string]adapterInfo {
	m := map[string]adapterInfo{}
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, directXKey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return m
	}
	defer root.Close()
	names, _ := root.ReadSubKeyNames(maxAdapterKeys)
	for _, n := range names {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, directXKey+`\`+n, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		if luid, _, err := k.GetIntegerValue("AdapterLuid"); err == nil {
			a := adapterInfo{}
			a.Name, _, _ = k.GetStringValue("Description")
			v, _, _ := k.GetIntegerValue("VendorId")
			a.Vendor = uint32(v)
			a.Memory, _, _ = k.GetIntegerValue("DedicatedVideoMemory")
			m[fmt.Sprintf("0x%08x_0x%08x", uint32(luid>>32), uint32(luid))] = a
		}
		k.Close()
	}
	return m
}
