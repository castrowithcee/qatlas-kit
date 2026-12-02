package hostmetrics

import (
	"context"
	"errors"
	"testing"
)

func TestOptionsRejectUnknownValues(t *testing.T) {
	for name, o := range map[string]Options{
		"relative path": {Filesystems: []string{"data"}},
		"empty path":    {Filesystems: []string{""}},
		"path in name":  {Interfaces: []string{"../eth0"}},
		"empty name":    {Interfaces: []string{""}},
		"space in name": {Interfaces: []string{"eth 0"}},
		"relative root": {Root: "proc"},
	} {
		if _, err := New(o); err == nil || errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("%s: err = %v, want a validation error", name, err)
		}
	}
}

func TestSampleStopsOnDoneContext(t *testing.T) {
	s, err := New(Options{})
	if err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Sample(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}
