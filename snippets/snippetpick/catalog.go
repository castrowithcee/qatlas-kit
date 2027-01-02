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
	TextHistory       tui.TextID = "snippetpick.history"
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

	TextButtonNew   tui.TextID = "snippetpick.button.new"
	TextButtonEdit  tui.TextID = "snippetpick.button.edit"
	TextEditNone    tui.TextID = "snippetpick.edit.none"
	TextEditFailed  tui.TextID = "snippetpick.edit.failed"
	TextEditDamaged tui.TextID = "snippetpick.edit.damaged"
	TextEditBinary  tui.TextID = "snippetpick.edit.binary"
	TextNoSource    tui.TextID = "snippetpick.edit.nosource"
	TextSaved       tui.TextID = "snippetpick.saved"
	TextSavedHidden tui.TextID = "snippetpick.saved.hidden"

	TextSaveTitle        tui.TextID = "snippetpick.save.title"
	TextEditTitle        tui.TextID = "snippetpick.save.edit"
	TextFormSave         tui.TextID = "snippetpick.save.save"
	TextFormCancel       tui.TextID = "snippetpick.save.cancel"
	TextFormBack         tui.TextID = "snippetpick.save.back"
	TextSectionEntry     tui.TextID = "snippetpick.save.section.entry"
	TextSectionVariable  tui.TextID = "snippetpick.save.section.variable"
	TextSectionShow      tui.TextID = "snippetpick.save.section.show"
	TextSectionMore      tui.TextID = "snippetpick.save.section.more"
	TextFieldName        tui.TextID = "snippetpick.save.name"
	TextFieldSource      tui.TextID = "snippetpick.save.source"
	TextFieldKind        tui.TextID = "snippetpick.save.kind"
	TextFieldPath        tui.TextID = "snippetpick.save.path"
	TextFieldCommand     tui.TextID = "snippetpick.save.command"
	TextFieldText        tui.TextID = "snippetpick.save.text"
	TextFieldScript      tui.TextID = "snippetpick.save.script"
	TextFieldArgs        tui.TextID = "snippetpick.save.args"
	TextFieldComment     tui.TextID = "snippetpick.save.comment"
	TextFieldDefault     tui.TextID = "snippetpick.save.default"
	TextFieldChoices     tui.TextID = "snippetpick.save.choices"
	TextFieldTags        tui.TextID = "snippetpick.save.tags"
	TextFieldOS          tui.TextID = "snippetpick.save.os"
	TextFieldShell       tui.TextID = "snippetpick.save.shell"
	TextFieldFiles       tui.TextID = "snippetpick.save.files"
	TextFieldConfirm     tui.TextID = "snippetpick.save.confirm"
	TextFieldKey         tui.TextID = "snippetpick.save.key"
	TextHintPath         tui.TextID = "snippetpick.save.hint.path"
	TextHintChoices      tui.TextID = "snippetpick.save.hint.choices"
	TextHintTags         tui.TextID = "snippetpick.save.hint.tags"
	TextHintShell        tui.TextID = "snippetpick.save.hint.shell"
	TextHintFiles        tui.TextID = "snippetpick.save.hint.files"
	TextHintConfirm      tui.TextID = "snippetpick.save.hint.confirm"
	TextHintKey          tui.TextID = "snippetpick.save.hint.key"
	TextNoteAsks         tui.TextID = "snippetpick.save.note.asks"
	TextNoteList         tui.TextID = "snippetpick.save.note.list"
	TextNoteOS           tui.TextID = "snippetpick.save.note.os"
	TextNoteOwn          tui.TextID = "snippetpick.save.note.own"
	TextNoteShared       tui.TextID = "snippetpick.save.note.shared"
	TextHiddenScript     tui.TextID = "snippetpick.save.hidden"
	TextMissingKeep      tui.TextID = "snippetpick.save.missing.keep"
	TextWarnMissing      tui.TextID = "snippetpick.save.warn.missing"
	TextWarnMissingAll   tui.TextID = "snippetpick.save.warn.missingall"
	TextWarnSyntax       tui.TextID = "snippetpick.save.warn.syntax"
	TextWarnDialect      tui.TextID = "snippetpick.save.warn.dialect"
	TextWarnDialects     tui.TextID = "snippetpick.save.warn.dialects"
	TextWarnComment      tui.TextID = "snippetpick.save.warn.comment"
	TextWarnHistory      tui.TextID = "snippetpick.save.warn.history"
	TextChoiceYes        tui.TextID = "snippetpick.save.yes"
	TextChoiceNo         tui.TextID = "snippetpick.save.no"
	TextChoiceSh         tui.TextID = "snippetpick.save.sh"
	TextChoiceBash       tui.TextID = "snippetpick.save.bash"
	TextChoiceZsh        tui.TextID = "snippetpick.save.zsh"
	TextChoicePowerShell tui.TextID = "snippetpick.save.powershell"

	TextLeaveQuestion     tui.TextID = "snippetpick.save.leave"
	TextSecretTitle       tui.TextID = "snippetpick.save.secret.title"
	TextSecretQuestion    tui.TextID = "snippetpick.save.secret.question"
	TextSecretConsequence tui.TextID = "snippetpick.save.secret.consequence"
	TextSecretYes         tui.TextID = "snippetpick.save.secret.yes"

	TextProblemNameEmpty     tui.TextID = "snippetpick.problem.nameempty"
	TextProblemNameNext      tui.TextID = "snippetpick.problem.namenext"
	TextProblemTextEmpty     tui.TextID = "snippetpick.problem.textempty"
	TextProblemTextNext      tui.TextID = "snippetpick.problem.textnext"
	TextProblemPathEmpty     tui.TextID = "snippetpick.problem.pathempty"
	TextProblemPath          tui.TextID = "snippetpick.problem.path"
	TextProblemPathUsed      tui.TextID = "snippetpick.problem.pathused"
	TextProblemPathNext      tui.TextID = "snippetpick.problem.pathnext"
	TextProblemArgs          tui.TextID = "snippetpick.problem.args"
	TextProblemArgsNext      tui.TextID = "snippetpick.problem.argsnext"
	TextProblemQuoted        tui.TextID = "snippetpick.problem.quoted"
	TextProblemQuotedNext    tui.TextID = "snippetpick.problem.quotednext"
	TextProblemPosition      tui.TextID = "snippetpick.problem.position"
	TextProblemPositionNext  tui.TextID = "snippetpick.problem.positionnext"
	TextProblemOwnScript     tui.TextID = "snippetpick.problem.ownscript"
	TextProblemOwnScriptNext tui.TextID = "snippetpick.problem.ownscriptnext"
	TextProblemPattern       tui.TextID = "snippetpick.problem.pattern"
	TextProblemPatternNext   tui.TextID = "snippetpick.problem.patternnext"
	TextProblemChanged       tui.TextID = "snippetpick.problem.changed"
	TextProblemChangedNext   tui.TextID = "snippetpick.problem.changednext"
	TextProblemBoth          tui.TextID = "snippetpick.problem.both"
	TextProblemBothNext      tui.TextID = "snippetpick.problem.bothnext"
	TextProblemGone          tui.TextID = "snippetpick.problem.gone"
	TextProblemPartly        tui.TextID = "snippetpick.problem.partly"
	TextProblemPartlyNext    tui.TextID = "snippetpick.problem.partlynext"
	TextProblemWrite         tui.TextID = "snippetpick.problem.write"
	TextProblemWriteNext     tui.TextID = "snippetpick.problem.writenext"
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
			TextHistory:       "Not used: a shell may take a ! or ^ for its history and then read a value as code: %s. Put the text with that sign in single quotes, or a blank after the !.",
			TextGone:          "it changed meanwhile and is no longer there",

			TextEmptyKey:    "No snippets yet. Press %s to write the first one.",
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

			TextButtonNew:   "New",
			TextButtonEdit:  "Edit",
			TextEditNone:    "Mark an entry first, then edit it.",
			TextEditFailed:  "This cannot be edited: %s",
			TextEditDamaged: "the metadata of the script are damaged, repair the file first: %s",
			TextEditBinary:  "the script is no text, so nobody could see what becomes an own version",
			TextNoSource:    "there is no source to write to. An own source has to be on first.",
			TextSaved:       "Saved: %s.",
			TextSavedHidden: "Saved: %s. It is not offered here, as its shell or its pattern does not fit.",

			TextSaveTitle:        "New snippet",
			TextEditTitle:        "Edit snippet",
			TextFormSave:         "Save",
			TextFormCancel:       "Cancel",
			TextFormBack:         "Back to the form",
			TextSectionEntry:     "Snippet",
			TextSectionVariable:  "Asks for %s",
			TextSectionShow:      "Where it shows",
			TextSectionMore:      "More",
			TextFieldName:        "Name",
			TextFieldSource:      "Save in",
			TextFieldKind:        "Kind",
			TextFieldPath:        "File",
			TextFieldCommand:     "Command",
			TextFieldText:        "Text",
			TextFieldScript:      "Script",
			TextFieldArgs:        "Arguments",
			TextFieldComment:     "Comment or example",
			TextFieldDefault:     "Default",
			TextFieldChoices:     "Choices (a, b)",
			TextFieldTags:        "Tags",
			TextFieldOS:          "System",
			TextFieldShell:       "Shell",
			TextFieldFiles:       "Pattern",
			TextFieldConfirm:     "Ask first",
			TextFieldKey:         "Key",
			TextHintPath:         "Below the folder of the scripts, such as backup/notes.sh.",
			TextHintChoices:      "A comma or enter ends each one. Any other value can still be given.",
			TextHintTags:         "A comma or enter ends each one.",
			TextHintShell:        "The shell the command is written for. For PowerShell it is offered only where that runs, else only where sh, bash or zsh does.",
			TextHintFiles:        "File name pattern such as *.log. The snippet is offered only if an entry matches.",
			TextHintConfirm:      "Ask every time before the snippet is used.",
			TextHintKey:          "The key that uses the snippet in this tool. Optional.",
			TextNoteAsks:         "%s asks for a value when it is used.",
			TextNoteList:         "%s stands for the selected entries.",
			TextNoteOS:           "For every system while none is ticked.",
			TextNoteOwn:          "This makes your own version. It takes the place of the one from %s, which stays as it is.",
			TextNoteShared:       "Everyone who uses %s gets it.",
			TextHiddenScript:     "No text (%d bytes). It stays as it is.",
			TextMissingKeep:      "choose the script it is now",
			TextWarnMissing:      "The text refers to the script %s, which %s does not hold.",
			TextWarnMissingAll:   "The text refers to the script %s, but %s holds no scripts yet.",
			TextWarnSyntax:       "Syntax error for %s in line %d, character %d. Correct the command, or save it anyway.",
			TextWarnDialect:      "Not every sh reads this command. Choose %s under Shell.",
			TextWarnDialects:     "Not every sh reads this command. Choose %s or %s under Shell.",
			TextWarnComment:      "In the input line of a shell this is not used, as it may read the comment before a value as code. Take quotes, brackets, $ and other signs out of the comment, or put it after the last value.",
			TextWarnHistory:      "In the input line of a shell this is not used, as it may take a ! or ^ for its history and then read a value as code. Put the text with that sign in single quotes, or a blank after the !.",
			TextChoiceYes:        "yes",
			TextChoiceNo:         "no",
			TextChoiceSh:         "General (sh)",
			TextChoiceBash:       "bash",
			TextChoiceZsh:        "zsh",
			TextChoicePowerShell: "PowerShell",

			TextLeaveQuestion:     "Drop what you typed?",
			TextSecretTitle:       "Password or token",
			TextSecretQuestion:    "Save this although it looks like a password or token?",
			TextSecretConsequence: "Look at: %s. It would stand readable in the file and stay in the history of the source. Write %s in its place and it is asked for when it is used.",
			TextSecretYes:         "Save anyway",

			TextProblemNameEmpty:     "The name is empty.",
			TextProblemNameNext:      "Give the snippet a name.",
			TextProblemTextEmpty:     "There is no text.",
			TextProblemTextNext:      "Type what the snippet holds.",
			TextProblemPathEmpty:     "The script has no file.",
			TextProblemPath:          "The file cannot have this name: %s",
			TextProblemPathUsed:      "There is a file with this name already. It was not touched.",
			TextProblemPathNext:      "Choose another name such as backup/notes.sh.",
			TextProblemArgs:          "The arguments cannot be read: %s",
			TextProblemArgsNext:      "Close every quote, and let a list of entries stand alone.",
			TextProblemQuoted:        "A placeholder stands in quotes where its value would not stay apart: %s",
			TextProblemQuotedNext:    "Close the quotes. Move a list of entries, and what stands in $( ) or in backticks, out of them.",
			TextProblemPosition:      "A placeholder stands where its value would not stay apart: %s",
			TextProblemPositionNext:  "Move the placeholder to where it is an argument of its own, not in a comment, a here-document or an expansion.",
			TextProblemOwnScript:     "The script %s lies in %s and not in your source.",
			TextProblemOwnScriptNext: "Choose one of yours, or edit that script in the list first, which makes your own version of it.",
			TextProblemPattern:       "The pattern is invalid.",
			TextProblemPatternNext:   "Use a file name pattern such as *.log or report-?.txt.",
			TextProblemChanged:       "The file changed since you opened it. Nothing was written, and your input is still here.",
			TextProblemChangedNext:   "What you did not change shows the new content now. Look at it, then save again.",
			TextProblemBoth:          "This changed there too and is now: %s",
			TextProblemBothNext:      "Saving again puts your input in its place.",
			TextProblemGone:          "The file is no longer there. Nothing was written, and your input is still here. Saving again adds it to %s as a new one.",
			TextProblemPartly:        "Only a part is saved yet: %s",
			TextProblemPartlyNext:    "Fix the cause and save again to finish it.",
			TextProblemWrite:         "Nothing was saved: %s",
			TextProblemWriteNext:     "Fix the cause and save again.",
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
			TextHistory:       "Nicht verwendet: Eine Shell bezieht ein ! oder ^ womöglich auf ihren Verlauf und liest dann einen Wert als Code: %s. Setze den Text mit diesem Zeichen in einfache Anführungszeichen oder ein Leerzeichen hinter das !.",
			TextGone:          "Es hat sich inzwischen geändert und ist nicht mehr da",

			TextEmptyKey:    "Noch keine Snippets. %s legt das erste an.",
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

			TextButtonNew:   "Neu",
			TextButtonEdit:  "Bearbeiten",
			TextEditNone:    "Markiere zuerst einen Eintrag und bearbeite ihn dann.",
			TextEditFailed:  "Das lässt sich nicht bearbeiten: %s",
			TextEditDamaged: "Die Angaben zum Skript sind beschädigt, repariere zuerst die Datei: %s",
			TextEditBinary:  "Das Skript ist kein Text, also sähe niemand, was zur eigenen Fassung wird",
			TextNoSource:    "Es gibt keine Quelle, in die geschrieben werden kann. Zuerst muss eine eigene Quelle eingeschaltet sein.",
			TextSaved:       "Gespeichert: %s.",
			TextSavedHidden: "Gespeichert: %s. Es wird hier nicht angeboten, weil die Shell oder das Muster nicht passt.",

			TextSaveTitle:        "Neues Snippet",
			TextEditTitle:        "Snippet bearbeiten",
			TextFormSave:         "Speichern",
			TextFormCancel:       "Abbrechen",
			TextFormBack:         "Zurück zum Formular",
			TextSectionEntry:     "Snippet",
			TextSectionVariable:  "Fragt nach %s",
			TextSectionShow:      "Wo es erscheint",
			TextSectionMore:      "Mehr",
			TextFieldName:        "Name",
			TextFieldSource:      "Ablegen in",
			TextFieldKind:        "Art",
			TextFieldPath:        "Datei",
			TextFieldCommand:     "Befehl",
			TextFieldText:        "Text",
			TextFieldScript:      "Skript",
			TextFieldArgs:        "Argumente",
			TextFieldComment:     "Kommentar oder Beispiel",
			TextFieldDefault:     "Vorgabe",
			TextFieldChoices:     "Auswahl (a, b)",
			TextFieldTags:        "Tags",
			TextFieldOS:          "System",
			TextFieldShell:       "Shell",
			TextFieldFiles:       "Muster",
			TextFieldConfirm:     "Erst fragen",
			TextFieldKey:         "Taste",
			TextHintPath:         "Unter dem Ordner der Skripte, etwa backup/notizen.sh.",
			TextHintChoices:      "Komma oder Enter schließt jeden Wert ab. Andere Werte bleiben möglich.",
			TextHintTags:         "Komma oder Enter schließt jeden Tag ab.",
			TextHintShell:        "Die Shell, für die der Befehl geschrieben ist. Für PowerShell wird er nur angeboten, wo PowerShell läuft, sonst nur, wo sh, bash oder zsh läuft.",
			TextHintFiles:        "Dateinamenmuster wie *.log. Das Snippet wird nur angeboten, wenn ein Eintrag passt.",
			TextHintConfirm:      "Vor jeder Verwendung des Snippets fragen.",
			TextHintKey:          "Die Taste, die das Snippet in diesem Werkzeug verwendet. Optional.",
			TextNoteAsks:         "%s fragt bei der Verwendung nach einem Wert.",
			TextNoteList:         "%s steht für die gewählten Einträge.",
			TextNoteOS:           "Für jedes System, solange keines angekreuzt ist.",
			TextNoteOwn:          "Das wird deine eigene Fassung. Sie tritt an die Stelle der aus %s, die unverändert bleibt.",
			TextNoteShared:       "Alle, die %s benutzen, bekommen es.",
			TextHiddenScript:     "Kein Text (%d Bytes). Er bleibt, wie er ist.",
			TextMissingKeep:      "wähle das Skript, das es jetzt ist",
			TextWarnMissing:      "Der Text verweist auf das Skript %s, das es in %s nicht gibt.",
			TextWarnMissingAll:   "Der Text verweist auf das Skript %s, aber in %s gibt es noch keine Skripte.",
			TextWarnSyntax:       "Syntaxfehler für %s in Zeile %d, Zeichen %d. Berichtige den Befehl oder speichere ihn trotzdem.",
			TextWarnDialect:      "Nicht jede sh versteht diesen Befehl. Wähle bei Shell %s.",
			TextWarnDialects:     "Nicht jede sh versteht diesen Befehl. Wähle bei Shell %s oder %s.",
			TextWarnComment:      "In der Eingabezeile einer Shell wird das nicht verwendet, weil sie den Kommentar vor einem Wert womöglich als Code liest. Nimm Anführungszeichen, Klammern, $ und andere Zeichen aus dem Kommentar oder setze ihn hinter den letzten Wert.",
			TextWarnHistory:      "In der Eingabezeile einer Shell wird das nicht verwendet, weil sie ein ! oder ^ womöglich auf ihren Verlauf bezieht und dann einen Wert als Code liest. Setze den Text mit diesem Zeichen in einfache Anführungszeichen oder ein Leerzeichen hinter das !.",
			TextChoiceYes:        "ja",
			TextChoiceNo:         "nein",
			TextChoiceSh:         "Allgemein (sh)",
			TextChoiceBash:       "bash",
			TextChoiceZsh:        "zsh",
			TextChoicePowerShell: "PowerShell",

			TextLeaveQuestion:     "Eingaben verwerfen?",
			TextSecretTitle:       "Passwort oder Token",
			TextSecretQuestion:    "Speichern, obwohl es nach Passwort oder Token aussieht?",
			TextSecretConsequence: "Sieh nach bei: %s. Es stünde lesbar in der Datei und bliebe im Verlauf der Quelle. Schreibe stattdessen %s, dann wird bei der Verwendung danach gefragt.",
			TextSecretYes:         "Trotzdem speichern",

			TextProblemNameEmpty:     "Der Name ist leer.",
			TextProblemNameNext:      "Gib dem Snippet einen Namen.",
			TextProblemTextEmpty:     "Der Text fehlt.",
			TextProblemTextNext:      "Gib ein, was das Snippet enthält.",
			TextProblemPathEmpty:     "Das Skript hat keine Datei.",
			TextProblemPath:          "Die Datei kann nicht so heißen: %s",
			TextProblemPathUsed:      "Eine Datei mit diesem Namen gibt es schon. Sie blieb unberührt.",
			TextProblemPathNext:      "Nimm einen anderen Namen wie backup/notizen.sh.",
			TextProblemArgs:          "Die Argumente lassen sich nicht lesen: %s",
			TextProblemArgsNext:      "Schließe jedes Anführungszeichen und lass die Liste der Einträge allein stehen.",
			TextProblemQuoted:        "Ein Platzhalter steht in Anführungszeichen, in denen sein Wert nicht für sich bliebe: %s",
			TextProblemQuotedNext:    "Schließe die Anführungszeichen. Setze eine Liste von Einträgen und was in $( ) oder in Backticks steht außerhalb von ihnen.",
			TextProblemPosition:      "Ein Platzhalter steht dort, wo sein Wert nicht für sich bliebe: %s",
			TextProblemPositionNext:  "Setze den Platzhalter dorthin, wo er ein eigenes Argument ist, nicht in einen Kommentar, ein Here-Dokument oder eine Expansion.",
			TextProblemOwnScript:     "Das Skript %s liegt in %s und nicht in deiner Quelle.",
			TextProblemOwnScriptNext: "Wähle eines von deinen oder bearbeite zuerst das Skript in der Liste, dann entsteht deine eigene Fassung davon.",
			TextProblemPattern:       "Das Muster ist ungültig.",
			TextProblemPatternNext:   "Nimm ein Dateinamenmuster wie *.log oder bericht-?.txt.",
			TextProblemChanged:       "Die Datei hat sich seit dem Öffnen geändert. Es wurde nichts geschrieben, und deine Eingaben stehen noch da.",
			TextProblemChangedNext:   "Was du nicht geändert hast, zeigt jetzt den neuen Stand. Sieh ihn dir an und speichere dann erneut.",
			TextProblemBoth:          "Das hat sich auch dort geändert und lautet jetzt: %s",
			TextProblemBothNext:      "Erneutes Speichern setzt deine Eingabe an die Stelle.",
			TextProblemGone:          "Die Datei ist nicht mehr da. Es wurde nichts geschrieben, und deine Eingaben stehen noch da. Erneutes Speichern legt sie in %s neu an.",
			TextProblemPartly:        "Erst ein Teil ist gespeichert: %s",
			TextProblemPartlyNext:    "Behebe die Ursache und speichere erneut, um es abzuschließen.",
			TextProblemWrite:         "Es wurde nichts gespeichert: %s",
			TextProblemWriteNext:     "Behebe die Ursache und speichere erneut.",
		},
	}
}
