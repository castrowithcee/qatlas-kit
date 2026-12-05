//go:build !linux

package hostmetrics

func newPerfOpener() perfOpener { return nil }
