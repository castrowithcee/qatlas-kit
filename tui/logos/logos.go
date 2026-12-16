package logos

import (
	"embed"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// The pictures are scaled from the originals in svg; their sources are in THIRD_PARTY_NOTICES.md.
//
//go:embed png
var files embed.FS

// The names of the logos.
const (
	BookStack  tui.IconName = "bookstack"
	GitHub     tui.IconName = "github"
	Infomaniak tui.IconName = "infomaniak"
	Lexware    tui.IconName = "lexware"
	Make       tui.IconName = "make"
	Matomo     tui.IconName = "matomo"
	N8n        tui.IconName = "n8n"
	SeaTable   tui.IconName = "seatable"
	Telegram   tui.IconName = "telegram"
	Todoist    tui.IconName = "todoist"
)

// All is the set of logos, for tui.IconsSpec.Own or tui.IconsSpec.Icons.
func All() []tui.Icon {
	read := func(file string) []byte {
		// A file that is missing leaves the picture empty, which a test rules out.
		pic, _ := files.ReadFile("png/" + file + ".png")
		return pic
	}
	// colored keeps its colours on a light and on a dark ground; dark is the file for the dark ground, if there is one.
	colored := func(name tui.IconName, nerd, light, dark string) tui.Icon {
		if dark == "" {
			dark = light
		}
		return tui.Icon{Name: name, NerdFont: nerd, Picture: tui.Picture{OnLight: read(light), OnDark: read(dark)}}
	}
	return []tui.Icon{
		colored(GitHub, "", "github", "github-light"),
		colored(Telegram, "", "telegram", ""),
		colored(Todoist, "", "todoist", ""),
		colored(N8n, "", "n8n", ""),
		colored(BookStack, "", "bookstack", ""),
		colored(Matomo, "", "matomo", ""),
		{Name: Infomaniak, Picture: tui.Picture{Mono: read("infomaniak")}},
		colored(Make, "", "make-black", "make-white"),
		colored(Lexware, "", "lexware", ""),
		colored(SeaTable, "", "seatable", ""),
	}
}
