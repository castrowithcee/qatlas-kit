//go:build !unix

package sudosftp

import (
	"context"
	"io"
)

// Start implements Starter and returns ErrUnsupported.
func (Device) Start(context.Context, string, io.Writer) (io.ReadWriteCloser, error) {
	return nil, ErrUnsupported
}
