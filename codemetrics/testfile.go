package codemetrics

import (
	"path"
	"slices"
	"strings"
)

// testRule names the files of one language that hold tests. A file is a test file when one part matches.
type testRule struct {
	// prefix is matched against the file name, suffix against the name without its extension.
	prefix, suffix []string
	// infix must occur in the file name.
	infix []string
	// dir is a folder name anywhere above the file.
	dir []string
}

func (r testRule) match(rel string) bool {
	base := path.Base(rel)
	stem := strings.TrimSuffix(base, path.Ext(base))
	has := func(list []string, ok func(string) bool) bool { return slices.ContainsFunc(list, ok) }
	return has(r.prefix, func(p string) bool { return strings.HasPrefix(base, p) }) ||
		has(r.suffix, func(p string) bool { return strings.HasSuffix(stem, p) }) ||
		has(r.infix, func(p string) bool { return strings.Contains(base, p) }) ||
		has(r.dir, func(d string) bool { return slices.Contains(strings.Split(path.Dir(rel), "/"), d) })
}
