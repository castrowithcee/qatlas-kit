package main

import (
	"fmt"
	"image"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/doctor/doctorview"
	"github.com/castrowithcee/qatlas-kit/hostmetrics"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
	logopkg "github.com/castrowithcee/qatlas-kit/tui/logos"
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

	icons *tui.Icons
	// image is the view of the Image section; imageWork is the scaling that drawing asked for, until Update runs it.
	image     *tui.ImageView
	imageWork tea.Cmd
	// support is how the terminal draws pictures, as it answered, for the Icons tab to name.
	support tea.ImageSupportMsg
	// pictures keeps the finished logos, shown are the pictures of the drawn screen.
	pictures map[pictureKey]image.Image
	shown    []tea.Image
	// symbols is the symbol set in force.
	symbols tui.SymbolSet
	// animStep counts the ticks of the animations, animating tells that run animGen of them is going.
	animating         bool
	animStep, animGen int

	width, height int
	area          tui.AreaID
	tabs          map[tui.AreaID]tui.TabID
	sections      map[blockKey]tui.NavSectionID
	zone          tui.FocusZone
	// item is the button of the open tab that has the focus while zone is the work area.
	item int
	// toast is what just happened; toasting tells that a tick for it is on its way.
	toast    tui.Toast
	toasting bool
	// inbox holds the messages, the failures the person must not miss.
	inbox tui.Inbox

	// The mouse probe of the frame tab.
	clickX, clickY int
	hit            string
	wheel, count   int
	// panel is the focused panel of the panels tab.
	panel int

	// settingsView is the settings of the kit; they stand in a window, or with settingsPage as the page of their area.
	settingsView    *tui.Settings
	settingsWindow  *tui.Window
	settingsOpen    bool
	settingsPage    bool
	settingsInForce map[tui.FieldID]tui.FormValue
	// behind is the area the page of the settings was switched from, switchTo the form asked for.
	behind      tui.AreaID
	switchTo    *bool
	sourcesPart *snippetsPart

	// windows holds what stands over the screen; it alone gives it input and draws it.
	windows *tui.WindowStack
	journal string

	// root is the temporary folder of the sample files, the only folder the Picker tabs read; bed and path
	// hold what the picker and the suggestion dialog took.
	root      string
	bed, path string
	// snippet is the line the last chosen snippet gave.
	snippet string
	// sources are the sample sources of the snippets, written when the picker opens first.
	sources *snippetSources
	// edited is the text the editor saved last, nil before it was first opened.
	edited *string

	cmdline *tui.CommandLine

	// blocks hold the live blocks of the tabs that show one, see block.
	blocks map[blockKey]block

	// The overlays of the path and, on the path forms, whether the area section has the focus.
	pathnav  *tui.PathNav
	pathArea bool
	// sidebar is the state of the navigation form of that name.
	sidebar *tui.Sidebar

	mouse *tui.MouseMap
	// hover highlights the target under the pointer; base is the drawn screen without the highlight.
	hover tui.Hover
	base  string
	// tip is the tooltip of the target under the pointer.
	tip tui.Tooltip
	// clicks tells a double click from two single ones, over every frame.
	clicks *tui.Clicks
	// The text the mouse selects in the text and log views.
	sel  tui.TextSelection
	view string

	// release is the number of the invented running version, newer tells that the one after it was found.
	release int
	newer   bool

	// working is the pretend work whose busy mark the header shows; spinStep counts its ticks and gen tells a
	// tick of the current run from a late one of an earlier run.
	working bool
	// quick makes the ticks come at once, for tests that wait for them.
	quick         bool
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

func newModel(prefs uiprefs.Prefs, profile tui.ColorProfile, charset tui.CharsetMode, environ []string, root string, now func() time.Time) (*model, error) {
	gs := groups()
	areas := make([]tui.Area, len(gs))
	ids := make([]string, len(gs))
	for i, g := range gs {
		areas[i], ids[i] = g.area, string(g.area.ID)
	}
	if err := tui.CheckAreas(areas); err != nil {
		return nil, err
	}
	themes, err := tui.NewThemeSet([]tui.Theme{tui.DarkTheme("demo-dark"), tui.PastelTheme("demo-pastel"), tui.LightTheme("demo-light")})
	if err != nil {
		return nil, err
	}
	if err := uiprefs.Validate(prefs, withAreas(schema(), themes.Names(), ids)); err != nil {
		return nil, usageError{err}
	}
	keys, err := tui.NewKeymap(keyTable(), charset)
	if err != nil {
		return nil, err
	}
	// The demo starts in the flat look; its settings switch back to the framed one to compare.
	if err := keys.SetLook(tui.FieldsFlat); err != nil {
		return nil, err
	}
	set, err := tui.NewIcons(tui.IconsSpec{Icons: icons.General(), Own: logopkg.All(), Environ: environ})
	if err != nil {
		return nil, err
	}
	view, err := set.NewImageView()
	if err != nil {
		return nil, err
	}
	view.Set(demoImage())
	m := &model{image: view, prefs: prefs, groups: gs, themes: themes, keys: keys, profile: profile, charset: charset, root: root, now: now, clicks: &tui.Clicks{Now: now}, icons: set,
		release: 2, newer: true,
		area: gs[0].area.ID, tabs: map[tui.AreaID]tui.TabID{}, sections: map[blockKey]tui.NavSectionID{}}
	if m.sidebar, err = m.newSidebar(keys); err != nil {
		return nil, err
	}
	if err := m.rebuildText(); err != nil {
		return nil, err
	}
	m.zone = m.top()
	m.restyle()
	return m, nil
}

// rebuildText builds the translator and the frame again for the language in force.
func (m *model) rebuildText() error {
	text, err := tui.NewTranslator(uiprefs.Language(m.prefs.Language), catalog(), m.keys)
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
	m.text, m.frame, m.cmdline, m.pathnav = text, tui.NewFrame(m.pageKeys(), text), line, nav
	if m.windows, err = m.newWindows(); err != nil {
		return err
	}
	if err := m.rebuildBlocks(); err != nil {
		return err
	}
	if m.settingsOpen {
		m.openSettings() // the stack of the windows is new
	}
	return nil
}

// restyle resolves the theme in force; a theme the set does not know falls back to the terminal theme.
func (m *model) restyle() {
	var known bool
	m.pictures = map[pictureKey]image.Image{} // the logos carry the colours of the theme
	m.styles, known = m.themes.Resolve(m.prefs.Theme, m.profile, m.charset, m.term)
	if !known {
		m.prefs.Theme = tui.ThemeTerminal
		m.say(tui.MessageWarning, m.text.Lookup(tui.TextThemeUnknown, m.prefs.Theme, tui.ThemeTerminal))
	}
}

func (m *model) Init() tea.Cmd {
	if m.themes.AsksTerminalColors(m.prefs.Theme, m.profile) {
		return tea.Batch(tea.RequestForegroundColor, tea.RequestBackgroundColor, m.usageCmd(), m.toastCmd())
	}
	return tea.Batch(m.usageCmd(), m.toastCmd())
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// A motion without a button changes nothing but the highlight and the tooltip, which need no new drawing of the
	// screen.
	tip, redraw := m.tip.Update(m.mouse, msg)
	_, tick := msg.(tui.TooltipTick)
	bare, changed := false, false
	if event, ok := msg.(tea.MouseMsg); ok {
		bare, changed = m.hover.Move(m.mouse, event)
	}
	if bare || tick {
		if changed || redraw {
			m.drawPointer()
		}
		return m, tip
	}
	was := string(m.area) + "/" + string(m.tab())
	cmd := m.handle(msg)
	if page := m.switchTo; page != nil {
		m.switchTo = nil
		m.switchSettings(*page)
	}
	// What a text field copied or cut goes to the clipboard of the system, as a selection of the screen does.
	if text, ok := m.keys.TakeCopy(); ok {
		cmd = tea.Batch(cmd, m.copySelection(text))
	}
	cmd = tea.Batch(cmd, tip, m.icons.Update(msg), m.pathsLoad(), m.doctorCmd(), m.editorCmd(), m.snippetsCmd(), m.usageCmd(), m.animationCmd(), m.gardenCmd(), m.toastCmd())
	m.settle(was)
	m.refresh()
	return m, tea.Batch(cmd, m.imageCmd())
}

func (m *model) handle(msg tea.Msg) tea.Cmd {
	// The result of a run or a repair belongs to the doctor view, whichever tab is open.
	if b := m.doctor(); b != nil && b.view.Handle(msg) {
		return nil
	}
	if b := m.editor(); b != nil && b.editor.Handle(msg) {
		return nil
	}
	if b := m.snippetsTab(); b != nil && b.panel != nil {
		if cmd, ok := b.panel.Handle(msg); ok {
			return cmd
		}
	}
	switch msg := msg.(type) {
	case tui.InputBatch:
		var cmds []tea.Cmd
		for _, one := range msg {
			cmds = append(cmds, m.handle(one))
		}
		return tea.Batch(cmds...)
	case toastTick:
		m.tickToast()
	case workTick:
		return m.tickWork(msg)
	case gardenTick:
		return m.garden().tick(m, msg)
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
	case tea.ImageSupportMsg:
		m.support = msg
	case pathAnswer:
		m.takePath(msg)
	case tea.ForegroundColorMsg:
		m.fg = tui.ColorOf(msg.Color)
		m.takeTerminalColors()
	case tea.BackgroundColorMsg:
		m.bg = tui.ColorOf(msg.Color)
		m.takeTerminalColors()
	case tea.PasteMsg:
		if cmd, ok := m.windows.Update(msg, m.mouse); ok {
			return cmd
		}
		if b := m.inBlock(m.zone); b != nil && !m.sidebarOpen() {
			b.paste(msg.Content)
		}
	case tea.KeyPressMsg:
		if text, copied := m.sel.CopyKey(msg); copied {
			return m.copySelection(text)
		}
		m.sel.Clear()
		if cmd, ok := m.windows.Update(msg, m.mouse); ok {
			return cmd
		}
		if m.sidebarKey(msg) {
			return nil
		}
		if b := m.inBlock(m.zone); b != nil && !m.sidebarOpen() && b.key(m, msg) {
			return nil
		}
		if action, ok := m.pageKeys().Match(msg, m.input()); ok {
			return m.run(action, tui.KeyName(msg))
		}
	case tea.MouseMsg:
		// A click on the toast closes it and reaches nothing below. Hit does not count as a click.
		if c, ok := msg.(tea.MouseClickMsg); ok && c.Button == tea.MouseLeft && m.toast.Click(m.mouse.Hit(c.X, c.Y)) {
			return nil
		}
		// The selection reads every mouse event first. A press on selectable text is held back, so a drag never
		// acts as a click; the release without motion hands the click on, as the press would have.
		if text, copied := m.sel.Mouse(m.mouse, msg); copied {
			return m.copySelection(text)
		}
		if _, ok := msg.(tea.MouseClickMsg); ok && m.sel.Holds() {
			return nil
		}
		if click, ok := m.sel.Replay(); ok {
			msg = click
		}
		if cmd, ok := m.windows.Update(msg, m.mouse); ok {
			return cmd
		}
		if b, ok := m.live().(*docsBlock); ok {
			b.run(m, b.line.Drag(m.mouse, msg))
		}
		return m.click(msg)
	}
	return nil
}

// copySelection hands text to the clipboard, says so and keeps it for ctrl+v.
func (m *model) copySelection(text string) tea.Cmd {
	m.keys.KeepCopy(text)
	m.say(tui.MessageStatus, m.text.Lookup(tui.TextCopyHandedOver))
	return tea.SetClipboard(text)
}

func (m *model) takeTerminalColors() {
	if m.fg != "" && m.bg != "" {
		m.term = &tui.TerminalColors{Foreground: m.fg, Background: m.bg}
		m.restyle()
	}
}

// click runs what the mouse hit exactly as the key or the tab click would.
func (m *model) click(msg tea.MouseMsg) tea.Cmd {
	if !m.sidebarOpen() && m.editorMouse(msg) {
		return nil
	}
	res := m.mouse.Handle(msg)
	if res.Menu {
		m.openContextMenu(res)
		return nil
	}
	if m.sidebarMouse(msg, res) {
		return nil
	}
	// An open list of values or calendar takes every click first, since one beside it only closes it.
	if b, ok := m.live().(interface{ unfolded() bool }); ok && b.unfolded() && (res.Handled || res.Missed) && res.WheelSteps == 0 {
		m.live().click(m, res)
		return nil
	}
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
		m.openPath(m.pathnav.OpenClick(m.frameSpec(), res))
	case res.Item == tui.ItemTabsMore:
		m.zone = res.Zone
		m.openPath(m.pathnav.OpenClick(m.frameSpec(), res))
	case m.choiceForm() && res.Zone == tui.ZoneTabs && res.Area != "":
		m.zone = tui.ZoneTabs
		m.openPath(m.pathnav.OpenAreas(m.frameSpec()))
	case m.windowEntry(res.Area):
		m.openSettings()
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
	if res.Item == itemCount {
		return itemCount
	}
	return string(res.Zone)
}

// run does one action; key is the key that triggered it, empty for a click.
func (m *model) run(action tui.ActionID, key string) tea.Cmd {
	if m.sidebarAct(action) {
		return nil
	}
	if g := m.garden(); g != nil {
		if cmd, done := g.run(m, action); done {
			return cmd
		}
	}
	// A button of a block names a key of the block, so its click goes there first, as the key would.
	if b := m.inBlock(m.zone); b != nil && key == "" && b.act(m, action) {
		return nil
	}
	switch action {
	case actQuit, actForceQuit:
		return tea.Quit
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
		m.openPath(m.pathnav.OpenOverview(m.frameSpec()))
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
		m.setSymbols((m.symbols + 1) % tui.SymbolSet(len(symbolSetNames)))
	case actPictures:
		m.setPictures(!m.prefs.Pictures)
	case actMouse:
		m.setMouse(!m.prefs.MouseEnabled)
	case actRightClick:
		m.setRightClick(!m.prefs.RightClick)
	case actFooter:
		if m.prefs.FooterRows == 1 {
			m.setFooterRows(2)
		} else {
			m.setFooterRows(1)
		}
	case tui.ActionUpdate:
		m.update()
	case tui.ActionUsage:
		m.setUsage(!m.prefs.UsageLine)
	case actUsageOpen:
		m.openUsage()
	case actPanelA, actPanelB, actPanelC:
		m.focusPanel(action)
	case actCount:
		m.count++
	case actCountReset:
		m.openQuestion()
	case actWork:
		return m.startWork()
	case actWorkStop:
		m.stopWork()
	case actBack:
		// Back goes up from a block to the line above it; a block that needs it took the key before.
		m.zone = tui.StepZoneLevel(m.zones(), m.zone, -1)
	case actHelp, actHelpF9:
		m.openHelp()
	case tui.ActionActions, tui.ActionActionsF4, tui.ActionActionsCtrlSpace:
		m.openActionOverview()
	case actInfo:
		m.openExplanation()
	case actCommands, actCmdF8:
		m.openCommandLine()
	case doctorview.ActionOpen:
		return m.openDoctor()
	case tui.ActionInbox:
		m.openInbox()
	case actShowSample:
		m.openArea("overview")
		m.tabs["overview"] = "sample"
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
	case actSnippets:
		m.openSnippets()
	case actGoLook, actGoGeneral, actGoKeys, actGoSources, actGoShared:
		for _, g := range goSettings {
			if g.action == action {
				m.goSettings(g.section)
			}
		}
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
		m.say(tui.MessageError, err.Error())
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
	m.changed(tui.TextSettingNavigation, m.prefs.Navigation)
}

func (m *model) setMouse(on bool) {
	m.prefs.MouseEnabled = on
	m.changed(tui.TextSettingMouse, m.onOff(on))
}

func (m *model) setRightClick(on bool) {
	m.prefs.RightClick = on
	m.changed(tui.TextSettingRightClick, m.onOff(on))
}

func (m *model) changed(label tui.TextID, value string) {
	m.say(tui.MessageStatus, m.text.Lookup(textChanged, m.text.Lookup(label), value))
}
