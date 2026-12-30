package archive

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/castrowithcee/qatlas-kit/fileretry"
)

// TestMoveNew leaves out the look of move, as if the name had been taken right after it.
func TestMoveNew(t *testing.T) {
	l := newLocal(t)
	put(t, l, map[string]string{"taken": "theirs", "empty/": "", "full/f": "theirs"})
	s, err := l.Stage(t.Context())
	must(t, err)
	must(t, s.Create(t.Context(), "f", 0o600, strings.NewReader("ours")))
	stage := s.(*localStage)
	for _, name := range []string{"taken", "TAKEN", "empty", "full"} {
		is(t, l.moveNew(stage.root, "", "f", name, false), fs.ErrExist)
	}

	at, err := windows.UTF16PtrFromString(filepath.Join(l.root.Name(), stage.outer, stageFolder, "f"))
	must(t, err)
	h, err := windows.CreateFile(at, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	must(t, err)
	if err := l.moveNew(stage.root, "", "f", "x", false); !fileretry.Transient(err) {
		t.Errorf("a file in use: %v, which is not tried again", err)
	}
	must(t, windows.CloseHandle(h))

	must(t, stage.root.Close())
	for _, name := range []string{"taken", "empty", "full"} {
		is(t, l.moveNew(stage.holder, "", stageFolder, name, true), fs.ErrExist)
	}
	must(t, l.moveNew(stage.holder, "", stageFolder, "x", true))
	must(t, s.Discard(t.Context()))
	wantHolds(t, l.root.Name(), map[string]string{"taken": "theirs", "empty": "folder", "full": "folder", "full/f": "theirs", "x": "folder", "x/f": "ours"})
}
