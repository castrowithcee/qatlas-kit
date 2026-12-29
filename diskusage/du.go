package diskusage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// from is the folder du and find start in. No entry is called ".", so a name with a line break can never look like the
// beginning of another line: every line begins with a place below it.
const from = "./."

// locale makes every host write numbers and names as they are.
var locale = []string{"env", "LC_ALL=C"}

// du lets the host count. It has the rights of the user.
func (u *Usage) du(ctx context.Context, t Tree) error {
	zero, err := endsWithZero(ctx, t)
	if err != nil {
		return err
	}
	out := &records{end: begins, unit: 1024, take: u.record}
	args := append(append([]string{}, locale...), "du", "-a", "-x", "-k", from)
	if zero {
		// Exact bytes, and names that end with a zero byte, are only in the du of GNU.
		out.end, out.unit = zeroByte, 1
		args = append(append([]string{}, locale...), "du", "-a", "-x", "-B1", "-0", from)
	}
	var complaints lines
	// The exit code only repeats that something was not readable.
	if _, err := t.Files.Run(ctx, fsys.Command{Dir: t.Root, Args: args, Stdout: out, Stderr: &complaints}); err != nil {
		return err
	}
	out.flush()
	if !u.whole() {
		return &fsys.Error{Op: fsys.OpRun, Path: "du", Kind: fsys.ErrUnsupported}
	}
	return u.kinds(ctx, t, complaints.count, !zero && complaints.count > 0)
}

// whole reports whether du came to its end, where it names the root.
func (u *Usage) whole() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.root.waiting <= 0
}

func endsWithZero(ctx context.Context, t Tree) (bool, error) {
	var out bytes.Buffer
	code, err := t.Files.Run(ctx, fsys.Command{Dir: t.Root, Args: append(append([]string{}, locale...), "du", "-B1", "-0", "/dev/null"), Stdout: &out})
	return code == 0 && bytes.HasSuffix(out.Bytes(), []byte{0}), err
}

// record takes what du says of an entry. Everything in a folder comes before the folder itself.
func (u *Usage) record(name string, used int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if name == "." {
		u.root.add(used-u.root.used, 0)
		u.root.done()
		return
	}
	u.status.Entries++
	n := u.root
	dir, base := path.Split(name)
	for part := range strings.SplitSeq(strings.TrimSuffix(dir, "/"), "/") {
		if part == "" {
			break
		}
		k := n.kids[part]
		if k == nil {
			k = u.put(n, part, 0, true)
		}
		n = k
	}
	if k := n.kids[base]; k != nil {
		k.add(used-k.used, 0)
		k.done()
	} else {
		u.put(n, base, used, false)
	}
	u.prune()
}

// tellFolders says of each folder whether the user may read it. Only the shell can ask for many at once.
const tellFolders = `for d; do if [ -r "$d" ] && [ -x "$d" ]; then printf 'r%s\000' "$d"; else printf 'u%s\000' "$d"; fi; done`

// kinds asks which entries are folders, since du does not tell an empty one from a file, and which could not be read.
// complaints is how often du said so, and silent that it leaves out a folder it could not read.
func (u *Usage) kinds(ctx context.Context, t Tree, complaints int, silent bool) error {
	out := &records{end: zeroByte}
	told := 0
	out.line = func(line []byte) {
		if len(line) < 2 {
			return
		}
		if name, ok := clean(string(line[1:])); ok {
			told++
			u.folder(name, line[0] == 'r', silent)
		}
	}
	args := append(append([]string{}, locale...), "find", from, "-xdev", "-type", "d", "-exec", "sh", "-c", tellFolders, "sh", "{}", "+")
	_, err := t.Files.Run(ctx, fsys.Command{Dir: t.Root, Args: args, Stdout: out})
	if ctx.Err() != nil || errors.Is(err, fsys.ErrDisconnected) {
		return err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if told == 0 && complaints > 0 {
		u.root.add(0, complaints)
	}
	if u.root.unreadable {
		return &fsys.Error{Op: fsys.OpList, Path: t.Root, Kind: fsys.ErrPermission}
	}
	return nil
}

// folder notes that name is one. Without a node it lies on another file system, it was too small for one, or it could not
// be read and du is silent about it.
func (u *Usage) folder(name string, readable, silent bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if name == "." {
		if !readable {
			u.root.miss()
		}
		return
	}
	if n := u.find(name); n != nil {
		n.dir = true
		if !readable {
			n.miss()
		}
		return
	}
	if readable || u.limit == 0 && !silent {
		return
	}
	dir, base := path.Split(name)
	if in := u.find(strings.TrimSuffix(dir, "/")); in != nil && silent {
		n := u.put(in, base, 0, true)
		n.miss()
		n.done()
		return
	}
	for dir := path.Dir(name); ; dir = path.Dir(dir) {
		if dir == "." {
			dir = ""
		}
		if n := u.find(dir); n != nil {
			n.small.unread++
			n.add(0, 1)
			return
		}
	}
}

// clean is a name as du or find writes it, relative to the root and "." for the root itself.
func clean(name string) (string, bool) {
	name = path.Clean(name)
	return name, !path.IsAbs(name) && name != ".." && !strings.HasPrefix(name, "../")
}

// maxRecord bounds what a host never ends.
const maxRecord = 64 << 10

// records takes what du prints, entry by entry.
type records struct {
	// end finds the end of the first entry in p, -1 where more has to come, and how much is between it and the next one.
	end  func(p []byte) (at, skip int)
	unit int64
	take func(name string, used int64)
	// line, where not nil, comes in place of take.
	line func([]byte)
	rest []byte
}

func (r *records) Write(p []byte) (int, error) {
	r.rest = append(r.rest, p...)
	done := 0
	for {
		at, skip := r.end(r.rest[done:])
		if at < 0 {
			break
		}
		r.give(r.rest[done : done+at])
		done += at + skip
	}
	r.rest = append(r.rest[:0], r.rest[done:]...)
	if len(r.rest) > maxRecord+len(p) {
		return 0, io.ErrShortBuffer
	}
	return len(p), nil
}

// flush takes what stands behind the last end.
func (r *records) flush() {
	r.give(bytes.TrimSuffix(r.rest, []byte{'\n'}))
	r.rest = nil
}

func (r *records) give(entry []byte) {
	if r.line != nil {
		r.line(entry)
		return
	}
	number, name, ok := strings.Cut(string(entry), "\t")
	used, err := strconv.ParseInt(number, 10, 64)
	if !ok || err != nil || used < 0 || used > 1<<62/r.unit {
		return
	}
	if name, ok := clean(name); ok {
		r.take(name, used*r.unit)
	}
}

func zeroByte(p []byte) (at, skip int) { return bytes.IndexByte(p, 0), 1 }

// next is the beginning of another entry after a line break, see from.
var next = regexp.MustCompile(`\n[0-9]+\t\./\.[/\n]`)

func begins(p []byte) (at, skip int) {
	if found := next.FindIndex(p); found != nil {
		return found[0], 1
	}
	return -1, 0
}

// lines counts them.
type lines struct{ count int }

func (l *lines) Write(p []byte) (int, error) {
	l.count += bytes.Count(p, []byte{'\n'})
	return len(p), nil
}
