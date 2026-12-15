package winservice

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/castrowithcee/qatlas-kit/sysservice/internal/servicefile"
)

// Security descriptors of the directories, owned by administrators and closed to inherited rules.
// 0x1200a9 is read and execute, 0x1301bf modify: read, write, execute and delete, but no change of the
// rules or the owner.
const (
	adminSDDL   = "O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	programSDDL = adminSDDL + "(A;OICI;0x1200a9;;;BU)"
)

func dataSDDL(sid string) string { return adminSDDL + "(A;OICI;0x1301bf;;;" + sid + ")" }

// stateTimeout bounds the wait for a service to stop.
const stateTimeout = 30 * time.Second

func knownFolders() (string, string, error) {
	programFiles, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", "", fmt.Errorf("find the Program Files folder: %w", err)
	}
	programData, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return "", "", fmt.Errorf("find the ProgramData folder: %w", err)
	}
	return programFiles, programData, nil
}

func withManager(fn func(m *mgr.Mgr) error) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("connect to the service control manager: %w", err)
	}
	defer m.Disconnect()
	return fn(m)
}

// openChecked opens service and validates its definition against want. It returns nil if the service does
// not exist.
func openChecked(m *mgr.Mgr, service string, want Definition) (*mgr.Service, error) {
	s, err := m.OpenService(service)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open service %s: %w", service, err)
	}
	if err := check(s, want); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// openInstalled is openChecked for a service that must exist.
func openInstalled(m *mgr.Mgr, service string, want Definition) (*mgr.Service, error) {
	s, err := openChecked(m, service, want)
	if err == nil && s == nil {
		err = fmt.Errorf("service %s is not installed", service)
	}
	return s, err
}

func check(s *mgr.Service, want Definition) error {
	c, err := s.Config()
	if err != nil {
		return fmt.Errorf("read the definition of service %s: %w", s.Name, err)
	}
	got := Definition{c.BinaryPathName, c.ServiceStartName, c.StartType, c.ServiceType}
	if err := checkDefinition(got, want); err != nil {
		return fmt.Errorf("service %s has another definition: %w", s.Name, err)
	}
	return nil
}

func install(_ context.Context, service string, args []string, p Paths, def Definition, executable string) error {
	return withManager(func(m *mgr.Mgr) (err error) {
		s, err := openChecked(m, service, def)
		if err != nil {
			return err
		}
		created := s == nil
		if err := protect(filepath.Dir(p.Program), programSDDL, true); err != nil {
			if s != nil {
				s.Close()
			}
			return err
		}
		if err := servicefile.InstallProgram(executable, p.Program); err != nil {
			if s != nil {
				s.Close()
			}
			return err
		}
		if created {
			s, err = m.CreateService(service, p.Program, mgr.Config{
				ServiceType:      ownProcess,
				StartType:        startAutomatic,
				ErrorControl:     mgr.ErrorNormal,
				ServiceStartName: def.ServiceStartName,
				DisplayName:      service,
				SidType:          windows.SERVICE_SID_TYPE_UNRESTRICTED,
			}, args...)
			if err != nil {
				return fmt.Errorf("create service %s: %w", service, err)
			}
		}
		// A service this call created is deleted again if a later step fails.
		defer func() {
			if err != nil && created {
				_ = s.Delete()
			}
			s.Close()
		}()
		if created {
			if err := check(s, def); err != nil {
				return err
			}
		}
		sid, _, _, err := windows.LookupSID("", def.ServiceStartName)
		if err != nil {
			return fmt.Errorf("look up account %s: %w", def.ServiceStartName, err)
		}
		for _, dir := range []string{filepath.Dir(p.Config), p.Config, p.State} {
			if err := protect(dir, dataSDDL(sid.String()), true); err != nil {
				return err
			}
		}
		return nil
	})
}

// protect gives dir the owner and access rules of sddl. A missing dir is created with them if create is
// set and skipped otherwise. An existing dir must be a plain directory owned by administrators or SYSTEM, so
// a directory another user prepared never reaches the service.
func protect(dir, sddl string, create bool) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	if create {
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			return err
		}
		name, err := windows.UTF16PtrFromString(dir)
		if err != nil {
			return err
		}
		sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
		err = windows.CreateDirectory(name, &sa)
		if err == nil {
			return nil
		}
		if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}
	info, err := os.Lstat(dir)
	if !create && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode().Type() != fs.ModeDir {
		return fmt.Errorf("%s is not a plain directory", dir)
	}
	current, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("read the owner of %s: %w", dir, err)
	}
	owner, _, err := current.Owner()
	if err != nil {
		return fmt.Errorf("read the owner of %s: %w", dir, err)
	}
	if !owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) && !owner.IsWellKnown(windows.WinLocalSystemSid) {
		return fmt.Errorf("%s is owned by %s, not by administrators or SYSTEM", dir, owner)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	err = windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
	if err != nil {
		return fmt.Errorf("set the access rules of %s: %w", dir, err)
	}
	return nil
}

func start(_ context.Context, service string, def Definition) error {
	return withManager(func(m *mgr.Mgr) error {
		s, err := openInstalled(m, service, def)
		if err != nil {
			return err
		}
		defer s.Close()
		if err := s.Start(); err != nil {
			return fmt.Errorf("start service %s: %w", service, err)
		}
		return nil
	})
}

func stop(ctx context.Context, service string) error {
	return withManager(func(m *mgr.Mgr) error {
		s, err := m.OpenService(service)
		if err != nil {
			return fmt.Errorf("open service %s: %w", service, err)
		}
		defer s.Close()
		return stopService(ctx, s)
	})
}

// stopService asks a running service to stop and waits until it stopped. A service that is starting is
// asked once it runs.
func stopService(ctx context.Context, s *mgr.Service) error {
	ctx, cancel := context.WithTimeout(ctx, stateTimeout)
	defer cancel()
	for {
		status, err := s.Query()
		if err != nil {
			return fmt.Errorf("query service %s: %w", s.Name, err)
		}
		switch status.State {
		case svc.Stopped:
			return nil
		case svc.Running, svc.Paused:
			_, err := s.Control(svc.Stop)
			if err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) && !errors.Is(err, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL) {
				return fmt.Errorf("stop service %s: %w", s.Name, err)
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("service %s did not stop: %w", s.Name, ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func restart(ctx context.Context, service string, def Definition) error {
	return withManager(func(m *mgr.Mgr) error {
		s, err := openInstalled(m, service, def)
		if err != nil {
			return err
		}
		defer s.Close()
		if err := stopService(ctx, s); err != nil {
			return err
		}
		if err := s.Start(); err != nil {
			return fmt.Errorf("start service %s: %w", service, err)
		}
		return nil
	})
}

func remove(ctx context.Context, service string, p Paths, def Definition) error {
	err := withManager(func(m *mgr.Mgr) error {
		s, err := openChecked(m, service, def)
		if err != nil || s == nil {
			return err
		}
		defer s.Close()
		if err := stopService(ctx, s); err != nil {
			return err
		}
		if err := s.Delete(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
			return fmt.Errorf("delete service %s: %w", service, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, dir := range []string{p.State, p.Config, filepath.Dir(p.Config)} {
		if err := protect(dir, adminSDDL, false); err != nil {
			return err
		}
	}
	return nil
}
