package main

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// minWidth and minHeight are the smallest terminal the frame is drawn in.
const (
	minWidth  = 40
	minHeight = 12
)

// model is the state of the workbench. Every change of state ends in refresh, which draws the frame once and
// keeps its click targets, so a click always meets the screen the person sees.
type model struct {
	prefs uiprefs.Prefs
	// now is the clock of the date fields; the program gets the real one, tests a fixed one.
	now func() time.Time
	// send delivers a message to the program from another goroutine; the answer of a search comes by it.
	send    func(tea.Msg)
	groups  []group
	themes  *tui.ThemeSet
	keys    *tui.Keymap
	text    tui.Translator
	frame   *tui.Frame
	styles  tui.Styles
	profile tui.ColorProfile
	charset tui.CharsetMode
	// fg and bg are what the terminal reported; both are needed for the terminal theme.
	fg, bg tui.Color
	term   *tui.TerminalColors

	img images
	// symbols is the symbol set in force.
	symbols int
	// animStep counts the ticks of the animations, animating tells that run animGen of them is going.
	animating         bool
	animStep, animGen int

	width, height int
	area          tui.AreaID
	tabs          map[tui.AreaID]tui.TabID
	sections      map[blockKey]tui.NavSectionID
	zone          tui.FocusZone
	// item is the button of the open tab that has the focus while zone is the work area.
	item    int
	message *tui.Message

	// The mouse probe of the frame tab.
	clickX, clickY int
	hit            string
	wheel, count   int
	// panel is the focused panel of the panels tab.
	panel int

	// The part standing over the screen, if any: a dialog, the help or an explanation. dialog and explanation
	// hold the same part as modal where it is one of them, for what only they offer.
	modal       tui.Modal
	kind        modalKind
	focus       tui.InputFocus
	dialog      *tui.Dialog
	explanation *tui.Explanation
	picker      *tui.List
	journal     string

	// root is the temporary folder of the sample files, the only folder the Picker tabs read; bed and path
	// hold what the picker and the suggestion dialog took.
	root      string
	bed, path string
	// edited is the text the editor saved last, nil before it was first opened.
	edited *string

	cmdline *tui.CommandLine
	cmdOpen bool

	// blocks hold the live blocks of the tabs that show one, see block.
	blocks map[blockKey]block

	// The overlays of the path and, on the path forms, whether the area section has the focus.
	pathnav  *tui.PathNav
	pathArea bool

	mouse *tui.MouseMap
	// The text the mouse selects in the text and log views.
	sel  tui.TextSelection
	view string

	// working is the pretend work whose busy mark the header shows; spinStep counts its ticks and gen tells a
	// tick of the current run from a late one of an earlier run.
	working       bool
	spinStep, gen int

	// The measurement: sample measures, snap is the last result (valid once measured), cpuHist the CPU
	// percentages since the start, usage the values of the usage line, usageOn tells that the tick chain of
	// run usageGen is going.
	sample     sampler
	snap       hostmetrics.Snapshot
	measured   bool
	cpuHist    []float64
	usage      []tui.UsageValue
	usageAlign tui.UsageAlign
	usageOn    bool
	usageGen   int
}

func newModel(prefs uiprefs.Prefs, profile tui.ColorProfile, charset tui.CharsetMode, root string, now func() time.Time) (*model, error) {
	gs := groups()
	areas := make([]tui.Area, len(gs))
	ids := make([]string, len(gs))
	for i, g := range gs {
		areas[i], ids[i] = g.area, string(g.area.ID)
	}
	if err := tui.CheckAreas(areas); err != nil {
		return nil, err
	}
	themes, err := tui.NewThemeSet([]tui.Theme{tui.DarkTheme("demo-dark"), tui.LightTheme("demo-light")})
	if err != nil {
		return nil, err
	}
	if err := uiprefs.Validate(prefs, withAreas(schema(), themes.Names(), ids)); err != nil {
		return nil, usageError{err}
	}
	keys, err := tui.NewKeymap(keyTable(len(gs)), charset)
	if err != nil {
		return nil, err
	}
	m := &model{prefs: prefs, groups: gs, themes: themes, keys: keys, profile: profile, charset: charset, root: root, now: now, img: images{on: true},
		area: gs[0].area.ID, tabs: map[tui.AreaID]tui.TabID{}, sections: map[blockKey]tui.NavSectionID{}}
	if err := m.rebuildText(); err != nil {
		return nil, err
	}
	m.zone = m.top()
	m.restyle()
	return m, nil
}

// withThemeNames gives every theme without a text of its own its name as the label of its choice in the
// settings form, in every language; the built-in themes of the kit are many and carry no translation.
func withThemeNames(cat i18n.Catalogs[tui.TextID], names []string) i18n.Catalogs[tui.TextID] {
	for _, texts := range cat {
		for _, name := range names {
			if id := tui.TextID("demo.theme." + name); texts[id] == "" {
				texts[id] = name
			}
		}
	}
	return cat
}

// rebuildText builds the translator and the frame again for the language in force.
func (m *model) rebuildText() error {
	text, err := tui.NewTranslator(uiprefs.Language(m.prefs.Language), withThemeNames(catalog(), m.themes.Names()), m.keys)
	if err != nil {
		return err
	}
	line, err := tui.NewCommandLine(tui.CommandLineSpec{Keys: tui.CommandLineKeys{Up: actUp, Down: actDown, Next: actZoneNext,
		Prev: actZonePrev, Enter: actEnter, Back: actBack}, Commands: commands(m.groups, text), CloseOutside: true}, m.keys, text)
	if err != nil {
		return err
	}
	nav, err := tui.NewPathNav(tui.PathNavKeys{Up: actUp, Down: actDown, PageUp: actPageUp, PageDown: actPageDown,
		First: actFirst, Last: actLast, Left: actLeft, Right: actRight, Enter: actEnter, Back: actBack, CloseOutside: true}, m.keys, text)
	if err != nil {
		return err
	}
	areas := make([]tui.Area, len(m.groups))
	for i, g := range m.groups {
		areas[i] = g.area
	}
	if err := nav.CheckAreas(areas); err != nil {
		return err
	}
	m.text, m.frame, m.cmdline, m.pathnav = text, tui.NewFrame(m.keys, text), line, nav
	return m.rebuildBlocks()
}

// restyle resolves the theme in force; a theme the set does not know falls back to the terminal theme.
func (m *model) restyle() {
	var known bool
	m.img.made = nil // the pictures carry the colours of the theme
	m.styles, known = m.themes.Resolve(m.prefs.Theme, m.profile, m.charset, m.term)
	if !known {
		m.prefs.Theme = tui.ThemeTerminal
		m.message = &tui.Message{Kind: tui.MessageWarning, Text: m.text.Lookup(tui.TextThemeUnknown, m.prefs.Theme, tui.ThemeTerminal)}
	}
}

func (m *model) Init() tea.Cmd {
	if m.themes.AsksTerminalColors(m.prefs.Theme, m.profile) {
		return tea.Batch(tea.RequestForegroundColor, tea.RequestBackgroundColor, tea.RequestImageSupport, m.usageCmd())
	}
	return tea.Batch(tea.RequestImageSupport, m.usageCmd())
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	was := string(m.area) + "/" + string(m.tab())
	cmd := m.handle(msg)
	cmd = tea.Batch(cmd, m.pathsLoad(), m.doctorCmd(), m.editorCmd(), m.usageCmd(), m.animationCmd())
	m.settle(was)
	m.refresh()
	return m, cmd
}

func (m *model) handle(msg tea.Msg) tea.Cmd {
	// The result of a run or a repair belongs to the doctor view, whichever tab is open.
	if b := m.doctor(); b != nil && b.view.Handle(msg) {
		return nil
	}
	if b := m.editor(); b != nil && b.editor.Handle(msg) {
		return nil
	}
	switch msg := msg.(type) {
	case tui.InputBatch:
		var cmds []tea.Cmd
		for _, one := range msg {
			cmds = append(cmds, m.handle(one))
		}
		return tea.Batch(cmds...)
	case workTick:
		return m.tickWork(msg)
	case animationTick:
		return m.tickAnimation(msg)
	case usageTick:
		return m.tickUsage(msg)
	case usageSampled:
		return m.takeUsage(msg)
	case searchDone:
		msg.block.answer(msg)
	case filePart:
		msg.block.takePart(msg)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m.askImages()
	case tea.ImageSupportMsg:
		return m.takeImageSupport(msg)
	case tmuxAnswered:
		m.takeTmux(msg)
	case pathAnswer:
		m.takePath(msg)
	case tea.ForegroundColorMsg:
		m.fg = tui.ColorOf(msg.Color)
		m.takeTerminalColors()
	case tea.BackgroundColorMsg:
		m.bg = tui.ColorOf(msg.Color)
		m.takeTerminalColors()
	case tea.PasteMsg:
		switch {
		case m.cmdOpen:
			m.cmdline.Paste(msg.Content)
		case m.dialog != nil:
			m.dialog.Paste(msg.Content)
		case m.kind == kindHelp && m.modal != nil:
			m.modal.(*tui.Help).Paste(msg.Content)
		case m.modal == nil:
			if b := m.inBlock(m.zone); b != nil {
				b.paste(msg.Content)
			}
		}
	case tea.KeyPressMsg:
		m.sel.Clear()
		switch {
		case m.cmdOpen:
			return m.commandKey(msg)
		case m.modal != nil:
			return m.modalKey(msg)
		case m.pathnav.Open():
			return m.pathKey(msg)
		}
		if b := m.inBlock(m.zone); b != nil && b.key(m, msg) {
			return nil
		}
		if action, ok := m.keys.Match(msg, m.input()); ok {
			return m.run(action, tui.KeyName(msg))
		}
	case tea.MouseMsg:
		// The selection reads every mouse event first. A press on selectable text is held back, so a drag never
		// acts as a click; the release without motion hands the click on, as the press would have.
		if text, copied := m.sel.Mouse(m.mouse, msg); copied {
			m.message = &tui.Message{Kind: tui.MessageStatus, Text: m.text.Lookup(tui.TextCopyHandedOver)}
			return tea.SetClipboard(text)
		}
		if _, ok := msg.(tea.MouseClickMsg); ok && m.sel.Holds() {
			return nil
		}
		if click, ok := m.sel.Replay(); ok {
			msg = click
		}
		if b, ok := m.live().(*docsBlock); ok && !m.cmdOpen && m.modal == nil && !m.pathnav.Open() {
			b.run(m, b.line.Drag(m.mouse, msg))
		}
		switch {
		case m.cmdOpen:
			return m.commandClick(msg)
		case m.modal != nil:
			return m.modalClick(msg)
		case m.pathnav.Open():
			return m.pathClick(msg)
		}
		return m.click(msg)
	}
	return nil
}

func (m *model) takeTerminalColors() {
	if m.fg != "" && m.bg != "" {
		m.term = &tui.TerminalColors{Foreground: m.fg, Background: m.bg}
		m.restyle()
	}
}

// click runs what the mouse hit exactly as the key or the tab click would.
func (m *model) click(msg tea.MouseMsg) tea.Cmd {
	if m.editorMouse(msg) {
		return nil
	}
	res := m.mouse.Handle(msg)
	if !res.Handled {
		return nil
	}
	b := m.inBlock(res.Zone)
	if _, ok := msg.(tea.MouseWheelMsg); ok {
		if b != nil {
			b.wheel(res)
		} else {
			m.wheel += res.WheelSteps
		}
		return nil
	}
	event := msg.Mouse()
	m.clickX, m.clickY, m.hit = event.X, event.Y, hitName(res)
	switch {
	case b != nil:
		// A target of a block carries the action of its key for the block to read back, so it never runs here.
		m.zone = res.Zone
		b.click(m, res)
	case res.Action != "":
		return m.run(res.Action, "")
	case m.pathForm() && res.Zone == tui.ZonePath && res.Area != "":
		m.zone, m.pathArea = tui.ZonePath, res.Tab == ""
		m.pathnav.OpenClick(m.frameSpec(), res)
	case res.Item == tui.ItemTabsMore:
		m.zone = res.Zone
		m.pathnav.OpenClick(m.frameSpec(), res)
	case m.choiceForm() && res.Zone == tui.ZoneTabs && res.Area != "":
		m.zone = tui.ZoneTabs
		m.pathnav.OpenAreas(m.frameSpec())
	case res.Area != "":
		m.openArea(res.Area)
		if res.Tab != "" {
			m.tabs[res.Area] = res.Tab
		}
		if res.Section != "" {
			m.sections[blockKey{res.Area, res.Tab}] = res.Section
		}
		m.zone = res.Zone
	case slices.Contains(m.zones(), res.Zone):
		m.zone = res.Zone
	}
	return nil
}

func hitName(res tui.MouseResult) string {
	switch {
	case res.Item == tui.ItemTabsMore:
		return string(res.Zone) + "/more"
	case res.Action != "":
		return string(res.Action)
	case res.Section != "":
		return fmt.Sprintf("%s/%s/%s", res.Area, res.Tab, res.Section)
	case res.Tab != "":
		return fmt.Sprintf("%s/%s", res.Area, res.Tab)
	case res.Area != "":
		return string(res.Area)
	}
	return string(res.Zone)
}

// run does one action; key is the key that triggered it, empty for a click.
func (m *model) run(action tui.ActionID, key string) tea.Cmd {
	// A footer hint of a block names a key of the block, so its click goes there first, as the key would.
	if b := m.inBlock(m.zone); b != nil && key == "" && b.act(m, action) {
		return nil
	}
	switch action {
	case actQuit, actForceQuit:
		return tea.Quit
	case actArea:
		if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= len(m.groups) {
			m.openArea(m.groups[n-1].area.ID)
		}
	case actDown:
		m.down()
	case actUp:
		m.up()
	case actEnter:
		m.enter()
	case actLeft:
		m.step(-1)
	case actRight:
		m.step(1)
	case actNavigate:
		forms := schema().Navigations
		m.setNavigation(forms[(slices.Index(forms, m.prefs.Navigation)+1)%len(forms)])
	case actMenu:
		if m.pathForm() || m.choiceForm() {
			m.pathnav.OpenOverview(m.frameSpec())
		}
	case actZoneNext:
		m.zone = tui.CycleZone(m.zones(), m.zone, 1)
	case actZonePrev:
		m.zone = tui.CycleZone(m.zones(), m.zone, -1)
	case actTheme:
		m.stepTheme(1)
	case actThemeBack:
		m.stepTheme(-1)
	case actLanguage:
		if m.prefs.Language == uiprefs.LanguageGerman {
			m.setLanguage(uiprefs.LanguageEnglish)
		} else {
			m.setLanguage(uiprefs.LanguageGerman)
		}
	case actIcons:
		sets := []string{uiprefs.IconsUnicode, uiprefs.IconsNerdFont, uiprefs.IconsNone}
		m.setIcons(sets[(slices.Index(sets, m.prefs.Icons)+1)%len(sets)])
	case actSymbols:
		m.setSymbols((m.symbols + 1) % symbolSets)
	case actImages:
		m.setImages(!m.img.on)
	case actMouse:
		m.setMouse(!m.prefs.MouseEnabled)
	case actFooter:
		m.setFooterRows(3 - max(m.prefs.FooterRows, 1))
	case tui.ActionUsage:
		m.setUsage(!m.prefs.UsageLine)
	case actUsageOpen:
		m.openUsage()
	case actPanelA, actPanelB, actPanelC:
		m.focusPanel(action)
	case actCount:
		m.count++
	case actWork:
		return m.startWork()
	case actWorkStop:
		m.stopWork()
	case actBack:
		// Back goes up from a block to the line above it; a block that needs it took the key before.
		m.zone = tui.StepZoneLevel(m.zones(), m.zone, -1)
	case actHelp, actHelpF9:
		m.openHelp()
	case tui.ActionActions, tui.ActionActionsF4:
		m.openActionOverview()
	case actInfo:
		m.openExplanation()
	case actCommands, actCmdF8:
		m.openCommandLine()
	case doctorview.ActionOpen:
		return m.openDoctor()
	case actAsk:
		m.openQuestion()
	case actRename:
		m.openInput()
	case actNotice:
		m.openNotice()
	case actPick:
		m.openPicker()
	case actSuggest:
		m.openSuggest()
	default:
		if b := m.live(); b != nil {
			b.act(m, action)
		}
	}
	return nil
}

// stepTheme switches the theme by one place, with wrap-around at both ends.
func (m *model) stepTheme(by int) { m.setTheme(m.themes.Step(m.prefs.Theme, by)) }

// The setters are what the switches and the settings form share: each takes the value at once.
func (m *model) setTheme(name string) {
	m.prefs.Theme = name
	m.restyle()
	m.changed(tui.TextSettingTheme, m.prefs.Theme)
}

func (m *model) setLanguage(language string) {
	m.prefs.Language = language
	if err := m.rebuildText(); err != nil {
		m.message = &tui.Message{Kind: tui.MessageError, Text: err.Error()}
		return
	}
	m.changed(tui.TextSettingLanguage, m.prefs.Language)
}

func (m *model) setIcons(icons string) {
	m.prefs.Icons = icons
	m.changed(tui.TextSettingIcons, m.prefs.Icons)
}

// setNavigation switches the form; a focus on the navigation goes to the line of the new form, a focus in
// the work area stays there.
func (m *model) setNavigation(form string) {
	onLine := m.onNavLine()
	m.prefs.Navigation = form
	m.pathArea = false
	if onLine {
		m.zone = m.top()
	}
	m.changed(textSettingNav, m.prefs.Navigation)
}

func (m *model) setMouse(on bool) {
	m.prefs.MouseEnabled = on
	m.changed(tui.TextSettingMouse, m.onOff(on))
}

func (m *model) changed(label tui.TextID, value string) {
	m.message = &tui.Message{Kind: tui.MessageStatus, Text: m.text.Lookup(textChanged, m.text.Lookup(label), value)}
}
