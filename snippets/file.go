package snippets

import (
	"errors"
	"io/fs"

	"github.com/castrowithcee/qatlas-kit/configfile"
)

// Revision names the exact content of a file that was read.
type Revision = configfile.Revision

// ErrChanged means that the file changed since the revision a change was based on. Nothing was written.
var ErrChanged = configfile.ErrConflict

// File is one collection on disk. A change touches only what differs: comments, order and unknown keys stay
// as the person wrote them. The file is written for the current user only.
type File struct {
	disk *configfile.Store[[]byte]
}

// New returns the file at path. It reads and creates nothing.
func New(path string) (*File, error) {
	same := func(b []byte) ([]byte, error) { return b, nil }
	f := &File{}
	disk, err := configfile.NewStore(path, configfile.Codec[[]byte]{
		Encode: same, Decode: same,
		Validate: func(b []byte) error { _, _, err := f.parse(b); return err },
	}, configfile.WithPrivateReplace())
	f.disk = disk
	return f, err
}

// Path is the place of the file.
func (f *File) Path() string { return f.disk.Path() }

// Load reads the collection and the revision it was read at. A missing file is an empty collection. With a
// *FormatError or *NewerError nothing is returned but the revision.
func (f *File) Load() ([]Snippet, Revision, error) {
	data, rev, err := f.disk.Snapshot()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, configfile.RevisionAbsent, nil
	}
	if err != nil {
		return nil, rev, err
	}
	items, _, err := f.parse(data)
	if err != nil {
		return nil, rev, err
	}
	return items, rev, nil
}

// Apply makes the ops on the file as it is now, under a lock shared with other processes, so a change made
// meanwhile stays. It suits a change that does not depend on what a person saw. A damaged or newer file is
// never written.
func (f *File) Apply(ops ...Op) error {
	_, err := f.disk.Update(func(data []byte) ([]byte, error) { return f.apply(data, ops) })
	return err
}

// ApplyFrom makes the ops only while the file still has the revision a person saw, else it returns
// ErrChanged and writes nothing.
func (f *File) ApplyFrom(seen Revision, ops ...Op) error {
	return f.disk.Transact(seen, func(save func([]byte) (Revision, error)) error {
		data, _, err := f.disk.Snapshot()
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		next, err := f.apply(data, ops)
		if err != nil {
			return err
		}
		_, err = save(next)
		return err
	})
}
