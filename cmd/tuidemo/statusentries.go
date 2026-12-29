package main

import (
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/tui/icons"
)

// actReminders switches the invented watering reminders: a click on its entry or the command "reminders".
const actReminders tui.ActionID = "reminders.toggle"

const (
	textKeyReminders      tui.TextID = "demo.key.reminders"
	textRemindersOn       tui.TextID = "demo.reminders.on"
	textRemindersOnShort  tui.TextID = "demo.reminders.on.short"
	textRemindersOff      tui.TextID = "demo.reminders.off"
	textRemindersOffShort tui.TextID = "demo.reminders.off.short"
	textRemindersOnTip    tui.TextID = "demo.reminders.on.tip"
	textRemindersOffTip   tui.TextID = "demo.reminders.off.tip"
	textGreenhouse        tui.TextID = "demo.greenhouse"
	textGreenhouseShort   tui.TextID = "demo.greenhouse.short"
	textGreenhouseTip     tui.TextID = "demo.greenhouse.tip"
)

func statusEntryCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textKeyReminders:      "switch reminders",
			textRemindersOn:       "Reminders on",
			textRemindersOnShort:  "rem. on",
			textRemindersOff:      "Reminders off",
			textRemindersOffShort: "rem. off",
			textRemindersOnTip:    "Watering reminders are on. A click switches them off.",
			textRemindersOffTip:   "Watering reminders are off. A click switches them on.",
			textGreenhouse:        "Greenhouse",
			textGreenhouseShort:   "GH",
			textGreenhouseTip:     "Temperature in the invented greenhouse.",
		},
		i18n.German: {
			textKeyReminders:      "Erinnerungen umschalten",
			textRemindersOn:       "Erinnerungen an",
			textRemindersOnShort:  "Erinn. an",
			textRemindersOff:      "Erinnerungen aus",
			textRemindersOffShort: "Erinn. aus",
			textRemindersOnTip:    "Die Gieß-Erinnerungen sind an. Ein Klick schaltet sie aus.",
			textRemindersOffTip:   "Die Gieß-Erinnerungen sind aus. Ein Klick schaltet sie an.",
			textGreenhouse:        "Gewächshaus",
			textGreenhouseShort:   "GWH",
			textGreenhouseTip:     "Temperatur im erfundenen Gewächshaus.",
		},
	}
}

// statusBar is the usual status bar between two entries of the program: the reminders at the left, which a click
// switches, and a reading of the greenhouse before the states at the right.
func (m *model) statusBar() tui.StatusBar {
	word := func(id tui.TextID) string { return m.text.Lookup(id) }
	reminders := tui.StatusMark{Text: word(textRemindersOn), Short: []string{word(textRemindersOnShort)},
		IconName: icons.Bell, Color: tui.ElementGreen, Tip: word(textRemindersOnTip), Action: actReminders}
	if m.quiet {
		reminders.Text, reminders.Short = word(textRemindersOff), []string{word(textRemindersOffShort)}
		reminders.IconName, reminders.Color, reminders.Tip = icons.Moon, tui.ElementPlain, word(textRemindersOffTip)
	}
	greenhouse := tui.StatusMark{Text: word(textGreenhouse), Short: []string{word(textGreenhouseShort)},
		Value: "21°", Width: 3,
		IconName: icons.Temperature, Color: tui.ElementOrange, Tip: word(textGreenhouseTip)}

	bar := tui.DefaultStatusBar()
	bar.Left = append([]tui.StatusItem{{Mark: reminders}}, bar.Left...)
	bar.Right = append([]tui.StatusItem{{Mark: greenhouse}}, bar.Right...)
	return bar
}

func (m *model) toggleReminders() {
	m.quiet = !m.quiet
	word := textRemindersOn
	if m.quiet {
		word = textRemindersOff
	}
	m.say(tui.MessageStatus, m.text.Lookup(word))
}
