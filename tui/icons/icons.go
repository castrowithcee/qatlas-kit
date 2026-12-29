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
	// plain is an icon in the colour of the text, with one symbol for every set.
	plain := func(name tui.IconName, file, symbol, nerd string) tui.Icon {
		return icon(name, file, nil, symbol, "", "", nerd)
	}
	dim := func(p tui.Palette) tui.Color { return p.TextDim }
	return []Group{
		{Name: "Interface", Icons: []tui.Icon{
			icon(Home, "home", tui.RoleAccent, "\u2302", "", "\u2617", "\uf015"),
			icon(Window, "app-window", tui.RoleBrand(0), "\u25a2", "", "", "\uf2d0"),
			icon(List, "list", tui.RoleBrand(6), "\u2023", "", "", "\uf0ca"),
			icon(Search, "search", tui.RoleAccent, "\u2315", "", "", "\uf002"),
			icon(Eye, "eye", tui.RoleBrand(5), "\u25c9", "", "", "\uf06e"),
			icon(Diamond, "diamond", tui.RoleAccent, "\u25ca", "", "\u29eb", "\U000f01c8"),
			plain(Menu, "menu-2", "\u2263", "\U000f035c"),
			plain(Apps, "apps", "\u259a", "\U000f003b"),
			plain(Dashboard, "dashboard", "\u25d3", "\U000f056e"),
			plain(LayoutDashboard, "layout-dashboard", "\u25e9", "\U000f0843"),
			plain(LayoutGrid, "layout-grid", "\u229e", "\U000f0570"),
			plain(LayoutList, "layout-list", "\u2254", "\U000f0572"),
			plain(LayoutKanban, "layout-kanban", "\u2599", "\U000f056d"),
			plain(LayoutSidebar, "layout-sidebar", "\u25e7", "\U000f10aa"),
			plain(Filter, "filter", "\u25bf", "\U000f0232"),
			plain(SortAscending, "sort-ascending-2", "\u25b4", "\U000f04bc"),
			plain(SortDescending, "sort-descending-2", "\u21c5", "\U000f04bd"),
			plain(Link, "link", "\u27dc", "\U000f0337"),
			plain(ExternalLink, "external-link", "\u21d7", "\U000f03cc"),
			plain(Pin, "pin", "\u21a7", "\U000f0403"),
			plain(Bookmark, "bookmark", "\u2759", "\U000f00c0"),
			plain(Star, "star", "\u2729", "\U000f04ce"),
			plain(Heart, "heart", "\u2765", "\U000f02d1"),
			plain(Tag, "tag", "\u25bb", "\U000f04f9"),
			plain(Tags, "tags", "\u27eb", "\U000f04fb"),
			plain(Category, "category", "\u25f3", "\U000f0831"),
			plain(Stack, "stack-2", "\u2756", "\U000f0328"),
			plain(Browser, "browser", "\u25f1", "\U000f0614"),
			plain(ArrowUp, "arrow-big-up", "\u21e1", "\U000f005d"),
			plain(ArrowDown, "arrow-big-down", "\u21e3", "\U000f0045"),
			plain(ArrowLeft, "arrow-big-left", "\u21e0", "\U000f004d"),
			plain(ArrowRight, "arrow-big-right", "\u279c", "\U000f0054"),
			plain(Collapse, "caret-up", "\u2303", "\U000f0143"),
			plain(Expand, "caret-down", "\u2304", "\U000f0140"),
			plain(Split, "layout-columns", "\u25eb", "\uf0db"),
			plain(SplitRows, "layout-rows", "\u229f", "\U000f0bcb"),
			plain(SidebarRight, "layout-sidebar-right", "\u25e8", "\U000f06fe"),
			plain(SidebarTop, "layout-navbar", "\u2b12", "\U000f06fc"),
			plain(SidebarBottom, "layout-bottombar", "\u2b13", "\U000f06fb"),
			plain(FullScreen, "maximize", "\u21f1", "\U000f0616"),
			plain(Resize, "arrows-horizontal", "\u21ff", "\U000f084e"),
		}},
		{Name: "Actions", Icons: []tui.Icon{
			icon(Edit, "edit", tui.RoleBrand(3), "\u270e", "", "", "\uf044"),
			plain(Plus, "plus", "+", "\U000f0415"),
			plain(Check, "check", "\u2713", "\U000f012c"),
			plain(Cross, "x", "\u2715", "\U000f0156"),
			plain(Trash, "trash", "\u232b", "\U000f0a79"),
			plain(Copy, "copy", "\u2750", "\U000f018f"),
			plain(Pencil, "pencil", "\u2710", "\U000f03eb"),
			plain(Download, "download", "\u21e9", "\U000f01da"),
			plain(Send, "send", "\u27a4", "\U000f048a"),
			plain(Replace, "replace", "\u21cb", "\U000f06d4"),
			plain(Exchange, "exchange", "\u21c4", "\U000f04e1"),
			plain(Archive, "archive", "\u25ac", "\U000f003c"),
			plain(Share, "share-3", "\u260d", "\U000f0496"),
			plain(ZoomIn, "zoom-in", "\u2719", "\U000f034b"),
			plain(ZoomOut, "zoom-out", "\u2212", "\U000f034a"),
			plain(Wand, "wand", "\u2727", "\U000f0068"),
			plain(Undo, "arrow-back-up", "\u21b6", "\U000f054c"),
			plain(Redo, "arrow-forward-up", "\u21b7", "\U000f044e"),
			plain(Refresh, "refresh", "\u21bb", "\U000f0450"),
			plain(Insert, "arrow-bar-to-right", "\u21a6", "\U000f02fa"),
			plain(Select, "square-check", "\u2610", "\U000f0135"),
			plain(More, "dots", "\u22ef", "\U000f01d8"),
			plain(Clear, "backspace", "\u2326", "\U000f01fe"),
		}},
		{Name: "State", Icons: []tui.Icon{
			icon(Help, "help-circle", tui.RoleAccent, "?", "?", "?", "\uf059"),
			icon(Warning, "alert-triangle", tui.RoleWarn, "\u25ec", "", "\u25ed", "\uf071"),
			icon(Success, "circle-check", tui.RoleOK, "\u2713", "", "\u2713", "\uf058"),
			plain(Info, "info-circle", "i", "\U000f02fc"),
			plain(Alert, "alert-circle", "\u2048", "\U000f0028"),
			plain(CircleCross, "circle-x", "\u2297", "\U000f0159"),
			plain(CircleMinus, "circle-minus", "\u2296", "\U000f0376"),
			plain(CirclePlus, "circle-plus", "\u271a", "\U000f0417"),
			plain(CircleDot, "circle-dot", "\u229a", "\U000f043e"),
			plain(Forbidden, "forbid", "\u2298", "\U000f073a"),
			plain(Bell, "bell", "\u266b", "\U000f009a"),
			plain(BellRinging, "bell-ringing", "\u266e", "\U000f009e"),
			plain(Hourglass, "hourglass", "\u22a0", "\U000f051f"),
			plain(Flag, "flag", "\u2691", "\U000f023b"),
			plain(Lightbulb, "bulb", "\u2735", "\U000f0335"),
			plain(Bolt, "bolt", "\u21af", "\U000f140b"),
		}},
		{Name: "Flow", Icons: []tui.Icon{
			plain(Play, "player-play", "\u25ba", "\U000f040a"),
			plain(Pause, "player-pause", "\u275a", "\U000f03e4"),
			plain(Stop, "player-stop", "\u25ae", "\U000f04db"),
			plain(Record, "player-record", "\u25d8", "\U000f044a"),
			plain(SkipBack, "player-skip-back", "\u21e4", "\U000f04ae"),
			plain(SkipForward, "player-skip-forward", "\u21e5", "\U000f04ad"),
			plain(Timeline, "timeline-event", "\u257c", "\U000f11fb"),
			plain(Automation, "settings-automation", "\u21ba", "\U000f11dd"),
		}},
		{Name: "Files", Icons: []tui.Icon{
			icon(File, "file", nil, "\u25af", "", "", "\uf15b"),
			icon(Folder, "folder", tui.RoleBrand(2), "\u25b1", "", "\u25b0", "\uf07b"),
			icon(ClipboardList, "clipboard-list", tui.RoleBrand(4), "\u22a1", "", "\u25ea", "\uf46d"),
			plain(FolderOpen, "folder-open", "\u25ff", "\U000f0770"),
			plain(Folders, "folders", "\u2292", "\U000f0253"),
			plain(Files, "files", "\u2751", "\U000f0222"),
			plain(FileText, "file-text", "\u25af", "\U000f0219"),
			plain(FileCode, "file-code", "\u25af", "\U000f022e"),
			plain(FileCheck, "file-check", "\u2711", "\U000f0216"),
			plain(FileAlert, "file-alert", "\u2047", "\U000f0a4b"),
			plain(FileDiff, "file-diff", "\u2213", "\U000f08aa"),
			plain(FileDownload, "file-download", "\u21d3", "\U000f0965"),
			plain(FileUpload, "file-upload", "\u21ea", "\U000f0a4d"),
			plain(FileSpreadsheet, "file-spreadsheet", "\u25f2", "\U000f0c7e"),
			plain(FileSettings, "file-settings", "\u25af", "\U000f107b"),
			plain(Clipboard, "clipboard", "\u2752", "\U000f0147"),
			plain(ClipboardCheck, "clipboard-check", "\u2b1a", "\U000f014e"),
			plain(Notes, "notes", "\u204b", "\U000f039e"),
			plain(Book, "book", "\u2761", "\U000f00ba"),
			plain(Photo, "photo", "\u2311", "\U000f02e9"),
			plain(Video, "video", "\u22b3", "\U000f0567"),
		}},
		{Name: "System", Icons: []tui.Icon{
			icon(Settings, "settings", dim, "\u2732", "", "\u2731", "\uf013"),
			plain(Server, "server", "\u229c", "\U000f048b"),
			plain(Database, "database", "\u25d2", "\U000f01bc"),
			plain(Desktop, "device-desktop", "\u25ad", "\U000f0379"),
			plain(Mobile, "device-mobile", "\u2758", "\U000f011c"),
			plain(Tablet, "device-tablet", "\u2b14", "\U000f04f6"),
			plain(Floppy, "device-floppy", "\u2b15", "\U000f0193"),
			plain(Usb, "device-usb", "\u2301", "\U000f0553"),
			plain(Terminal, "terminal-2", "\u276f", "\U000f018d"),
			plain(Container, "container", "\u2293", "\uf4b7"),
			plain(Package, "package", "\u2b18", "\U000f03d6"),
			plain(Box, "box", "\u259e", "\U000f01a7"),
			plain(Cloud, "cloud", "\u25e0", "\U000f015f"),
			plain(CloudComputing, "cloud-computing", "\u25da", "\U000f07b5"),
			plain(CloudConnection, "cloud-data-connection", "\u25db", "\U000f063f"),
			plain(Globe, "world", "\u25cd", "\U000f01e7"),
			plain(Sitemap, "sitemap", "\u22a4", "\U000f04aa"),
			plain(Gauge, "gauge", "\u25d7", "\U000f029a"),
			plain(Temperature, "temperature", "\u2070", "\U000f050f"),
			plain(Bug, "bug", "\u2689", "\U000f00e4"),
			plain(Code, "code-circle", "\u27e8", "\U000f10d6"),
			plain(Puzzle, "puzzle", "\u2724", "\U000f0431"),
			plain(Tool, "tool", "\u271b", "\U000f05b7"),
			plain(Versions, "versions", "\u21c8", "\U000f062c"),
			plain(GitBranch, "git-branch", "\u2325", "\ue0a0"),
			plain(Snippet, "braces", "\u2774", "\U000f0169"),
			plain(Mouse, "mouse", "\u25d6", "\U000f037d"),
		}},
		{Name: "Security", Icons: []tui.Icon{
			plain(Lock, "lock", "\u220e", "\U000f033e"),
			plain(Key, "key", "\u22b8", "\U000f0306"),
			plain(Shield, "shield", "\u2314", "\U000f0498"),
			plain(ShieldCheck, "shield-check", "\u2720", "\U000f0565"),
			plain(ShieldLock, "shield-lock", "\u271e", "\U000f099d"),
			plain(Vault, "vault", "\u2388", "\U000f0a6a"),
			plain(Badge, "id-badge", "\u25d9", "\U000f0da7"),
		}},
		{Name: "Communication", Icons: []tui.Icon{
			icon(Message, "message", tui.RoleBrand(1), "\u274f", "", "\u275d", "\uf27a"),
			plain(User, "user", "\u263b", "\U000f0004"),
			plain(Chat, "message-circle", "\u275e", "\U000f0b79"),
			plain(Messages, "messages", "\u2771", "\U000f028c"),
			plain(Mail, "mail", "\u2327", "\U000f01ee"),
			plain(MailOpened, "mail-opened", "\u22ce", "\U000f01ef"),
			plain(Inbox, "inbox", "\u2294", "\U000f0687"),
			plain(Phone, "phone", "\u2706", "\U000f03f2"),
			plain(Microphone, "microphone", "\u2686", "\U000f036c"),
			plain(Headset, "headset", "\u260a", "\U000f02ce"),
		}},
		{Name: "Time and data", Icons: []tui.Icon{
			plain(Calendar, "calendar", "\u259b", "\U000f00ed"),
			plain(CalendarEvent, "calendar-event", "\u259c", "\U000f00ef"),
			plain(Clock, "clock", "\u25f7", "\U000f0954"),
			plain(Alarm, "alarm", "\u25f4", "\U000f0020"),
			plain(ChartPie, "chart-pie", "\u25d4", "\U000f012b"),
			plain(ChartDonut, "chart-donut", "\u25cc", "\U000f07af"),
			plain(ChartArea, "chart-area-line", "\u259f", "\U000f0127"),
			plain(ChartScatter, "chart-dots", "\u223a", "\U000f0e92"),
			plain(Report, "report-analytics", "\u25f6", "\U000f041f"),
			plain(Table, "table", "\u25f0", "\U000f04eb"),
			plain(Calculator, "calculator", "\u2a2f", "\U000f00ec"),
			plain(Target, "target", "\u2a00", "\U000f04fe"),
		}},
		{Name: "Business and places", Icons: []tui.Icon{
			plain(Briefcase, "briefcase", "\u228e", "\U000f00d6"),
			plain(CreditCard, "credit-card", "\u228f", "\U000f0fef"),
			plain(Coin, "coin-euro", "\u20a0", "\U000f01ad"),
			plain(Receipt, "receipt", "\u224b", "\U000f0449"),
			plain(Cart, "shopping-cart", "\u228d", "\U000f0110"),
			plain(Truck, "truck", "\u21f0", "\U000f053d"),
			plain(Ticket, "ticket", "\u224e", "\U000f0516"),
			plain(Gift, "gift", "\u2318", "\U000f0e44"),
			plain(Map, "map", "\u25f8", "\U000f034d"),
			plain(Location, "map-pin", "\u229b", "\U000f034e"),
			plain(Compass, "compass", "\u272a", "\U000f018b"),
			plain(Trophy, "trophy", "\u2655", "\U000f0538"),
		}},
		{Name: "Environment", Icons: []tui.Icon{
			plain(Sun, "sun", "\u263c", "\U000f05a8"),
			plain(Moon, "moon", "\u263e", "\U000f0f65"),
			plain(Palette, "palette", "\u25d5", "\U000f03d8"),
			plain(Camera, "camera", "\u2742", "\U000f0100"),
			plain(Sparkles, "sparkles", "\u2726", "\U000f1545"),
			plain(Flame, "flame", "\u2739", "\U000f0238"),
			plain(Droplet, "droplet", "\u275c", "\U000f058c"),
			plain(Leaf, "leaf", "\u2767", "\U000f032a"),
			plain(Car, "car", "\u229d", "\U000f010b"),
			plain(Plane, "plane", "\u271c", "\U000f001d"),
		}},
	}
}
