package git_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/git"
)

func TestParseSource(t *testing.T) {
	for typed, want := range map[string]git.Source{
		"https://example.com/group/tool.git":      {URL: "https://example.com/group/tool.git", Name: "tool"},
		" https://example.com:8443/tool/ ":        {URL: "https://example.com:8443/tool/", Name: "tool"},
		"https://example.com/tool/.git":           {URL: "https://example.com/tool/.git", Name: "tool"},
		"https://me@example.com/org/_git/tool":    {URL: "https://example.com/org/_git/tool", Name: "tool", Login: true},
		"ssh://git@example.com:2222/~me/tool.git": {URL: "ssh://git@example.com:2222/~me/tool.git", Name: "tool"},
		"ssh://example.com/srv/a%20b":             {URL: "ssh://example.com/srv/a%20b", Name: "a%20b"},
		"git@example.com:group/tool.git":          {URL: "git@example.com:group/tool.git", Name: "tool"},
		"git@[2001:db8::1]:/srv/tool":             {URL: "git@[2001:db8::1]:/srv/tool", Name: "tool"},
		"git@example.com:tool.git":                {URL: "git@example.com:tool.git", Name: "tool"},
	} {
		if got, err := git.ParseSource(typed); err != nil || got != want {
			t.Errorf("%q gives %+v, %v", typed, got, err)
		}
	}
}

func TestParseSourceRefuses(t *testing.T) {
	for typed, want := range map[string]error{
		"": git.ErrSource, "tool": git.ErrSource, "/srv/tool": git.ErrSource, "../tool": git.ErrSource,
		"ext::sh -c id": git.ErrSource, "ext::id": git.ErrSource, "fd::7": git.ErrSource, "git@ext::id": git.ErrSource,
		"ext::https://example.com/a": git.ErrSource, "ext://example.com/a": git.ErrSource,
		"http://example.com/a": git.ErrSource, "git://example.com/a": git.ErrSource, "file:///srv/a": git.ErrSource,
		"--upload-pack=id": git.ErrSource, "-a@example.com:tool": git.ErrSource, "git@-oProxyCommand=id:tool": git.ErrSource,
		"git@example.com:-tool": git.ErrSource, "ssh://-oProxyCommand=id/a": git.ErrSource, "ssh://-a@example.com/a": git.ErrSource,
		"https://-example.com/a": git.ErrSource, "https://example.com": git.ErrSource, "https://example.com/": git.ErrSource,
		"https:///a": git.ErrSource, "https:example.com/a": git.ErrSource, "https://example.com/a b": git.ErrSource,
		"git@example.com:a\nb": git.ErrSource, "example.com:tool": git.ErrSource,
		"https://example.com/a?token=1": git.ErrSourceExtra, "https://example.com/a#b": git.ErrSourceExtra,
		"https://me:hidden@example.com/a": git.ErrSourcePassword, "https://:hidden@example.com/a": git.ErrSourcePassword,
		"ssh://git:hidden@example.com/a": git.ErrSourcePassword,
	} {
		got, err := git.ParseSource(typed)
		if !errors.Is(err, want) || got != (git.Source{}) {
			t.Errorf("%q gives %+v, %v", typed, got, err)
		}
		if err != nil && strings.Contains(err.Error(), "hidden") {
			t.Errorf("the error repeats a password: %v", err)
		}
	}
}
