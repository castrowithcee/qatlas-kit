package kit

import (
	"os"
	"regexp"
	"testing"

	"github.com/castrowithcee/qatlas-kit/archtest"
)

func TestTechnicalNamesAreApplicationOwned(t *testing.T) {
	forbidden := archtest.Pattern(regexp.MustCompile("(?i)(" + "qat" + "las|" + "cr" + "ew|" + "sys" + "min)"))
	module := archtest.Files{Under: []string{"."}, Tests: archtest.WithTests}
	const hint = "names, prefixes, paths, keys and labels come from the application"
	archtest.Check(t, os.DirFS("."), []archtest.Rule{
		{Name: "identifiers", Files: module, Check: archtest.ForbidIdentifiers(forbidden), Hint: hint},
		{Name: "literals", Files: module, Check: archtest.ForbidLiterals(forbidden), Hint: hint},
		{Name: "imports", Files: module, Check: archtest.ForbidImportPaths(forbidden), Hint: hint},
	}, []archtest.Exception{{
		Rule: "literals", File: "tui/themes_builtin_hand.go", Item: "qat" + "las",
		Reason: "the built-in theme of the kit carries the name of the product series the kit belongs to; the name is spelled out once, as a constant",
	}})
}

func TestWebImportsNoTerminalPackages(t *testing.T) {
	archtest.Check(t, os.DirFS("."), []archtest.Rule{{
		Name:  "web",
		Files: archtest.Files{Under: []string{"web"}, Tests: archtest.WithTests},
		Check: archtest.ForbidImports("tui/...", "uiprefs/...", "highlight/..."),
		Hint:  "a web server must not pull the terminal user interface into the application",
	}}, nil)
}
