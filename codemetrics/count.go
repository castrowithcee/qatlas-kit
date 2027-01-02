package codemetrics

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	// ErrBinary is returned for a binary file, which has no numbers.
	ErrBinary = errors.New("binary file")
	// ErrGenerated is returned for a generated file, which is not measured.
	ErrGenerated = errors.New("generated file")
)

const (
	// binarySniff is the window Git searches for a NUL byte.
	binarySniff   = 8000
	maxLineBytes  = 1 << 16
	maxFileBlocks = 10
	previewRunes  = 100
	charsPerToken = 4
)

// Block is a run of consecutive lines that hold only comment.
type Block struct {
	// Path is the file of the block, as given to Measure.
	Path string
	// Start and End are the first and last line, counted from 1.
	Start, End int
	// Preview is the first line of the block, shortened. It is file content and not trustworthy.
	Preview string
}

// Lines is the length of the block.
func (b Block) Lines() int { return b.End - b.Start + 1 }

// File holds the numbers of one file.
type File struct {
	// Path is the path given to Measure.
	Path string
	// Language is one of Languages, or Other for an unknown file.
	Language string
	// Lines is the total; Code, Comment and Blank add up to it for a language with comment detection. Files
	// without it (text, JSON, other) count only Blank besides Lines.
	Lines, Code, Comment, Blank int
	// Chars are the Unicode characters, with one for each line end.
	Chars int
	// Blocks are the longest comment blocks, longest first.
	Blocks []Block
	// Test is true for a file that holds tests, by the naming patterns of its language.
	Test bool
	// Funcs are the functions of the file in source order, for the languages that have them. Empty for a file
	// that could not be parsed.
	Funcs []Func
	// FuncErr is why a file of such a language has no functions, as a short text that may quote the file; empty
	// otherwise. The other numbers stay valid.
	FuncErr string
}

// EstimatedTokens is a rough estimate of the tokens it takes to read the file, from its characters alone.
func (f File) EstimatedTokens() int { return (f.Chars + charsPerToken - 1) / charsPerToken }

// Ratio is the share of comment lines in the lines that are not blank; false where no line has detection.
func (f File) Ratio() (float64, bool) {
	if f.Code+f.Comment == 0 {
		return 0, false
	}
	return float64(f.Comment) / float64(f.Code+f.Comment), true
}

// Measure measures the content of one file. path uses "/"; only its names matter, nothing is opened. A final
// line without a line end counts. The error is ErrBinary or ErrGenerated.
func Measure(path string, data []byte) (File, error) {
	return measure(path, bytes.NewReader(data))
}

// measure reads r line by line and keeps at most maxFuncSource of it for the functions, so its memory stays
// bounded.
func measure(rel string, r io.Reader) (File, error) {
	if generatedName(rel) {
		return File{}, ErrGenerated
	}
	syn := syntaxFor(rel)
	var find funcFinder
	if syn != nil {
		find = funcFinders[syn.name]
	}
	chars, src := &charCounter{}, &srcBuffer{}
	var seen io.Writer = chars
	if find != nil {
		seen = io.MultiWriter(chars, src)
	}
	br := bufio.NewReaderSize(io.TeeReader(r, seen), 32<<10)
	head, _ := br.Peek(binarySniff)
	if bytes.IndexByte(head, 0) >= 0 {
		return File{}, ErrBinary
	}
	f := File{Path: rel, Language: Other}
	var sc *scanner
	if syn != nil {
		f.Language, f.Test = syn.name, syn.tests.match(rel)
		if !syn.plain {
			sc = &scanner{syn: syn}
		}
	}
	marked := syn == nil || (!syn.plain && !syn.documentation)
	run := Block{Path: rel}
	endRun := func() {
		if run.Start != 0 {
			f.addBlock(run)
			run.Start, run.Preview = 0, ""
		}
	}
	for {
		text, ok, err := readLine(br)
		if err != nil {
			return File{}, err
		}
		if !ok {
			endRun()
			f.Chars = chars.total()
			if find != nil {
				if err := findFuncs(&f, syn, find, src.b); err != nil {
					return File{}, err
				}
			}
			return f, nil
		}
		f.Lines++
		if marked && f.Lines <= generatedLines && generatedMark.MatchString(text) {
			return File{}, ErrGenerated
		}
		var code, comment bool
		if sc != nil {
			code, comment = sc.line(text)
		}
		if strings.TrimSpace(text) == "" {
			f.Blank++
		}
		if code {
			f.Code++
		}
		if !comment || code {
			endRun()
			continue
		}
		f.Comment++
		if run.Start == 0 {
			run.Start = f.Lines
		}
		if run.Preview == "" {
			run.Preview = preview(text)
		}
		run.End = f.Lines
	}
}

// charCounter counts the characters of a stream, in which a character may be split between two writes.
type charCounter struct {
	n    int
	rest []byte
	cr   bool
}

func (c *charCounter) Write(p []byte) (int, error) {
	b := append(c.rest, p...)
	for len(b) > 0 && utf8.FullRune(b) {
		r, size := utf8.DecodeRune(b)
		b = b[size:]
		if r != '\n' || !c.cr {
			c.n++
		}
		c.cr = r == '\r'
	}
	c.rest = append(c.rest[:0], b...)
	return len(p), nil
}

// total counts each byte of a character cut off at the end, as utf8.RuneCount does.
func (c *charCounter) total() int { return c.n + len(c.rest) }

// readLine returns the next line without its line end and with at most maxLineBytes of text. ok is false at
// the end of the input; a final line without a line end still counts.
func readLine(br *bufio.Reader) (text string, ok bool, err error) {
	var buf []byte
	seen := false
	for {
		chunk, err := br.ReadSlice('\n')
		seen = seen || len(chunk) > 0
		if room := maxLineBytes - len(buf); room > 0 {
			buf = append(buf, chunk[:min(room, len(chunk))]...)
		}
		switch err {
		case nil:
			return trimEnd(buf), true, nil
		case bufio.ErrBufferFull:
		case io.EOF:
			return trimEnd(buf), seen, nil
		default:
			return "", false, err
		}
	}
}

func trimEnd(b []byte) string {
	b = bytes.TrimSuffix(b, []byte("\n"))
	return string(bytes.TrimSuffix(b, []byte("\r")))
}

// preview makes the text of a comment line short and valid UTF-8 without the comment marks in front of it, so
// a line of marks only gives nothing. Control characters stay, for the user interface to handle.
func preview(line string) string {
	line = strings.ToValidUTF8(strings.TrimLeft(strings.TrimSpace(line), "/*#\"' \t"), "\uFFFD")
	if utf8.RuneCountInString(line) <= previewRunes {
		return line
	}
	return string([]rune(line)[:previewRunes]) + "…"
}

// addBlock keeps the longest blocks, longest first, earlier first among equals.
func (f *File) addBlock(b Block) {
	f.Blocks = append(f.Blocks, b)
	slices.SortStableFunc(f.Blocks, func(a, b Block) int { return b.Lines() - a.Lines() })
	if len(f.Blocks) > maxFileBlocks {
		f.Blocks = f.Blocks[:maxFileBlocks]
	}
}
