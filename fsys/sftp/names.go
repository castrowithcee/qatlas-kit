package sftp

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-kit/fsys"
)

const (
	// maxAsked is how many numbers one question for names holds.
	maxAsked = 500
	// maxNames is how many numbers are looked up in all.
	maxNames = 20_000
)

// names remembers the names of owners and groups, also that a number has none.
type names struct {
	mu            sync.Mutex
	users, groups map[int]string
}

// unknown returns the numbers in infos nobody has asked for yet.
func (n *names) unknown(infos []fsys.Info) (users, groups []int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	// By index, because a copy of an entry would also read its Link, which others write meanwhile.
	for i := range infos {
		if infos[i].NameOnly {
			continue
		}
		uid, gid := infos[i].UID, infos[i].GID
		if _, ok := n.users[uid]; !ok && !slices.Contains(users, uid) && len(users) < maxAsked {
			users = append(users, uid)
		}
		if _, ok := n.groups[gid]; !ok && !slices.Contains(groups, gid) && len(groups) < maxAsked {
			groups = append(groups, gid)
		}
	}
	return users, groups
}

func (n *names) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.users) + len(n.groups)
}

func (n *names) learn(users, groups map[int]string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.users == nil {
		n.users, n.groups = map[int]string{}, map[int]string{}
	}
	for id, name := range users {
		n.users[id] = name
	}
	for id, name := range groups {
		n.groups[id] = name
	}
}

func (n *names) fill(infos []fsys.Info) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for i := range infos {
		if !infos[i].NameOnly {
			infos[i].User, infos[i].Group = n.users[infos[i].UID], n.groups[infos[i].GID]
		}
	}
}

func (f *FS) addNames(ctx context.Context, c *conn, infos []fsys.Info) {
	f.learnNames(ctx, c, infos)
	c.names.fill(infos)
}

// learnNames asks the host for the names that are missing. Without them the numbers have to do, such as for an account
// that runs no commands.
func (f *FS) learnNames(ctx context.Context, c *conn, infos []fsys.Info) {
	users, groups := c.names.unknown(infos)
	// No honest host has so many, and without an end a list could cost any time and memory.
	if c.names.count() > maxNames || !f.Can(fsys.CanRun) {
		return
	}
	if len(users)+len(groups) == 0 {
		return
	}
	// A listing is there without the names, so nobody is asked for them.
	ctx = fsys.Quiet(ctx)
	u, g := map[int]string{}, map[int]string{}
	var userErr, groupErr error
	var both sync.WaitGroup
	both.Go(func() { userErr = f.lookUp(ctx, "passwd", "user", "uid", users, u) })
	both.Go(func() { groupErr = f.lookUp(ctx, "group", "group", "gid", groups, g) })
	both.Wait()
	if ctx.Err() == nil && !errors.Is(errors.Join(userErr, groupErr), fsys.ErrUnasked) {
		c.names.learn(u, g)
	}
}

// askNames reads the databases the way the system does: with getent, or with dscacheutil on macOS.
const askNames = `database=$1 kind=$2 number=$3; shift 3
if command -v getent >/dev/null 2>&1; then exec getent "$database" "$@"; fi
for id; do dscacheutil -q "$kind" -a "$number" "$id"; done`

func (f *FS) lookUp(ctx context.Context, database, kind, number string, ids []int, names map[int]string) error {
	if len(ids) == 0 {
		return nil
	}
	args := []string{"sh", "-c", askNames, "sh", database, kind, number}
	for _, id := range ids {
		args, names[id] = append(args, strconv.Itoa(id)), ""
	}
	var out strings.Builder
	_, err := f.Run(ctx, fsys.Command{Args: args, Stdout: &out})
	known := func(id, name string) {
		if n, err := strconv.Atoi(id); err == nil {
			if _, asked := names[n]; asked {
				names[n] = name
			}
		}
	}
	name := ""
	for line := range strings.Lines(out.String()) {
		line = strings.TrimSpace(line)
		if key, value, ok := strings.Cut(line, ": "); ok && key == "name" {
			name = value
		} else if ok && key == number {
			known(value, name)
		} else if cols := strings.Split(line, ":"); len(cols) > 2 {
			known(cols[2], cols[0])
		}
	}
	return err
}
