//go:build windows

package hostmetrics

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// systemPageFileInformation is the class SystemPageFileInformation of NtQuerySystemInformation.
const systemPageFileInformation = 18

// ifFilterInterface is the FilterInterface bit of MibIfRow2.InterfaceAndOperStatusFlags: a filter driver
// layered on an adapter, which repeats the traffic of that adapter.
const ifFilterInterface = 0x2

// defaultFilesystem is the system drive.
var defaultFilesystem = systemDrive()

func systemDrive() string {
	if dir, err := windows.GetSystemDirectory(); err == nil {
		if v := filepath.VolumeName(dir); v != "" {
			return v + `\`
		}
	}
	return `C:\`
}

// windowsHost calls kernel32 and iphlpapi through x/sys/windows, without cgo. Options.Root does not apply.
type windowsHost struct {
	getSystemTimes, globalMemoryStatusEx *windows.LazyProc
	ifaces                               map[string]bool // empty selects all interfaces but loopback
}

func newPlatform(o Options) (platform, error) {
	k := windows.NewLazySystemDLL("kernel32.dll")
	h := &windowsHost{
		getSystemTimes:       k.NewProc("GetSystemTimes"),
		globalMemoryStatusEx: k.NewProc("GlobalMemoryStatusEx"),
		ifaces:               map[string]bool{},
	}
	for _, n := range o.Interfaces {
		h.ifaces[n] = true
	}
	return h, nil
}

func ticks(f windows.Filetime) float64 {
	return float64(uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime))
}

// cpu uses GetSystemTimes. Kernel time includes idle time.
func (h *windowsHost) cpu(time.Time) (cpuReading, error) {
	var idle, kernel, user windows.Filetime
	r, _, err := h.getSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if r == 0 {
		return cpuReading{}, fmt.Errorf("hostmetrics: GetSystemTimes: %w", err)
	}
	total := ticks(kernel) + ticks(user)
	return cpuReading{busy: total - ticks(idle), total: total}, nil
}

type memoryStatusEx struct {
	Length, MemoryLoad                  uint32
	TotalPhys, AvailPhys                uint64
	TotalPageFile, AvailPageFile        uint64
	TotalVirtual, AvailVirtual, AvailEV uint64
}

// memory is physical memory minus AvailPhys, which includes the standby cache that can be freed.
func (h *windowsHost) memory() (Usage, error) {
	m := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	if r, _, err := h.globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return Usage{}, fmt.Errorf("hostmetrics: GlobalMemoryStatusEx: %w", err)
	}
	return usage(m.TotalPhys-min(m.AvailPhys, m.TotalPhys), m.TotalPhys), nil
}

// swap is the page file. GlobalMemoryStatusEx has only the commit limit and charge, which are not the page
// file, so the page file sizes come from NtQuerySystemInformation.
func (h *windowsHost) swap() (Usage, error) {
	buf := make([]byte, 64<<10)
	var n uint32
	if err := windows.NtQuerySystemInformation(systemPageFileInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)), &n); err != nil {
		return Usage{}, fmt.Errorf("hostmetrics: page file information: %w", err)
	}
	used, total, err := parsePageFiles(buf[:min(int(n), len(buf))])
	if err != nil {
		return Usage{}, err
	}
	page := uint64(os.Getpagesize())
	return usage(used*page, total*page), nil
}

func (h *windowsHost) filesystem(path string) (Usage, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return Usage{}, err
	}
	var avail, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &total, &free); err != nil {
		return Usage{}, err
	}
	return diskUsage(1, total, free, avail)
}

func (h *windowsHost) network(now time.Time) (netReading, error) {
	var t *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormal, &t); err != nil {
		return netReading{}, fmt.Errorf("hostmetrics: GetIfTable2: %w", err)
	}
	defer windows.FreeMibTable(unsafe.Pointer(t))
	r := netReading{at: now}
	n := 0
	for _, row := range unsafe.Slice(&t.Table[0], t.NumEntries) {
		if row.Type == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		if len(h.ifaces) > 0 {
			if !h.ifaces[windows.UTF16ToString(row.Alias[:])] {
				continue
			}
		} else if row.InterfaceAndOperStatusFlags&ifFilterInterface != 0 {
			continue
		}
		r.received += row.InOctets
		r.sent += row.OutOctets
		n++
	}
	if n == 0 {
		return netReading{}, errors.New("hostmetrics: no network interface selected")
	}
	return r, nil
}
