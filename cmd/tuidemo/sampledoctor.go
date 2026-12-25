package main

import (
	"context"
	"errors"
	"sync"

	"github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// sampleHost is the invented machine the checks of the Doctor tab examine: a few flags in memory. The repairs
// set a flag and nothing else, so the program never changes the real host.
type sampleHost struct {
	mu    sync.Mutex
	fixed map[string]bool
}

func (h *sampleHost) isFixed(check string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.fixed[check]
}

func (h *sampleHost) fix(check string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fixed[check] = true
}

// doctorText is the ID of a text of a sample check: its field is title, cause, next, summary or step.
func doctorText(check, field string) tui.TextID {
	return tui.TextID("demo.doctor." + check + "." + field)
}

const (
	textDoctorReason     tui.TextID = "demo.doctor.reason"
	textDoctorExecFailed tui.TextID = "demo.doctor.exec.failed"
	textNoteViewDoctor   tui.TextID = "demo.note.view.doctor"
	textTabViewDoctor    tui.TextID = "demo.tab.view.doctor"
)

// sampleChecks builds the registry of the invented checks, with their texts in the language of text: one ok,
// one info, two warnings, an error and a check that needs root and so stays unchecked. Four findings carry a
// repair, of which two need root.
func sampleChecks(host *sampleHost, text tui.Translator) (*doctor.Registry, error) {
	reg := doctor.New(doctor.Options{NoRootReason: text.Lookup(textDoctorReason)})
	find := func(check string, sev doctor.Severity, repair *doctor.Repair) func(context.Context) ([]doctor.Finding, error) {
		return func(context.Context) ([]doctor.Finding, error) {
			if host.isFixed(check) {
				return nil, nil
			}
			return []doctor.Finding{{Severity: sev, Subject: text.Lookup(doctorText(check, "title")),
				Cause: text.Lookup(doctorText(check, "cause")), NextStep: text.Lookup(doctorText(check, "next")), Repair: repair}}, nil
		}
	}
	plan := func(check, step string, root bool) *doctor.Repair {
		return &doctor.Repair{Summary: text.Lookup(doctorText(check, "summary")), Display: []string{step}, NeedsRoot: root,
			Run: func(context.Context) error { host.fix(check); return nil }}
	}
	// Cached thumbnails come back by themselves, so this repair asks nothing.
	harmless := func(r *doctor.Repair) *doctor.Repair { r.Harmless = true; return r }
	for _, c := range []doctor.Check{
		{ID: "clock", Title: text.Lookup(doctorText("clock", "title")), Area: "system", Run: find("clock", doctor.SeverityOK, nil)},
		{ID: "update", Title: text.Lookup(doctorText("update", "title")), Area: "system", Run: find("update", doctor.SeverityInfo, nil)},
		{ID: "disk", Title: text.Lookup(doctorText("disk", "title")), Area: "storage",
			Run: find("disk", doctor.SeverityWarning, harmless(plan("disk", "rm -r ~/.cache/example-garden/thumbs", false)))},
		{ID: "backup", Title: text.Lookup(doctorText("backup", "title")), Area: "storage", NeedsRoot: true,
			Run: find("backup", doctor.SeverityWarning, nil)},
		{ID: "service", Title: text.Lookup(doctorText("service", "title")), Area: "service",
			Run: find("service", doctor.SeverityError, plan("service", "systemctl restart example-garden.service", true))},
		{ID: "socket", Title: text.Lookup(doctorText("socket", "title")), Area: "service",
			Run: find("socket", doctor.SeverityWarning, plan("socket", "chmod 660 /run/example-garden/ctl.sock", true))},
	} {
		if err := reg.Register(c); err != nil {
			return nil, err
		}
	}
	return reg, nil
}

// execute is the executor of the demo, the function an application supplies to run a repair after the
// confirmation. It runs the repair of the finding, which here only sets a flag in memory; the repair of the
// control socket is the one it refuses, so the failure of an executor can be tried.
func execute(text tui.Translator) func(context.Context, doctor.Finding) error {
	return func(ctx context.Context, f doctor.Finding) error {
		if f.Check == "socket" {
			return errors.New(text.Lookup(textDoctorExecFailed))
		}
		return f.Repair.Run(ctx)
	}
}

func doctorCatalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			textTabViewDoctor:    "Doctor",
			textDoctorReason:     "needs root rights, which the demo does not have",
			textDoctorExecFailed: "the demo executor refuses this repair (invented)",
			textNoteViewDoctor: "Findings of invented checks. {doctor.repair} repairs after a question, cached thumbnails at once, {reload} runs " +
				"every check again, {search} filters. Repairs only set a flag in memory. The control socket one fails on purpose. " +
				"The command doctor opens this tab from any area.",

			doctorText("clock", "title"):  "System clock",
			doctorText("update", "title"): "Program version",
			doctorText("update", "cause"): "Version 2.1 is available, version 2.0 is installed.",
			doctorText("update", "next"):  "Update when it suits you.",

			doctorText("disk", "title"):   "Free disk space",
			doctorText("disk", "cause"):   "Only 4 percent of the sample volume is free.",
			doctorText("disk", "next"):    "Remove cached files or add space.",
			doctorText("disk", "summary"): "Delete the cached thumbnails of the sample program.",

			doctorText("backup", "title"): "Backup target",
			doctorText("backup", "cause"): "The last backup is older than a week.",
			doctorText("backup", "next"):  "Run a backup.",

			doctorText("service", "title"):   "Garden service",
			doctorText("service", "cause"):   "The service example-garden.service is stopped.",
			doctorText("service", "next"):    "Start the service.",
			doctorText("service", "summary"): "Restart the service.",

			doctorText("socket", "title"):   "Control socket",
			doctorText("socket", "cause"):   "The socket ctl.sock can be read by every user.",
			doctorText("socket", "next"):    "Restrict the socket to its group.",
			doctorText("socket", "summary"): "Restrict the control socket to its group.",
		},
		i18n.German: {
			textTabViewDoctor:    "Doctor",
			textDoctorReason:     "braucht root-Rechte, die die Demo nicht hat",
			textDoctorExecFailed: "der Ausführer der Demo lehnt diese Reparatur ab (erfunden)",
			textNoteViewDoctor: "Befunde erfundener Prüfungen. {doctor.repair} repariert nach Rückfrage, Vorschaubilder sofort, {reload} prüft " +
				"erneut, {search} filtert. Reparaturen setzen nur ein Flag im Speicher, die am Steuer-Socket scheitert " +
				"absichtlich. Der Befehl doctor öffnet den Reiter aus jedem Bereich.",

			doctorText("clock", "title"):  "Systemuhr",
			doctorText("update", "title"): "Programmversion",
			doctorText("update", "cause"): "Version 2.1 ist verfügbar, Version 2.0 ist installiert.",
			doctorText("update", "next"):  "Aktualisiere, wenn es passt.",

			doctorText("disk", "title"):   "Freier Speicherplatz",
			doctorText("disk", "cause"):   "Nur 4 Prozent des Beispieldatenträgers sind frei.",
			doctorText("disk", "next"):    "Zwischengespeicherte Dateien entfernen oder Platz schaffen.",
			doctorText("disk", "summary"): "Die zwischengespeicherten Vorschaubilder des Beispielprogramms löschen.",

			doctorText("backup", "title"): "Sicherungsziel",
			doctorText("backup", "cause"): "Die letzte Sicherung ist älter als eine Woche.",
			doctorText("backup", "next"):  "Eine Sicherung ausführen.",

			doctorText("service", "title"):   "Gartendienst",
			doctorText("service", "cause"):   "Der Dienst example-garden.service ist gestoppt.",
			doctorText("service", "next"):    "Den Dienst starten.",
			doctorText("service", "summary"): "Den Dienst neu starten.",

			doctorText("socket", "title"):   "Steuer-Socket",
			doctorText("socket", "cause"):   "Der Socket ctl.sock kann von jedem Benutzer gelesen werden.",
			doctorText("socket", "next"):    "Den Socket auf seine Gruppe beschränken.",
			doctorText("socket", "summary"): "Den Steuer-Socket auf seine Gruppe beschränken.",
		},
	}
}
