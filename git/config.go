package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

// config is what one run of git told about the configuration of a repository.
type config struct {
	// noPrograms are the arguments that switch off every text filter and hook the configuration names.
	noPrograms []string
	// noHooks are those of them that switch off hooks.
	noHooks []string
	// files are those it was read from and those it includes, and lost says that one of these cannot be told.
	files []string
	lost  bool
}

// noPrograms are the arguments of git that switch off every text filter and hook the configuration names.
func noPrograms(ctx context.Context, h Host, dir string) ([]string, error) {
	c, err := readConfig(ctx, h, dir)
	return c.noPrograms, err
}

// off are the settings behind "filter.<name>" and "hook.<name>" that switch such a program off. An empty command is none.
var off = map[string][]string{
	"filter": {".clean=", ".smudge=", ".process=", ".required=false"},
	"hook":   {".enabled=false"},
}

func readConfig(ctx context.Context, h Host, dir string) (config, error) {
	out, err := run(ctx, h, dir, "config", "--null", "--show-origin", "--list")
	if err != nil {
		return config{}, err
	}
	var c config
	seen := map[string]bool{}
	// Records come in pairs: where it is from, then the key, a line break and the value.
	records := strings.Split(out, "\x00")
	for i := 0; i+1 < len(records); i += 2 {
		file, fromFile := strings.CutPrefix(records[i], "file:")
		if fromFile {
			file = from(h, dir, file)
			c.files = append(c.files, file)
		}
		key, value, _ := strings.Cut(records[i+1], "\n")
		if key == "include.path" || strings.HasPrefix(key, "includeif.") && strings.HasSuffix(key, ".path") {
			c.include(h, value, file)
		}
		kind, _, _ := strings.Cut(key, ".")
		end := strings.LastIndexByte(key, '.')
		if off[kind] == nil || end <= len(kind) || seen[key[:end]] {
			continue
		}
		name := key[:end]
		seen[name] = true
		if strings.Contains(name, "=") {
			// -c ends the key at the first "=", so this one could not be switched off.
			return config{}, &Error{Text: fmt.Sprintf("the name %q in the configuration is not supported", name)}
		}
		for _, setting := range off[kind] {
			c.noPrograms = append(c.noPrograms, "-c", name+setting)
			if kind == "hook" {
				c.noHooks = append(c.noHooks, "-c", name+setting)
			}
		}
	}
	slices.Sort(c.files)
	c.files = slices.Compact(c.files)
	return c, nil
}

// include notes the file that file includes as name, also one that is not there or whose condition does not hold.
func (c *config) include(h Host, name, file string) {
	if rest, ok := strings.CutPrefix(name, "~/"); ok {
		home, err := homeDir()
		c.lost = c.lost || err != nil
		name = path.Join(home, rest)
	}
	switch {
	case name == "" || strings.HasPrefix(name, "~") || strings.HasPrefix(name, "%("), file == "" && !path.IsAbs(from(h, "", name)):
		c.lost = true
	default:
		c.files = append(c.files, from(h, path.Dir(file), name))
	}
}

// homeDir is the home folder on this device as git looks for it.
func homeDir() (string, error) {
	home := os.Getenv("HOME")
	if home == "" {
		var err error
		if home, err = os.UserHomeDir(); err != nil {
			return "", err
		}
	}
	return fsys.ParsePath(home), nil
}

// keepSettings is how long the settings of a repository are kept at most. It covers what no stamp sees, such as the
// configuration of the system.
const keepSettings = 30 * time.Second

// configCache keeps the configuration of one working tree while the files it was read from stay as they are.
type configCache struct {
	last config
	seen string // stamp of the files last was read from, empty to ask again
	at   time.Time
}

func (c *configCache) noPrograms(ctx context.Context, h Host, root string) ([]string, error) {
	if _, here := h.(*localHost); !here {
		// The files that count depend on the environment of git, which only this device tells.
		return noPrograms(ctx, h, root)
	}
	stamp, ok := configStamp(ctx, h, root, c.last.files)
	if ok && stamp == c.seen && time.Since(c.at) < keepSettings {
		return c.last.noPrograms, nil
	}
	now, err := readConfig(ctx, h, root)
	if err != nil {
		return nil, err
	}
	c.seen = ""
	if ok && !now.lost && slices.Equal(now.files, c.last.files) { // else the stamp lacks a new one
		c.seen = stamp
	}
	c.last, c.at = now, time.Now()
	return now.noPrograms, nil
}

// maxConfig is how much of one file of the configuration a stamp holds.
const maxConfig = 1 << 20

// configStamp holds what is in the files that decide the configuration of the working tree root on this device: HEAD, on
// which a condition may depend, those of the repository, the usual global ones and more. ok is false if it cannot be told.
func configStamp(ctx context.Context, h Host, root string, more []string) (stamp string, ok bool) {
	own, common := gitDirs(ctx, h, root)
	home, err := homeDir()
	if own == "" || err != nil {
		return "", false
	}
	xdg := fsys.ParsePath(os.Getenv("XDG_CONFIG_HOME"))
	if xdg == "" {
		xdg = path.Join(home, ".config")
	}
	names := append([]string{
		path.Join(own, "HEAD"), path.Join(common, "config"), path.Join(own, "config.worktree"),
		path.Join(home, ".gitconfig"), path.Join(xdg, "git/config"), fsys.ParsePath(os.Getenv("GIT_CONFIG_GLOBAL")),
	}, more...)
	var b strings.Builder
	for _, name := range names {
		if name == "" || name == os.DevNull {
			continue
		}
		data, err := readFile(ctx, h, name, maxConfig)
		if err != nil && !errors.Is(err, fsys.ErrNotExist) || len(data) == maxConfig {
			return "", false
		}
		fmt.Fprintf(&b, "%q %t %q\n", name, err == nil, data)
	}
	return b.String(), true
}

// gitDirs returns the git folder of a working tree and the one it shares with the others of its repository, both empty if
// there is none.
func gitDirs(ctx context.Context, h Host, root string) (own, common string) {
	const longPath = 32 << 10
	own = path.Join(root, ".git")
	info, err := stat(ctx, h, own)
	if err != nil {
		return "", ""
	}
	if !info.Mode.IsDir() {
		link, err := readFile(ctx, h, own, longPath)
		to, ok := strings.CutPrefix(strings.TrimSpace(string(link)), "gitdir: ")
		if err != nil || !ok {
			return "", ""
		}
		own = from(h, root, to)
	}
	if to, err := readFile(ctx, h, path.Join(own, "commondir"), longPath); err == nil {
		return own, from(h, own, strings.TrimSpace(string(to)))
	}
	return own, own
}
