package checksum

import (
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// ofNothing is the checksum of an empty file.
const ofNothing = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// locale makes every host write names as they are.
var locale = []string{"env", "LC_ALL=C"}

// programs compute the checksums of the files behind their arguments.
var programs = [][]string{{"sha256sum"}, {"shasum", "-a", "256"}}

// askHost lets a program of the host compute the checksums. It has the rights of the user, and what it does not answer
// stays open.
func (w *work) askHost(ctx context.Context, files []int) {
	if len(files) == 0 {
		return
	}
	program := w.choose(ctx)
	if program == nil {
		return
	}
	var names []string
	open := map[string][]int{}
	for _, i := range files {
		name := w.results[i].Path
		if !plain(name) {
			w.askOne(ctx, program, i)
			continue
		}
		if open[name] == nil {
			names = append(names, name)
		}
		open[name] = append(open[name], i)
	}
	if len(names) == 0 {
		return
	}
	w.progress.Work(names[0])
	out := &lines{take: func(line string) {
		sum, rest, _ := strings.Cut(line, " ")
		// Behind the space stands another one, or a star for binary mode.
		if len(rest) < 2 || !isSum(sum) {
			return
		}
		for _, i := range open[rest[1:]] {
			w.done(i, sum)
		}
		delete(open, rest[1:])
		w.progress.Work(rest[1:])
	}}
	args := append(append(append([]string{}, locale...), "xargs", "-0", "-n", strconv.Itoa(perCall)), program...)
	// A failed call only leaves its files open.
	_, _ = w.files.Run(ctx, fsys.Command{Args: args, Stdin: strings.NewReader(strings.Join(names, "\x00") + "\x00"), Stdout: out})
}

// choose returns the first program that knows the checksum of nothing, nil without one.
func (w *work) choose(ctx context.Context) []string {
	for _, program := range programs {
		if sum, ok := w.call(ctx, program, "/dev/null"); ok && sum == ofNothing {
			return program
		}
	}
	return nil
}

// plain reports whether every program writes name as it is, and in one line. Some put a backslash before some
// characters, others write a line break as it is.
func plain(name string) bool {
	return !strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f || r == '\\' })
}

// askOne asks for a file in a call of its own, so that its name in the answer does not matter.
func (w *work) askOne(ctx context.Context, program []string, i int) {
	w.progress.Work(w.results[i].Path)
	if sum, ok := w.call(ctx, program, w.results[i].Path); ok {
		w.done(i, sum)
	}
}

func (w *work) call(ctx context.Context, program []string, name string) (sum string, ok bool) {
	var out bounded
	args := append(append(append([]string{}, locale...), program...), name)
	code, err := w.files.Run(ctx, fsys.Command{Args: args, Stdout: &out})
	// A backslash at the start says that the name is written in another way.
	sum = strings.TrimPrefix(out.held.String(), `\`)
	sum = sum[:min(len(sum), len(ofNothing))]
	return sum, err == nil && code == 0 && isSum(sum)
}

func isSum(s string) bool {
	_, err := hex.DecodeString(s)
	return err == nil && len(s) == len(ofNothing) && s == strings.ToLower(s)
}

func (w *work) done(i int, sum string) {
	w.results[i].Sum = sum
	w.progress.Add(w.before[i].Size)
	w.progress.File()
}

// maxLine bounds what a host never ends. A line holds a checksum and a path.
const maxLine = 64 << 10

// bounded keeps an output of at most maxLine bytes.
type bounded struct{ held bytes.Buffer }

func (b *bounded) Write(p []byte) (int, error) {
	if b.held.Len()+len(p) > maxLine {
		return 0, io.ErrShortBuffer
	}
	return b.held.Write(p)
}

// lines hands over what is written to it line by line. What follows the last line break is lost.
type lines struct {
	take func(string)
	rest []byte
}

func (l *lines) Write(p []byte) (int, error) {
	l.rest = append(l.rest, p...)
	for {
		line, rest, ok := bytes.Cut(l.rest, []byte{'\n'})
		if !ok {
			if len(l.rest) > maxLine {
				return 0, io.ErrShortBuffer
			}
			return len(p), nil
		}
		l.take(string(line))
		l.rest = rest
	}
}
