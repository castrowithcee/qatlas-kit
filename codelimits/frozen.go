package codelimits

import (
	"context"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-kit/codemetrics"
)

// Freeze takes every current excess of the project into its frozen list, with the value of today, and returns
// how many those are. r is the measurement of the whole project. It works only while the list is empty, and is
// ErrNotEmpty otherwise.
func (s *Store) Freeze(ctx context.Context, project string, r codemetrics.Result) (int, error) {
	if err := checkProject(project, true); err != nil {
		return 0, err
	}
	var n int
	err := s.update(ctx, func(root *yaml.Node, c Config) (bool, error) {
		if len(c.Projects[project].Frozen) > 0 {
			return false, ErrNotEmpty
		}
		all := c.For(project).freeze(r)
		n = len(all)
		return atLevel(root, project, n > 0, func(p *yaml.Node) bool {
			for _, f := range all {
				putEntry(p, "frozen", f.Target, f.Rule, map[string]*yaml.Node{"value": intNode(f.Value)}, []string{"value"})
			}
			return n > 0
		}), nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// Lower sets each frozen value of the project to the current one where that is lower, and removes an entry whose
// file or function is now within the limit it would have without the entry, or is gone. It never adds an entry
// and never raises a value. r is the measurement of the whole project; entries for what it could not read stay.
func (s *Store) Lower(ctx context.Context, project string, r codemetrics.Result) (Lowered, error) {
	if err := checkProject(project, true); err != nil {
		return Lowered{}, err
	}
	var out Lowered
	err := s.update(ctx, func(root *yaml.Node, c Config) (bool, error) {
		kept, counts := c.For(project).lower(r)
		out = counts
		return atLevel(root, project, false, func(p *yaml.Node) bool {
			seq := child(p, "frozen")
			if seq == nil || counts == (Lowered{}) {
				return false
			}
			// The entries of the document and of c are in the same order.
			var left []*yaml.Node
			for i, item := range seq.Content {
				if kept[i] != nil {
					setKey(item, "value", intNode(kept[i].Value))
					left = append(left, item)
				}
			}
			seq.Content = left
			prune(p, "frozen")
			return true
		}), nil
	})
	if err != nil {
		return Lowered{}, err
	}
	return out, nil
}
