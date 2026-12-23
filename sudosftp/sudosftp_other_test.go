//go:build !unix

package sudosftp

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestDeviceIsUnsupported(t *testing.T) {
	_, err := Open(t.Context(), Options{Ask: func(context.Context, Question) ([]byte, error) {
		t.Error("asked")
		return nil, nil
	}})
	if !errors.Is(err, ErrUnsupported) || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Open = %v", err)
	}
	if _, err := (Device{}).Start(t.Context(), "", io.Discard); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Start = %v", err)
	}
}
