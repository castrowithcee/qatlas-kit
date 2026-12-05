//go:build !windows

package hostmetrics

import "context"

func windowsGPUs(context.Context, bool) []GPU { return nil }
