package snippets

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// maxFirstLine is the longest line with #! that is read, in bytes. Linux and macOS read no more.
const maxFirstLine = 511

// ErrNoInterpreter means that nothing says for sure which program runs a script on a system, so there is no call.
var ErrNoInterpreter = errors.New("no interpreter for the script")

// interpreters are the programs for the endings that name one.
var interpreters = map[string]string{".sh": "sh", ".bash": "bash", ".ps1": "pwsh"}

// Target is where a script runs.
type Target struct {
	// Path is the file of the script there. It is taken as it is, so ~ is no home folder. Empty means the file in the
	// source, which only this computer has.
	Path string
	// OS is the system there: OSLinux, OSMacOS or OSWindows. Empty means the system of this computer.
	OS string
}

// Call is a program with its arguments, to be started without a shell.
type Call struct {
	Program string
	Args    []string
	// Env are entries to add to the environment of the program.
	Env []string
}

// SystemHere returns the system of this computer, OSLinux, OSMacOS or OSWindows.
func SystemHere() string {
	switch runtime.GOOS {
	case "windows":
		return OSWindows
	case "darwin":
		return OSMacOS
	}
	return OSLinux
}

// Interpreter returns the program that runs the script on system, OSLinux, OSMacOS or OSWindows, with the arguments that
// come before the path of the script. An empty system is the one of this computer. Where there is none, or the metadata
// cannot be read, the error is the reason, and the script gives no call there.
func (sc StoredScript) Interpreter(system string) ([]string, error) {
	program, _, err := sc.interpreter(system, sc.Path)
	return program, err
}

// interpreter is Interpreter for a script that lies at file. ps reports whether it is PowerShell.
func (sc StoredScript) interpreter(system, file string) (program []string, ps bool, err error) {
	switch system {
	case "":
		system = SystemHere()
	case OSLinux, OSMacOS, OSWindows:
	default:
		return nil, false, fmt.Errorf("unknown system %q", system)
	}
	refuse := func(why string) ([]string, bool, error) {
		return nil, false, fmt.Errorf("%w: %s", ErrNoInterpreter, why)
	}
	switch name := interpreters[strings.ToLower(path.Ext(sc.Path))]; {
	case sc.Err != nil:
		return nil, false, sc.Err
	case sc.first != "" && system != OSWindows:
		if program = fromFirstLine(sc.first, system); program == nil {
			return refuse("its first line names no program with an absolute path or cannot be read")
		}
	case name == "":
		return refuse("neither its first line nor its ending names one that this system knows")
	default:
		program = []string{name}
	}
	if program, ps = powerShellOf(program); !ps {
		return program, false, nil
	}
	if strings.ToLower(path.Ext(file)) != ".ps1" {
		return refuse("PowerShell only runs a file that ends with .ps1")
	}
	if system == OSWindows {
		if strings.ContainsAny(file, "[]*?`") {
			return refuse("Windows PowerShell takes [ ] * ? and ` in the path of a script for a pattern")
		}
		program = []string{"powershell.exe"}
	}
	return program, true, nil
}

// fromFirstLine splits a line with #! the way system does: Linux takes everything after the program as one argument,
// macOS splits it at blanks. It returns nil for a line that is not safe to use.
func fromFirstLine(line, system string) []string {
	program, rest := strings.Trim(strings.TrimPrefix(line, "#!"), " \t"), ""
	if i := strings.IndexAny(program, " \t"); i >= 0 {
		program, rest = program[:i], strings.Trim(program[i:], " \t")
	}
	out := []string{program}
	if system == OSMacOS {
		out = append(out, strings.FieldsFunc(rest, func(r rune) bool { return r == ' ' || r == '\t' })...)
	} else if rest != "" {
		out = append(out, rest)
	}
	if len(line) > maxFirstLine || !strings.HasPrefix(program, "/") || hasControl(strings.Join(out, "")) {
		return nil
	}
	return out
}

// powerShellOf reports whether program is PowerShell, itself or through env, and returns it then without the arguments
// of the first line: the call gives its own.
func powerShellOf(program []string) ([]string, bool) {
	named := func(s string) bool { s = path.Base(s); return s == "pwsh" || s == "pwsh-preview" || s == "powershell" }
	if named(program[0]) {
		return program[:1], true
	}
	if path.Base(program[0]) == "env" {
		for _, word := range strings.Fields(strings.Join(program[1:], " ")) {
			if named(word) {
				return []string{program[0], word}, true
			}
			if !strings.HasPrefix(word, "-") && !strings.Contains(word, "=") {
				break
			}
		}
	}
	return program, false
}

// argument is one argument in ScriptInfo.Args.
type argument struct {
	parts []part
	// list is {}, which stands for one argument for each entry.
	list bool
	// param is a word such as -Name, which a PowerShell script takes for the name of a parameter.
	param bool
}

var paramName = regexp.MustCompile(`^-[A-Za-z_][A-Za-z0-9_]*$`)

// splitArgs splits args at spaces. Single or double quotes keep what stands between them together and are dropped. In
// them the other quotes, and everywhere a backslash, are text. {{name}} may stand anywhere and never makes a second
// argument.
func splitArgs(args string) ([]argument, error) {
	var out []argument
	for i := 0; i < len(args); {
		if args[i] == ' ' {
			i++
			continue
		}
		var a argument
		var plain strings.Builder
		from, quote := i, byte(0)
		for i < len(args) && (quote != 0 || args[i] != ' ') {
			c, rest := args[i], args[i:]
			name, size := named(rest)
			switch {
			case size > 0:
				a.parts = append(a.parts, part{kind: 't', text: plain.String()}, part{kind: 'n', text: name})
				plain.Reset()
				i += size
				continue
			case strings.HasPrefix(rest, scriptMark):
				return nil, errors.New("it cannot refer to another script")
			case quote == 0 && strings.HasPrefix(rest, ListMark):
				if i > from || len(rest) > len(ListMark) && rest[len(ListMark)] != ' ' {
					return nil, errors.New("{} must be an argument of its own, or stand in quotes to be text")
				}
				a.list = true
				i++
			case c == quote:
				quote = 0
			case quote == 0 && (c == '\'' || c == '"'):
				quote = c
			default:
				plain.WriteByte(c)
			}
			i++
		}
		if quote != 0 {
			return nil, errors.New("a quote is not closed")
		}
		a.parts = append(a.parts, part{kind: 't', text: plain.String()})
		a.param = paramName.MatchString(args[from:i])
		out = append(out, a)
	}
	return out, nil
}

// Needs names what the script needs: the values Args asks for and whether it holds {}.
func (i ScriptInfo) Needs() (Needs, error) {
	args, err := splitArgs(i.Args)
	if err != nil {
		return Needs{}, fmt.Errorf("args: %w", err)
	}
	return needs(partsIn(args)), nil
}

func partsIn(args []argument) (all []part) {
	for _, a := range args {
		if a.list {
			all = append(all, part{kind: 'l'})
		}
		all = append(all, a.parts...)
	}
	return all
}

// scriptCall is the call of a script, before it takes the form of a list or of a line.
type scriptCall struct {
	program []string
	ps      bool
	file    string
	args    []string
	// param says for each of args whether it names a parameter.
	param []bool
}

func (sc StoredScript) call(at Target, v Values) (out scriptCall, err error) {
	out.file = at.Path
	if out.file == "" {
		if at.OS != "" && at.OS != SystemHere() {
			return out, errors.New("the path of the script on the other computer is required")
		}
		out.file = sc.File
	}
	if strings.IndexByte(out.file, 0) >= 0 {
		return out, fmt.Errorf("%w: the path of the script", ErrNUL)
	}
	if out.program, out.ps, err = sc.interpreter(at.OS, out.file); err != nil {
		return out, err
	}
	out.file = asArgument(out.file)
	args, err := splitArgs(sc.Args)
	if err != nil {
		return out, fmt.Errorf("args: %w", err)
	}
	items, _ := asked(partsIn(args))
	values, err := v.of(items)
	if err != nil {
		return out, err
	}
	for _, a := range args {
		if a.list {
			out.args = append(out.args, v.List...)
			out.param = append(out.param, make([]bool, len(v.List))...)
			continue
		}
		text := ""
		for _, p := range a.parts {
			if p.kind == 'n' {
				text += values[indexOf(items, p)]
			} else {
				text += p.text
			}
		}
		out.args, out.param = append(out.args, text), append(out.param, a.param)
	}
	return out, nil
}

// Call returns the call of the script as a program and its arguments, which no shell reads. Each argument of Args
// stays one argument, whatever its values hold. A PowerShell script is started the way PowerShell starts a command, so
// neither the path nor a value stands in the arguments, and Env carries them.
func (sc StoredScript) Call(at Target, v Values) (Call, error) {
	c, err := sc.call(at, v)
	if err != nil {
		return Call{}, err
	}
	if !c.ps {
		return Call{Program: c.program[0], Args: append(append(c.program[1:len(c.program):len(c.program)], c.file), c.args...)}, nil
	}
	command, values := c.inPowerShell()
	// Without this PowerShell ends with 1 for every exit code of the script but 0.
	args, env, err := PowerShell(command+"; if (!$?) { exit $LASTEXITCODE }", values)
	if err != nil {
		return Call{}, err
	}
	return Call{Program: c.program[0], Args: append(c.program[1:len(c.program):len(c.program)], args...), Env: env}, nil
}

// inPowerShell returns the command that runs a PowerShell script inside of PowerShell.
func (c scriptCall) inPowerShell() (command string, v Values) {
	b := newCommand("&")
	b.add(c.file)
	for i, arg := range c.args {
		if c.param[i] {
			b.text += " " + arg
		} else {
			b.add(arg)
		}
	}
	return b.text, b.values
}

// Line returns the call of the script as a line for a terminal in which shell runs, ShellSh or ShellPowerShell, with
// the path and each argument quoted. PowerShell runs a PowerShell script itself, whatever its first line says.
func (sc StoredScript) Line(shell string, at Target, v Values) (string, error) {
	ps, err := isPS(shell)
	if err != nil {
		return "", err
	}
	c, err := sc.call(at, v)
	if err != nil {
		return "", err
	}
	if ps && c.ps {
		command, values := c.inPowerShell()
		line, _, err := LineFor(shell, command, values)
		return line, err
	}
	b := newCommand("")
	if ps {
		b = newCommand("&")
	}
	for _, word := range c.program {
		if plainWord.MatchString(word) {
			b.text += " " + word
		} else {
			b.add(word)
		}
	}
	if c.ps {
		command, values := c.inPowerShell()
		inner, _, err := LineFor(ShellPowerShell, command, values)
		if err != nil {
			return "", err
		}
		b.text += " -NoLogo -NoProfile -Command"
		b.add(inner)
	} else {
		for _, arg := range append([]string{c.file}, c.args...) {
			b.add(arg)
		}
	}
	line, _, err := LineFor(shell, strings.TrimPrefix(b.text, " "), b.values)
	return line, err
}

// plainWord is a word that neither shell reads as more than text.
var plainWord = regexp.MustCompile(`^[A-Za-z/][A-Za-z0-9_./-]*$`)

// commandBuilder makes a command whose words are placeholders.
type commandBuilder struct {
	text   string
	values Values
}

func newCommand(text string) *commandBuilder {
	return &commandBuilder{text: text, values: Values{Named: map[string]string{}}}
}

func (b *commandBuilder) add(word string) {
	name := "w" + strconv.Itoa(len(b.values.Named))
	b.values.Named[name] = word
	b.text += " {{" + name + "}}"
}
