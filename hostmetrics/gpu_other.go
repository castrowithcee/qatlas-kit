//go:build !linux

package hostmetrics

func amdGPUs(string) []GPU { return nil }
