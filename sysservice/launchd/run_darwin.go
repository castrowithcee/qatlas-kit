package launchd

import (
	"context"
	"io"
	"os/exec"
)

// runCommand returns the standard output of the command. Its standard error is discarded, so neither ever
// reaches an error.
func runCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = io.Discard
	return cmd.Output()
}
