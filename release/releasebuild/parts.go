package releasebuild

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/release"
)

// maxArchiveBytes bounds the size of one archive that Merge reads.
const maxArchiveBytes = 512 << 20

// BuildTargets builds only the selected targets, given as "goos/goarch" and each one of Config.Targets,
// and writes just their archives to o.Output, which must be missing or empty, and returns their names,
// sorted. All other inputs are checked as for Build. Merge combines the outputs of such builds.
func BuildTargets(ctx context.Context, c Config, o Options, selection []string) ([]string, error) {
	plan, err := prepare(c, o)
	if err != nil {
		return nil, err
	}
	var selected []target
	for _, raw := range selection {
		goos, goarch, _ := strings.Cut(raw, "/")
		t := target{goos, goarch}
		if !slices.Contains(plan.targets, t) {
			return nil, fmt.Errorf("target %q is not one of the targets", raw)
		}
		if slices.Contains(selected, t) {
			return nil, fmt.Errorf("target %q is selected twice", raw)
		}
		selected = append(selected, t)
	}
	if len(selected) == 0 {
		return nil, errors.New("at least one target is required")
	}
	if err := emptyOutput(o.Output); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "release-build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	assets, err := plan.archives(ctx, work, selected)
	if err != nil {
		return nil, err
	}
	names := slices.Sorted(maps.Keys(assets))
	return names, writeAssets(o.Output, names, assets)
}

// Merge combines the outputs of BuildTargets, the directories in parts, into the release assets that Build
// writes to o.Output in one run, and returns their names, sorted. The parts are untrusted input. Merge
// reads only regular files, never follows a symbolic link, and refuses a part that holds anything but
// archives of the build: a file that is not an expected archive, an archive that two parts hold, an
// archive whose program does not verify or whose entries have an unsafe or repeated path, and a missing
// archive. It takes no checksums.txt, installer or direct update file from a part, which it refuses by
// name, but writes them itself, as Build does. Nothing is written unless every check passes.
func Merge(c Config, o Options, parts []string) ([]string, error) {
	plan, err := prepare(c, o)
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		return nil, errors.New("at least one part is required")
	}
	if err := emptyOutput(o.Output); err != nil {
		return nil, err
	}
	// programs maps each archive the build writes to the program name inside it.
	programs := map[string]string{}
	for _, t := range plan.targets {
		programs[ArchiveName(plan.Program, plan.Version, t.goos, t.goarch)] = plan.Program
		if prev := plan.PreviousArchive; prev != nil {
			programs[ArchiveName(prev.Program, plan.Version, t.goos, t.goarch)] = prev.Program
		}
	}
	own := append(slices.Sorted(maps.Keys(plan.installers)), "checksums.txt", release.DirectUpdateAsset)
	assets := map[string][]byte{}
	for _, part := range parts {
		info, err := os.Lstat(part)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("part %s is not a directory", part)
		}
		entries, err := os.ReadDir(part)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			name := e.Name()
			program, expected := programs[name]
			switch {
			case slices.Contains(own, name):
				return nil, fmt.Errorf("part %s holds %s, which the merge writes itself", part, name)
			case !expected:
				return nil, fmt.Errorf("part %s holds %s, which is not an archive of the build", part, name)
			case !e.Type().IsRegular():
				return nil, fmt.Errorf("%s in part %s is not a regular file", name, part)
			case assets[name] != nil:
				return nil, fmt.Errorf("archive %s is in more than one part", name)
			}
			data, err := readArchive(filepath.Join(part, name))
			if err != nil {
				return nil, err
			}
			programFile := "bin/" + program
			if strings.HasSuffix(name, ".zip") {
				programFile += ".exe"
			}
			if _, err := release.ProgramSHA256(name, data, programFile); err != nil {
				return nil, fmt.Errorf("check %s: %w", name, err)
			}
			assets[name] = data
		}
	}
	var missing []string
	for name := range programs {
		if assets[name] == nil {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, fmt.Errorf("no part holds %s", strings.Join(missing, ", "))
	}
	return plan.finish(assets, o.Output)
}

func readArchive(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxArchiveBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxArchiveBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", file, maxArchiveBytes)
	}
	return data, nil
}
