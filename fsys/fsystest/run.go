package fsystest

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing/iotest"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/internal/testwait"
)

// run returns exit code, output and error output of a command.
func (k *kit) run(cmd fsys.Command) (int, string, string) {
	k.Helper()
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	code, err := k.FS.Run(k.ctx, cmd)
	k.ok(err)
	return code, out.String(), errOut.String()
}

// canRun checks the refusal where the way runs no commands.
func (k *kit) canRun() bool {
	k.Helper()
	if k.FS.Can(fsys.CanRun) {
		// These checks need the programs of Unix. The package of the way has its own for Windows.
		return !k.FS.Can(fsys.WindowsNames)
	}
	_, err := k.FS.Run(k.ctx, fsys.Command{Args: []string{"true"}})
	k.is(err, fsys.ErrUnsupported)
	return false
}

func checkRun(k *kit) {
	if !k.canRun() {
		return
	}
	args := []string{"a b", "$HOME", "`x`", "'\"\\", "*", "", "line\nbreak", "bad\xff", "-n"}
	code, out, _ := k.run(fsys.Command{Args: append([]string{"printf", `%s|`}, args...)})
	if want := strings.Join(args, "|") + "|"; code != 0 || out != want {
		k.Errorf("arguments arrive as %q with code %d, want %q", out, code, want)
	}
	code, out, errOut := k.run(fsys.Command{Args: []string{"sh", "-c", "echo out; echo err >&2; exit 3"}})
	if code != 3 || out != "out\n" || errOut != "err\n" {
		k.Errorf("code %d, output %q, error output %q", code, out, errOut)
	}
	if code, _, _ := k.run(fsys.Command{Args: []string{"sh", "-c", "kill -KILL $$"}}); code != 128+9 {
		k.Errorf("code %d after a signal, want %d", code, 128+9)
	}

	k.ok(k.FS.Mkdir(k.ctx, k.path("a dir"), 0o755))
	k.write("a dir/inside", "")
	if _, out, _ := k.run(fsys.Command{Args: []string{"ls"}, Dir: k.path("a dir")}); out != "inside\n" {
		k.Errorf("ls in the directory prints %q", out)
	}
	home, err := k.FS.Home(k.ctx)
	k.ok(err)
	_, there, _ := k.run(fsys.Command{Args: []string{"pwd", "-P"}, Dir: home})
	if _, out, _ := k.run(fsys.Command{Args: []string{"pwd", "-P"}}); out != there {
		k.Errorf("without a directory the command runs in %q, want %q", out, there)
	}

	if _, out, _ := k.run(fsys.Command{Args: []string{"cat"}, Stdin: strings.NewReader(big)}); out != big {
		k.Errorf("%d bytes come back from %d", len(out), len(big))
	}
	if _, out, _ := k.run(fsys.Command{Args: []string{"cat"}}); out != "" {
		k.Errorf("without input cat prints %q", out)
	}
	// Neither an input nobody reads nor one that never ends holds up the end.
	k.run(fsys.Command{Args: []string{"true"}, Stdin: strings.NewReader(big)})
	endless, w := io.Pipe()
	defer w.Close()
	k.run(fsys.Command{Args: []string{"true"}, Stdin: endless})
}

func checkRunFailing(k *kit) {
	if !k.canRun() {
		return
	}
	// Where every file may run, the zero byte still keeps a shell from taking it for a script.
	program := k.write("program", "\x00")
	for _, c := range []struct {
		cmd  fsys.Command
		want error
	}{
		{fsys.Command{}, fsys.ErrInvalid},
		{fsys.Command{Args: []string{"true"}, Dir: "relative"}, fsys.ErrInvalid},
		{fsys.Command{Args: []string{"no-such-program-here"}}, fsys.ErrNotExist},
		{fsys.Command{Args: []string{k.path("none")}}, fsys.ErrNotExist},
		{fsys.Command{Args: []string{"true"}, Dir: k.path("none")}, fsys.ErrNotExist},
		{fsys.Command{Args: []string{program}}, fsys.ErrPermission},
		{fsys.Command{Args: []string{"sh", "-c", "exit 127"}}, fsys.ErrNotExist},
	} {
		_, err := k.FS.Run(k.ctx, c.cmd)
		k.is(err, c.want)
	}
	broken := errors.New("broken stream")
	in := io.MultiReader(strings.NewReader("half"), iotest.ErrReader(broken))
	if _, err := k.FS.Run(k.ctx, fsys.Command{Args: []string{"sleep", "600"}, Stdin: in}); err != broken {
		k.Errorf("error %v, want the one of the input", err)
	}
	out := writeFunc(func([]byte) (int, error) { return 0, broken })
	if _, err := k.FS.Run(k.ctx, fsys.Command{Args: []string{"sh", "-c", "echo x; sleep 600"}, Stdout: out}); err != broken {
		k.Errorf("error %v, want the one of the output", err)
	}
}

type writeFunc func(p []byte) (int, error)

func (f writeFunc) Write(p []byte) (int, error) { return f(p) }

// checkRunCancelled ends a command as soon as it runs, with the child it started.
func checkRunCancelled(k *kit) {
	if !k.canRun() {
		return
	}
	for _, script := range []string{
		"echo up; sleep 600 & wait",
		"trap '' TERM; echo up; sleep 600; echo late",
	} {
		ctx, cancel := context.WithCancel(k.ctx)
		var out bytes.Buffer
		start := time.Now()
		_, err := k.FS.Run(ctx, fsys.Command{Args: []string{"sh", "-c", script}, Stdout: writeFunc(func(p []byte) (int, error) {
			cancel()
			return out.Write(p)
		})})
		cancel()
		k.is(err, context.Canceled)
		if out.String() != "up\n" {
			k.Errorf("output %q", out.String())
		}
		if took := time.Since(start); took > testwait.Scaled(time.Minute) {
			k.Errorf("the command ended after %v", took)
		}
	}
}
