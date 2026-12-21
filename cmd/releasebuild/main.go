package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "releasebuild:", err)
		var usage usageError
		if errors.As(err, &usage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

type usageError struct{ error }

// stringList is a repeatable flag.
type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

func run(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("releasebuild", flag.ContinueOnError)
	config := flags.String("config", "", "release configuration file (JSON)")
	var o releasebuild.Options
	flags.StringVar(&o.Program, "program", "", "program file name without .exe")
	flags.StringVar(&o.Namespace, "namespace", "", "signature namespace, <name>-release")
	flags.StringVar(&o.SignatureAsset, "signature-asset", "", "release file name of the signature over checksums.txt")
	var previous releasebuild.PreviousSignature
	flags.StringVar(&previous.Namespace, "previous-namespace", "", "former signature namespace for an additional signature (optional)")
	flags.StringVar(&previous.SignatureAsset, "previous-signature-asset", "", "former release file name of the additional signature (optional)")
	flags.StringVar(&o.AllowedSigners, "allowed-signers", "", "allowed signers file with the release keys")
	flags.StringVar(&o.ReleasesURL, "releases-url", "", "https URL of the release page")
	flags.StringVar(&o.Version, "version", "", "SemVer tag of the release")
	flags.StringVar(&o.Output, "out", "", "empty output directory")
	groups := flags.Bool("groups", false, "print the targets by build machine as JSON and exit")
	targets := flags.String("targets", "", "build only these comma separated targets and write just their archives")
	var parts stringList
	flags.Var(&parts, "part", "output directory of a -targets build to merge into the release assets (repeatable)")
	if err := flags.Parse(args); err != nil {
		return usageError{err}
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("no arguments are accepted")}
	}
	if *groups {
		var other []string
		flags.Visit(func(f *flag.Flag) {
			if f.Name != "groups" && f.Name != "config" {
				other = append(other, "-"+f.Name)
			}
		})
		if *config == "" || len(other) > 0 {
			return usageError{errors.New("-groups takes -config and nothing else")}
		}
		c, err := releasebuild.LoadConfig(*config)
		if err != nil {
			return err
		}
		list, err := c.Groups()
		if err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(list)
	}
	if *targets != "" && len(parts) > 0 {
		return usageError{errors.New("-targets and -part cannot be combined")}
	}
	for name, value := range map[string]string{"config": *config, "program": o.Program, "namespace": o.Namespace, "signature-asset": o.SignatureAsset,
		"allowed-signers": o.AllowedSigners, "releases-url": o.ReleasesURL, "version": o.Version, "out": o.Output} {
		if value == "" {
			return usageError{fmt.Errorf("-%s is required", name)}
		}
	}
	if (previous.Namespace == "") != (previous.SignatureAsset == "") {
		return usageError{errors.New("-previous-namespace and -previous-signature-asset must be set together")}
	}
	if previous.Namespace != "" {
		o.PreviousSignature = &previous
	}
	c, err := releasebuild.LoadConfig(*config)
	if err != nil {
		return err
	}
	ctx := context.Background()
	if o.SourceDate, err = sourceDate(ctx, o.Version); err != nil {
		return err
	}
	o.Log = os.Stderr
	var assets []string
	switch {
	case len(parts) > 0:
		assets, err = releasebuild.Merge(c, o, parts)
	case *targets != "":
		assets, err = releasebuild.BuildTargets(ctx, c, o, strings.Split(*targets, ","))
	default:
		assets, err = releasebuild.Build(ctx, c, o)
	}
	if err != nil {
		return err
	}
	for _, name := range assets {
		fmt.Fprintln(stdout, name)
	}
	return nil
}

func sourceDate(ctx context.Context, version string) (time.Time, error) {
	raw := os.Getenv("SOURCE_DATE_EPOCH")
	if raw == "" {
		out, err := exec.CommandContext(ctx, "git", "show", "-s", "--format=%ct", "refs/tags/"+version+"^{commit}").Output()
		if err != nil {
			return time.Time{}, fmt.Errorf("SOURCE_DATE_EPOCH is unset and the commit time of tag %q is unknown: %w", version, err)
		}
		raw = strings.TrimSpace(string(out))
	}
	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid SOURCE_DATE_EPOCH %q", raw)
	}
	return time.Unix(seconds, 0), nil
}
