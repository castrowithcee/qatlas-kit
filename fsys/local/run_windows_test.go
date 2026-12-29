package local

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
)

// doesEnv makes this test program stand for another one.
const doesEnv = "FSYS_TEST_DOES"

func TestMain(m *testing.M) {
	switch os.Getenv(doesEnv) {
	case "":
		os.Exit(m.Run())
	case "tell":
		for _, arg := range os.Args[1:] {
			fmt.Printf("%q\n", arg)
		}
		fmt.Fprint(os.Stderr, "error output")
		os.Exit(3)
	case "folder":
		dir, _ := os.Getwd()
		fmt.Print(dir)
	case "copy":
		_, _ = io.Copy(os.Stdout, os.Stdin)
	case "setting":
		value, set := os.LookupEnv("FSYS_TEST_SETTING")
		fmt.Printf("%s %t", value, set)
	case "wait":
		fmt.Print("up")
		time.Sleep(10 * time.Minute)
	}
}

// does is the call of this test program as another one.
func does(t *testing.T, what string, args ...string) []string {
	t.Helper()
	self, err := os.Executable()
	must(t, err)
	return append([]string{"env", doesEnv + "=" + what, fsys.ParsePath(self)}, args...)
}

func runs(t *testing.T, c fsys.Command) (string, int) {
	t.Helper()
	var out bytes.Buffer
	c.Stdout = &out
	code, err := newFS(t).Run(t.Context(), c)
	must(t, err)
	return out.String(), code
}

func TestRun(t *testing.T) {
	_, dir := place(t)
	args := []string{"two words", `say "hi"`, `ends with \`, `a b\\"c`, "", "$HOME", "%PATH%", "*", "a&b", "größe", "-n", "line\nbreak"}
	var want string
	for _, a := range args {
		want += fmt.Sprintf("%q\n", a)
	}
	var said bytes.Buffer
	if out, code := runs(t, fsys.Command{Args: does(t, "tell", args...), Dir: dir, Stderr: &said}); out != want || code != 3 || said.String() != "error output" {
		t.Errorf("got %q, %d, %q, want %q", out, code, said.String(), want)
	}

	hard := dir + "/it's [a] $folder ü"
	must(t, os.Mkdir(fsys.Native("", hard), 0o700))
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	for in, want := range map[string]string{hard: fsys.Native("", hard), "": home} {
		if out, _ := runs(t, fsys.Command{Args: does(t, "folder"), Dir: in}); !strings.EqualFold(out, want) {
			t.Errorf("in %q it runs in %q, want %q", in, out, want)
		}
	}

	big := strings.Repeat("0123456789\n", 50_000)
	if out, _ := runs(t, fsys.Command{Args: does(t, "copy"), Stdin: strings.NewReader(big)}); out != big {
		t.Errorf("%d bytes come back from %d", len(out), len(big))
	}
	if out, _ := runs(t, fsys.Command{Args: does(t, "copy")}); out != "" {
		t.Errorf("without input it reads %q", out)
	}
	// Neither an input nobody reads nor one that never ends holds up the end.
	runs(t, fsys.Command{Args: does(t, "folder"), Stdin: strings.NewReader(big)})
	endless, w := io.Pipe()
	defer w.Close()
	runs(t, fsys.Command{Args: does(t, "folder"), Stdin: endless})
}

func TestRunSetsTheEnvironment(t *testing.T) {
	t.Setenv("FSYS_TEST_SETTING", "outside")
	call := does(t, "setting")
	for _, c := range []struct {
		put  []string
		want string
	}{{nil, "outside true"}, {[]string{"-u", "fsys_test_setting"}, " false"}, {[]string{"FSYS_TEST_SETTING=a=b c"}, "a=b c true"}, {[]string{"-u", "FSYS_TEST_SETTING", "FSYS_TEST_SETTING=new"}, "new true"}} {
		if out, _ := runs(t, fsys.Command{Args: slices.Insert(slices.Clone(call), 1, c.put...)}); out != c.want {
			t.Errorf("%q: got %q, want %q", c.put, out, c.want)
		}
	}
}

func TestRunFailing(t *testing.T) {
	files, dir := place(t)
	script := dir + "/script.cmd"
	must(t, os.WriteFile(fsys.Native("", script), []byte("@echo ran\r\n"), 0o600))
	t.Setenv("PATH", fsys.Native("", dir)+";"+os.Getenv("PATH"))
	for _, c := range []struct {
		cmd  fsys.Command
		want error
	}{
		{fsys.Command{}, fsys.ErrInvalid},
		{fsys.Command{Args: does(t, "folder"), Dir: "relative"}, fsys.ErrInvalid},
		{fsys.Command{Args: does(t, "folder"), Dir: "/"}, fsys.ErrOnlyDrives},
		{fsys.Command{Args: does(t, "folder"), Dir: dir + "/none"}, fsys.ErrNotExist},
		{fsys.Command{Args: []string{"no-such-program-here"}}, fsys.ErrNotExist},
		{fsys.Command{Args: []string{dir + "/none"}}, fsys.ErrNotExist},
		{fsys.Command{Args: []string{"env", "A=b"}}, fsys.ErrNotExist},
		// cmd.exe would read what they get.
		{fsys.Command{Args: []string{"script"}}, fsys.ErrNotExist},
		{fsys.Command{Args: []string{"script.cmd"}}, fsys.ErrNotExist},
		{fsys.Command{Args: []string{script}}, fsys.ErrNotExist},
	} {
		if _, err := files.Run(t.Context(), c.cmd); !errors.Is(err, c.want) {
			t.Errorf("%q in %q: got %v, want %v", c.cmd.Args, c.cmd.Dir, err, c.want)
		}
	}
	broken := errors.New("broken stream")
	in := io.MultiReader(strings.NewReader("half"), iotest.ErrReader(broken))
	if _, err := files.Run(t.Context(), fsys.Command{Args: does(t, "wait"), Stdin: in}); err != broken {
		t.Errorf("got %v, want the error of the input", err)
	}
	if _, err := files.Run(t.Context(), fsys.Command{Args: does(t, "wait"), Stdout: writer(func([]byte) error { return broken })}); err != broken {
		t.Errorf("got %v, want the error of the output", err)
	}
}

type writer func([]byte) error

func (w writer) Write(p []byte) (int, error) { return len(p), w(p) }

func TestRunStops(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	start := time.Now()
	_, err := newFS(t).Run(ctx, fsys.Command{Args: does(t, "wait"), Stdout: writer(func([]byte) error { stop(); return nil })})
	if took := time.Since(start); !errors.Is(err, context.Canceled) || took > testwait.Scaled(time.Minute) {
		t.Errorf("got %v after %v", err, took)
	}
}

// TestNothingRunsFromHere puts programs into the present folder, which PATH names as well.
func TestNothingRunsFromHere(t *testing.T) {
	here, there := t.TempDir(), t.TempDir()
	for _, file := range []string{filepath.Join(here, "tool.exe"), filepath.Join(here, "pwsh.exe"), filepath.Join(here, "powershell.exe"), filepath.Join(there, "tool.cmd")} {
		must(t, os.WriteFile(file, nil, 0o700))
	}
	t.Chdir(here)
	t.Setenv("PATH", ".;;"+there)
	if at, err := lookPath("tool"); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("found %q, %v", at, err)
	}
	if at, err := PowerShell(); err != nil || !filepath.IsAbs(at) || strings.EqualFold(filepath.Dir(at), here) {
		t.Errorf("PowerShell is %q, %v", at, err)
	}
	own := filepath.Join(there, "Tool.exe")
	must(t, os.WriteFile(own, nil, 0o700))
	for _, name := range []string{"tool", "tool.exe", fsys.ParsePath(own), own} {
		if at, err := lookPath(name); err != nil || !strings.EqualFold(at, own) {
			t.Errorf("%q is %q, %v", name, at, err)
		}
	}
}

// TestShell lets the shell say where it is.
func TestShell(t *testing.T) {
	_, dir := place(t)
	dir += "/it's [a] $folder"
	must(t, os.Mkdir(fsys.Native("", dir), 0o700))
	// The folder for temporary files may have a short name, and PowerShell says the long one.
	long, err := filepath.EvalSymlinks(fsys.Native("", dir))
	must(t, err)
	shell, err := Shell(dir)
	must(t, err)
	if want, err := PowerShell(); err != nil || shell.cmd.Path != want {
		t.Errorf("the shell is %q, want %q, %v", shell.cmd.Path, want, err)
	}
	old, err := windowsPowerShell()
	must(t, err)
	for _, program := range []string{shell.cmd.Path, old} {
		var out bytes.Buffer
		one := NewTerminal(slices.Insert(shellCall(program, shell.cmd.Dir), 1, "-NoProfile"), shell.cmd.Dir)
		one.SetStdin(strings.NewReader("'<' + (Get-Location).Path + '>'\nexit\n"))
		one.SetStdout(&out)
		if err := one.Run(); err != nil || !strings.Contains(out.String(), "<"+long+">") {
			t.Errorf("%s says %q, %v", program, out.String(), err)
		}
	}
	if _, err := Shell("/"); !errors.Is(err, fsys.ErrOnlyDrives) {
		t.Errorf("a shell in the list of drives gives %v", err)
	}
}
