// Package icons is the icon set of the kit for a terminal user interface, with the pictures built into the program. An
// application hands General to tui.NewIcons and names an icon by its constant wherever the tui package takes an
// IconName:
//
//	set, err := tui.NewIcons(tui.IconsSpec{Icons: icons.General(), Own: own, Environ: os.Environ()})
//	area := tui.Area{ID: "start", Title: titleStart, IconName: icons.Home}
//
// The package stands apart from tui, so a program that does not import it carries none of the pictures. How an icon is
// drawn, as a picture, a Nerd Font glyph or a symbol, is the contract of tui.Icons.
//
// Every icon has a picture in one colour, which takes the colour of its text, a glyph of Nerd Fonts 3 and a symbol in
// each of the three symbol sets. A symbol is one cell wide in every terminal and has no emoji form.
//
// The icons by their names:
//
//   - Interface: Home, Window, Settings, List, ClipboardList, Edit, Search, Eye
//   - Content: File, Folder, Message, Diamond
//   - State: Help, Warning, Success
//
// # Always enforced
//
// General returns new values on every call, so a change to them reaches no one else. tui.NewIcons checks them like the
// icons of an application.
//
// # Options
//
// The package has no option of its own. An application changes the Role of an icon in the slice of General, or replaces
// the whole icon through tui.IconsSpec.Own.
package icons
