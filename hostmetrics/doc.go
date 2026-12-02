// Package hostmetrics measures the load of the machine the process runs on: CPU, memory, swap, file
// systems, network traffic and GPUs. A Sampler returns a Snapshot per call of Sample. The package keeps no
// package state, owns no goroutine and runs no shell.
//
// Every value of a Snapshot says whether it is available. A source that is missing or fails makes its value
// not available instead of zero, and Sample does not fail on it. CPU utilization and network rates refer to
// the previous Snapshot of the same Sampler, so the first Snapshot has neither. Memory counts memory that
// can be freed (caches) as not used; on Linux this is MemAvailable. Inside a Linux container with a cgroup
// limit (version 2, else version 1), CPU and memory refer to that limit.
//
// Linux, macOS and Windows are supported. On other platforms New returns an error that wraps
// errors.ErrUnsupported. None of the sources needs cgo.
//
//   - Linux: CPU from /proc/stat, memory and swap from /proc/meminfo, file systems from statfs, network
//     from /proc/net/dev. In a container, CPU and memory come from the cgroup limit.
//   - macOS: memory from sysctl (hw.memsize and the page counts, with free, speculative, file-backed and
//     purgeable pages as available), swap from vm.swapusage, file systems from statfs, network from the
//     interface dump of the routing socket. CPU utilization is not available on macOS, because its counters
//     need cgo.
//   - Windows: CPU from GetSystemTimes, memory from GlobalMemoryStatusEx (available memory includes the
//     standby cache), swap from the page file sizes of NtQuerySystemInformation, file systems from
//     GetDiskFreeSpaceEx (default: the system drive), network from GetIfTable2.
//
// GPUs come from these sources, and a GPU is never counted twice:
//
//   - Linux: nvidia-smi (NVIDIA), the sysfs files of the amdgpu driver (AMD) and the PMU of the drivers
//     i915 and xe (Intel), see below.
//   - macOS: ioreg (Apple silicon, Intel and AMD GPUs).
//   - Windows: nvidia-smi (NVIDIA) and the performance counters of pdh.dll for the other adapters.
//
// On macOS the utilization is the "Device Utilization %" of the PerformanceStatistics of each
// IOAccelerator. GPU memory is available only where the statistics name used and free video memory
// (discrete GPUs, "vramUsedBytes" and "vramFreeBytes"). Integrated and Apple silicon GPUs share system
// memory and name no total, so their memory is not available.
//
// On Windows, adapters that nvidia-smi does not cover come from the counters "GPU Engine(*)\Utilization
// Percentage" and "GPU Adapter Memory(*)\Dedicated Usage" of pdh.dll, for every vendor. The utilization of
// an adapter is the highest of its engines, with the processes of an engine summed. Instances belong to an
// adapter by the LUID in their name. The utilization is a rate, so one Sample opens the query, collects
// twice 250 ms apart and closes it, which makes a Sample on Windows take that long longer. Adapter name,
// vendor and dedicated video memory come from the registry key HKLM\SOFTWARE\Microsoft\DirectX. GPU
// memory is available only where that key names the total. An adapter is never counted twice: when
// nvidia-smi returned GPUs, only adapters of a known vendor other than NVIDIA are added, and the software
// renderer is left out. A missing counter set, a failure or the time limit adds no GPU.
//
// On Linux, the utilization of an Intel GPU comes from the PMU of its driver, a perf event source below
// /sys/bus/event_source/devices: the directories i915 and i915_<pci>, and xe and xe_<pci>. The counters are
// opened with perf_event_open for the whole system on the first CPU of the cpumask. For i915 these are the
// busy times of the engines ("rcs0-busy" and the like), for xe the active and total ticks of each engine,
// probed over tiles 0 to 1, classes 0 to 4 and instances 0 to 3. The utilization is a rate, so one Sample
// opens the counters, reads them, waits 250 ms, reads them again and closes them, which makes a Sample take
// that long longer on a machine with an Intel GPU. The wait ends with the context. The utilization of a
// card is the highest of its engines. GPU memory is not available. Opening the counters needs permission:
// the process must have CAP_PERFMON (or root), or /proc/sys/kernel/perf_event_paranoid must be low enough
// for system-wide counters (the value -1 always, in many distributions 0 or less). Without it, or when a
// counter fails, the GPU is listed with its utilization not available, and Sample neither fails nor
// blocks. The package does not change these rights, and it does not read /proc/<pid>/fdinfo. Only the
// drivers i915 and xe are read, so a card of another vendor, which nvidia-smi or the amdgpu files report,
// is never counted again.
//
// # Always enforced
//
// The loopback interface is never counted, also when an option names it. Files of /proc, /sys and the
// cgroup tree are read with a size limit and their content is parsed as foreign data: an unexpected line
// makes the value not available. A counter that went backwards gives no rate. Nothing is read by walking a
// directory tree, so a Sample stays cheap enough for a period of one second. An option with an invalid value
// makes New fail.
//
// The GPU measurement runs nvidia-smi and, on macOS, ioreg -r -d 1 -w 0 -c IOAccelerator directly, never
// through a shell, with fixed arguments and a time limit of two seconds for all programs together. A
// program is looked up in PATH once, when New runs. Its output is parsed as foreign data and limited to
// 64 KiB and 64 GPUs: a missing program, a failure, a run past the time limit or output that does not parse
// adds no GPU, and Sample neither fails nor waits longer than the time limit for it. A Commander must stop
// when its context is done. The AMD files are read from the entries "card<n>" of one directory,
// /sys/class/drm, without a walk, and only for entries that have gpu_busy_percent, so no card is counted
// twice. The GPU measurement does not hold the lock of the Sampler.
//
// # Options
//
//   - Options.Filesystems: absolute paths whose file systems are measured. Default: the root file system, on Windows the system drive.
//   - Options.Interfaces: network interfaces by name (on Windows the interface alias). Default: on Linux the
//     interfaces that have a device (/sys/class/net/<name>/device), which leaves out virtual interfaces of
//     containers and bridges. On macOS and Windows all interfaces but loopback, on Windows without filter
//     driver layers, which repeat the traffic of their adapter.
//   - Options.DisableGPU: turns the GPU measurement off. Default: GPUs are measured where a source is present.
//   - Options.Root: a prefix for /proc, /sys and the cgroup tree, to read a copy of them. Default: the file system root. Ignored on macOS and Windows.
//   - Options.Commander: runs the programs of the GPU measurement. Default: the program is run directly with os/exec.
package hostmetrics
