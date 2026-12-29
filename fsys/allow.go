package fsys

import (
	"context"
	"errors"
)

// ErrDeclined means that the person was asked about a change and does not want it.
var ErrDeclined = errors.New("declined")

// Asker is a way that asks the person before it changes some places.
type Asker interface {
	// Allow asks about a change of the entry at path now, so that the question does not come halfway.
	Allow(ctx context.Context, path string) error
}

// Allow asks the person what has to be asked before a change of the entries at paths. Their calls in the same operation
// then ask nothing more. A way that never asks allows everything.
func Allow(ctx context.Context, files FS, paths ...string) error {
	a, ok := files.(Asker)
	if !ok {
		return nil
	}
	for _, p := range paths {
		if err := a.Allow(ctx, p); err != nil {
			return err
		}
	}
	return nil
}
