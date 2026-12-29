package main

import (
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The texts of the sample list.
const (
	textGardenState         tui.TextID = "demo.garden.state"
	textGardenIdle          tui.TextID = "demo.garden.idle"
	textGardenRunning       tui.TextID = "demo.garden.running"
	textGardenFailed        tui.TextID = "demo.garden.failed"
	textGardenProposed      tui.TextID = "demo.garden.proposed"
	textGardenRejectedState tui.TextID = "demo.garden.rejectedstate"
	textGardenAny           tui.TextID = "demo.garden.any"
	textGardenEmpty         tui.TextID = "demo.garden.empty"

	textGardenFinished    tui.TextID = "demo.garden.finished"
	textGardenBroke       tui.TextID = "demo.garden.broke"
	textGardenBrokeDetail tui.TextID = "demo.garden.brokedetail"
	textGardenMarkRunning tui.TextID = "demo.garden.mark.running"
	textGardenMarkFailed  tui.TextID = "demo.garden.mark.failed"

	textGardenMarkRunningShort tui.TextID = "demo.garden.mark.running.short"
	textGardenMarkFailedShort  tui.TextID = "demo.garden.mark.failed.short"

	textGardenNewTitle    tui.TextID = "demo.garden.new.title"
	textGardenNewName     tui.TextID = "demo.garden.new.name"
	textGardenAdded       tui.TextID = "demo.garden.added"
	textGardenEditTitle   tui.TextID = "demo.garden.edit.title"
	textGardenEditBed     tui.TextID = "demo.garden.edit.bed"
	textGardenEdited      tui.TextID = "demo.garden.edited"
	textGardenRenameTitle tui.TextID = "demo.garden.rename.title"
	textGardenRenameName  tui.TextID = "demo.garden.rename.name"
	textGardenRenamed     tui.TextID = "demo.garden.renamed"

	textGardenDeleteTitle           tui.TextID = "demo.garden.delete.title"
	textGardenDeleteQuestion        tui.TextID = "demo.garden.delete.question"
	textGardenDeleteConsequence     tui.TextID = "demo.garden.delete.consequence"
	textGardenDeleted               tui.TextID = "demo.garden.deleted"
	textGardenApproveTitle          tui.TextID = "demo.garden.approve.title"
	textGardenApproveQuestion       tui.TextID = "demo.garden.approve.question"
	textGardenApproveConsequence    tui.TextID = "demo.garden.approve.consequence"
	textGardenApproveAllTitle       tui.TextID = "demo.garden.approveall.title"
	textGardenApproveAllQuestion    tui.TextID = "demo.garden.approveall.question"
	textGardenApproveAllConsequence tui.TextID = "demo.garden.approveall.consequence"
	textGardenApprovedAll           tui.TextID = "demo.garden.approvedall"

	textGardenCopyOf    tui.TextID = "demo.garden.copyof"
	textGardenCloned    tui.TextID = "demo.garden.cloned"
	textGardenTestOK    tui.TextID = "demo.garden.test.ok"
	textGardenTestFails tui.TextID = "demo.garden.test.fails"
	textGardenStarted   tui.TextID = "demo.garden.started"
	textGardenRestarted tui.TextID = "demo.garden.restarted"
	textGardenStopped   tui.TextID = "demo.garden.stopped"
	textGardenCancelled tui.TextID = "demo.garden.cancelled"
	textGardenApproved  tui.TextID = "demo.garden.approved"
	textGardenRejected  tui.TextID = "demo.garden.rejected"
	textGardenReloaded  tui.TextID = "demo.garden.reloaded"

	textGardenLogTitle    tui.TextID = "demo.garden.log.title"
	textGardenLogHeading  tui.TextID = "demo.garden.log.heading"
	textGardenLogStart    tui.TextID = "demo.garden.log.start"
	textGardenLogRunning  tui.TextID = "demo.garden.log.running"
	textGardenLogFailed   tui.TextID = "demo.garden.log.failed"
	textGardenLogProposed tui.TextID = "demo.garden.log.proposed"
	textGardenLogIdle     tui.TextID = "demo.garden.log.idle"
)

// gardenStateText is the word of each state in the list.
var gardenStateText = map[gstate]tui.TextID{stIdle: textGardenIdle, stRunning: textGardenRunning, stFailed: textGardenFailed,
	stProposed: textGardenProposed, stRejected: textGardenRejectedState}

func gardenCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textGardenState:         "State",
			textGardenIdle:          "ready",
			textGardenRunning:       "running",
			textGardenFailed:        "failed",
			textGardenProposed:      "proposed",
			textGardenRejectedState: "rejected",
			textGardenAny:           "all",
			textGardenEmpty:         "No entries here. {new} adds one.",

			textGardenFinished:    "%s finished",
			textGardenBroke:       "%s failed: the valve is blocked",
			textGardenBrokeDetail: "The bed %s was not watered. Restart the job once the valve moves.",
			textGardenMarkRunning: "running",
			textGardenMarkFailed:  "failed",

			textGardenMarkRunningShort: "run",
			textGardenMarkFailedShort:  "fail",

			textGardenNewTitle:    "New entry",
			textGardenNewName:     "Name of the new entry:",
			textGardenAdded:       "%s added",
			textGardenEditTitle:   "Edit entry",
			textGardenEditBed:     "Bed of %s:",
			textGardenEdited:      "%s now stands in %s",
			textGardenRenameTitle: "Rename entry",
			textGardenRenameName:  "New name for %s:",
			textGardenRenamed:     "Renamed to %s",

			textGardenDeleteTitle:           "Delete entry",
			textGardenDeleteQuestion:        "Delete %s?",
			textGardenDeleteConsequence:     "The entry is gone for good.",
			textGardenDeleted:               "%s deleted",
			textGardenApproveTitle:          "Approve",
			textGardenApproveQuestion:       "Approve %s?",
			textGardenApproveConsequence:    "It becomes a ready entry.",
			textGardenApproveAllTitle:       "Approve all",
			textGardenApproveAllQuestion:    "Approve all %d open proposals?",
			textGardenApproveAllConsequence: "Each becomes a ready entry.",
			textGardenApprovedAll:           "%d proposals approved",

			textGardenCopyOf:    "%s copy",
			textGardenCloned:    "Duplicated as %s",
			textGardenTestOK:    "%s: the test passed",
			textGardenTestFails: "%s: the test fails, the valve is blocked",
			textGardenStarted:   "%s started",
			textGardenRestarted: "%s started again",
			textGardenStopped:   "%s stopped",
			textGardenCancelled: "%s cancelled",
			textGardenApproved:  "%s approved",
			textGardenRejected:  "%s rejected",
			textGardenReloaded:  "%d entries read again",

			textGardenLogTitle:    "Output",
			textGardenLogHeading:  "Output of %s",
			textGardenLogStart:    "Last watered %s in %s.",
			textGardenLogRunning:  "Running: step %d of %d.",
			textGardenLogFailed:   "The last run ended: the valve is blocked.",
			textGardenLogProposed: "A proposal: nothing has run yet.",
			textGardenLogIdle:     "Ready, nothing is running.",
		},
		i18n.German: {
			textGardenState:         "Zustand",
			textGardenIdle:          "bereit",
			textGardenRunning:       "läuft",
			textGardenFailed:        "fehlgeschlagen",
			textGardenProposed:      "vorgeschlagen",
			textGardenRejectedState: "abgelehnt",
			textGardenAny:           "alle",
			textGardenEmpty:         "Hier gibt es keine Einträge. {new} legt einen an.",

			textGardenFinished:    "%s ist fertig",
			textGardenBroke:       "%s ist fehlgeschlagen: Das Ventil klemmt",
			textGardenBrokeDetail: "Das Beet %s wurde nicht gegossen. Die Aufgabe neu starten, sobald sich das Ventil bewegt.",
			textGardenMarkRunning: "laufend",
			textGardenMarkFailed:  "fehlgeschlagen",

			textGardenMarkRunningShort: "läuft",
			textGardenMarkFailedShort:  "Fehler",

			textGardenNewTitle:    "Neuer Eintrag",
			textGardenNewName:     "Name des neuen Eintrags:",
			textGardenAdded:       "%s angelegt",
			textGardenEditTitle:   "Eintrag bearbeiten",
			textGardenEditBed:     "Beet von %s:",
			textGardenEdited:      "%s steht jetzt in %s",
			textGardenRenameTitle: "Eintrag umbenennen",
			textGardenRenameName:  "Neuer Name für %s:",
			textGardenRenamed:     "Umbenannt in %s",

			textGardenDeleteTitle:           "Eintrag löschen",
			textGardenDeleteQuestion:        "%s löschen?",
			textGardenDeleteConsequence:     "Der Eintrag ist danach weg.",
			textGardenDeleted:               "%s gelöscht",
			textGardenApproveTitle:          "Freigeben",
			textGardenApproveQuestion:       "%s freigeben?",
			textGardenApproveConsequence:    "Der Vorschlag wird zu einem bereiten Eintrag.",
			textGardenApproveAllTitle:       "Alle freigeben",
			textGardenApproveAllQuestion:    "Alle %d offenen Vorschläge freigeben?",
			textGardenApproveAllConsequence: "Jeder wird zu einem bereiten Eintrag.",
			textGardenApprovedAll:           "%d Vorschläge freigegeben",

			textGardenCopyOf:    "%s Kopie",
			textGardenCloned:    "Dupliziert als %s",
			textGardenTestOK:    "%s: Test bestanden",
			textGardenTestFails: "%s: Der Test schlägt fehl, das Ventil klemmt",
			textGardenStarted:   "%s gestartet",
			textGardenRestarted: "%s neu gestartet",
			textGardenStopped:   "%s gestoppt",
			textGardenCancelled: "%s abgebrochen",
			textGardenApproved:  "%s freigegeben",
			textGardenRejected:  "%s abgelehnt",
			textGardenReloaded:  "%d Einträge neu gelesen",

			textGardenLogTitle:    "Ausgabe",
			textGardenLogHeading:  "Ausgabe von %s",
			textGardenLogStart:    "Zuletzt gegossen am %s in %s.",
			textGardenLogRunning:  "Läuft: Schritt %d von %d.",
			textGardenLogFailed:   "Der letzte Lauf endete: Das Ventil klemmt.",
			textGardenLogProposed: "Ein Vorschlag: Noch ist nichts gelaufen.",
			textGardenLogIdle:     "Bereit, nichts läuft.",
		},
	}
}
