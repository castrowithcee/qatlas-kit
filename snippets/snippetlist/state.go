package snippetlist

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"
	"github.com/castrowithcee/qatlas-kit/snippets"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsync"
)

const (
	stateFile    = "usage.json"
	stateVersion = 1
	maxRecords   = 4000
)

// record is what is remembered about one entry.
type record struct {
	Used      time.Time `json:"used,omitzero"`
	Confirmed string    `json:"confirmed,omitempty"`
	// Touched is the last change, by which the oldest records are forgotten.
	Touched time.Time `json:"touched,omitzero"`
}

type stored struct {
	Version int               `json:"version"`
	Entries map[string]record `json:"entries"`
}

func newState(folder *snippetsync.Folder) (*configfile.Store[[]byte], error) {
	same := func(b []byte) ([]byte, error) { return b, nil }
	return configfile.NewStore(filepath.Join(folder.LocalDir(), stateFile), configfile.Codec[[]byte]{
		Encode: same, Decode: same, Validate: func([]byte) error { return nil },
	}, configfile.WithPrivateReplace())
}

// parse returns the content of the file. With an error it is empty.
func (l *List) parse(data []byte) (stored, error) {
	empty := stored{Version: stateVersion, Entries: map[string]record{}}
	var head struct {
		Version int `json:"version"`
	}
	err := json.Unmarshal(data, &head)
	if err == nil && head.Version > stateVersion {
		return empty, &snippets.NewerError{Path: l.state.Path(), Found: head.Version, Known: stateVersion}
	}
	var out stored
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	if err == nil && out.Version != stateVersion {
		err = errors.New("it has no version")
	}
	if err != nil {
		return empty, fmt.Errorf("%s is damaged: %w", l.state.Path(), err)
	}
	if out.Entries == nil {
		out.Entries = empty.Entries
	}
	return out, nil
}

func (l *List) read() (stored, error) {
	data, _, err := l.state.Snapshot()
	if errors.Is(err, fs.ErrNotExist) {
		return stored{}, nil
	}
	if err != nil {
		return stored{}, err
	}
	return l.parse(data)
}

// change edits one record under the lock of the file. A damaged file starts anew, and the store backs it up first.
func (l *List) change(key string, edit func(*record, time.Time)) error {
	if err := l.folder.MakeLocal(); err != nil {
		return err
	}
	_, err := l.state.Update(func(data []byte) ([]byte, error) {
		state, err := l.parse(data)
		if newer := (*snippets.NewerError)(nil); errors.As(err, &newer) {
			return nil, err
		}
		now := l.now().UTC()
		r := state.Entries[key]
		edit(&r, now)
		r.Touched = now
		state.Entries[key] = r
		if extra := len(state.Entries) - maxRecords; extra > 0 {
			oldest := slices.SortedFunc(maps.Keys(state.Entries), func(a, b string) int {
				return state.Entries[a].Touched.Compare(state.Entries[b].Touched)
			})
			for _, old := range oldest[:extra] {
				delete(state.Entries, old)
			}
		}
		return json.Marshal(state)
	})
	return err
}
