package git

import (
	"bytes"
	"context"
	"net/url"
	"path"
	"slices"
	"strings"
)

// Origins are the places, see PlaceOf, that the repositories dirs and those one or two folders below the folder below
// come from. Hidden folders and links below it are left out. It reads their configuration alone, without the files it
// includes, and runs nothing they name. A folder that holds no repository or cannot be read counts for nothing.
func Origins(ctx context.Context, h Host, below string, dirs []string) (map[string]bool, error) {
	dirs = slices.Clone(dirs)
	level := []string{below}
	for range 2 {
		var next []string
		for _, dir := range level {
			held, _ := entries(ctx, h, dir)
			for name, info := range held {
				if info.Mode.IsDir() && !strings.HasPrefix(name, ".") {
					next = append(next, path.Join(dir, name))
				}
			}
		}
		dirs, level = append(dirs, next...), next
	}
	places := map[string]bool{}
	for _, dir := range dirs {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		if info, err := stat(ctx, h, path.Join(dir, ".git/config")); err != nil || !info.Mode.IsRegular() {
			continue
		}
		var out bytes.Buffer
		// The exit code says no more than the output: 1 is a repository without a remote.
		if _, err := look(ctx, h, dir, &out, "config", "--file", ".git/config", "--get-regexp", `^remote\..*\.url$`); err != nil {
			return nil, err
		}
		for line := range strings.Lines(out.String()) {
			line = strings.TrimRight(line, "\r\n")
			// The name of a remote may hold a space, but an address that someone clones from does not.
			if place := PlaceOf(line[strings.LastIndexByte(line, ' ')+1:]); place != "" {
				places[place] = true
			}
		}
	}
	return places, nil
}

// PlaceOf is the host and the path an address names, in lower case and the same for every way to the same repository. A
// user name or password in it does not count. It is empty for an address of a form ParseSource does not take.
func PlaceOf(address string) string {
	// A configuration may hold what ParseSource refuses to clone with.
	if u, err := url.Parse(address); err == nil && u.User != nil && (u.Scheme == "https" || u.Scheme == "ssh") {
		u.User = nil
		address = u.String()
	}
	s, err := ParseSource(address)
	if err != nil {
		return ""
	}
	host, at := "", ""
	if m := shortForm.FindStringSubmatch(s.URL); m != nil && !strings.Contains(s.URL, "://") {
		host, at = m[1], m[2]
	} else if u, err := url.Parse(s.URL); err == nil {
		host, at = u.Hostname(), u.Path
	}
	at = strings.TrimSuffix(strings.Trim(at, "/"), ".git")
	return strings.ToLower(strings.Trim(host, "[]") + "/" + at)
}
