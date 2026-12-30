package textsearch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// tool is a way to search.
type tool struct {
	name string
	// args is the command without the files, nil where the package reads them itself.
	args []string
	// output takes what the command prints, and done what is left at its end.
	output func(context.Context, *Search, Tree) (out io.Writer, done func() error)
}

// choose asks the host what it has. That shows at once whether the tool takes the expression.
func choose(ctx context.Context, t Tree, q Query) (tool, error) {
	// The find and xargs of Windows are others or missing, and a program reads a line break in the text as a second text.
	if t.Files.Can(fsys.CanRun) && !t.Files.Can(fsys.WindowsNames) && !strings.ContainsAny(q.Text, "\n\x00") {
		var ways []tool
		if t.UseRg {
			ways = append(ways, tool{name: "rg", args: rgArgs(q), output: rgOutput})
		}
		if t.UseGrep {
			ways = append(ways, tool{name: "grep", args: grepArgs(q), output: grepOutput})
		}
		for _, w := range ways {
			err := w.try(ctx, t)
			if !errors.Is(err, fsys.ErrNotExist) && !errors.Is(err, fsys.ErrPermission) && !errors.Is(err, fsys.ErrUnsupported) {
				return w, err
			}
		}
	}
	return tool{}, newHits(q).bad()
}

func (h *hits) bad() error {
	if h.err != nil {
		return &SyntaxError{strings.TrimPrefix(h.err.Error(), "error parsing regexp: ")}
	}
	return nil
}

func rgArgs(q Query) []string {
	// Without mmap rg sees a zero byte wherever it is, and no encoding is guessed, as the package does neither.
	args := []string{"rg", "--no-config", "--json", "--no-mmap", "--encoding", "none", "--crlf"}
	if !q.Regexp {
		args = append(args, "--fixed-strings")
	}
	return common(args, q)
}

func grepArgs(q Query) []string {
	// The long form of --null means the same to every grep.
	// -I would also drop every file with bytes that are no UTF-8, so textFiles judges instead.
	args := []string{"grep", "-n", "-b", "-H", "--null", "-a", "-D", "skip", "--color=never"}
	if q.Regexp {
		args = append(args, "-E")
		q.Text = beforeCR(q.Text)
	} else {
		args = append(args, "-F")
	}
	return common(args, q)
}

func common(args []string, q Query) []string {
	if !q.Case {
		args = append(args, "-i")
	}
	if q.Word {
		args = append(args, "-w")
	}
	return append(args, "-e", q.Text, "--")
}

// beforeCR lets every "$" of an extended expression match before the carriage return of CRLF too.
func beforeCR(expr string) string {
	var out strings.Builder
	set := -1 // where the open bracket expression begins
	for i := 0; i < len(expr); i++ {
		switch c := expr[i]; {
		case set >= 0:
			if c == '[' && i+1 < len(expr) && strings.IndexByte(":.=", expr[i+1]) >= 0 {
				if end := strings.Index(expr[i+2:], string(expr[i+1])+"]"); end >= 0 {
					out.WriteString(expr[i : i+end+4])
					i += end + 3
					continue
				}
			}
			// A "]" right at the beginning stands for itself.
			if c == ']' && i > set+1 && !(i == set+2 && expr[set+1] == '^') {
				set = -1
			}
		case c == '[':
			set = i
		case c == '\\' && i+1 < len(expr):
			out.WriteByte(c)
			i++
		case c == '$':
			out.WriteString("(\r$|$)")
			continue
		}
		out.WriteByte(expr[i])
	}
	return out.String()
}

// locale makes grep read text as UTF-8, also where the host sets nothing for commands.
var locale = []string{"env", "LC_ALL=C.UTF-8"}

// try searches an empty file.
func (w tool) try(ctx context.Context, t Tree) error {
	var said limited
	args := append(append([]string{}, locale...), append(w.args, "/dev/null")...)
	code, err := t.Files.Run(ctx, fsys.Command{Dir: t.Root, Args: args, Stderr: &said})
	if err == nil && code > 1 {
		return &SyntaxError{strings.TrimSpace(strings.TrimPrefix(said.String(), w.name+": "))}
	}
	return err
}

// limited keeps the beginning of what is written.
type limited struct{ bytes.Buffer }

func (l *limited) Write(p []byte) (int, error) {
	l.Buffer.Write(p[:min(len(p), max(1000-l.Len(), 0))])
	return len(p), nil
}

// perCall is how many files one command gets. Each one answers for its files before the next one starts.
const perCall = 1000

// runTool lets the host search. The names go to xargs, since a command line holds only so many.
func (s *Search) runTool(ctx context.Context, t Tree, w tool, names []string) error {
	for len(names) > 0 {
		n := min(len(names), perCall)
		out, done := w.output(ctx, s, t)
		var complaints splitter
		failed := 0
		complaints.longest, complaints.take = maxLine, func(int64, int64, []byte) error { failed++; return nil }
		args := append(append([]string{}, locale...), append([]string{"xargs", "-0"}, w.args...)...)
		// The exit code only repeats that a file was not readable or had no match.
		_, err := t.Files.Run(ctx, fsys.Command{Dir: t.Root, Args: args, Stdin: &list{names: names[:n]}, Stdout: out, Stderr: &complaints})
		if err == nil {
			err = done()
		}
		s.update(func(st *Status) { st.Unreadable += failed })
		if err != nil {
			return err
		}
		names = names[n:]
	}
	return context.Cause(ctx)
}

// list writes names for xargs. None of them begins with a hyphen, which would be an option.
type list struct {
	names []string
	rest  []byte
}

func (l *list) Read(p []byte) (int, error) {
	for len(l.rest) < len(p) && len(l.names) > 0 {
		l.rest = append(append(append(l.rest, "./"...), l.names[0]...), 0)
		l.names = l.names[1:]
	}
	if len(l.rest) == 0 {
		return 0, io.EOF
	}
	n := copy(p, l.rest)
	l.rest = l.rest[n:]
	return n, nil
}

func (s *Search) long(n int) { s.update(func(st *Status) { st.LongLines += n }) }

// large says whether a file in which a tool found something is too large, and counts it.
func (s *Search) large(ctx context.Context, t Tree, name string) bool {
	if s.maxSize < 0 {
		return false
	}
	info, err := t.Files.Stat(ctx, path.Join(t.Root, name))
	if err != nil || info.Size <= s.maxSize {
		return false
	}
	s.update(func(st *Status) { st.Large++ })
	return true
}

// maxName bounds what may be the beginning of a name.
const maxName = 64 << 10

// flushAt is how many matches of grep wait at most for the check of their files.
const flushAt = 1000

// grepOutput reads the name, a zero byte, the number, the place and the line. The matches wait until their files are
// known to be small enough and text.
func grepOutput(ctx context.Context, s *Search, t Tree) (io.Writer, func() error) {
	l := &splitter{longest: maxName + s.maxLine}
	var begun []byte
	var found []Match
	last, ofLast := "", 0
	flush := func() error {
		var names []string
		keep := map[string]bool{}
		for _, m := range found {
			if _, seen := keep[m.Path]; !seen {
				if keep[m.Path] = !s.large(ctx, t, m.Path); keep[m.Path] {
					names = append(names, m.Path)
				}
			}
		}
		text, err := textFiles(ctx, t, names)
		if err != nil {
			return err
		}
		var out []Match
		for _, m := range found {
			if text[m.Path] {
				out = append(out, m)
			}
		}
		found = nil
		return s.add(out...)
	}
	l.take = func(_, _ int64, line []byte) error {
		name, rest, ok := bytes.Cut(line, []byte{0})
		if !ok {
			// A name may hold line breaks.
			if begun = append(append(begun, name...), '\n'); len(begun) > maxName {
				begun = nil
			}
			return nil
		}
		name, begun = append(begun, name...), nil
		number, rest, _ := bytes.Cut(rest, []byte{':'})
		place, text, ok := bytes.Cut(rest, []byte{':'})
		n, err1 := strconv.ParseInt(string(number), 10, 64)
		off, err2 := strconv.ParseInt(string(place), 10, 64)
		if !ok || errors.Join(err1, err2) != nil {
			return nil
		}
		file := strings.TrimPrefix(string(name), "./")
		if file != last {
			if len(found) >= flushAt {
				if err := flush(); err != nil {
					return err
				}
			}
			last, ofLast = file, 0
		}
		text = bytes.TrimSuffix(text, []byte{'\r'})
		if len(text) > s.maxLine {
			s.long(1)
		} else if ofLast <= s.maxMatches {
			ofLast++
			found = append(found, s.hits.match(file, n, off, text))
		}
		return nil
	}
	return l, func() error {
		s.long(l.long)
		if err := l.end(); err != nil {
			return err
		}
		return flush()
	}
}

// textFiles says which of the files have no zero byte. In the locale C no other byte makes grep take a file for
// binary, and then it counts no line.
func textFiles(ctx context.Context, t Tree, names []string) (map[string]bool, error) {
	text := map[string]bool{}
	if len(names) == 0 {
		return text, nil
	}
	var out bytes.Buffer
	_, err := t.Files.Run(ctx, fsys.Command{Dir: t.Root, Stdin: &list{names: names}, Stdout: &out,
		Args: []string{"env", "LC_ALL=C", "xargs", "-0", "grep", "-I", "-c", "-H", "--null", "-D", "skip", "-e", "", "--"}})
	if err != nil {
		return nil, err
	}
	rest := out.Bytes()
	for _, name := range names {
		after, ok := bytes.CutPrefix(rest, []byte("./"+name))
		// The grep of BSD puts a colon before a count, also with --null.
		if !ok || len(after) == 0 || after[0] != 0 && after[0] != ':' {
			continue
		}
		var count []byte
		count, rest, _ = bytes.Cut(after[1:], []byte{'\n'})
		text[name] = string(count) != "0"
	}
	return text, nil
}

// text is a string in the output of rg, or its bytes where it is no UTF-8.
type text struct {
	Text  string
	Bytes []byte
}

func (t text) get() []byte {
	if t.Bytes != nil {
		return t.Bytes
	}
	return []byte(t.Text)
}

// event is one line of the output of rg.
type event struct {
	Type string
	Data struct {
		Path   text
		Lines  text
		Number int64  `json:"line_number"`
		Offset int64  `json:"absolute_offset"`
		Binary *int64 `json:"binary_offset"`
	}
}

// rgOutput takes the matches of a file once rg knows that it is text.
func rgOutput(ctx context.Context, s *Search, t Tree) (io.Writer, func() error) {
	var found []Match
	long := 0
	// The line stands in JSON, where a character can take six bytes, and each hit in it some forty more.
	l := &splitter{longest: 64*s.maxLine + 6*maxName}
	l.take = func(_, _ int64, line []byte) error {
		var e event
		if json.Unmarshal(line, &e) != nil {
			return nil
		}
		name := strings.TrimPrefix(string(e.Data.Path.get()), "./")
		switch e.Type {
		case "begin":
			found, long = nil, 0
		case "match":
			text := bytes.TrimSuffix(bytes.TrimSuffix(e.Data.Lines.get(), []byte{'\n'}), []byte{'\r'})
			switch {
			case len(text) > s.maxLine:
				long++
			case len(found) <= s.maxMatches:
				found = append(found, s.hits.match(name, e.Data.Number, e.Data.Offset, text))
			}
		case "end":
			if !s.large(ctx, t, name) && e.Data.Binary == nil {
				s.long(long)
				return s.add(found...)
			}
		}
		return nil
	}
	return l, func() error {
		s.long(l.long)
		return l.end()
	}
}
