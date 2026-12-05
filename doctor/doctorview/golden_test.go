package doctorview

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("view differs from %s:\ngot:\n%s\nwant:\n%s", golden, got, want)
	}
}

// goldenView is the view over the fake after its first run, with a key table in the character set of st.
func goldenView(t *testing.T, st tui.Styles, lang i18n.Lang) *View {
	t.Helper()
	f := newFake()
	keys := keymap(t, st.Charset())
	v, err := New(Spec{Keys: exampleKeys(), Check: f.check, Repair: f.repair}, keys, translator(t, lang, keys))
	if err != nil {
		t.Fatal(err)
	}
	run(t, v, v.Run())
	return v
}

// The goldens fix the look of the view, of the question of a repair and of the result of a repair byte for
// byte, in English and German. Run with -update to rewrite them.
func TestGoldenViews(t *testing.T) {
	for _, tt := range []struct {
		name, look    string
		lang          i18n.Lang
		width, height int
		state         string
	}{
		{"view.wide.golden", "plain", i18n.English, 100, 24, ""},
		{"view.wide.de.golden", "plain", i18n.German, 100, 24, ""},
		{"view.wide.dark.golden", "dark", i18n.English, 100, 24, ""},
		{"view.narrow.golden", "plain", i18n.English, 40, 24, ""},
		{"view.narrow.de.golden", "plain", i18n.German, 40, 24, ""},
		{"confirm.wide.golden", "plain", i18n.English, 100, 24, "confirm"},
		{"confirm.wide.de.golden", "plain", i18n.German, 100, 24, "confirm"},
		{"confirm.wide.dark.golden", "dark", i18n.English, 100, 24, "confirm"},
		{"repaired.wide.golden", "plain", i18n.English, 100, 24, "repaired"},
		{"repaired.wide.de.golden", "plain", i18n.German, 100, 24, "repaired"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := looks(t)[tt.look]
			v := goldenView(t, st, tt.lang)
			switch tt.state {
			case "confirm":
				v.Update(press("F"))
				screen, _ := v.View(st, tt.width, tt.height)
				out, _, ok := v.ModalOverlay(st, screen, tt.width, tt.height, tui.Rect{Width: tt.width, Height: tt.height})
				if !ok {
					t.Fatal("the question does not fit")
				}
				checkGolden(t, tt.name, out+"\n")
				return
			case "repaired":
				v.Update(press("F"))
				cmd, _ := v.Update(press("y"))
				run(t, v, cmd)
			}
			out, _ := v.View(st, tt.width, tt.height)
			checkGolden(t, tt.name, out+"\n")
		})
	}
}
