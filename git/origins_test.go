package git_test

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/git"
)

func TestPlaceOf(t *testing.T) {
	const want = "example.com/group/tool"
	for _, same := range []string{"git@example.com:group/tool.git", "ssh://git@example.com:2222/group/tool",
		"https://example.com/group/Tool.git/", "https://me:pw@" + "example.com:8443/group/tool"} {
		if got := git.PlaceOf(same); got != want {
			t.Errorf("%s is at %q", same, got)
		}
	}
	for _, none := range []string{"", "/srv/tool", "file:///srv/tool", "ext::sh"} {
		if got := git.PlaceOf(none); got != "" {
			t.Errorf("%q is at %q", none, got)
		}
	}
}

func TestOrigins(t *testing.T) {
	eachHost(t, func(t *testing.T, h git.Host) {
		home := isolate(t)
		gitIn(t, home, "init", "-q", "all/one")
		for dir, address := range map[string]string{"all/one": "https://token@example.com/one", "all/group/two": "git@example.com:two.git",
			"else where": "ssh://git@example.com/three", "unasked": "https://example.com/four", "all/none": ""} {
			if dir != "all/one" {
				gitIn(t, home, "init", "-q", dir)
			}
			if address != "" {
				gitIn(t, filepath.Join(home, dir), "remote", "add", "origin", address)
			}
		}
		at := path(home)
		got, err := git.Origins(t.Context(), h, at+"/all", []string{at + "/else where", at + "/gone"})
		want := []string{"example.com/one", "example.com/three", "example.com/two"}
		if err != nil || !slices.Equal(slices.Sorted(maps.Keys(got)), want) {
			t.Errorf("got %v, %v", got, err)
		}
		if got, err := git.Origins(t.Context(), h, at+"/gone", nil); err != nil || len(got) != 0 {
			t.Errorf("got %v, %v", got, err)
		}
	})
}
