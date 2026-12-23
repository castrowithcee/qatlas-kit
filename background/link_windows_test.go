package background

import (
	"context"
	"errors"
	"testing"
)

func TestLinkIsUnsupported(t *testing.T) {
	result, err := Start(context.Background(), Command{}, nil, Options{Link: true})
	if !errors.Is(err, errors.ErrUnsupported) || result.Process != nil {
		t.Fatalf("Start() = %+v, %v; want ErrUnsupported and no process", result, err)
	}
}
