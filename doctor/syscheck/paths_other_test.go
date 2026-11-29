//go:build !unix

package syscheck

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/doctor"
)

func TestPathsUncheckedWithoutOwnership(t *testing.T) {
	root := t.TempDir()
	spec := PathsSpec{Root: root, Paths: []PathSpec{{ID: "dir", Path: "/", Dir: true, Mode: 0o700}}}
	f := wantSeverity(t, runCheck(t, NewPaths(base(), spec)), doctor.SeverityUnchecked)
	if f.Reason == "" {
		t.Fatal("no reason")
	}
}
