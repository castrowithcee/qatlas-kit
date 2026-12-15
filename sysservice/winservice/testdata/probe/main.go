// Command probe is the service the integration test installs: it writes its process ID to the file named by
// its first argument and runs until the service control manager stops it.
package main

import (
	"context"
	"os"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/sysservice/winservice"
)

func main() {
	err := winservice.Run(func(ctx context.Context) error {
		if err := os.WriteFile(os.Args[1], []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
			return err
		}
		<-ctx.Done()
		return nil
	})
	if err != nil {
		os.Exit(1)
	}
}
