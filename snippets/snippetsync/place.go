package snippetsync

import (
	"bufio"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fileretry"
	"github.com/castrowithcee/qatlas-kit/snippets"
)

const (
	// journal names the commits a change of the folder leads from and to, while it is under way.
	journal = snippets.WorkFolder + "/moving"
	// stage holds the new contents before they get their places.
	stage = snippets.WorkFolder + "/next"

	attributesFile = ".gitattributes"
)

// errAgain means that the folder or the remote changed in the meantime, so the transfer has to look again.
var errAgain = errors.New("the source changes all the time")

// move is what happens to one file of the folder. old is what is there, nil for nothing, and new what is to be there.
type move struct {
	path     string
	old, new *file
}

// plan returns the moves that lead the folder from one commit to another, and the files of the new one that are left
// out. index says what is in the folder now.
func (r *repo) plan(ctx context.Context, from, to string, index map[string]indexed) (moves []move, absent []string, files []file, err error) {
	before, err := r.files(ctx, from)
	if err != nil {
		return nil, nil, nil, err
	}
	if files, err = r.files(ctx, to); err != nil {
		return nil, nil, nil, err
	}
	have := present(index)
	old := map[string]*file{}
	for i, f := range before {
		if have[f.path] {
			old[f.path] = &before[i]
		}
	}
	out := leftOut(files, have, r.limited, runtime.GOOS)
	for i, f := range files {
		is, wanted := old[f.path], out[f.path] == ""
		delete(old, f.path)
		same := is != nil && is.id == f.id && is.mode == f.mode
		switch {
		case wanted && !same:
			moves = append(moves, move{f.path, is, &files[i]})
		case !wanted && is != nil && !same:
			moves = append(moves, move{f.path, is, nil})
		}
		if !wanted && !same {
			absent = append(absent, f.path)
		}
	}
	for _, at := range slices.Sorted(maps.Keys(old)) {
		moves = append(moves, move{at, old[at], nil})
	}
	return moves, absent, files, nil
}

// forward leads the branch and the folder from the commit from to the commit to, which is a later one. The caller holds
// the lock of the source, and has recorded the folder in from. A file that was changed since ends it with errAgain and
// everything as it was. A cancelled context does that too.
func (r *repo) forward(ctx context.Context, root *os.Root, index *heldIndex, from head, to string) error {
	moves, absent, files, err := r.plan(ctx, from.commit, to, from.index)
	if err != nil {
		return err
	}
	if err := r.checkHead(ctx, root, files); err != nil {
		return err
	}
	if err := writeJournal(root, from.commit, to); err != nil {
		return err
	}
	occupied, err := r.put(ctx, root, moves, false)
	if err == nil {
		err = r.nextIndex(ctx, index, to, append(absent, occupied...))
	}
	if err == nil && ctx.Err() != nil {
		err = context.Cause(ctx)
	}
	// The rest takes moments, and so does the way back. An interrupted one is finished with the next commit.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTime)
	defer cancel()
	if err == nil {
		_, err = r.run(ctx, call{args: []string{"update-ref", "-m", "snippets: take what is new", from.branch, to, from.commit},
			env: r.identity()})
	}
	if err != nil {
		if back := r.back(ctx, root, moves); back != nil {
			return fmt.Errorf("%w (the folder is put in order with the next transfer: %v)", err, back)
		}
		return errors.Join(err, root.Remove(journal))
	}
	return errors.Join(index.install(), root.RemoveAll(stage), root.Remove(journal))
}

// back undoes moves, except for files that were changed since.
func (r *repo) back(ctx context.Context, root *os.Root, moves []move) error {
	moves = slices.Clone(moves)
	for i, m := range moves {
		moves[i].old, moves[i].new = m.new, m.old
	}
	_, err := r.put(ctx, root, moves, true)
	return errors.Join(err, root.RemoveAll(stage))
}

func writeJournal(root *os.Root, from, to string) error {
	if from == "" {
		from = "-"
	}
	f, err := root.OpenFile(journal, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(from + " " + to + "\n")
	return errors.Join(err, f.Sync(), f.Close())
}

var wholeJournal = regexp.MustCompile(`^(-|[0-9a-f]+) ([0-9a-f]+)\n$`)

// recover ends a change of the folder that was interrupted, as by a program that was killed: before the branch moved it
// undoes the change, and after that it finishes it.
func (r *repo) recover(ctx context.Context, root *os.Root) error {
	data, err := root.ReadFile(journal)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if m := wholeJournal.FindStringSubmatch(string(data)); m != nil {
		index, err := lockIndex(ctx, root)
		if err != nil {
			return err
		}
		defer index.release()
		at, err := r.ready(ctx, root)
		if err != nil {
			return err
		}
		switch from, to := strings.TrimPrefix(m[1], "-"), m[2]; at.commit {
		case to:
			if _, err := root.Lstat(workIndex); err == nil {
				if err := index.install(); err != nil {
					return err
				}
			}
		case from:
			moves, _, _, err := r.plan(ctx, from, to, at.index)
			if err == nil {
				err = r.back(ctx, root, moves)
			}
			if err != nil {
				return err
			}
		}
	}
	return root.Remove(journal)
}

// checkHead refuses a commit whose version package snippets does not write, as nothing could be changed after it.
func (r *repo) checkHead(ctx context.Context, root *os.Root, files []file) error {
	at := slices.IndexFunc(files, func(f file) bool { return f.path == snippets.SourceFile && f.mode != modeLink })
	if at < 0 {
		return nil
	}
	if err := errors.Join(root.RemoveAll(stage), root.Mkdir(stage, 0o700)); err != nil {
		return err
	}
	if err := r.blobs(ctx, []string{files[at].id}, func(_ int, content io.Reader) error {
		data, err := io.ReadAll(io.LimitReader(content, maxForeignFile))
		if err != nil {
			return err
		}
		return root.WriteFile(stage+"/"+snippets.SourceFile, data, 0o600)
	}); err != nil {
		return err
	}
	next, err := snippets.NewSource(filepath.Join(r.dir, stage))
	if err != nil {
		return err
	}
	_, err = next.Load()
	const from = "what comes from the remote"
	if newer := (*snippets.NewerError)(nil); errors.As(err, &newer) {
		return &snippets.NewerError{Path: from, Found: newer.Found, Known: newer.Known}
	}
	if bad := (*snippets.FormatError)(nil); errors.As(err, &bad) {
		return &snippets.FormatError{Path: from, Line: bad.Line, Reason: bad.Reason}
	}
	return err
}

// nextIndex makes the workIndex the one of the commit to, with a mark at each file that is absent from the folder.
func (r *repo) nextIndex(ctx context.Context, index *heldIndex, to string, absent []string) error {
	if err := index.copy(); err != nil {
		return err
	}
	env := []string{"GIT_INDEX_FILE=" + r.inWork("index")}
	if _, err := r.run(ctx, call{env: env, args: []string{"read-tree", "-m", "-i", "--no-sparse-checkout", to}}); err != nil {
		return err
	}
	files, _, err := r.index(ctx, env)
	if err != nil {
		return err
	}
	var mark, unmark []string
	for _, at := range absent {
		if in, ok := files[at]; ok && !in.absent {
			mark = append(mark, at)
		}
		delete(files, at)
	}
	for at, in := range files {
		if in.absent {
			unmark = append(unmark, at)
		}
	}
	if err := r.setIndex(ctx, env, nil, nil, mark, unmark); err != nil {
		return err
	}
	// So Git need not read each file again. Code 1 says that some differ.
	if _, err := r.run(ctx, call{env: env, args: []string{"update-index", "-q", "--refresh"}}); err != nil && !saidNo(err) {
		return err
	}
	return nil
}

// put makes the moves. A place where something else lies already is left as it is and returned. A file that is not as
// the move says ends it with errAgain, or with undo is left alone, as somebody changed it since.
func (r *repo) put(ctx context.Context, root *os.Root, moves []move, undo bool) (occupied []string, err error) {
	// Attributes say how the others are written and compared, so they come first.
	var parts [2][]move
	convert := false
	for _, m := range moves {
		i := 1
		if path.Base(m.path) == attributesFile {
			i = 0
		}
		parts[i] = append(parts[i], m)
	}
	if !r.limited {
		if convert, err = r.hasAttributes(ctx, root, len(parts[0]) > 0); err != nil {
			return nil, err
		}
	}
	for _, part := range parts {
		if len(part) == 0 {
			continue
		}
		if err := r.stage(ctx, root, part, convert); err != nil {
			return nil, err
		}
		seen, err := r.look(ctx, root, part)
		if err != nil {
			return nil, err
		}
		// Where names in other capital letters are the same, a new name shows the file that is about to go.
		going := map[string]bool{}
		for _, m := range part {
			if m.new == nil {
				going[strings.ToLower(m.path)] = true
			}
		}
		var todo []int
		for i, m := range part {
			if m.old == nil && going[strings.ToLower(m.path)] {
				seen[i] = onDisk{}
			}
			at := seen[i]
			isOld, isNew := at.there && m.old != nil && at.id == m.old.id, at.there && m.new != nil && at.id == m.new.id
			switch {
			case isOld:
				todo = append(todo, i)
			case isNew || !at.there && m.new == nil:
			case !at.there && (m.old == nil || undo):
				todo = append(todo, i)
			case undo:
			case m.old == nil:
				occupied = append(occupied, m.path)
			default:
				return nil, errAgain
			}
		}
		// What goes makes room first, as a file may become a folder.
		for _, removal := range []bool{true, false} {
			for _, i := range todo {
				m := part[i]
				if (m.new == nil) != removal {
					continue
				}
				if err := ctx.Err(); err != nil {
					return nil, context.Cause(ctx)
				}
				switch err := makeMove(root, m, seen[i], i); {
				case errors.Is(err, errTaken) && m.old == nil:
					occupied = append(occupied, m.path)
				case errors.Is(err, errTaken) && undo, err == nil:
				case errors.Is(err, errTaken):
					return nil, errAgain
				default:
					return nil, err
				}
			}
		}
	}
	return occupied, nil
}

// hasAttributes reports whether files of the person's own source may be written in another form than they are recorded.
func (r *repo) hasAttributes(ctx context.Context, root *os.Root, coming bool) (bool, error) {
	if _, err := root.Lstat(".git/info/attributes"); err == nil || coming {
		return true, nil
	}
	out, err := r.run(ctx, call{args: []string{"ls-files", "-z", "--", ":(glob)**/" + attributesFile}})
	return len(out) > 0, err
}

// stage writes the new contents into the folder of that name, each under its number.
func (r *repo) stage(ctx context.Context, root *os.Root, moves []move, convert bool) error {
	if err := errors.Join(root.RemoveAll(stage), root.Mkdir(stage, 0o700)); err != nil {
		return err
	}
	var ids []string
	var at []int
	for i, m := range moves {
		if m.new == nil {
			continue
		}
		switch {
		case m.new.mode == modeLink:
			if err := root.Symlink(filepath.FromSlash(m.new.target), staged(i)); err != nil {
				return err
			}
		case convert:
			if err := writeStaged(root, i, m.new.mode, func(f io.Writer) error {
				_, err := r.run(ctx, call{args: []string{"cat-file", "--filters", "--path=" + m.path, m.new.id}, out: f, config: []string{"core.eol=lf"}})
				return err
			}); err != nil {
				return err
			}
		default:
			ids, at = append(ids, m.new.id), append(at, i)
		}
	}
	return r.blobs(ctx, ids, func(n int, content io.Reader) error {
		return writeStaged(root, at[n], moves[at[n]].new.mode, func(f io.Writer) error {
			_, err := io.Copy(f, content)
			return err
		})
	})
}

func staged(i int) string { return stage + "/" + strconv.Itoa(i) }

func writeStaged(root *os.Root, i int, mode string, write func(io.Writer) error) error {
	f, err := root.OpenFile(staged(i), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := errors.Join(write(f), f.Close()); err != nil {
		return err
	}
	if mode == modeProgram {
		return root.Chmod(staged(i), 0o700)
	}
	return nil
}

// readBatch reads the answer of git cat-file --batch.
func readBatch(from io.Reader, count int, each func(i int, content io.Reader) error) error {
	in := bufio.NewReader(from)
	for i := range count {
		line, err := in.ReadString('\n')
		if err != nil {
			return err
		}
		fields := strings.Fields(line)
		size := int64(-1)
		if len(fields) == 3 && fields[1] == "blob" {
			size, _ = strconv.ParseInt(fields[2], 10, 64)
		}
		if size < 0 {
			return errors.New("git cat-file: a content is missing")
		}
		content := &io.LimitedReader{R: in, N: size}
		if err := each(i, content); err != nil {
			return err
		}
		if _, err := io.Copy(io.Discard, content); err != nil {
			return err
		}
		if end, err := in.ReadByte(); err != nil || end != '\n' || content.N != 0 {
			return errors.New("git cat-file: the answer is not complete")
		}
	}
	return nil
}

// onDisk is what lies at a path.
type onDisk struct {
	there bool
	id    string // as Git names the content, or empty for what is neither a file nor a link
	info  fs.FileInfo
	sum   [sha256.Size]byte
}

// look returns what lies at the path of each move.
func (r *repo) look(ctx context.Context, root *os.Root, moves []move) ([]onDisk, error) {
	seen := make([]onDisk, len(moves))
	var names strings.Builder
	var at []int
	for i, m := range moves {
		now, err := lookAt(root, m.path)
		if err != nil {
			return nil, err
		}
		if now.there && now.info.Mode().IsRegular() {
			if strings.Contains(m.path, "\n") {
				return nil, fmt.Errorf("%q: a name with a line break is not supported", m.path)
			}
			names.WriteString(m.path + "\n")
			at = append(at, i)
		} else if now.there && now.info.Mode().Type() == fs.ModeSymlink {
			target, err := root.Readlink(filepath.FromSlash(m.path))
			if err != nil {
				return nil, err
			}
			some := m.new
			if some == nil {
				some = m.old
			}
			now.id = blobID([]byte(filepath.ToSlash(target)), len(some.id))
		}
		seen[i] = now
	}
	if len(at) == 0 {
		return seen, nil
	}
	out, err := r.run(ctx, call{args: []string{"hash-object", "--stdin-paths"}, stdin: names.String()})
	if err != nil {
		return nil, err
	}
	ids := strings.Fields(string(out))
	if len(ids) != len(at) {
		return nil, errors.New("git hash-object: the answer is not complete")
	}
	for i, id := range ids {
		seen[at[i]].id = id
	}
	return seen, nil
}

// blobID is the name Git gives to a content, in the form with length digits.
func blobID(data []byte, length int) string {
	var h hash.Hash = sha1.New()
	if length == 2*sha256.Size {
		h = sha256.New()
	}
	fmt.Fprintf(h, "blob %d\x00", len(data))
	_, _ = h.Write(data)
	return fmt.Sprintf("%x", h.Sum(nil))
}

// lookAt returns what lies at a path, with nothing for one that leads through something that is no folder.
func lookAt(root *os.Root, at string) (onDisk, error) {
	if clear, err := throughFolders(root, at, false); err != nil || !clear {
		return onDisk{}, err
	}
	info, err := root.Lstat(filepath.FromSlash(at))
	if errors.Is(err, fs.ErrNotExist) {
		return onDisk{}, nil
	}
	if err != nil {
		return onDisk{}, err
	}
	now := onDisk{there: true, info: info}
	if info.Mode().IsRegular() {
		f, err := root.Open(filepath.FromSlash(at))
		if err != nil {
			return onDisk{}, err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		if err := errors.Join(err, f.Close()); err != nil {
			return onDisk{}, err
		}
		copy(now.sum[:], h.Sum(nil))
	}
	return now, nil
}

// throughFolders reports whether only folders lead to at, and no link. With create it makes the missing ones.
func throughFolders(root *os.Root, at string, create bool) (bool, error) {
	for i, c := range at {
		if c != '/' {
			continue
		}
		dir := filepath.FromSlash(at[:i])
		info, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) && create {
			if err := root.Mkdir(dir, 0o700); err != nil {
				return false, err
			}
			continue
		}
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !info.IsDir() {
			return false, nil
		}
	}
	return true, nil
}

// errTaken means that something else lies at a path than before.
var errTaken = errors.New("something else is there")

// makeMove makes the move number i, if the file is still what was seen.
func makeMove(root *os.Root, m move, seen onDisk, i int) error {
	if m.new != nil {
		if clear, err := throughFolders(root, m.path, true); err != nil {
			return err
		} else if !clear {
			return errTaken
		}
	}
	at := filepath.FromSlash(m.path)
	return fileretry.Do(func() error {
		// An editor does not know the lock, so look again at the last moment.
		now, err := lookAt(root, m.path)
		if err != nil {
			return err
		}
		if now.there != seen.there || now.there && (now.sum != seen.sum || now.info.Mode() != seen.info.Mode() ||
			now.info.Size() != seen.info.Size() || !now.info.ModTime().Equal(seen.info.ModTime())) {
			return errTaken
		}
		if m.new != nil {
			return root.Rename(staged(i), at)
		}
		if err := root.Remove(at); err != nil {
			return err
		}
		for dir := path.Dir(m.path); dir != "."; dir = path.Dir(dir) {
			if root.Remove(filepath.FromSlash(dir)) != nil { // something is left in it
				break
			}
		}
		return nil
	}, fileretry.Options{Transient: fileretry.Transient})
}
