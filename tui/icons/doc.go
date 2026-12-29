// Package icons is the icon set of the kit for a terminal user interface, with the pictures built into the program. An
// application hands General to tui.NewIcons and names an icon by its constant wherever the tui package takes an
// IconName:
//
//	set, err := tui.NewIcons(tui.IconsSpec{Icons: icons.General(), Own: own, Environ: os.Environ()})
//	area := tui.Area{ID: "start", Title: titleStart, IconName: icons.Home}
//
// Which icon stands for a place or an action is not the choice of an application: tui.StandardIcons holds one icon for
// each meaning, and tuitest.CheckIcons tests an application against it. A meaning the table lacks is added there.
//
// The package stands apart from tui, so a program that does not import it carries none of the pictures. How an icon is
// drawn, as a picture, a Nerd Font glyph or a symbol, is the contract of tui.Icons.
//
// Every icon has a picture in one colour, which takes the colour of its text, a glyph of Nerd Fonts 3 and a symbol. The
// glyphs are those of the release v3.4.0 (glyphnames.json), each used once.
//
// A symbol is one cell wide in every terminal, has no emoji form and is outside the APL block. It is the same in all
// three symbol sets where the set has no drawing of its own. Two icons share a symbol only where they mean nearly the
// same: Success and Check, and File, FileText, FileCode and FileSettings. Which symbols a terminal can draw depends on
// its font and the fonts it falls back to, which the kit cannot tell. Role is empty for most icons, which keeps the
// colour of the text; an application sets one on the icons it wants coloured.
//
// Groups returns the icons by subject, General all of them in the same order. The icons by their names:
//
//   - Interface: Home, Window, List, Search, Eye, Diamond, Menu, Apps, Dashboard, LayoutDashboard, LayoutGrid,
//     LayoutList, LayoutKanban, LayoutSidebar, Filter, SortAscending, SortDescending, Link, ExternalLink, Pin,
//     Bookmark, Star, Heart, Tag, Tags, Category, Stack, Browser, ArrowUp, ArrowDown, ArrowLeft, ArrowRight,
//     Collapse, Expand, Split, SplitRows, SidebarRight, SidebarTop, SidebarBottom, FullScreen, Resize
//   - Actions: Edit, Plus, Check, Cross, Trash, Copy, Pencil, Download, Send, Replace, Exchange, Archive, Share,
//     ZoomIn, ZoomOut, Wand, Undo, Redo, Refresh, Insert, Select, More, Clear
//   - State: Help, Warning, Success, Info, Alert, CircleCross, CircleMinus, CirclePlus, CircleDot, Forbidden, Bell,
//     BellRinging, Hourglass, Flag, Lightbulb, Bolt
//   - Flow: Play, Pause, Stop, Record, SkipBack, SkipForward, Timeline, Automation
//   - Files: File, Folder, ClipboardList, FolderOpen, Folders, Files, FileText, FileCode, FileCheck, FileAlert,
//     FileDiff, FileDownload, FileUpload, FileSpreadsheet, FileSettings, Clipboard, ClipboardCheck, Notes, Book,
//     Photo, Video
//   - System: Settings, Server, Database, Desktop, Mobile, Tablet, Floppy, Usb, Terminal, Container, Package, Box,
//     Cloud, CloudComputing, CloudConnection, Globe, Sitemap, Gauge, Temperature, Bug, Code, Puzzle, Tool, Versions,
//     GitBranch, Snippet, Mouse
//   - Security: Lock, Key, Shield, ShieldCheck, ShieldLock, Vault, Badge
//   - Communication: Message, User, Chat, Messages, Mail, MailOpened, Inbox, Phone, Microphone, Headset
//   - Time and data: Calendar, CalendarEvent, Clock, Alarm, ChartPie, ChartDonut, ChartArea, ChartScatter, Report,
//     Table, Calculator, Target
//   - Business and places: Briefcase, CreditCard, Coin, Receipt, Cart, Truck, Ticket, Gift, Map, Location, Compass,
//     Trophy
//   - Environment: Sun, Moon, Palette, Camera, Sparkles, Flame, Droplet, Leaf, Car, Plane
//
// # Always enforced
//
// General and Groups return new values on every call, so a change to them reaches no one else. tui.NewIcons checks
// them like the icons of an application.
//
// # Options
//
// The package has no option of its own. An application changes the Role of an icon in the slice of General, or replaces
// the whole icon through tui.IconsSpec.Own.
package icons
