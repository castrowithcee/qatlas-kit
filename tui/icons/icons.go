package icons

import (
	"embed"

	"github.com/castrowithcee/qatlas-kit/tui"
)

// The pictures are scaled from the originals in svg and reduced to their opacity; their source is in
// THIRD_PARTY_NOTICES.md.
//
//go:embed png
var files embed.FS

// The names of the icons.
const (
	ClipboardList tui.IconName = "clipboard-list"
	Diamond       tui.IconName = "diamond"
	Edit          tui.IconName = "edit"
	Eye           tui.IconName = "eye"
	File          tui.IconName = "file"
	Folder        tui.IconName = "folder"
	Help          tui.IconName = "help"
	Home          tui.IconName = "home"
	List          tui.IconName = "list"
	Message       tui.IconName = "message"
	Search        tui.IconName = "search"
	Settings      tui.IconName = "settings"
	Success       tui.IconName = "success"
	Warning       tui.IconName = "warning"
	Window        tui.IconName = "window"
)

// General is the set of general icons, for tui.IconsSpec.Icons.
func General() []tui.Icon {
	icon := func(name tui.IconName, file string, role tui.PaletteRole, outline, boxed, filled, nerd string) tui.Icon {
		// A file that is missing leaves the picture empty, which a test rules out.
		pic, _ := files.ReadFile("png/" + file + ".png")
		return tui.Icon{Name: name, Symbol: outline, Boxes: boxed, Filled: filled, NerdFont: nerd, Role: role,
			Picture: tui.Picture{Mono: pic}}
	}
	dim := func(p tui.Palette) tui.Color { return p.TextDim }
	return []tui.Icon{
		icon(Home, "home", tui.RoleAccent, "⌂", "⍓", "☗", ""),
		icon(Window, "app-window", tui.RoleBrand(0), "◫", "⎕", "⬒", ""),
		icon(Settings, "settings", dim, "✲", "⌹", "✱", ""),
		icon(Message, "message", tui.RoleBrand(1), "❏", "⍞", "❝", ""),
		icon(Help, "help-circle", tui.RoleAccent, "⍰", "⍰", "?", ""),
		icon(List, "list", tui.RoleBrand(6), "≣", "⌸", "≣", ""),
		icon(Edit, "edit", tui.RoleBrand(3), "✎", "⍁", "✎", ""),
		icon(ClipboardList, "clipboard-list", tui.RoleBrand(4), "⊡", "⌻", "◪", ""),
		icon(Eye, "eye", tui.RoleBrand(5), "⌾", "⌼", "◉", ""),
		icon(Diamond, "diamond", tui.RoleAccent, "◊", "⌺", "❖", ""),
		icon(Folder, "folder", tui.RoleBrand(2), "▱", "⍈", "▰", ""),
		icon(File, "file", nil, "▯", "⌷", "▮", ""),
		icon(Search, "search", tui.RoleAccent, "⌕", "⌕", "⌕", ""),
		icon(Warning, "alert-triangle", tui.RoleWarn, "◬", "⍍", "◭", ""),
		icon(Success, "circle-check", tui.RoleOK, "✓", "✓", "✓", ""),
	}
}
