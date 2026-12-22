package tui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

// squarePNG is a picture of size pixels in c whose left column is clear.
func squarePNG(t *testing.T, size int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := 1; x < size; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return pngOf(t, img)
}

func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

var (
	red  = color.NRGBA{R: 0xff, A: 0xff}
	blue = color.NRGBA{B: 0xff, A: 0xff}
)

// gardenIcons are the set of an application: pot with every form, rake and bed for the rows and commands.
func gardenIcons(t *testing.T) []Icon {
	mono := Picture{Mono: squarePNG(t, 8, red)}
	return []Icon{
		{Name: "pot", Symbol: "◊", Boxes: "⌺", Filled: "❖", NerdFont: "\uf121", Role: RoleWarn, Picture: mono},
		{Name: "rake", Symbol: "≣", NerdFont: "\uf0ca", Picture: mono},
		{Name: "bed", Symbol: "▱", Picture: mono},
	}
}

func newIcons(t *testing.T, spec IconsSpec) *Icons {
	t.Helper()
	if spec.Environ == nil {
		spec.Environ = []string{}
	}
	set, err := NewIcons(spec)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// drawnBy is set after the terminal answered with protocol.
func drawnBy(set *Icons, protocol tea.ImageProtocol) *Icons {
	set.Update(tea.ImageSupportMsg{Protocol: protocol})
	return set
}

func choose(t *testing.T, set *Icons, c IconChoice) {
	t.Helper()
	if err := set.Choose(c); err != nil {
		t.Fatal(err)
	}
}

// iconPlaces draws the four places that show an icon by its name and returns each as a whole screen.
func iconPlaces(t *testing.T, st Styles) map[string]string {
	t.Helper()
	f, _ := sampleFrame(t, st, i18n.English)
	spec := sampleSpec(100, 12)
	spec.IconName = "pot"
	for i := range spec.Areas {
		spec.Areas[i].IconName = "rake"
	}
	frame, _ := f.Render(spec)
	choice := spec
	choice.Nav = NavHeaderChoice
	header, _ := f.Render(choice)
	commands := sampleCommands()
	commands[4].IconName = "bed"
	line, _ := sampleCommandLine(t, i18n.English, commands)
	found, _ := line.View(st, 100, 20)
	l, _ := newSampleList(t, st, i18n.English, nil)
	plants := samplePlants()
	plants[1].IconName = "bed"
	if err := l.SetItems(plants); err != nil {
		t.Fatal(err)
	}
	rows, _ := l.View(st, 100, 10)
	return map[string]string{"frame": frame, "choice in the header": header, "command line": found, "list": rows}
}

// Every place shows an icon by its name in the best form of the terminal.
func TestIconsShowByNameInEveryFormAtEveryPlace(t *testing.T) {
	for _, tt := range []struct {
		name     string
		protocol tea.ImageProtocol
		choice   IconChoice
		look     string
		// pot, rake and bed are what stands before the text, with the blank; a picture leaves two free cells.
		pot, rake, bed string
		pictures       bool
	}{
		{"picture", tea.ImageProtocolKitty, IconChoice{}, "dark", "   ", "   ", "   ", true},
		{"picture before nerd font", tea.ImageProtocolITerm2, IconChoice{Form: IconNerdFont}, "dark", "   ", "   ", "   ", true},
		{"nerd font", tea.ImageProtocolHalfBlocks, IconChoice{Form: IconNerdFont}, "dark", "\uf121 ", "\uf0ca ", "▱ ", false},
		{"pictures off", tea.ImageProtocolKitty, IconChoice{Form: IconNerdFont, NoPictures: true}, "dark", "\uf121 ", "\uf0ca ", "▱ ", false},
		{"symbol", tea.ImageProtocolHalfBlocks, IconChoice{}, "dark", "◊ ", "≣ ", "▱ ", false},
		{"symbol without colour", tea.ImageProtocolAuto, IconChoice{}, "mono", "◊ ", "≣ ", "▱ ", false},
		{"none", tea.ImageProtocolKitty, IconChoice{Form: IconNone}, "dark", "", "", "", false},
		{"ASCII", tea.ImageProtocolKitty, IconChoice{}, "asciidark", "", "", "", false},
	} {
		set := drawnBy(newIcons(t, IconsSpec{Icons: gardenIcons(t)}), tt.protocol)
		choose(t, set, tt.choice)
		st := looks(t)[tt.look].WithIcons(set)
		for place, screen := range iconPlaces(t, st) {
			want := []struct {
				icon, text string
				icons      int
			}{{tt.bed, "reload", 1}}
			switch place {
			case "frame":
				want[0].icon, want[0].text = tt.pot, "example"
				want = append(want, want[0], want[0], want[0])
				for i, title := range []string{"Overview", "Items", "Settings"} {
					want[i+1].icon, want[i+1].text = tt.rake, title
				}
			case "choice in the header":
				want[0].icon, want[0].text = tt.pot, "example"
				want = append(want, want[0])
				want[1].icon, want[1].text = tt.rake, "Settings"
			case "list":
				want[0].text = "mint"
			}
			got, images := set.Place(st, screen, 100, 20)
			if strings.ContainsFunc(got, isIconPlaceholder) {
				t.Errorf("%s, %s: a placeholder is left", tt.name, place)
			}
			if tt.pictures != (len(images) == len(want)) || !tt.pictures && len(images) > 0 {
				t.Errorf("%s, %s: %d pictures for %d icons", tt.name, place, len(images), len(want))
			}
			rows := plainRows(got)
			for y, r := range rows {
				if wide := ansi.StringWidth(r); wide != 100 {
					t.Errorf("%s, %s: row %d is %d cells wide", tt.name, place, y, wide)
				}
			}
			for _, w := range want {
				y := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, w.icon+w.text) })
				if y < 0 {
					t.Errorf("%s, %s: no %q in\n%s", tt.name, place, w.icon+w.text, strings.Join(rows, "\n"))
					continue
				}
				x := ansi.StringWidth(rows[y][:strings.Index(rows[y], w.icon+w.text)])
				if tt.pictures && !slices.ContainsFunc(images, func(im tea.Image) bool {
					return im.X == x && im.Y == y && im.Width == 2 && im.Height == 1
				}) {
					t.Errorf("%s, %s: no picture before %s at %d,%d", tt.name, place, w.text, x, y)
				}
			}
		}
	}
}

// Where an icon has no form for the terminal, its text stands alone and the column stays in line.
func TestIconColumnStaysInLine(t *testing.T) {
	icons := append(gardenIcons(t), Icon{Name: "mark", Picture: Picture{Mono: squarePNG(t, 8, red)}})
	for protocol, room := range map[tea.ImageProtocol]int{tea.ImageProtocolKitty: 3, tea.ImageProtocolHalfBlocks: 2} {
		set := drawnBy(newIcons(t, IconsSpec{Icons: icons}), protocol)
		st := looks(t)["dark"].WithIcons(set)
		l, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.Ticks = true })
		plain, _ := newSampleList(t, st, i18n.English, func(s *ListSpec) { s.Ticks = true })
		plants := samplePlants()
		_ = plain.SetItems(plants)
		plants[0].IconName, plants[1].IconName, plants[2].IconName = "bed", "mark", "nonesuch"
		if err := l.SetItems(plants); err != nil {
			t.Fatal(err)
		}
		view, _ := l.View(st, 100, 10)
		view, _ = set.Place(st, view, 100, 10)
		bare, _ := plain.View(st, 100, 10)
		rows, want := plainRows(view), plainRows(bare)
		for i, name := range []string{"NAME", "", "basil", "mint", "oak", "thyme", "fern"} {
			if name == "" {
				continue
			}
			at := func(row string) int { return ansi.StringWidth(row[:strings.Index(row, name)]) }
			if got := at(rows[i]); got != at(want[i])+room {
				t.Errorf("%v: %s stands at %d, want %d:\n%s", protocol, name, got, at(want[i])+room, strings.Join(rows, "\n"))
			}
		}
	}
}

// Parts drawn without the icons, or that name none, look the same to the byte.
func TestScreensWithoutIconsAreUnchanged(t *testing.T) {
	set := drawnBy(newIcons(t, IconsSpec{Icons: gardenIcons(t)}), tea.ImageProtocolKitty)
	for look, st := range looks(t) {
		f, _ := sampleFrame(t, st, i18n.English)
		spec := sampleSpec(100, 12)
		spec.Icon = "◊"
		spec.Status = append(spec.Status, StatusMark{Kind: StatusBusy, Text: "works", Spin: true, Step: 3})
		c, _ := sampleCommandLine(t, i18n.English, sampleCommands())
		l, _ := newSampleList(t, st, i18n.English, nil)
		if err := l.SetItems(samplePlants()); err != nil {
			t.Fatal(err)
		}
		draw := func(st Styles) []string {
			frame, _ := f.Frame.Render(st, spec)
			line, _ := c.View(st, 100, 20)
			rows, _ := l.View(st, 100, 10)
			return []string{frame, line, rows}
		}
		plain := draw(st)
		if got := draw(st.WithIcons(set)); !slices.Equal(got, plain) {
			t.Errorf("%s: the icons change a screen that names none", look)
		}
		for _, screen := range plain {
			if got, images := set.Place(st.WithIcons(set), screen, 100, 20); got != screen || images != nil {
				t.Errorf("%s: Place changes a screen without icons", look)
			}
		}
		spec.IconName, spec.Areas[0].IconName = "pot", "rake"
		if got := draw(st); !slices.Equal(got, plain) {
			t.Errorf("%s: a name changes the screen of styles without icons", look)
		}
	}
}

func TestApplicationChoosesEverySymbolSet(t *testing.T) {
	set := newIcons(t, IconsSpec{Icons: gardenIcons(t)})
	shown := func(name IconName) string {
		st := looks(t)["dark"].WithIcons(set)
		out, _ := set.Place(st, st.Icon(name), 10, 1)
		return ansi.Strip(out)
	}
	if got := shown("pot"); got != "◊" {
		t.Errorf("without a choice %q shows, want the outline", got)
	}
	for symbols, want := range map[SymbolSet]string{SymbolsOutline: "◊", SymbolsBoxes: "⌺", SymbolsFilled: "❖"} {
		choose(t, set, IconChoice{Symbols: symbols})
		if got := shown("pot"); got != want {
			t.Errorf("set %d shows %q, want %q", symbols, got, want)
		}
		if got := shown("bed"); got != "▱" {
			t.Errorf("set %d: an icon with one symbol shows %q", symbols, got)
		}
	}
	for _, bad := range []IconChoice{{Form: IconNone + 1}, {Symbols: SymbolsFilled + 1}} {
		if set.Choose(bad) == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
	if got := shown("pot"); got == "" {
		t.Error("a refused choice took effect")
	}
}

// An application adds icons of its own in one colour and coloured, and replaces one of the set.
func TestApplicationAddsAndReplacesIcons(t *testing.T) {
	green, grey := color.NRGBA{G: 0xff, A: 0xff}, color.NRGBA{R: 0x80, G: 0x80, B: 0x80, A: 0xff}
	set := drawnBy(newIcons(t, IconsSpec{Icons: gardenIcons(t), Own: []Icon{
		{Name: "leaf", Symbol: "✲", Picture: Picture{Mono: squarePNG(t, 16, red)}},
		{Name: "shop", Picture: Picture{OnLight: squarePNG(t, 16, blue), OnDark: squarePNG(t, 16, green)}},
		{Name: "pot", Symbol: "☗", Picture: Picture{OnLight: squarePNG(t, 8, grey), OnDark: squarePNG(t, 8, grey)}},
	}}), tea.ImageProtocolKitty)
	if err := set.Check("pot", "rake", "bed", "leaf", "shop"); err != nil {
		t.Fatal(err)
	}
	if err := set.Check("leaf", "nonesuch"); err == nil || !strings.Contains(err.Error(), "nonesuch") || strings.Contains(err.Error(), "leaf") {
		t.Errorf("Check() = %v", err)
	}
	pixel := func(look string, name IconName) color.NRGBA {
		st := looks(t)[look].WithIcons(set)
		_, images := set.Place(st, st.Render(StyleWarn, st.Icon(name)), 10, 1)
		if len(images) != 1 {
			t.Fatalf("%s: %d pictures", name, len(images))
		}
		if _, _, _, a := images[0].Image.At(0, 0).RGBA(); a != 0 {
			t.Errorf("%s: the clear part is drawn", name)
		}
		return images[0].Image.At(4, 4).(color.NRGBA)
	}
	// Only the ground a terminal reports tells light from dark where the screen paints none.
	set.Update(tea.BackgroundColorMsg{Color: color.Black})
	warn := hexRGB(t, looks(t)["dark"].Palette().Warn)
	if got := pixel("dark", "leaf"); got != (color.NRGBA{R: warn.r, G: warn.g, B: warn.b, A: 0xff}) {
		t.Errorf("the picture of one colour is %v, want that of its text %v", got, warn)
	}
	if got := pixel("dark", "shop"); got != green {
		t.Errorf("on a dark ground the coloured picture is %v", got)
	}
	if got := pixel("dark", "pot"); got != grey {
		t.Errorf("the replaced icon is %v, want the own one", got)
	}
	set.Update(tea.BackgroundColorMsg{Color: color.White})
	if got := pixel("light256", "shop"); got != blue {
		t.Errorf("on a light ground the coloured picture is %v", got)
	}
	choose(t, set, IconChoice{NoPictures: true, Symbols: SymbolsFilled})
	st := looks(t)["dark"].WithIcons(set)
	for name, want := range map[IconName]string{"pot": "☗", "leaf": "✲", "shop": ""} {
		if out, _ := set.Place(st, st.Icon(name), 10, 1); ansi.Strip(out) != want {
			t.Errorf("%s shows %q, want %q", name, ansi.Strip(out), want)
		}
	}
}

func TestNewIconsRefusesWhatCannotBeDrawn(t *testing.T) {
	ok := squarePNG(t, 8, red)
	full := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range full.Pix {
		full.Pix[i] = 0xff
	}
	many := make([]Icon, maxIcons+1)
	for i := range many {
		many[i] = Icon{Name: IconName(fmt.Sprintf("n%d", i)), Symbol: "◊"}
	}
	for name, tt := range map[string]struct {
		icons []Icon
		want  string
	}{
		"no name":         {[]Icon{{Symbol: "◊"}}, "no name"},
		"malformed name":  {[]Icon{{Name: "Big Pot", Symbol: "◊"}}, "lower-case"},
		"control in name": {[]Icon{{Name: "pot\x1b", Symbol: "◊"}}, "lower-case"},
		"repeated name":   {[]Icon{{Name: "pot", Symbol: "◊"}, {Name: "pot", Symbol: "≣"}}, "twice"},
		"no form":         {[]Icon{{Name: "pot", Role: RoleOK}}, "neither"},
		"two characters":  {[]Icon{{Name: "pot", Symbol: "ab"}}, "code points"},
		"escape as glyph": {[]Icon{{Name: "pot", Symbol: "◊", NerdFont: "\x1b"}}, "control"},
		"placeholder":     {[]Icon{{Name: "pot", Symbol: "◊", Filled: string(rune(iconWide))}}, "placeholder"},
		"no PNG":          {[]Icon{{Name: "pot", Picture: Picture{Mono: []byte("<svg><path/></svg>")}}}, "png"},
		"cut PNG":         {[]Icon{{Name: "pot", Picture: Picture{Mono: ok[:len(ok)-20]}}}, "the picture"},
		"too large":       {[]Icon{{Name: "pot", Picture: Picture{Mono: squarePNG(t, maxPicture+1, red)}}}, "at most"},
		"no square":       {[]Icon{{Name: "pot", Picture: Picture{Mono: pngOf(t, image.NewNRGBA(image.Rect(0, 0, 4, 2)))}}}, "square"},
		"filled square":   {[]Icon{{Name: "pot", Picture: Picture{Mono: pngOf(t, full)}}}, "filled square"},
		"one ground":      {[]Icon{{Name: "pot", Picture: Picture{OnDark: ok}}}, "for a light and for a dark"},
		"both kinds":      {[]Icon{{Name: "pot", Picture: Picture{Mono: ok, OnLight: ok, OnDark: ok}}}, "both"},
		"too many":        {many, "at most 2048"},
	} {
		for place, spec := range map[string]IconsSpec{"set": {Icons: tt.icons}, "own": {Own: tt.icons}} {
			if _, err := NewIcons(spec); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("%s in %s: %v, want %q", name, place, err, tt.want)
			}
		}
	}
	if _, err := NewIcons(IconsSpec{Icons: many[:maxIcons], Environ: []string{}}); err != nil {
		t.Errorf("the whole range: %v", err)
	}
}

// The last icon of a full set still shows and keeps clear of every other placeholder.
func TestPlaceholdersHoldAFullSet(t *testing.T) {
	icons := make([]Icon, maxIcons)
	for i := range icons {
		icons[i] = Icon{Name: IconName(fmt.Sprintf("n%d", i)), Symbol: "◊", Picture: Picture{Mono: squarePNG(t, 2, red)}}
	}
	icons[maxIcons-1].Symbol = "☗"
	set := newIcons(t, IconsSpec{Icons: icons})
	for protocol, want := range map[tea.ImageProtocol]string{tea.ImageProtocolKitty: "  ", tea.ImageProtocolHalfBlocks: "☗"} {
		drawnBy(set, protocol)
		st := looks(t)["dark"].WithIcons(set)
		for _, text := range []string{st.Icon(icons[maxIcons-1].Name), fadeIcons(st.Icon(icons[maxIcons-1].Name))} {
			out, images := set.Place(st, text, 10, 1)
			if ansi.Strip(out) != want || (len(images) == 1) != (want == "  ") {
				t.Errorf("%v: the last icon shows %q with %d pictures", protocol, ansi.Strip(out), len(images))
			}
		}
	}
}

// Every placeholder is unprintable, so no text that came from outside can show an icon, and has the width its icon
// needs by both measures.
func TestForeignPlaceholdersAreMasked(t *testing.T) {
	st := looks(t)["dark"].WithIcons(drawnBy(newIcons(t, IconsSpec{Icons: gardenIcons(t)}), tea.ImageProtocolKitty))
	for base, width := range map[rune]int{iconWide: 2, iconNarrow: 1} {
		for r := base; r < base+iconCodes; r++ {
			s := string(r)
			if ansi.StringWidth(s) != width || ansi.StringWidthWc(s) != width || lipgloss.Width(s) != width {
				t.Fatalf("U+%04X is not %d cells wide", r, width)
			}
			if got := Escape("a" + s + "b"); got != fmt.Sprintf(`a\U%08xb`, r) {
				t.Fatalf("Escape(U+%04X) = %q", r, got)
			}
			if got := EscapeTabs(s); strings.ContainsFunc(got, isIconPlaceholder) {
				t.Fatalf("EscapeTabs(U+%04X) = %q", r, got)
			}
			if CheckIcon(s) == nil {
				t.Fatalf("CheckIcon accepts U+%04X", r)
			}
		}
	}

	evil := "x" + st.Icon("pot") + string(rune(iconNarrow))
	f, _ := sampleFrame(t, st, i18n.English)
	spec := sampleSpec(100, 12)
	spec.Product, spec.Icon, spec.Areas[0].Icon, spec.Position = evil, st.Icon("pot"), st.Icon("pot"), evil
	spec.Status[0].Text = evil
	spec.Toast, spec.Now = Toast{Kind: MessageError, Text: evil, Shown: toastStart}, toastStart
	frame, _ := f.Render(spec)
	l, _ := newSampleList(t, st, i18n.English, nil)
	plants := samplePlants()
	plants[0].Cells[0], plants[1].Group = evil, evil
	if err := l.SetItems(plants); err != nil {
		t.Fatal(err)
	}
	l.SetGrouped(true)
	l.SetFilter(evil)
	rows, _ := l.View(st, 100, 10)
	c, _ := sampleCommandLine(t, i18n.English, sampleCommands())
	c.Paste(evil)
	line, _ := c.View(st, 100, 10)
	d := newSampleDialog(t, evilDialog(evil), i18n.English)
	dialog, _ := d.View(st, 60, 12)
	e := newText(t, TextViewSpec{}, i18n.English)
	e.SetText(evil, nil)
	text, _ := e.View(st, 60, 8)
	strip, _ := st.TabStrip([]string{evil}, 0, true)
	for part, view := range map[string]string{"frame": frame, "list": rows, "command line": line, "dialog": dialog, "text view": text,
		"running text": st.RunningText(evil, 3), "tab strip": strip, "button": st.Button(ButtonNormal, evil, true)} {
		if strings.ContainsFunc(view, isIconPlaceholder) {
			t.Errorf("%s: a placeholder from outside reaches the screen", part)
		}
	}
	commands := sampleCommands()
	commands[0].Icon = st.Icon("pot")
	keys := sampleKeymap(t, CharsetUnicode)
	if _, err := NewCommandLine(CommandLineSpec{Commands: commands, Keys: sampleCommandKeys}, keys, newTranslator(t, i18n.English, commandCatalogs(), keys)); err == nil {
		t.Error("a command takes a placeholder as its glyph")
	}
	if err := CheckFrame(spec); err == nil {
		t.Error("CheckFrame takes a placeholder as a glyph")
	}
}

func evilDialog(text string) DialogSpec {
	spec := confirmSpec()
	spec.Question, spec.Consequence, spec.Details = text, text, []DialogLine{{Prefix: text, Text: text}}
	return spec
}

// The pictures depend on the protocol, the feature of tmux, the choice and nothing else.
func TestPicturesForEveryTerminal(t *testing.T) {
	answers := map[string]func() (string, error){"outside": nil,
		"sixel":  func() (string, error) { return "256,RGB,sixel,title\n", nil },
		"plain":  func() (string, error) { return "256,RGB,nosixel,title\n", nil },
		"failed": func() (string, error) { return "sixel", errors.New("no server") }}
	for protocol := tea.ImageProtocolAuto; protocol <= tea.ImageProtocolITerm2; protocol++ {
		for mux, features := range answers {
			for _, choice := range []IconChoice{{}, {Form: IconNerdFont}, {Form: IconNone}, {NoPictures: true}} {
				set := newIcons(t, IconsSpec{Icons: gardenIcons(t)})
				set.features = features
				choose(t, set, choice)
				if cmd := set.Update(tea.ImageSupportMsg{Protocol: protocol}); cmd != nil {
					if set.Pictures() {
						t.Errorf("%v in tmux: pictures before tmux answered", protocol)
					}
					set.Update(cmd())
				}
				want := choice.Form != IconNone && !choice.NoPictures && (protocol == tea.ImageProtocolKitty || protocol == tea.ImageProtocolITerm2 ||
					protocol == tea.ImageProtocolSixel && (mux == "outside" || mux == "sixel"))
				if got := set.Pictures(); got != want {
					t.Errorf("%v, tmux %s, %+v: pictures %v, want %v", protocol, mux, choice, got, want)
				}
			}
		}
	}
}

func TestTmuxIsAskedOnlyWhereItRuns(t *testing.T) {
	for _, environ := range [][]string{{}, {"TERM=xterm"}, {"TMUX="}} {
		if tmuxFeatures(environ) != nil {
			t.Errorf("%v: tmux is asked", environ)
		}
	}
	if tmuxFeatures([]string{"TMUX=/tmp/invented,1,0"}) == nil {
		t.Error("tmux is not asked")
	}
	if _, err := NewIcons(IconsSpec{Icons: gardenIcons(t)}); err == nil || !strings.Contains(err.Error(), "environment") {
		t.Errorf("without the environment nobody knows whether tmux runs: %v", err)
	}
}

// Another terminal may attach to tmux, so a new size asks again, and an answer from before no longer counts.
func TestResizeAsksAgainAndDropsALateAnswer(t *testing.T) {
	set := newIcons(t, IconsSpec{Icons: gardenIcons(t)})
	if cmd := set.Update(tea.WindowSizeMsg{Width: 80, Height: 24}); cmd == nil {
		t.Fatal("the first size asks nothing")
	} else if batch, ok := cmd().(tea.BatchMsg); !ok || len(batch) != 3 {
		t.Errorf("the first size asks %v, want the pictures and both colours", batch)
	}
	set.Update(tea.ForegroundColorMsg{Color: color.White})
	set.Update(tea.BackgroundColorMsg{Color: color.Black})
	if cmd := set.Update(tea.WindowSizeMsg{Width: 80, Height: 24}); reflect.ValueOf(cmd).Pointer() != reflect.ValueOf(tea.RequestImageSupport).Pointer() {
		t.Error("with the colours known a new size asks more than the pictures")
	}
	set.features = func() (string, error) { return "sixel", nil }
	late := set.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolSixel})()
	other := newIcons(t, IconsSpec{Icons: gardenIcons(t)})
	other.gen = set.gen
	other.Update(late)
	if other.sixel {
		t.Error("the answer to one set counts for another")
	}
	set.Update(late)
	if !set.Pictures() {
		t.Fatal("tmux names the feature, but no picture shows")
	}
	set.Update(tea.WindowSizeMsg{Width: 90, Height: 30})
	set.Update(late)
	if set.Pictures() {
		t.Error("the answer from before the resize still counts")
	}
}

// A glyph has the colour of its role on the ground of the screen and that of its text on a fill and behind a window.
func TestGlyphsStandInTheColourOfTheirRole(t *testing.T) {
	set := newIcons(t, IconsSpec{Icons: gardenIcons(t)})
	st := looks(t)["dark"].WithIcons(set)
	warn := ansi.NewStyle().ForegroundColor(lipgloss.Color(string(st.Palette().Warn))).String()
	hint := ansi.NewStyle().ForegroundColor(lipgloss.Color(string(st.Palette().TextDim))).String()
	for name, tt := range map[string]struct {
		text    string
		colored bool
	}{
		"ground":  {st.Paint(st.Render(StyleHint, st.Icon("pot")+" name"), 20, 1), true},
		"unfaced": {st.Render(StyleHint, st.Icon("pot")+" name"), true},
		"fill":    {st.Render(StyleActiveRow, st.Icon("pot")+" name"), false},
		"behind":  {overlay(st.Icon("pot")+" name", nil, 20, 1, 5, 0, st), false},
		"no role": {st.Render(StyleHint, st.Icon("rake")+" name"), false},
	} {
		out, _ := set.Place(st, tt.text, 20, 1)
		if got := strings.Contains(out, warn+"◊"); got != tt.colored {
			t.Errorf("%s: role colour %v in %q", name, got, out)
		}
		if tt.colored && !strings.Contains(out, "◊"+hint+" name") {
			t.Errorf("%s: the text behind the icon lost its colour: %q", name, out)
		}
	}
}

// Nothing a window, the command line or a menu draws is covered by a picture, wherever its edge meets one; the pictures
// left beside it are dimmed.
func TestNoPictureCoversWhatStandsOverTheScreen(t *testing.T) {
	const width, height = 80, 24
	color16 := squarePNG(t, 8, red)
	set := drawnBy(newIcons(t, IconsSpec{Icons: []Icon{{Name: "pot", Picture: Picture{OnLight: color16, OnDark: color16}}}}), tea.ImageProtocolKitty)
	st := looks(t)["dark"].WithIcons(set)
	room := Rect{Width: width, Height: height}
	commands, _ := sampleCommandLine(t, i18n.English, sampleCommands())
	menu := samplePathNav(t, i18n.English)
	if !menu.OpenOverview(pathSpec(width)) {
		t.Fatal("the menu did not open")
	}
	dialog := newSampleDialog(t, confirmSpec(), i18n.English)
	list := filledList(t, nil)
	for name, draw := range map[string]func(screen string) (string, []Target, bool){
		"dialog":       func(s string) (string, []Target, bool) { return dialog.Overlay(st, s, width, height, room) },
		"command line": func(s string) (string, []Target, bool) { return commands.Overlay(st, s, width, height, room) },
		"menu":         func(s string) (string, []Target, bool) { return menu.Overlay(st, s, width, height, room) },
		"list":         func(s string) (string, []Target, bool) { return list.Overlay(st, s, width, height, room) },
	} {
		for shift := range 3 { // so that each edge falls before, into and behind a picture
			row := strings.Repeat(".", shift) + strings.Repeat(st.Icon("pot")+".", width/3)
			screen := strings.TrimSuffix(strings.Repeat(Clip(row, width)+"\n", height), "\n")
			_, bare := set.Place(st, screen, width, height)
			view, _, ok := draw(screen)
			if !ok {
				t.Fatalf("%s: no room", name)
			}
			// Without an icon behind it the same window shows which cells are its own.
			alone, _, _ := draw(strings.TrimSuffix(strings.Repeat(strings.Repeat(".", width)+"\n", height), "\n"))
			out, images := set.Place(st, view, width, height)
			if len(images) == 0 || len(images) >= len(bare) {
				t.Errorf("%s: %d of %d pictures left", name, len(images), len(bare))
			}
			rows, own := plainRows(out), plainRows(alone)
			for _, im := range images {
				if under := ansi.Cut(rows[im.Y], im.X, im.X+2); under != "  " {
					t.Errorf("%s: a picture covers %q", name, under)
				}
				if under := ansi.Cut(own[im.Y], im.X, im.X+2); under != ".." {
					t.Errorf("%s: a picture stands on %q of the window at %d,%d", name, under, im.X, im.Y)
				}
				if _, _, _, a := im.Image.At(4, 4).RGBA(); a == 0xffff {
					t.Errorf("%s: a picture behind it is not dimmed", name)
				}
			}
			for y, r := range rows {
				if ansi.StringWidth(r) != width {
					t.Errorf("%s: row %d is %d cells wide", name, y, ansi.StringWidth(r))
				}
			}
		}
	}

	// An icon of the window itself shows in full strength.
	own := sampleCommands()
	own[0].IconName = "pot"
	commands, _ = sampleCommandLine(t, i18n.English, own)
	view, _, _ := commands.Overlay(st, "", width, height, room)
	_, images := set.Place(st, view, width, height)
	if len(images) != 1 {
		t.Fatalf("%d pictures in the command line, want 1", len(images))
	}
	if _, _, _, a := images[0].Image.At(4, 4).RGBA(); a != 0xffff {
		t.Error("the icon of the command line is dimmed")
	}
}

// The same picture is the same value in every drawing, so the terminal gets it once.
func TestPicturesAreMadeOnce(t *testing.T) {
	set := drawnBy(newIcons(t, IconsSpec{Icons: gardenIcons(t)}), tea.ImageProtocolKitty)
	st := looks(t)["dark"].WithIcons(set)
	_, a := set.Place(st, st.Icon("pot")+st.Icon("pot"), 10, 1)
	_, b := set.Place(st, "\n"+st.Icon("pot"), 10, 2)
	if len(a) != 2 || len(b) != 1 || a[0].Image != a[1].Image || a[0].Image != b[0].Image {
		t.Error("a picture is made again")
	}
	if b[0].X != 0 || b[0].Y != 1 {
		t.Errorf("the picture stands at %d,%d", b[0].X, b[0].Y)
	}
	// Icons outside the screen leave no placeholder and no picture.
	out, images := set.Place(st, "ab"+st.Icon("pot")+"\n"+st.Icon("pot"), 3, 1)
	if strings.ContainsFunc(out, isIconPlaceholder) || len(images) != 0 {
		t.Errorf("outside the screen: %q, %d pictures", out, len(images))
	}
}

// The text a mouse selects in a row starts behind its icon.
func TestSelectionLeavesTheIconOut(t *testing.T) {
	st := looks(t)["dark"].WithIcons(newIcons(t, IconsSpec{Icons: gardenIcons(t)}))
	l, _ := newSampleList(t, st, i18n.English, nil)
	plants := samplePlants()
	plants[0].IconName = "bed"
	if err := l.SetItems(plants); err != nil {
		t.Fatal(err)
	}
	l.View(st, 100, 10)
	if got := l.drawn.rows[0].x; got != 2+2 {
		t.Errorf("the text of the row starts at %d, want 4", got)
	}
}

// The fast way for the usual PNG and the general one read the same opacity.
func TestOpacityIsThatOfEveryPixel(t *testing.T) {
	fast := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	slow := image.NewRGBA64(fast.Bounds())
	for i := range 16 {
		c := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: uint8(i * 17)}
		fast.SetNRGBA(i%4, i/4, c)
		slow.Set(i%4, i/4, c)
	}
	for _, src := range []image.Image{fast, slow, fast.SubImage(image.Rect(1, 1, 3, 3))} {
		got, b := opacity(src), src.Bounds()
		for y := range b.Dy() {
			for x := range b.Dx() {
				if want := fast.NRGBAAt(b.Min.X+x, b.Min.Y+y).A; got.AlphaAt(x, y).A != want {
					t.Errorf("%T at %d,%d: %d, want %d", src, x, y, got.AlphaAt(x, y).A, want)
				}
			}
		}
	}
}
