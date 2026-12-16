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
	}, []archtest.Exception{
		{Rule: "literals", File: "tui/suggestedkeys_test.go", Item: "qat" + "las", Reason: "the path of the guide in this repository"},
	})
}

// The pictures of the icons reach only a program that imports them itself, so no other package of the module does.
func TestOnlyTheApplicationImportsThePictures(t *testing.T) {
	archtest.Check(t, os.DirFS("."), []archtest.Rule{
		{
			Name:  "pictures",
			Files: archtest.Files{Under: []string{"."}, Except: []string{"cmd/tuidemo", "tui/icons"}},
			Check: archtest.ForbidImports("tui/icons/..."),
			Hint:  "take the icons as values; the application imports their package",
		},
		{
			Name:  "files in tui",
			Files: archtest.Files{Under: []string{"tui"}, Except: []string{"tui/icons"}},
			Check: archtest.ForbidImportPaths(archtest.Exact("embed")),
			Hint:  "every application with a terminal user interface would carry the files",
		},
	}, nil)
}

func TestWebImportsNoTerminalPackages(t *testing.T) {
	archtest.Check(t, os.DirFS("."), []archtest.Rule{{
		Name:  "web",
		Files: archtest.Files{Under: []string{"web"}, Tests: archtest.WithTests},
		Check: archtest.ForbidImports("tui/...", "uiprefs/...", "highlight/..."),
		Hint:  "a web server must not pull the terminal user interface into the application",
	}}, nil)
}
