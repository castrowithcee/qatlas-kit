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

// Group is icons that belong together, such as the files or the security icons.
type Group struct {
	// Name is a short English title.
	Name  string
	Icons []tui.Icon
}

// General is the set of general icons, for tui.IconsSpec.Icons: the icons of every group, in the order of Groups.
func General() []tui.Icon {
	var all []tui.Icon
	for _, group := range Groups() {
		all = append(all, group.Icons...)
	}
	return all
}

// Groups is the general icon set by subject. Every icon is in exactly one group.
func Groups() []Group {
	icon := func(name tui.IconName, file string, role tui.PaletteRole, outline, boxed, filled, nerd string) tui.Icon {
		// A file that is missing leaves the picture empty, which a test rules out.
		pic, _ := files.ReadFile("png/" + file + ".png")
		return tui.Icon{Name: name, Symbol: outline, Boxes: boxed, Filled: filled, NerdFont: nerd, Role: role,
			Picture: tui.Picture{Mono: pic}}
	}
	// plain is an icon in the colour of the text, which has the outline symbol only where one carries its meaning.
	plain := func(name tui.IconName, file, symbol, nerd string) tui.Icon {
		return icon(name, file, nil, symbol, "", "", nerd)
	}
	dim := func(p tui.Palette) tui.Color { return p.TextDim }
	return []Group{
		{Name: "Interface", Icons: []tui.Icon{
			icon(Home, "home", tui.RoleAccent, "\u2302", "\u2353", "\u2617", "\uf015"),
			icon(Window, "app-window", tui.RoleBrand(0), "\u25eb", "\u2395", "\u2b12", "\uf2d0"),
			icon(List, "list", tui.RoleBrand(6), "\u2263", "\u2338", "\u2263", "\uf0ca"),
			icon(Search, "search", tui.RoleAccent, "\u2315", "\u2315", "\u2315", "\uf002"),
			icon(Eye, "eye", tui.RoleBrand(5), "\u233e", "\u233c", "\u25c9", "\uf06e"),
			icon(Diamond, "diamond", tui.RoleAccent, "\u25ca", "\u233a", "\u2756", "\U000f01c8"),
			plain(Menu, "menu-2", "", "\U000f035c"),
			plain(Apps, "apps", "", "\U000f003b"),
			plain(Dashboard, "dashboard", "", "\U000f056e"),
			plain(LayoutDashboard, "layout-dashboard", "", "\U000f0843"),
			plain(LayoutGrid, "layout-grid", "\u229e", "\U000f0570"),
			plain(LayoutList, "layout-list", "", "\U000f0572"),
			plain(LayoutKanban, "layout-kanban", "", "\U000f056d"),
			plain(LayoutSidebar, "layout-sidebar", "", "\U000f10aa"),
			plain(Filter, "filter", "", "\U000f0232"),
			plain(SortAscending, "sort-ascending-2", "\u25b4", "\U000f04bc"),
			plain(SortDescending, "sort-descending-2", "\u25be", "\U000f04bd"),
			plain(Link, "link", "", "\U000f0337"),
			plain(ExternalLink, "external-link", "\u21d7", "\U000f03cc"),
			plain(Pin, "pin", "", "\U000f0403"),
			plain(Bookmark, "bookmark", "", "\U000f00c0"),
			plain(Star, "star", "\u2729", "\U000f04ce"),
			plain(Heart, "heart", "\u2765", "\U000f02d1"),
			plain(Tag, "tag", "", "\U000f04f9"),
			plain(Tags, "tags", "", "\U000f04fb"),
			plain(Category, "category", "", "\U000f0831"),
			plain(Stack, "stack-2", "", "\U000f0328"),
			plain(Browser, "browser", "", "\U000f0614"),
		}},
		{Name: "Actions", Icons: []tui.Icon{
			icon(Edit, "edit", tui.RoleBrand(3), "\u270e", "\u2341", "\u270e", "\uf044"),
			plain(Plus, "plus", "+", "\U000f0415"),
			plain(Check, "check", "", "\U000f012c"),
			plain(Cross, "x", "\u2715", "\U000f0156"),
			plain(Trash, "trash", "", "\U000f0a79"),
			plain(Copy, "copy", "\u2750", "\U000f018f"),
			plain(Pencil, "pencil", "\u2710", "\U000f03eb"),
			plain(Download, "download", "\u21e9", "\U000f01da"),
			plain(Send, "send", "\u27a4", "\U000f048a"),
			plain(Replace, "replace", "", "\U000f06d4"),
			plain(Exchange, "exchange", "\u21c4", "\U000f04e1"),
			plain(Archive, "archive", "", "\U000f003c"),
			plain(Share, "share-3", "", "\U000f0496"),
			plain(ZoomIn, "zoom-in", "", "\U000f034b"),
			plain(ZoomOut, "zoom-out", "", "\U000f034a"),
			plain(Wand, "wand", "", "\U000f0068"),
		}},
		{Name: "State", Icons: []tui.Icon{
			icon(Help, "help-circle", tui.RoleAccent, "\u2370", "\u2370", "?", "\uf059"),
			icon(Warning, "alert-triangle", tui.RoleWarn, "\u25ec", "\u234d", "\u25ed", "\uf071"),
			icon(Success, "circle-check", tui.RoleOK, "\u2713", "\u2713", "\u2713", "\uf058"),
			plain(Info, "info-circle", "", "\U000f02fc"),
			plain(Alert, "alert-circle", "", "\U000f0028"),
			plain(CircleCross, "circle-x", "\u2297", "\U000f0159"),
			plain(CircleMinus, "circle-minus", "\u2296", "\U000f0376"),
			plain(CirclePlus, "circle-plus", "", "\U000f0417"),
			plain(CircleDot, "circle-dot", "\u229a", "\U000f043e"),
			plain(Forbidden, "forbid", "\u2298", "\U000f073a"),
			plain(Bell, "bell", "", "\U000f009a"),
			plain(BellRinging, "bell-ringing", "", "\U000f009e"),
			plain(Hourglass, "hourglass", "", "\U000f051f"),
			plain(Flag, "flag", "\u2691", "\U000f023b"),
			plain(Lightbulb, "bulb", "", "\U000f0335"),
			plain(Bolt, "bolt", "\u21af", "\U000f140b"),
		}},
		{Name: "Flow", Icons: []tui.Icon{
			plain(Play, "player-play", "\u25ba", "\U000f040a"),
			plain(Pause, "player-pause", "", "\U000f03e4"),
			plain(Stop, "player-stop", "", "\U000f04db"),
			plain(Record, "player-record", "", "\U000f044a"),
			plain(SkipBack, "player-skip-back", "", "\U000f04ae"),
			plain(SkipForward, "player-skip-forward", "", "\U000f04ad"),
			plain(Timeline, "timeline-event", "", "\U000f11fb"),
			plain(Automation, "settings-automation", "", "\U000f11dd"),
		}},
		{Name: "Files", Icons: []tui.Icon{
			icon(File, "file", nil, "\u25af", "\u2337", "\u25ae", "\uf15b"),
			icon(Folder, "folder", tui.RoleBrand(2), "\u25b1", "\u2348", "\u25b0", "\uf07b"),
			icon(ClipboardList, "clipboard-list", tui.RoleBrand(4), "\u22a1", "\u233b", "\u25ea", "\uf46d"),
			plain(FolderOpen, "folder-open", "", "\U000f0770"),
			plain(Folders, "folders", "", "\U000f0253"),
			plain(Files, "files", "", "\U000f0222"),
			plain(FileText, "file-text", "", "\U000f0219"),
			plain(FileCode, "file-code", "", "\U000f022e"),
			plain(FileCheck, "file-check", "", "\U000f0216"),
			plain(FileAlert, "file-alert", "", "\U000f0a4b"),
			plain(FileDiff, "file-diff", "", "\U000f08aa"),
			plain(FileDownload, "file-download", "", "\U000f0965"),
			plain(FileUpload, "file-upload", "", "\U000f0a4d"),
			plain(FileSpreadsheet, "file-spreadsheet", "", "\U000f0c7e"),
			plain(FileSettings, "file-settings", "", "\U000f107b"),
			plain(Clipboard, "clipboard", "", "\U000f0147"),
			plain(ClipboardCheck, "clipboard-check", "", "\U000f014e"),
			plain(Notes, "notes", "", "\U000f039e"),
			plain(Book, "book", "", "\U000f00ba"),
			plain(Photo, "photo", "", "\U000f02e9"),
			plain(Video, "video", "", "\U000f0567"),
		}},
		{Name: "System", Icons: []tui.Icon{
			icon(Settings, "settings", dim, "\u2732", "\u2339", "\u2731", "\uf013"),
			plain(Server, "server", "", "\U000f048b"),
			plain(Database, "database", "", "\U000f01bc"),
			plain(Desktop, "device-desktop", "", "\U000f0379"),
			plain(Mobile, "device-mobile", "", "\U000f011c"),
			plain(Tablet, "device-tablet", "", "\U000f04f6"),
			plain(Floppy, "device-floppy", "", "\U000f0193"),
			plain(Usb, "device-usb", "", "\U000f0553"),
			plain(Terminal, "terminal-2", "", "\U000f018d"),
			plain(Container, "container", "", "\uf4b7"),
			plain(Package, "package", "", "\U000f03d6"),
			plain(Box, "box", "", "\U000f01a7"),
			plain(Cloud, "cloud", "", "\U000f015f"),
			plain(CloudComputing, "cloud-computing", "", "\U000f07b5"),
			plain(CloudConnection, "cloud-data-connection", "", "\U000f063f"),
			plain(Globe, "world", "", "\U000f01e7"),
			plain(Sitemap, "sitemap", "", "\U000f04aa"),
			plain(Gauge, "gauge", "", "\U000f029a"),
			plain(Temperature, "temperature", "", "\U000f050f"),
			plain(Bug, "bug", "", "\U000f00e4"),
			plain(Code, "code-circle", "", "\U000f10d6"),
			plain(Puzzle, "puzzle", "", "\U000f0431"),
			plain(Tool, "tool", "", "\U000f05b7"),
			plain(Versions, "versions", "", "\U000f062c"),
		}},
		{Name: "Security", Icons: []tui.Icon{
			plain(Lock, "lock", "", "\U000f033e"),
			plain(Key, "key", "", "\U000f0306"),
			plain(Shield, "shield", "", "\U000f0498"),
			plain(ShieldCheck, "shield-check", "", "\U000f0565"),
			plain(ShieldLock, "shield-lock", "", "\U000f099d"),
			plain(Vault, "vault", "", "\U000f0a6a"),
			plain(Badge, "id-badge", "", "\U000f0da7"),
		}},
		{Name: "Communication", Icons: []tui.Icon{
			icon(Message, "message", tui.RoleBrand(1), "\u274f", "\u235e", "\u275d", "\uf27a"),
			plain(User, "user", "", "\U000f0004"),
			plain(Chat, "message-circle", "", "\U000f0b79"),
			plain(Messages, "messages", "", "\U000f028c"),
			plain(Mail, "mail", "", "\U000f01ee"),
			plain(MailOpened, "mail-opened", "", "\U000f01ef"),
			plain(Inbox, "inbox", "", "\U000f0687"),
			plain(Phone, "phone", "\u2706", "\U000f03f2"),
			plain(Microphone, "microphone", "", "\U000f036c"),
			plain(Headset, "headset", "", "\U000f02ce"),
		}},
		{Name: "Time and data", Icons: []tui.Icon{
			plain(Calendar, "calendar", "", "\U000f00ed"),
			plain(CalendarEvent, "calendar-event", "", "\U000f00ef"),
			plain(Clock, "clock", "", "\U000f0954"),
			plain(Alarm, "alarm", "", "\U000f0020"),
			plain(ChartPie, "chart-pie", "\u25d4", "\U000f012b"),
			plain(ChartDonut, "chart-donut", "", "\U000f07af"),
			plain(ChartArea, "chart-area-line", "", "\U000f0127"),
			plain(ChartScatter, "chart-dots", "", "\U000f0e92"),
			plain(Report, "report-analytics", "", "\U000f041f"),
			plain(Table, "table", "", "\U000f04eb"),
			plain(Calculator, "calculator", "", "\U000f00ec"),
			plain(Target, "target", "\u2316", "\U000f04fe"),
		}},
		{Name: "Business and places", Icons: []tui.Icon{
			plain(Briefcase, "briefcase", "", "\U000f00d6"),
			plain(CreditCard, "credit-card", "", "\U000f0fef"),
			plain(Coin, "coin-euro", "", "\U000f01ad"),
			plain(Receipt, "receipt", "", "\U000f0449"),
			plain(Cart, "shopping-cart", "", "\U000f0110"),
			plain(Truck, "truck", "", "\U000f053d"),
			plain(Ticket, "ticket", "", "\U000f0516"),
			plain(Gift, "gift", "", "\U000f0e44"),
			plain(Map, "map", "", "\U000f034d"),
			plain(Location, "map-pin", "", "\U000f034e"),
			plain(Compass, "compass", "", "\U000f018b"),
			plain(Trophy, "trophy", "", "\U000f0538"),
		}},
		{Name: "Environment", Icons: []tui.Icon{
			plain(Sun, "sun", "\u263c", "\U000f05a8"),
			plain(Moon, "moon", "\u263e", "\U000f0f65"),
			plain(Palette, "palette", "", "\U000f03d8"),
			plain(Camera, "camera", "", "\U000f0100"),
			plain(Sparkles, "sparkles", "\u2726", "\U000f1545"),
			plain(Flame, "flame", "", "\U000f0238"),
			plain(Droplet, "droplet", "", "\U000f058c"),
			plain(Leaf, "leaf", "", "\U000f032a"),
			plain(Car, "car", "", "\U000f010b"),
			plain(Plane, "plane", "", "\U000f001d"),
		}},
	}
}
