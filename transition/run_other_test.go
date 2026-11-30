//go:build !windows

package transition

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestRunRefusesAFIFOBeforeApply(t *testing.T) {
	root, _, _ := backupFixture(t)
	if err := unix.Mkfifo(filepath.Join(root, "etc", "app", "sub", "queue"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := markerOptions(root)
	mustRun(t, nil, o)
	before := treeState(t, root)
	tr := step("with-fifo", hp("etc", "app"))
	tr.Apply = func(context.Context, Host) error {
		t.Error("Apply called")
		return nil
	}
	err := Run(context.Background(), []Transition{tr}, o)
	if re := runError(t, err); !errors.Is(err, ErrSpecialFile) || !re.RolledBack {
		t.Fatalf("got %v, want ErrSpecialFile and a complete rollback", err)
	}
	assertSameTree(t, before, treeState(t, root))
}
