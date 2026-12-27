package snippetpick

import (
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The IDs of Catalog. They share the prefix "snippetpick.", which an application leaves to this package.
const (
	TextTitle      tui.TextID = "snippetpick.title"
	TextColName    tui.TextID = "snippetpick.col.name"
	TextColCommand tui.TextID = "snippetpick.col.command"
	TextColKind    tui.TextID = "snippetpick.col.kind"
	TextColTags    tui.TextID = "snippetpick.col.tags"

	TextKindCommand tui.TextID = "snippetpick.kind.command"
	TextKindText    tui.TextID = "snippetpick.kind.text"
	TextKindScript  tui.TextID = "snippetpick.kind.script"
	TextRowMissing  tui.TextID = "snippetpick.row.missing"
	TextRowDamaged  tui.TextID = "snippetpick.row.damaged"

	TextFilterSource  tui.TextID = "snippetpick.filter.source"
	TextFilterTag     tui.TextID = "snippetpick.filter.tag"
	TextFilterSystem  tui.TextID = "snippetpick.filter.system"
	TextSystemLinux   tui.TextID = "snippetpick.system.linux"
	TextSystemMacOS   tui.TextID = "snippetpick.system.macos"
	TextSystemWindows tui.TextID = "snippetpick.system.windows"
	TextRest          tui.TextID = "snippetpick.rest"
	TextHidden        tui.TextID = "snippetpick.hidden"

	TextSourcesUnread tui.TextID = "snippetpick.err.sources"
	TextFilesDamaged  tui.TextID = "snippetpick.err.files"
	TextUseUnread     tui.TextID = "snippetpick.err.use"
	TextMissing       tui.TextID = "snippetpick.missing"
	TextDamaged       tui.TextID = "snippetpick.damaged"
	TextComment       tui.TextID = "snippetpick.comment"
	TextGone          tui.TextID = "snippetpick.gone"

	TextEmptyKey    tui.TextID = "snippetpick.empty.key"
	TextEmptyBare   tui.TextID = "snippetpick.empty.bare"
	TextEmptyNoFit  tui.TextID = "snippetpick.empty.nofit"
	TextEmptyFilter tui.TextID = "snippetpick.empty.filter"
	TextErrFormat   tui.TextID = "snippetpick.err.format"
	TextErrNewer    tui.TextID = "snippetpick.err.newer"
	TextErrRead     tui.TextID = "snippetpick.err.read"
	TextNotOffered  tui.TextID = "snippetpick.notoffered"
	TextUnusable    tui.TextID = "snippetpick.unusable"
	TextValuesTitle tui.TextID = "snippetpick.values.title"
	TextValuesFrom  tui.TextID = "snippetpick.values.from"
	TextValuesUse   tui.TextID = "snippetpick.values.use"
	TextValuesBack  tui.TextID = "snippetpick.values.back"

	TextConfirmTitle       tui.TextID = "snippetpick.confirm.title"
	TextConfirmQuestion    tui.TextID = "snippetpick.confirm.question"
	TextConfirmConsequence tui.TextID = "snippetpick.confirm.consequence"
	TextConfirmFrom        tui.TextID = "snippetpick.confirm.from"
	TextConfirmForeign     tui.TextID = "snippetpick.confirm.foreign"
	TextConfirmChanged     tui.TextID = "snippetpick.confirm.changed"
	TextConfirmStored      tui.TextID = "snippetpick.confirm.stored"
	TextConfirmScript      tui.TextID = "snippetpick.confirm.script"
	TextConfirmYes         tui.TextID = "snippetpick.confirm.yes"
	TextConfirmNo          tui.TextID = "snippetpick.confirm.no"

	TextLineTitle  tui.TextID = "snippetpick.line.title"
	TextLineUse    tui.TextID = "snippetpick.line.use"
	TextLineCancel tui.TextID = "snippetpick.line.cancel"
	TextLineUnread tui.TextID = "snippetpick.line.unread"

	TextSaveTitle    tui.TextID = "snippetpick.save.title"
	TextSaveLead     tui.TextID = "snippetpick.save.lead"
	TextFieldName    tui.TextID = "snippetpick.save.name"
	TextFieldCommand tui.TextID = "snippetpick.save.command"
	TextFieldTags    tui.TextID = "snippetpick.save.tags"
	TextFieldFiles   tui.TextID = "snippetpick.save.files"
	TextFieldConfirm tui.TextID = "snippetpick.save.confirm"
	TextFieldKey     tui.TextID = "snippetpick.save.key"
	TextFieldShell   tui.TextID = "snippetpick.save.shell"
	TextHintName     tui.TextID = "snippetpick.save.hint.name"
	TextHintCommand  tui.TextID = "snippetpick.save.hint.command"
	TextHintTags     tui.TextID = "snippetpick.save.hint.tags"
	TextHintFiles    tui.TextID = "snippetpick.save.hint.files"
	TextHintConfirm  tui.TextID = "snippetpick.save.hint.confirm"
	TextHintKey      tui.TextID = "snippetpick.save.hint.key"
	TextHintShell    tui.TextID = "snippetpick.save.hint.shell"
	TextChoiceYes    tui.TextID = "snippetpick.save.yes"
	TextChoiceNo     tui.TextID = "snippetpick.save.no"

	TextChoiceSh         tui.TextID = "snippetpick.save.sh"
	TextChoicePowerShell tui.TextID = "snippetpick.save.powershell"

	TextProblemNameEmpty    tui.TextID = "snippetpick.problem.nameempty"
	TextProblemNameNext     tui.TextID = "snippetpick.problem.namenext"
	TextProblemNameUsed     tui.TextID = "snippetpick.problem.nameused"
	TextProblemCommandEmpty tui.TextID = "snippetpick.problem.commandempty"
	TextProblemCommandNext  tui.TextID = "snippetpick.problem.commandnext"
	TextProblemQuoted       tui.TextID = "snippetpick.problem.quoted"
	TextProblemQuotedNext   tui.TextID = "snippetpick.problem.quotednext"
	TextProblemPosition     tui.TextID = "snippetpick.problem.position"
	TextProblemPositionNext tui.TextID = "snippetpick.problem.positionnext"
	TextProblemScript       tui.TextID = "snippetpick.problem.script"
	TextProblemScriptNext   tui.TextID = "snippetpick.problem.scriptnext"
	TextProblemPattern      tui.TextID = "snippetpick.problem.pattern"
	TextProblemPatternNext  tui.TextID = "snippetpick.problem.patternnext"
	TextProblemChanged      tui.TextID = "snippetpick.problem.changed"
	TextProblemChangedNext  tui.TextID = "snippetpick.problem.changednext"
	TextProblemWrite        tui.TextID = "snippetpick.problem.write"
	TextProblemWriteNext    tui.TextID = "snippetpick.problem.writenext"
)

// Catalog returns the texts of this package in English and German, for the application to merge into the
// catalog it hands tui.NewTranslator. Each call returns a new copy.
func Catalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			TextTitle:      "Snippets",
			TextColName:    "Name",
			TextColCommand: "Content",
			TextColKind:    "Kind",
			TextColTags:    "Tags",

			TextKindCommand: "command",
			TextKindText:    "text",
			TextKindScript:  "script",
			TextRowMissing:  "script missing: %s",
			TextRowDamaged:  "damaged",

			TextFilterSource:  "Source",
			TextFilterTag:     "Tag",
			TextFilterSystem:  "System",
			TextSystemLinux:   "Linux",
			TextSystemMacOS:   "macOS",
			TextSystemWindows: "Windows",
			TextRest:          "Found by search only: %d.",
			TextHidden:        "Hidden by filters: %d.",

			TextSourcesUnread: "Sources that cannot be read: %d, such as %s.",
			TextFilesDamaged:  "Files left out: %d, such as %s.",
			TextUseUnread:     "What was used and agreed to before is not known: %s.",
			TextMissing:       "Not used: %s does not hold the script %s. Put it back, or let the snippet refer to another one.",
			TextDamaged:       "Not used: the metadata of the script are damaged: %s.",
			TextComment:       "Not used: a shell may read a comment before a value as code, and then the value too: %s. Take quotes, brackets, $ and other signs out of the comment, or put it after the last value.",
			TextGone:          "it changed meanwhile and is no longer there",

			TextEmptyKey:    "No snippets yet. Press %s on a command to save it as the first one.",
			TextEmptyBare:   "No snippets yet. Save a command as a snippet to create the first one.",
			TextEmptyNoFit:  "No snippet fits the selected entries.",
			TextEmptyFilter: "Nothing passes the filters.",
			TextErrFormat:   "The snippets cannot be read: %s",
			TextErrNewer:    "The snippets were written by a newer version: %s",
			TextErrRead:     "The snippets could not be loaded: %s",
			TextNotOffered:  "%d not offered: a pattern or a placeholder is invalid.",
			TextUnusable:    "This snippet cannot be used: %s",
			TextValuesTitle: "Values",
			TextValuesFrom:  "%s from %s",
			TextValuesUse:   "Use",
			TextValuesBack:  "Back",

			TextConfirmTitle:       "Confirm",
			TextConfirmQuestion:    "Use %s?",
			TextConfirmConsequence: "This snippet asks first. After your answer the tool gets it.",
			TextConfirmFrom:        "Use %s from %s?",
			TextConfirmForeign:     "Others wrote it, and you have not agreed to this content yet. You are asked again once it changes.",
			TextConfirmChanged:     "It changed after you chose it. This is how it is now.",
			TextConfirmStored:      "The snippet as it is stored:",
			TextConfirmScript:      "The script %s:",
			TextConfirmYes:         "Use",
			TextConfirmNo:          "Cancel",

			TextLineTitle:  "Edit the line, then use it",
			TextLineUse:    "use line",
			TextLineCancel: "cancel",
			TextLineUnread: "Not read yet: showing more.",

			TextSaveTitle:        "Save as snippet",
			TextSaveLead:         "Name and command are required. An empty pair of braces stands for the selected entries, a name in double braces for a value asked for later.",
			TextFieldName:        "Name",
			TextFieldCommand:     "Command",
			TextFieldTags:        "Tags",
			TextFieldFiles:       "Pattern",
			TextFieldConfirm:     "Ask first",
			TextFieldKey:         "Key",
			TextFieldShell:       "Shell",
			TextHintName:         "Unique in the collection.",
			TextHintCommand:      "Shown and run as written. Placeholders stay outside quotes.",
			TextHintTags:         "Separated by commas.",
			TextHintFiles:        "File name pattern such as *.log. The snippet is offered only if an entry matches.",
			TextHintConfirm:      "Ask before the snippet is used.",
			TextHintKey:          "The key that uses the snippet in this tool. Optional.",
			TextHintShell:        "The shell the command is written for. It is offered only where that shell runs.",
			TextChoiceYes:        "yes",
			TextChoiceNo:         "no",
			TextChoiceSh:         "sh",
			TextChoicePowerShell: "PowerShell",

			TextProblemNameEmpty:    "The name is empty.",
			TextProblemNameNext:     "Give the snippet a name.",
			TextProblemNameUsed:     "A snippet with this name exists.",
			TextProblemCommandEmpty: "The command is empty.",
			TextProblemCommandNext:  "Type the command.",
			TextProblemQuoted:       "A placeholder stands in quotes: %s",
			TextProblemQuotedNext:   "Move the placeholder out of the quotes, since the shell would not keep its values apart there.",
			TextProblemPosition:     "A placeholder stands where its value would not stay apart: %s",
			TextProblemPositionNext: "Move the placeholder to where it is an argument of its own, not in a comment, a here-document or an expansion.",
			TextProblemScript:       "The command refers to a script, which this collection cannot hold: %s",
			TextProblemScriptNext:   "Write the path of the script instead of the reference.",
			TextProblemPattern:      "The pattern is invalid.",
			TextProblemPatternNext:  "Use a file name pattern such as *.log or report-?.txt.",
			TextProblemChanged:      "The snippets changed since they were read. Nothing was written.",
			TextProblemChangedNext:  "Save again to add the snippet to the current content.",
			TextProblemWrite:        "The snippet was not saved: %s",
			TextProblemWriteNext:    "Nothing was written. Fix the cause and save again.",
		},
		i18n.German: {
			TextTitle:      "Snippets",
			TextColName:    "Name",
			TextColCommand: "Inhalt",
			TextColKind:    "Art",
			TextColTags:    "Tags",

			TextKindCommand: "Befehl",
			TextKindText:    "Text",
			TextKindScript:  "Skript",
			TextRowMissing:  "Skript fehlt: %s",
			TextRowDamaged:  "beschädigt",

			TextFilterSource:  "Quelle",
			TextFilterTag:     "Tag",
			TextFilterSystem:  "System",
			TextSystemLinux:   "Linux",
			TextSystemMacOS:   "macOS",
			TextSystemWindows: "Windows",
			TextRest:          "Nur über die Suche: %d.",
			TextHidden:        "Durch Filter ausgeblendet: %d.",

			TextSourcesUnread: "Nicht lesbare Quellen: %d, etwa %s.",
			TextFilesDamaged:  "Ausgelassene Dateien: %d, etwa %s.",
			TextUseUnread:     "Frühere Benutzung und Zustimmung sind nicht bekannt: %s.",
			TextMissing:       "Nicht verwendet: In %s fehlt das Skript %s. Lege es wieder an oder lass das Snippet auf ein anderes verweisen.",
			TextDamaged:       "Nicht verwendet: Die Angaben zum Skript sind beschädigt: %s.",
			TextComment:       "Nicht verwendet: Eine Shell liest einen Kommentar vor einem Wert womöglich als Code und dann auch den Wert: %s. Nimm Anführungszeichen, Klammern, $ und andere Zeichen aus dem Kommentar oder setze ihn hinter den letzten Wert.",
			TextGone:          "Es hat sich inzwischen geändert und ist nicht mehr da",

			TextEmptyKey:    "Noch keine Snippets. %s auf einem Befehl speichert ihn als erstes.",
			TextEmptyBare:   "Noch keine Snippets. Speichere einen Befehl als Snippet, um das erste anzulegen.",
			TextEmptyNoFit:  "Kein Snippet passt zu den gewählten Einträgen.",
			TextEmptyFilter: "Nichts passt zu den Filtern.",
			TextErrFormat:   "Die Snippets lassen sich nicht lesen: %s",
			TextErrNewer:    "Die Snippets stammen von einer neueren Version: %s",
			TextErrRead:     "Die Snippets ließen sich nicht laden: %s",
			TextNotOffered:  "%d nicht angeboten: Ein Muster oder ein Platzhalter ist ungültig.",
			TextUnusable:    "Dieses Snippet lässt sich nicht verwenden: %s",
			TextValuesTitle: "Werte",
			TextValuesFrom:  "%s aus %s",
			TextValuesUse:   "Verwenden",
			TextValuesBack:  "Zurück",

			TextConfirmTitle:       "Bestätigen",
			TextConfirmQuestion:    "%s verwenden?",
			TextConfirmConsequence: "Dieses Snippet fragt zuerst. Nach deiner Antwort bekommt es das Werkzeug.",
			TextConfirmFrom:        "%s aus %s verwenden?",
			TextConfirmForeign:     "Andere haben es geschrieben, und du hast diesem Inhalt noch nicht zugestimmt. Nach einer Änderung wirst du erneut gefragt.",
			TextConfirmChanged:     "Es hat sich nach deiner Wahl geändert. So sieht es jetzt aus.",
			TextConfirmStored:      "Das Snippet, wie es gespeichert ist:",
			TextConfirmScript:      "Das Skript %s:",
			TextConfirmYes:         "Verwenden",
			TextConfirmNo:          "Abbrechen",

			TextLineTitle:  "Zeile ändern, dann verwenden",
			TextLineUse:    "Zeile verwenden",
			TextLineCancel: "abbrechen",
			TextLineUnread: "Noch nicht gelesen: zeige mehr.",

			TextSaveTitle:        "Als Snippet speichern",
			TextSaveLead:         "Name und Befehl sind Pflicht. Ein leeres Paar geschweifter Klammern steht für die gewählten Einträge, ein Name in doppelten geschweiften Klammern für einen Wert, der später erfragt wird.",
			TextFieldName:        "Name",
			TextFieldCommand:     "Befehl",
			TextFieldTags:        "Tags",
			TextFieldFiles:       "Muster",
			TextFieldConfirm:     "Erst fragen",
			TextFieldKey:         "Taste",
			TextFieldShell:       "Shell",
			TextHintName:         "Eindeutig in der Sammlung.",
			TextHintCommand:      "Wird so gezeigt und ausgeführt. Platzhalter stehen nicht in Anführungszeichen.",
			TextHintTags:         "Durch Kommas getrennt.",
			TextHintFiles:        "Dateinamenmuster wie *.log. Das Snippet wird nur angeboten, wenn ein Eintrag passt.",
			TextHintConfirm:      "Vor der Verwendung des Snippets fragen.",
			TextHintKey:          "Die Taste, die das Snippet in diesem Werkzeug verwendet. Optional.",
			TextHintShell:        "Die Shell, für die der Befehl geschrieben ist. Er wird nur angeboten, wo diese Shell läuft.",
			TextChoiceYes:        "ja",
			TextChoiceNo:         "nein",
			TextChoiceSh:         "sh",
			TextChoicePowerShell: "PowerShell",

			TextProblemNameEmpty:    "Der Name ist leer.",
			TextProblemNameNext:     "Gib dem Snippet einen Namen.",
			TextProblemNameUsed:     "Ein Snippet mit diesem Namen gibt es schon.",
			TextProblemCommandEmpty: "Der Befehl ist leer.",
			TextProblemCommandNext:  "Gib den Befehl ein.",
			TextProblemQuoted:       "Ein Platzhalter steht in Anführungszeichen: %s",
			TextProblemQuotedNext:   "Setze den Platzhalter außerhalb der Anführungszeichen, denn die Shell hielte seine Werte dort nicht auseinander.",
			TextProblemPosition:     "Ein Platzhalter steht dort, wo sein Wert nicht für sich bliebe: %s",
			TextProblemPositionNext: "Setze den Platzhalter dorthin, wo er ein eigenes Argument ist, nicht in einen Kommentar, ein Here-Dokument oder eine Expansion.",
			TextProblemScript:       "Der Befehl verweist auf ein Skript, das diese Sammlung nicht enthalten kann: %s",
			TextProblemScriptNext:   "Schreibe den Pfad des Skripts statt des Verweises.",
			TextProblemPattern:      "Das Muster ist ungültig.",
			TextProblemPatternNext:  "Nimm ein Dateinamenmuster wie *.log oder bericht-?.txt.",
			TextProblemChanged:      "Die Snippets haben sich seit dem Lesen geändert. Es wurde nichts geschrieben.",
			TextProblemChangedNext:  "Speichere erneut, um das Snippet zum aktuellen Stand hinzuzufügen.",
			TextProblemWrite:        "Das Snippet wurde nicht gespeichert: %s",
			TextProblemWriteNext:    "Es wurde nichts geschrieben. Behebe die Ursache und speichere erneut.",
		},
	}
}
