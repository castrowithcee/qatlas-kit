package cli

import (
	"bufio"
	"io"
	"os"
	"runtime"
	"strings"

	"golang.org/x/term"

	"github.com/castrowithcee/qatlas-kit/output"
)

// Confirmation describes what a request needs before it takes effect and which flags the caller gave.
type Confirmation struct {
	Agent           bool
	Yes             bool
	Confirm         bool
	RequiresConfirm bool
	// ConfirmAnswers makes Confirm answer Question too, for a command that offers no --yes.
	ConfirmAnswers bool
	// Question may hold foreign text: every control or unprintable character but a line break is shown escaped.
	Question string
}

// ConfirmAction invokes action only after ConfirmRequest accepts the request.
func ConfirmAction(options Confirmation, action func() error) error {
	if err := ConfirmRequest(options); err != nil {
		return err
	}
	return action()
}

// ConfirmRequest never reads stdin. It opens a terminal only when a question is needed.
func ConfirmRequest(options Confirmation) error {
	return confirmWith(options, Interactive, openTerminal)
}

type terminalPair struct {
	in    io.Reader
	out   io.Writer
	close func()
}

// Interactive reports whether at least one standard stream is a terminal.
func Interactive() bool {
	for _, stream := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		if term.IsTerminal(int(stream.Fd())) {
			return true
		}
	}
	return false
}

func confirmWith(options Confirmation, interactive func() bool, open func() (terminalPair, error)) error {
	confirmed := options.Confirm || !options.RequiresConfirm
	answered := options.Question == "" || options.Yes || options.ConfirmAnswers && options.Confirm
	if confirmed && answered {
		return nil
	}
	flag, message := "--yes", "this request needs an explicit answer"
	if !confirmed || options.ConfirmAnswers {
		flag, message = "--confirm", "this request needs --confirm"
	}
	refused := &Failure{
		Code: output.CodeConfirmationRequired, Usage: true,
		Message:  message,
		NextStep: "Review the effects, then repeat this request with " + flag + ".",
	}
	if options.Question == "" || options.Agent || !interactive() {
		return refused
	}
	tty, err := open()
	if err != nil {
		refused.Message = "no terminal is available for confirmation"
		refused.Cause = err
		return refused
	}
	defer tty.close()
	if _, err := io.WriteString(tty.out, escapeLines(options.Question)+" [y/N] "); err != nil {
		return declined()
	}
	line, err := bufio.NewReader(io.LimitReader(tty.in, 64)).ReadString('\n')
	if err != nil {
		return declined()
	}
	answer := strings.ToLower(strings.TrimSpace(line))
	if answer != "y" && answer != "yes" {
		return declined()
	}
	return nil
}

func declined() error {
	return &Failure{
		Code: output.CodeConfirmationDeclined, Usage: true,
		Message:  "confirmation was declined",
		NextStep: "No change was made. Repeat the request if you want to continue.",
	}
}

func openTerminal() (terminalPair, error) {
	if runtime.GOOS == "windows" {
		in, err := os.Open("CONIN$")
		if err != nil {
			return terminalPair{}, err
		}
		out, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
		if err != nil {
			_ = in.Close()
			return terminalPair{}, err
		}
		return terminalPair{in: in, out: out, close: func() { _ = in.Close(); _ = out.Close() }}, nil
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return terminalPair{}, err
	}
	return terminalPair{in: tty, out: tty, close: func() { _ = tty.Close() }}, nil
}
