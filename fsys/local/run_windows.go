package local

import (
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// program is the command for args in dir.
func program(args []string, dir string) (*exec.Cmd, error) {
	at, err := workDir(dir)
	if err != nil {
		return nil, err
	}
	args, env := withEnv(args)
	if len(args) == 0 {
		return nil, exec.ErrNotFound
	}
	file, err := lookPath(args[0])
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(file, args[1:]...)
	cmd.Dir, cmd.Env, cmd.SysProcAttr = at, env, OwnConsole()
	return cmd, nil
}

// workDir is dir as programs take it, which do not know the long form of a path.
func workDir(dir string) (string, error) {
	if isTop(dir) {
		return "", errDrives
	}
	if _, err := native(dir); err != nil {
		return "", err
	}
	return fsys.Native("", path.Clean(dir)), nil
}

// withEnv does the work of env, which Windows does not have: it takes the program off args with its options -u and its
// settings, and returns the environment they make, or nil for that of this process.
func withEnv(args []string) (rest, env []string) {
	if args[0] != "env" {
		return args, nil
	}
	env = os.Environ()
	for args = args[1:]; len(args) > 0; args = args[1:] {
		if args[0] == "-u" && len(args) > 1 {
			args = args[1:]
			env = slices.DeleteFunc(env, func(e string) bool {
				name, _, _ := strings.Cut(e, "=")
				return strings.EqualFold(name, args[0])
			})
			continue
		}
		if !strings.Contains(args[0], "=") {
			break
		}
		// Of a name that comes twice the last one counts.
		env = append(env, args[0])
	}
	return args, env
}

// LookPath finds a program that takes its arguments as they are.
func LookPath(name string) (string, error) { return lookPath(name) }

// lookPath finds a program, never in the present folder: that may hold anything. It passes over scripts of cmd.exe, which
// would read the arguments as a line of its own.
func lookPath(name string) (string, error) {
	if name == fsys.PowerShell {
		return PowerShell()
	}
	at := fsys.Native("", name)
	dirs := []string{filepath.Dir(at)}
	if !strings.ContainsAny(at, `/\`) {
		dirs = filepath.SplitList(os.Getenv("PATH"))
	}
	endings := []string{".exe", ".com"}
	if ending := strings.ToLower(filepath.Ext(at)); slices.Contains(endings, ending) {
		endings = []string{""}
	}
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, ending := range endings {
			if file := filepath.Join(dir, filepath.Base(at)+ending); isFile(file) {
				return file, nil
			}
		}
	}
	return "", exec.ErrNotFound
}

// isFile does not follow links, since programs from the Microsoft Store are links nobody else can follow.
func isFile(at string) bool {
	st, err := os.Lstat(at)
	return err == nil && !st.IsDir()
}

// PowerShell is the full path of PowerShell 7 where this device has it, else of the Windows PowerShell that comes with
// Windows.
func PowerShell() (string, error) {
	if dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0); err == nil {
		if at := filepath.Join(dir, "PowerShell", "7", "pwsh.exe"); isFile(at) {
			return at, nil
		}
	}
	if at, err := lookPath("pwsh"); err == nil {
		return at, nil
	}
	return windowsPowerShell()
}

func windowsPowerShell() (string, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	if at := filepath.Join(dir, "WindowsPowerShell", "v1.0", "powershell.exe"); isFile(at) {
		return at, nil
	}
	return "", exec.ErrNotFound
}

// family is a command with everything it started.
type family struct{ *Job }

func startFamily(cmd *exec.Cmd, low bool) (family, error) {
	if low {
		cmd.SysProcAttr.CreationFlags |= windows.BELOW_NORMAL_PRIORITY_CLASS
	}
	job, err := StartJob(cmd, false)
	return family{job}, err
}

// quit is kill, since Windows has no way to ask a program without a window.
func (f family) quit()    { f.Kill() }
func (f family) kill()    { f.Kill() }
func (f family) release() { f.Close() }

// Call is the program of args at the terminal, in the present folder. It takes a leading env as program does, and unlike
// that one keeps the console of this process.
func Call(args []string) (*Terminal, error) {
	args, env := withEnv(args)
	file, err := lookPath(args[0])
	if err != nil {
		return nil, startError(args[0], err)
	}
	cmd := exec.Command(file, args[1:]...)
	cmd.Env = env
	return &Terminal{cmd}, nil
}

// shellCall starts PowerShell for the user. Windows PowerShell takes brackets in the folder it starts in for a pattern and
// begins elsewhere, so it goes there itself.
func shellCall(file, at string) []string {
	call := []string{file, "-NoLogo"}
	if strings.ContainsAny(at, "[]") {
		call = append(call, "-NoExit", "-Command", "Set-Location -LiteralPath ([Environment]::CurrentDirectory)")
	}
	return call
}

// Shell is PowerShell in dir.
func Shell(dir string) (*Terminal, error) {
	at, err := workDir(dir)
	if err != nil {
		return nil, fail(fsys.OpRun, dir, err)
	}
	file, err := PowerShell()
	if err != nil {
		return nil, startError(fsys.PowerShell, err)
	}
	return NewTerminal(shellCall(file, at), at), nil
}

// Start starts nothing on Windows yet.
func Start(args []string, _ io.Writer) (io.ReadWriteCloser, error) {
	return nil, fsys.NotOnWindows(fsys.OpRun, args[0])
}
