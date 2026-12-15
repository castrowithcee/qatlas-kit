//go:build windows

package userservice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// runKey holds the programs Windows starts when the user logs in; writing it needs no administrator rights.
const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

type windowsHost struct{ s *Service }

func newWindowsBackend(s *Service) (backend, error) { return windowsHost{s}, nil }

func (b windowsHost) install(context.Context) error {
	entry, err := runEntry(b.s.cfg, b.s.paths.Program)
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(b.s.cfg.name(), entry)
}

func (b windowsHost) start(context.Context) error {
	pids, err := b.processes()
	if err != nil || len(pids) > 0 {
		return err
	}
	return b.launch()
}

func (b windowsHost) stop(context.Context) error {
	pids, err := b.processes()
	if err != nil {
		return err
	}
	// The calling process ends last, so a service that stops itself ends its other instances first.
	if i := slices.Index(pids, os.Getpid()); i >= 0 {
		pids = append(slices.Delete(pids, i, i+1), os.Getpid())
	}
	for _, pid := range pids {
		if err := terminate(pid); err != nil {
			return err
		}
	}
	return nil
}

// restart ends every instance but the calling process and starts a new one. A service that restarts
// itself, for example after an update, exits afterwards.
func (b windowsHost) restart(context.Context) error {
	pids, err := b.processes()
	if err != nil {
		return err
	}
	for _, pid := range pids {
		if pid == os.Getpid() {
			continue
		}
		if err := terminate(pid); err != nil {
			return err
		}
	}
	return b.launch()
}

func (b windowsHost) remove(ctx context.Context) error {
	if err := b.stop(ctx); err != nil {
		return err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(b.s.cfg.name()); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func (b windowsHost) status(context.Context) (Status, error) {
	installed, err := b.entry()
	if err != nil {
		return Status{}, err
	}
	pids, err := b.processes()
	if err != nil {
		return Status{}, err
	}
	st := Status{Installed: installed}
	if len(pids) > 0 {
		st.Running, st.PID = true, pids[0]
	}
	return st, nil
}

// entry reports whether the login entry exists and checks it.
func (b windowsHost) entry() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer k.Close()
	v, _, err := k.GetStringValue(b.s.cfg.name())
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("login entry %s: %w", b.s.cfg.name(), err)
	}
	if err := validateRunEntry(v, b.s.paths.Program); err != nil {
		return false, fmt.Errorf("login entry %s: %w", b.s.cfg.name(), err)
	}
	return true, nil
}

// launch starts the program outside the console and, where the job allows it, outside the job of the caller.
func (b windowsHost) launch() error {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		dir = filepath.VolumeName(b.s.paths.Program) + `\`
	}
	start := func(flags uint32) (*exec.Cmd, error) {
		cmd := exec.Command(b.s.paths.Program, b.s.cfg.Args...)
		cmd.Dir = dir
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		return cmd, cmd.Start()
	}
	flags := uint32(windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP)
	cmd, err := start(flags | windows.CREATE_BREAKAWAY_FROM_JOB)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		cmd, err = start(flags)
	}
	if err != nil {
		return fmt.Errorf("starting service %s: %w", b.s.cfg.name(), err)
	}
	return cmd.Process.Release()
}

// processes returns the processes of the user whose command line starts the program with the service
// arguments. The command line keeps the path even when an update moved the running program aside.
func (b windowsHost) processes() ([]int, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var pids []int
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		args, cerr := commandLine(e.ProcessID)
		if cerr != nil {
			// Processes of other users and protected processes cannot be read and are not the service.
			continue
		}
		if len(args) > 0 && strings.EqualFold(args[0], b.s.paths.Program) && slices.Equal(args[1:], b.s.cfg.Args) {
			pids = append(pids, int(e.ProcessID))
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, err
	}
	return pids, nil
}

func commandLine(pid uint32) ([]string, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	buf := make([]byte, 1024)
	for {
		var n uint32
		err := windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)), &n)
		if err == nil {
			break
		}
		if int(n) > len(buf) && (errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) ||
			errors.Is(err, windows.STATUS_BUFFER_TOO_SMALL) || errors.Is(err, windows.STATUS_BUFFER_OVERFLOW)) {
			buf = make([]byte, n)
			continue
		}
		return nil, err
	}
	return windows.DecomposeCommandLine((*windows.NTUnicodeString)(unsafe.Pointer(&buf[0])).String())
}

// terminate ends pid and waits for its end; a process that ended on its own meanwhile is no error.
func terminate(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("ending process %d: %w", pid, err)
	}
	defer windows.CloseHandle(h)
	_ = windows.TerminateProcess(h, 1)
	if ev, err := windows.WaitForSingleObject(h, 10_000); err != nil || ev != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("process %d did not end", pid)
	}
	return nil
}
