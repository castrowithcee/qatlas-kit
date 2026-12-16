// Package logos is a set of logos of widespread services for a terminal user interface, with the pictures built into
// the program. An application hands All to tui.NewIcons, next to the general icons if it has them, and names a logo by
// its constant wherever the tui package takes an IconName:
//
//	set, err := tui.NewIcons(tui.IconsSpec{Icons: icons.General(), Own: logos.All(), Environ: os.Environ()})
//	line := styles.Icon(logos.GitHub) + " GitHub"
//
// The package stands apart from tui and from tui/icons, so a program that does not import it carries none of the
// logos. A logo is a trademark of its owner. It names the service a tool connects to and says nothing of a tie to
// the owner or of an endorsement, so a tool shows the name of the service next to it and does not use the logo as its
// own sign.
//
// A logo has a picture and no symbol, because no character stands for a brand. A terminal that draws pictures shows
// the picture, scaled from 128 pixels, in its own colours. Elsewhere only the name stands, which the application
// writes, and with icons set to a Nerd Font the glyph of Nerd Fonts 3 where the font has one (GitHub and Telegram).
// Block graphics never stand in.
//
// The logos by their names:
//
//   - Code and chat: GitHub, Telegram
//   - Work: Todoist, n8n, BookStack, Make, SeaTable
//   - Business: Lexware
//   - Web: Matomo, Infomaniak
//
// GitHub has its dark form on a light ground and its light form on a dark one. Make is black on a light and white on a
// dark ground. Infomaniak has one colour, that of the text around it. The others keep their colours on both.
//
// # Always enforced
//
// All returns new values on every call, so a change to them reaches no one else. tui.NewIcons checks them like the
// icons of an application: each picture is a square PNG with the sizes and colours its kind needs.
//
// # Options
//
// The package has no option of its own. An application leaves a logo out by filtering the slice of All, or replaces
// one through tui.IconsSpec.Own.
//
// # Terms of the marks
//
// The license of the pictures does not cover the marks of the services, which follow the guidelines of their owners.
// A tool that shows a logo keeps these terms itself:
//
//   - Make: at least 96 pixels wide, with clear space around it and only black or white. The set keeps the colours; an
//     icon in a line is smaller, so a tool that shows it there decides whether that fits the guideline.
//   - Matomo: no suggestion that the tool is approved by, sponsored by or affiliated with Matomo.
//   - GitHub: only to say that the tool works with GitHub, never as the sign of the tool.
//   - Telegram: people must understand that the tool does not represent Telegram officially.
//   - Lexware: the owner releases its logo for work and reporting about Lexware, so a tool asks the owner if its use
//     is not that.
//
// THIRD_PARTY_NOTICES.md of the module names the source, license and result of the check for every logo.
package logos
