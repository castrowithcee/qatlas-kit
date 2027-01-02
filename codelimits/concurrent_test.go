package codelimits_test

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-kit/codelimits"
)

// Writers at the same time, on one store and on stores of their own as two programs have them, lose nothing.
func TestWritersAtTheSameTimeLoseNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "limits.yaml")
	shared, err := codelimits.Open(path)
	must(t, err)
	const writers, each = 6, 10
	var all sync.WaitGroup
	for w := range writers {
		s := shared
		if w%2 == 0 {
			s, err = codelimits.Open(path)
			must(t, err)
		}
		all.Go(func() {
			for i := range each {
				err := s.SetException(ctx, shop, codelimits.Exception{
					Target: codelimits.Target{Path: fmt.Sprintf("w%d/f%d.go", w, i)}, Rule: codelimits.LinesCode, Limit: 1, Reason: "r"})
				if err != nil {
					t.Error(err)
				}
			}
		})
	}
	all.Wait()
	if n := len(load(t, shared).Projects[shop].Exceptions); n != writers*each {
		t.Fatalf("%d entries, want %d", n, writers*each)
	}
}
