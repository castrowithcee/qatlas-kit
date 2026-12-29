//go:build !linux && !darwin && !windows

package background

import (
	"context"
	"io"
	"os"
)

func startProcess(context.Context, Command, []byte, bool) (Result, error) {
	return Result{}, ErrUnsupported
}

func inherited() (handover, report, link *os.File, ok bool) { return nil, nil, nil, false }

func (c *Child) request() ([]byte, error) { return nil, ErrUnsupported }

func untilEnd(file *os.File) io.Reader { return file }
