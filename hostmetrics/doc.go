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
// Linux is the supported platform. On other platforms New returns an error that wraps errors.ErrUnsupported.
// GPUs come from nvidia-smi (NVIDIA) and, on Linux, from the sysfs files of the amdgpu driver (AMD).
//
// # Always enforced
//
// The loopback interface is never counted, also when an option names it. Files of /proc, /sys and the
// cgroup tree are read with a size limit and their content is parsed as foreign data: an unexpected line
// makes the value not available. A counter that went backwards gives no rate. Nothing is read by walking a
// directory tree, so a Sample stays cheap enough for a period of one second. An option with an invalid value
// makes New fail.
//
// The GPU measurement runs nvidia-smi directly, never through a shell, with fixed arguments and a time
// limit of two seconds per run. The program is looked up in PATH once, when New runs. Its output is parsed
// as foreign data and limited to 64 KiB and 64 GPUs: a missing program, a failure, a run past the time limit
// or output that does not parse adds no GPU, and Sample neither fails nor waits longer than the time limit
// for it. A Commander must stop when its context is done. The AMD files are read from the entries "card<n>"
// of one directory, /sys/class/drm, without a walk, and only for entries that have gpu_busy_percent, so no
// card is counted twice. The GPU measurement does not hold the lock of the Sampler.
//
// # Options
//
//   - Options.Filesystems: absolute paths whose file systems are measured. Default: the root file system.
//   - Options.Interfaces: network interfaces by name. Default: on Linux the interfaces that have a device
//     (/sys/class/net/<name>/device), which leaves out virtual interfaces of containers and bridges.
//   - Options.DisableGPU: turns the GPU measurement off. Default: GPUs are measured where a source is present.
//   - Options.Root: a prefix for /proc, /sys and the cgroup tree, to read a copy of them. Default: the file system root.
//   - Options.Commander: runs the programs of the GPU measurement. Default: the program is run directly with os/exec.
package hostmetrics
