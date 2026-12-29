package fileops

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/fsys/winacl"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// securityUndo gives entries back exactly the rights they had before a SecurityChange. One that has them is not open any
// more and loses its state after the change.
type securityUndo struct{ open []*Entry }

func newSecurityUndo(r Record) *securityUndo {
	u := &securityUndo{}
	for _, e := range r.Entries {
		u.open = append(u.open, &e)
	}
	slices.SortStableFunc(u.open, func(a, b *Entry) int { return cmp.Compare(depth(a), depth(b)) })
	return u
}

func depth(e *Entry) int { return strings.Count(e.Path, "/") }

// check fails for every entry that has changed since. One that shows its rights to nobody at the moment is checked
// once the folder it is in has its own back.
func (u *securityUndo) check(ctx context.Context, files fsys.FS, p *jobs.Progress) {
	each(u.open, func(e *Entry) {
		present, err := files.Security(fsys.Quiet(ctx), e.Path)
		switch {
		case errors.Is(err, fsys.ErrPermission):
			return
		case err != nil:
		case present.Folder != e.now.Folder || present.Link != e.now.Link:
			err = &fsys.Error{Op: fsys.OpSetSecurity, Path: e.Path, Kind: fsys.ErrChanged}
		case winacl.Same(present, *e.was):
			e.now = nil
		case !winacl.Same(present, *e.now):
			err = &fsys.Error{Op: fsys.OpSetSecurity, Path: e.Path, Kind: fsys.ErrChanged}
		}
		if err != nil {
			p.Fail(e.Path, err)
		}
	})
	u.forget()
}

func (u *securityUndo) forget() {
	u.open = slices.DeleteFunc(u.open, func(e *Entry) bool { return e.now == nil })
}

// work starts at the top, since the rights of a folder may be what it takes to reach what lies in it.
func (u *securityUndo) work(ctx context.Context, files fsys.FS, p *jobs.Progress) error {
	ctx, abort := context.WithCancelCause(ctx)
	defer abort(nil)
	p.Plan(len(u.open), 0)
	p.Planned()
	for from := 0; from < len(u.open) && ctx.Err() == nil; {
		to := from
		for to < len(u.open) && depth(u.open[to]) == depth(u.open[from]) {
			to++
		}
		each(u.open[from:to], func(e *Entry) {
			if ctx.Err() != nil {
				return
			}
			p.Work(e.Path)
			if err := files.SetSecurity(ctx, e.Path, *e.now, *e.was); err != nil {
				failOrAbort(ctx, p, abort, e.Path, err)
				return
			}
			e.now = nil
			p.File()
		})
		from = to
	}
	u.forget()
	return context.Cause(ctx)
}
