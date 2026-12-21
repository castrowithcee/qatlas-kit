package releasebuild

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// Default machines, the labels of the GitHub hosted runners. Config.Runners overrides them per target.
const (
	linuxRunner = "ubuntu-latest"
	macRunner   = "macos-latest"
)

var runnerPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Group is the set of targets that one machine builds.
type Group struct {
	// Runner is the name of the machine.
	Runner string `json:"runner"`
	// Targets are the targets of the machine as "goos/goarch", sorted.
	Targets []string `json:"targets"`
}

// runnerSettings checks Config.Runners against the targets.
func (c Config) runnerSettings() error {
	for _, key := range slices.Sorted(maps.Keys(c.Runners)) {
		if !slices.Contains(c.Targets, key) {
			return fmt.Errorf("runner target %q is not one of the targets", key)
		}
		if !runnerPattern.MatchString(c.Runners[key]) {
			return fmt.Errorf("runner %q of target %s is not a valid machine name", c.Runners[key], key)
		}
	}
	return nil
}

// Groups returns the targets grouped by the machine that builds them, sorted by machine name. A target
// builds on its entry in Config.Runners. Without one, a darwin target with an entry in Config.CGO builds
// on "macos-latest", because linking needs the system libraries of Apple, and every other target on
// "ubuntu-latest". Without any setting that is one group of all targets on "ubuntu-latest".
func (c Config) Groups() ([]Group, error) {
	targets, err := c.targets()
	if err != nil {
		return nil, err
	}
	if err := c.cgoSettings(); err != nil {
		return nil, err
	}
	if err := c.runnerSettings(); err != nil {
		return nil, err
	}
	byRunner := map[string][]string{}
	for _, t := range targets {
		key := t.goos + "/" + t.goarch
		runner, ok := c.Runners[key]
		if !ok {
			runner = linuxRunner
			if _, cgo := c.CGO[key]; cgo && t.goos == "darwin" {
				runner = macRunner
			}
		}
		byRunner[runner] = append(byRunner[runner], key)
	}
	var groups []Group
	for _, runner := range slices.Sorted(maps.Keys(byRunner)) {
		groups = append(groups, Group{Runner: runner, Targets: byRunner[runner]})
	}
	return groups, nil
}
