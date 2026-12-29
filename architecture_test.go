package kit

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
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
		{Rule: "literals", File: "snippets/source.go", Item: "qat" + "las", Reason: "the file that marks a source of snippets is part of a format several programs share"},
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
			Name:  "logos",
			Files: archtest.Files{Under: []string{"."}, Except: []string{"cmd/tuidemo", "tui/logos"}},
			Check: archtest.ForbidImports("tui/logos/..."),
			Hint:  "the logos are a package of their own, so a program carries them only if its application imports them",
		},
		{
			Name:  "files in tui",
			Files: archtest.Files{Under: []string{"tui"}, Except: []string{"tui/icons", "tui/logos"}},
			Check: archtest.ForbidImportPaths(archtest.Exact("embed")),
			Hint:  "every application with a terminal user interface would carry the files",
		},
	}, nil)
}

// A program with the terminal user interface and the general icons carries no logo: nothing it needs imports the logos.
func TestProgramWithGeneralIconsCarriesNoLogo(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "./tui", "./tui/icons").Output()
	if err != nil {
		t.Fatal(err)
	}
	deps := string(out)
	if !strings.Contains(deps, "/tui/icons\n") {
		t.Fatalf("the icons are not among the dependencies:\n%s", deps)
	}
	if strings.Contains(deps, "/tui/logos") {
		t.Errorf("the logos are among the dependencies:\n%s", deps)
	}
}

// Only the way over SFTP needs its library, so no other package of the module imports it.
func TestOnlyTheWayOverSFTPImportsItsLibrary(t *testing.T) {
	archtest.Check(t, os.DirFS("."), []archtest.Rule{{
		Name:  "sftp",
		Files: archtest.Files{Under: []string{"."}, Except: []string{"fsys/sftp"}, Tests: archtest.WithTests},
		Check: archtest.ForbidImportPaths(archtest.Pattern(regexp.MustCompile(`^github\.com/(pkg/sftp|kr/fs)(/|$)`))),
		Hint:  "reach a host through fsys; only its way over SFTP uses the library",
	}}, nil)
}

func TestServersImportNoTerminalPackages(t *testing.T) {
	archtest.Check(t, os.DirFS("."), []archtest.Rule{{
		Name:  "web",
		Files: archtest.Files{Under: []string{"web", "preview", "internal/loopback"}, Tests: archtest.WithTests},
		Check: archtest.ForbidImports("tui/...", "uiprefs/...", "highlight/..."),
		Hint:  "a web server must not pull the terminal user interface into the application",
	}}, nil)
}
