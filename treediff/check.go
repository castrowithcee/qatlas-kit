package treediff

import (
	"context"
	"errors"
	"sync"

	"github.com/castrowithcee/qatlas-kit/checksum"
	"github.com/castrowithcee/qatlas-kit/fsys"
	"github.com/castrowithcee/qatlas-kit/jobs"
)

// The most files and bytes of one side whose checksums are computed in one go. What was compared by then stays after a
// stop.
const (
	batchFiles = 256
	batchBytes = 256 << 20
)

// Check compares the checksums of all files of the same size that have not been compared yet.
func (c *Comparison) Check(ctx context.Context) error {
	ctx, end := fsys.AsOne(ctx)
	defer end()
	c.mu.Lock()
	progress := &jobs.Progress{}
	c.progress, c.bytes = progress, 0
	var open []int
	for i, e := range c.entries {
		if e.open() {
			open = append(open, i)
			c.bytes += e.Sizes[Left] + e.Sizes[Right]
		}
	}
	c.mu.Unlock()
	for len(open) > 0 {
		n := c.batch(open)
		if err := c.sums(ctx, open[:n], progress); err != nil {
			return err
		}
		open = open[n:]
	}
	return nil
}

// batch is how many of the files go together.
func (c *Comparison) batch(files []int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	bytes := int64(0)
	for n, i := range files {
		bytes += c.entries[i].Sizes[Left]
		if n == batchFiles || n > 0 && bytes > batchBytes {
			return n
		}
	}
	return len(files)
}

// sums compares the files at these places, both sides at once.
func (c *Comparison) sums(ctx context.Context, files []int, progress *jobs.Progress) error {
	names := make([]string, len(files))
	c.mu.Lock()
	for n, i := range files {
		names[n] = c.entries[i].Path
	}
	c.mu.Unlock()
	var sums [2][]checksum.Result
	var errs [2]error
	var both sync.WaitGroup
	for i, s := range c.sides {
		both.Go(func() {
			paths := make([]string, len(names))
			for n, name := range names {
				paths[n] = s.at(name)
			}
			sums[i], errs[i] = checksum.Sum(ctx, s.Files, s.Remote, paths, progress)
		})
	}
	both.Wait()
	for i, err := range errs {
		if err != nil {
			return &Error{i, err}
		}
		for _, r := range sums[i] {
			if errors.Is(r.Err, fsys.ErrDisconnected) {
				return &Error{i, r.Err}
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for n, i := range files {
		e, left, right := c.entries[i], sums[Left][n], sums[Right][n]
		c.count(e, -1)
		e.Why, e.Errs = ByNothing, [2]error{left.Err, right.Err}
		e.Checked = left.Err == nil && right.Err == nil
		switch {
		case !e.Checked:
			e.State = Unread
		case left.Sum == right.Sum:
			e.State = Same
		default:
			e.State, e.Why = Different, ByContent
		}
		c.entries[i] = e
		c.count(e, 1)
	}
	return nil
}
