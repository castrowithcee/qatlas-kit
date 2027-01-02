package codemetrics

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const (
	// maxFuncSource bounds the memory of the function finders.
	maxFuncSource = 8 << 20
	// maxNameBytes keeps a name that every method of a type repeats from growing with the product of both.
	maxNameBytes = 256
)

// Func is one function or method of a source file.
type Func struct {
	// Path is the file of the function, as given to Measure.
	Path string
	// Name is the function, "Type.Method" for a method where the language has types. It is file content and
	// not trustworthy. Of a name above 256 bytes only the end is kept, behind "…". Names need not be unique.
	Name string
	// Start and End are the first and last line, counted from 1; Start is the declaration, not its comment.
	Start, End int
	// Complexity counts like gocyclo: 1 plus the branches of the function.
	Complexity int
}

// Lines is the length of the function.
func (f Func) Lines() int { return f.End - f.Start + 1 }

// funcFinder finds the functions of a file in source order. An error means the file could not be parsed,
// except ErrGenerated.
type funcFinder func(syn *syntax, path string, src []byte) ([]Func, error)

// funcFinders holds the finder of every language that has functions, by its name in Languages.
var funcFinders = func() map[string]funcFinder {
	m := map[string]funcFinder{"go": goFuncs, "python": pythonFuncs, "ruby": rubyFuncs}
	for name, l := range braceLangs {
		m[name] = l.finder
	}
	return m
}()

// findFuncs fills in the functions of f, or why it has none. The only error is ErrGenerated.
func findFuncs(f *File, syn *syntax, find funcFinder, src []byte) error {
	var funcs []Func
	var err error
	if len(src) > maxFuncSource {
		err = errors.New("the file is too large to parse")
	} else {
		funcs, err = find(syn, f.Path, src)
	}
	switch {
	case errors.Is(err, ErrGenerated):
		return err
	case err != nil:
		line, _, _ := strings.Cut(err.Error(), "\n")
		f.FuncErr = qualify("", line)
	default:
		f.Funcs = funcs
	}
	return nil
}

// qualify puts name behind prefix, valid UTF-8 and bounded to maxNameBytes. The result shares no memory with
// a longer string.
func qualify(prefix, name string) string {
	if name == "" {
		return prefix
	}
	if prefix != "" {
		name = prefix + "." + name
	}
	name = strings.ToValidUTF8(name, "\uFFFD")
	if len(name) <= maxNameBytes {
		return strings.Clone(name)
	}
	i := len(name) - maxNameBytes
	for i < len(name) && !utf8.RuneStart(name[i]) {
		i++
	}
	return "…" + name[i:]
}

// srcBuffer keeps what is written to it, up to one byte more than maxFuncSource, which tells a larger file.
type srcBuffer struct{ b []byte }

func (s *srcBuffer) Write(p []byte) (int, error) {
	s.b = append(s.b, p[:min(len(p), maxFuncSource+1-len(s.b))]...)
	return len(p), nil
}
