package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/preview"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "previewdemo:", err)
		var usage usageError
		if errors.As(err, &usage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

type usageError struct{ error }

func run(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("previewdemo", flag.ContinueOnError)
	port := flags.Int("port", 0, "loopback port (0 picks a free one)")
	safe := flags.Bool("safe", false, "show the file without its scripts and without the Internet")
	noReload := flags.Bool("no-reload", false, "keep the page as it is when its files change")
	if err := flags.Parse(args); err != nil {
		return usageError{err}
	}
	if flags.NArg() != 1 {
		return usageError{errors.New("name exactly one file, after the flags")}
	}
	file := flags.Arg(0)
	info, err := os.Stat(file)
	if err != nil {
		return fmt.Errorf("cannot show the file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a file; name a file", file)
	}
	root, err := os.OpenRoot(filepath.Dir(file))
	if err != nil {
		return err
	}
	defer root.Close()

	view := preview.Normal
	if *safe {
		view = preview.Safe
	}
	srv, err := preview.Listen(preview.Options{Files: root.FS(), View: view, Port: *port,
		NoReload: *noReload})
	if errors.Is(err, preview.ErrPortInUse) {
		return fmt.Errorf("port %d is in use; name another with -port or leave it out", *port)
	}
	if err != nil {
		return err
	}
	defer srv.Close()
	address, err := srv.URL(filepath.Base(file))
	if errors.Is(err, preview.ErrPath) {
		return fmt.Errorf("%s is hidden or has a name the preview never serves", file)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Open %s\nThe address works once. From another machine, add to ~/.ssh/config: %s\n", address,
		srv.LocalForward())
	fmt.Fprintln(out, "Press Ctrl+C to quit.")
	return srv.Serve(ctx)
}
