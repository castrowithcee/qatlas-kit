package cli

import (
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"

	"github.com/castrowithcee/qatlas-kit/logline"
)

const logTabCells = 8

// LogLine is one line, or a text of several, for a LogWriter.
type LogLine struct {
	// Text may hold line breaks, which split it into several lines that share Time and Source.
	Text string
	// Time is the time of the line; the zero Time is none.
	Time time.Time
	// Source names where the line came from, such as a stream or a component; empty is none.
	Source string
}

// LogWriter writes log lines as a command prints them, coloured in a terminal. Package logline tells their
// parts apart, as for the log view of a terminal user interface.
type LogWriter struct {
	out   io.Writer
	color bool
}

// NewLogWriter returns a writer to out under the environment environ, in the form of os.Environ. It colours
// only where out is a terminal, TERM is not dumb and NO_COLOR is unset or empty.
func NewLogWriter(out io.Writer, environ []string) *LogWriter {
	f, ok := out.(*os.File)
	return &LogWriter{out: out, color: ok && colorAllowed(environ) && term.IsTerminal(int(f.Fd())) && enableColor(f)}
}

func colorAllowed(environ []string) bool {
	values := map[string]string{}
	for _, kv := range environ {
		name, value, _ := strings.Cut(kv, "=")
		values[name] = value // the last one counts, as in the process environment
	}
	return values["NO_COLOR"] == "" && values["TERM"] != "dumb"
}

// Write writes line as one line of output for each line of its text: the time, the source and the text,
// separated by a space. A line break in the text is "\n" or "\r\n", and one at the very end adds no empty
// line. Tabs become spaces up to the next tab stop and every other control character is shown escaped.
func (w *LogWriter) Write(line LogLine) error {
	text := strings.TrimSuffix(strings.ReplaceAll(line.Text, "\r\n", "\n"), "\n")
	var b strings.Builder
	for _, part := range strings.Split(text, "\n") {
		if !line.Time.IsZero() {
			w.paint(&b, logline.RoleDim, line.Time.Format("15:04:05"))
			b.WriteByte(' ')
		}
		if line.Source != "" {
			w.paint(&b, logline.RoleSource, escapeControl(line.Source))
			b.WriteByte(' ')
		}
		w.body(&b, escapeTabs(part))
		b.WriteByte('\n')
	}
	_, err := io.WriteString(w.out, b.String())
	return err
}

// body writes text, which is already escaped, with its sections in colour.
func (w *LogWriter) body(b *strings.Builder, text string) {
	at := 0
	if w.color {
		for _, s := range logline.Spans(text) {
			b.WriteString(text[at:s.Start])
			w.paint(b, s.Role, text[s.Start:s.End])
			at = s.End
		}
	}
	b.WriteString(text[at:])
}

func (w *LogWriter) paint(b *strings.Builder, role logline.Role, text string) {
	code := logColor(role)
	if !w.color || code == "" {
		b.WriteString(text)
		return
	}
	b.WriteString("\x1b[" + code + "m" + text + "\x1b[m")
}

// logColor is the colour of a role among the 16 of the terminal's own scheme, as the log view draws it in the
// theme of that scheme.
func logColor(role logline.Role) string {
	switch role {
	case logline.RoleDim:
		return "90"
	case logline.RoleInfo:
		return "34"
	case logline.RoleOK:
		return "1;32"
	case logline.RoleWarn:
		return "1;33"
	case logline.RoleFail:
		return "1;31"
	case logline.RoleSource:
		return "35"
	case logline.RoleString:
		return "32"
	case logline.RoleAddress, logline.RoleNumber:
		return "36"
	}
	return ""
}

// escapeTabs is escapeControl with tabs as spaces up to the next tab stop, as the log view shows them.
func escapeTabs(text string) string {
	var b strings.Builder
	column := 0
	for i, part := range strings.Split(text, "\t") {
		if i > 0 {
			gap := logTabCells - column%logTabCells
			b.WriteString(strings.Repeat(" ", gap))
			column += gap
		}
		part = escapeControl(part)
		b.WriteString(part)
		column += ansi.StringWidth(part)
	}
	return b.String()
}
