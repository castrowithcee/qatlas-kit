package doctorview

import (
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The IDs of Catalog. They share the prefix "doctorview.", which an application leaves to this package.
const (
	TextColSeverity tui.TextID = "doctorview.col.severity"
	TextColSubject  tui.TextID = "doctorview.col.subject"
	TextColArea     tui.TextID = "doctorview.col.area"
	TextColRepair   tui.TextID = "doctorview.col.repair"

	TextSeverityError     tui.TextID = "doctorview.severity.error"
	TextSeverityWarning   tui.TextID = "doctorview.severity.warning"
	TextSeverityUnchecked tui.TextID = "doctorview.severity.unchecked"
	TextSeverityInfo      tui.TextID = "doctorview.severity.info"
	TextSeverityOK        tui.TextID = "doctorview.severity.ok"

	TextRepairAvailable tui.TextID = "doctorview.repair.available"
	TextRepairRoot      tui.TextID = "doctorview.repair.root"

	TextEmptyNotRun  tui.TextID = "doctorview.empty.notrun"
	TextEmptyRunning tui.TextID = "doctorview.empty.running"
	TextEmptyNone    tui.TextID = "doctorview.empty.none"

	TextDetailID     tui.TextID = "doctorview.detail.id"
	TextDetailArea   tui.TextID = "doctorview.detail.area"
	TextDetailCause  tui.TextID = "doctorview.detail.cause"
	TextDetailNext   tui.TextID = "doctorview.detail.next"
	TextDetailReason tui.TextID = "doctorview.detail.reason"
	TextDetailRepair tui.TextID = "doctorview.detail.repair"
	TextDetailRoot   tui.TextID = "doctorview.detail.root"
	TextDetailNoRoot tui.TextID = "doctorview.detail.noroot"

	TextKeyRepair  tui.TextID = "doctorview.key.repair"
	TextKeyRecheck tui.TextID = "doctorview.key.recheck"
	TextCommand    tui.TextID = "doctorview.command"

	TextRepairTitle           tui.TextID = "doctorview.confirm.title"
	TextRepairQuestion        tui.TextID = "doctorview.confirm.question"
	TextRepairConsequence     tui.TextID = "doctorview.confirm.consequence"
	TextRepairConsequenceRoot tui.TextID = "doctorview.confirm.consequenceroot"
	TextRepairConfirm         tui.TextID = "doctorview.confirm.run"
	TextRepairCancel          tui.TextID = "doctorview.confirm.cancel"

	TextChecking        tui.TextID = "doctorview.run.checking"
	TextRepairing       tui.TextID = "doctorview.run.repairing"
	TextCheckFailed     tui.TextID = "doctorview.run.checkfailed"
	TextRecheckFailed   tui.TextID = "doctorview.run.recheckfailed"
	TextRepairRan       tui.TextID = "doctorview.run.ran"
	TextRepairFailed    tui.TextID = "doctorview.run.failed"
	TextNowReports      tui.TextID = "doctorview.run.now"
	TextNoLongerReports tui.TextID = "doctorview.run.gone"
	TextNoRepair        tui.TextID = "doctorview.run.norepair"
)

// Catalog returns the texts of the view in English and German, for the application to merge into the
// catalog it hands tui.NewTranslator. Each call returns a new copy.
func Catalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			TextColSeverity: "Severity",
			TextColSubject:  "Subject",
			TextColArea:     "Area",
			TextColRepair:   "Repair",

			TextSeverityError:     "error",
			TextSeverityWarning:   "warning",
			TextSeverityUnchecked: "unchecked",
			TextSeverityInfo:      "info",
			TextSeverityOK:        "ok",

			TextRepairAvailable: "available",
			TextRepairRoot:      "needs root",

			TextEmptyNotRun:  "No check has run yet. Press %s to run the checks.",
			TextEmptyRunning: "The checks are running.",
			TextEmptyNone:    "No check reported a finding. Press %s to run the checks again.",

			TextDetailID:     "ID",
			TextDetailArea:   "Area",
			TextDetailCause:  "Cause",
			TextDetailNext:   "Next step",
			TextDetailReason: "Not checked because",
			TextDetailRepair: "Repair",
			TextDetailRoot:   "The repair needs root.",
			TextDetailNoRoot: "The repair needs no root.",

			TextKeyRepair:  "repair",
			TextKeyRecheck: "check again",
			TextCommand:    "Show the findings of the checks and repair them",

			TextRepairTitle:           "Repair",
			TextRepairQuestion:        "Repair %s?",
			TextRepairConsequence:     "These changes are made, then the check runs again.",
			TextRepairConsequenceRoot: "These changes are made with root rights, then the check runs again.",
			TextRepairConfirm:         "Repair",
			TextRepairCancel:          "Cancel",

			TextChecking:        "Running the checks …",
			TextRepairing:       "Repairing %s …",
			TextCheckFailed:     "The checks could not run: %s",
			TextRecheckFailed:   "The check could not run again: %s",
			TextRepairRan:       "The repair of %s ran.",
			TextRepairFailed:    "The repair of %s failed: %s.",
			TextNowReports:      "The check now reports %s.",
			TextNoLongerReports: "The check no longer reports it.",
			TextNoRepair:        "%s has no repair.",
		},
		i18n.German: {
			TextColSeverity: "Schwere",
			TextColSubject:  "Gegenstand",
			TextColArea:     "Bereich",
			TextColRepair:   "Reparatur",

			TextSeverityError:     "Fehler",
			TextSeverityWarning:   "Warnung",
			TextSeverityUnchecked: "nicht geprüft",
			TextSeverityInfo:      "Info",
			TextSeverityOK:        "ok",

			TextRepairAvailable: "verfügbar",
			TextRepairRoot:      "braucht root",

			TextEmptyNotRun:  "Noch keine Prüfung gelaufen. %s startet die Prüfungen.",
			TextEmptyRunning: "Die Prüfungen laufen.",
			TextEmptyNone:    "Keine Prüfung hat einen Befund gemeldet. %s prüft erneut.",

			TextDetailID:     "ID",
			TextDetailArea:   "Bereich",
			TextDetailCause:  "Ursache",
			TextDetailNext:   "Nächster Schritt",
			TextDetailReason: "Nicht geprüft, weil",
			TextDetailRepair: "Reparatur",
			TextDetailRoot:   "Die Reparatur braucht root-Rechte.",
			TextDetailNoRoot: "Die Reparatur braucht keine root-Rechte.",

			TextKeyRepair:  "reparieren",
			TextKeyRecheck: "erneut prüfen",
			TextCommand:    "Befunde der Prüfungen zeigen und reparieren",

			TextRepairTitle:           "Reparatur",
			TextRepairQuestion:        "%s reparieren?",
			TextRepairConsequence:     "Diese Änderungen werden ausgeführt, danach läuft die Prüfung erneut.",
			TextRepairConsequenceRoot: "Diese Änderungen werden mit root-Rechten ausgeführt, danach läuft die Prüfung erneut.",
			TextRepairConfirm:         "Reparieren",
			TextRepairCancel:          "Abbrechen",

			TextChecking:        "Die Prüfungen laufen …",
			TextRepairing:       "%s wird repariert …",
			TextCheckFailed:     "Die Prüfungen konnten nicht laufen: %s",
			TextRecheckFailed:   "Die Prüfung konnte nicht erneut laufen: %s",
			TextRepairRan:       "Die Reparatur von %s ist gelaufen.",
			TextRepairFailed:    "Die Reparatur von %s ist fehlgeschlagen: %s.",
			TextNowReports:      "Die Prüfung meldet jetzt %s.",
			TextNoLongerReports: "Die Prüfung meldet den Befund nicht mehr.",
			TextNoRepair:        "Für %s gibt es keine Reparatur.",
		},
	}
}
