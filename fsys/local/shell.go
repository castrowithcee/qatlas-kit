package local

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// Terminal is a program that takes over the terminal of the application until it ends.
type Terminal struct{ cmd *exec.Cmd }

// NewTerminal is the program args[0] with the other args in dir, empty for the present folder.
func NewTerminal(args []string, dir string) *Terminal {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	return &Terminal{cmd}
}

// SetStdin, SetStdout and SetStderr name the terminal.
func (t *Terminal) SetStdin(r io.Reader)  { t.cmd.Stdin = r }
func (t *Terminal) SetStdout(w io.Writer) { t.cmd.Stdout = w }
func (t *Terminal) SetStderr(w io.Writer) { t.cmd.Stderr = w }

// Run returns an error only where the program did not start. Its exit code is a matter between it and the person.
func (t *Terminal) Run() error {
	err := t.cmd.Run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		return nil
	}
	return err
}

// Code runs the program and returns its exit code, 128 plus the signal where one ended it, as a shell does.
// Interrupt and quit from the terminal reach the program and do not end this process meanwhile. The error says that the
// program did not start.
func (t *Terminal) Code() (int, error) {
	// Caught and not ignored: an ignored signal would stay ignored in the program.
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, os.Interrupt, syscall.SIGQUIT)
	defer signal.Stop(caught)
	err := t.cmd.Run()
	exit := (*exec.ExitError)(nil)
	if !errors.As(err, &exit) {
		return 0, err
	}
	if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal()), nil
	}
	return exit.ExitCode(), nil
}
