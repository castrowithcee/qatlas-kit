package checksum

import (
	"context"
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// askWay lets the way compute the checksums. What it says it cannot do stays open. Its answer may come from another
// device, so only exactly one well-formed result for a path that was asked for counts.
func (w *work) askWay(ctx context.Context, way fsys.Summer, files []int) {
	for some := range slices.Chunk(files, perCall) {
		if ctx.Err() != nil {
			return
		}
		var names []string
		open := map[string][]int{}
		for _, i := range some {
			name := w.results[i].Path
			if open[name] == nil {
				names = append(names, name)
			}
			open[name] = append(open[name], i)
		}
		w.progress.Work(names[0])
		sums, err := way.Sums(ctx, slices.Clone(names))
		if errors.Is(err, fsys.ErrUnsupported) {
			continue
		}
		answers := map[string][]fsys.Sum{}
		for _, s := range sums {
			if open[s.Path] != nil {
				answers[s.Path] = append(answers[s.Path], s)
			}
		}
		for _, name := range names {
			answer, failed := answers[name], err
			switch {
			case failed != nil:
			case len(answer) != 1:
				failed = &fsys.Error{Op: fsys.OpRead, Path: name, Err: ErrAnswer}
			case errors.Is(answer[0].Err, fsys.ErrUnsupported):
				continue
			case answer[0].Err != nil:
				failed = answer[0].Err
			case !isSum(answer[0].SHA256):
				failed = &fsys.Error{Op: fsys.OpRead, Path: name, Err: ErrAnswer}
			}
			for _, i := range open[name] {
				if failed != nil {
					w.results[i].Err = failed
				} else {
					w.done(i, answer[0].SHA256)
				}
			}
		}
	}
}
