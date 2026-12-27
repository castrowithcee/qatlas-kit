package snippetmanage

import (
	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/snippets/snippetsource"
	"github.com/castrowithcee/qatlas-kit/tui"
)

// The IDs of Catalog. They share the prefix "snippetmanage.", which an application leaves to this package. Each
// snippetsource.Kind also has the ID "snippetmanage.kind.<kind>" and each snippetsource.Step "snippetmanage.step.<step>".
const (
	TextTitle             tui.TextID = "snippetmanage.title"
	TextOwnTitle          tui.TextID = "snippetmanage.own.title"
	TextOwnLocal          tui.TextID = "snippetmanage.own.local"
	TextOthersTitle       tui.TextID = "snippetmanage.others.title"
	TextOthersLead        tui.TextID = "snippetmanage.others.lead"
	TextCountOne          tui.TextID = "snippetmanage.count.one"
	TextCountMany         tui.TextID = "snippetmanage.count.many"
	TextAccessRead        tui.TextID = "snippetmanage.access.read"
	TextAccessWrite       tui.TextID = "snippetmanage.access.write"
	TextStateLocal        tui.TextID = "snippetmanage.state.local"
	TextStateNew          tui.TextID = "snippetmanage.state.new"
	TextStateUpToDate     tui.TextID = "snippetmanage.state.uptodate"
	TextStatePending      tui.TextID = "snippetmanage.state.pending"
	TextStateOff          tui.TextID = "snippetmanage.state.off"
	TextReading           tui.TextID = "snippetmanage.reading"
	TextBusy              tui.TextID = "snippetmanage.busy"
	TextSwitchOn          tui.TextID = "snippetmanage.switch.on"
	TextSwitchOff         tui.TextID = "snippetmanage.switch.off"
	TextButtonConnect     tui.TextID = "snippetmanage.button.connect"
	TextButtonSync        tui.TextID = "snippetmanage.button.sync"
	TextButtonDisconnect  tui.TextID = "snippetmanage.button.disconnect"
	TextButtonRemove      tui.TextID = "snippetmanage.button.remove"
	TextButtonAdd         tui.TextID = "snippetmanage.button.add"
	TextButtonCancel      tui.TextID = "snippetmanage.button.cancel"
	TextButtonRetry       tui.TextID = "snippetmanage.button.retry"
	TextButtonGiveUp      tui.TextID = "snippetmanage.button.giveup"
	TextButtonLater       tui.TextID = "snippetmanage.button.later"
	TextButtonDoConnect   tui.TextID = "snippetmanage.button.doconnect"
	TextButtonDoAdd       tui.TextID = "snippetmanage.button.doadd"
	TextButtonDiscard     tui.TextID = "snippetmanage.button.discard"
	TextRunningSync       tui.TextID = "snippetmanage.running.sync"
	TextRunningConnect    tui.TextID = "snippetmanage.running.connect"
	TextRunningAdd        tui.TextID = "snippetmanage.running.add"
	TextRunningSwitch     tui.TextID = "snippetmanage.running.switch"
	TextRunningDisconnect tui.TextID = "snippetmanage.running.disconnect"
	TextRunningRemove     tui.TextID = "snippetmanage.running.remove"
	TextRunningToken      tui.TextID = "snippetmanage.running.token"
	TextRunningImpact     tui.TextID = "snippetmanage.running.impact"
	TextRunningAbandon    tui.TextID = "snippetmanage.running.abandon"
	TextConnected         tui.TextID = "snippetmanage.done.connected"
	TextSynced            tui.TextID = "snippetmanage.done.synced"
	TextDisconnected      tui.TextID = "snippetmanage.done.disconnected"
	TextRemoved           tui.TextID = "snippetmanage.done.removed"
	TextTokenRemoved      tui.TextID = "snippetmanage.done.tokenremoved"
	TextGivenUp           tui.TextID = "snippetmanage.done.givenup"
	TextCancelled         tui.TextID = "snippetmanage.done.cancelled"
	TextFormConnect       tui.TextID = "snippetmanage.form.connect"
	TextFormAdd           tui.TextID = "snippetmanage.form.add"
	TextLeadConnect       tui.TextID = "snippetmanage.form.connect.lead"
	TextLeadAdd           tui.TextID = "snippetmanage.form.add.lead"
	TextFieldAddress      tui.TextID = "snippetmanage.field.address"
	TextFieldAddressHint  tui.TextID = "snippetmanage.field.address.hint"
	TextFieldName         tui.TextID = "snippetmanage.field.name"
	TextFieldNameHint     tui.TextID = "snippetmanage.field.name.hint"
	TextSameAddress       tui.TextID = "snippetmanage.form.sameaddress"
	TextAskDisconnect     tui.TextID = "snippetmanage.ask.disconnect"
	TextDisconnectKeeps   tui.TextID = "snippetmanage.ask.disconnect.keeps"
	TextAskRemove         tui.TextID = "snippetmanage.ask.remove"
	TextRemoveLoses       tui.TextID = "snippetmanage.ask.remove.loses"
	TextImpactUnsent      tui.TextID = "snippetmanage.impact.unsent"
	TextImpactOwnStay     tui.TextID = "snippetmanage.impact.own"
	TextImpactKeyStays    tui.TextID = "snippetmanage.impact.key.stays"
	TextImpactKeyGoes     tui.TextID = "snippetmanage.impact.key.goes"
	TextImpactTokenStays  tui.TextID = "snippetmanage.impact.token"
	TextAskDiscard        tui.TextID = "snippetmanage.ask.discard"
	TextDiscardLoses      tui.TextID = "snippetmanage.ask.discard.loses"
	TextTokenTitle        tui.TextID = "snippetmanage.token.title"
	TextTokenNote         tui.TextID = "snippetmanage.token.note"
	TextAskToken          tui.TextID = "snippetmanage.ask.token"
	TextTokenGoes         tui.TextID = "snippetmanage.ask.token.goes"
	TextButtonAccess      tui.TextID = "snippetmanage.button.access"
	TextButtonShowKey     tui.TextID = "snippetmanage.button.showkey"
	TextButtonHostKey     tui.TextID = "snippetmanage.button.hostkey"
	TextButtonToken       tui.TextID = "snippetmanage.button.token"
	TextButtonDeployKey   tui.TextID = "snippetmanage.button.deploykey"
	TextButtonCopyKey     tui.TextID = "snippetmanage.button.copykey"
	TextButtonCheckAgain  tui.TextID = "snippetmanage.button.checkagain"
	TextButtonTrust       tui.TextID = "snippetmanage.button.trust"
	TextButtonBack        tui.TextID = "snippetmanage.button.back"
	TextRunningSetToken   tui.TextID = "snippetmanage.running.settoken"
	TextRunningDeployKey  tui.TextID = "snippetmanage.running.deploykey"
	TextRunningAccept     tui.TextID = "snippetmanage.running.accept"
	TextAccessChoose      tui.TextID = "snippetmanage.access.choose"
	TextAccessTokenStored tui.TextID = "snippetmanage.access.tokenstored"
	TextAccessKeyStored   tui.TextID = "snippetmanage.access.keystored"
	TextFormToken         tui.TextID = "snippetmanage.form.token"
	TextFieldUser         tui.TextID = "snippetmanage.field.user"
	TextFieldUserHint     tui.TextID = "snippetmanage.field.user.hint"
	TextTokenEmpty        tui.TextID = "snippetmanage.token.empty"
	TextTokenEnter        tui.TextID = "snippetmanage.token.enter"
	TextTokenAgain        tui.TextID = "snippetmanage.token.again"
	TextKeyAdd            tui.TextID = "snippetmanage.key.add"
	TextKeyAddWrite       tui.TextID = "snippetmanage.key.addwrite"
	TextHostKeyHost       tui.TextID = "snippetmanage.hostkey.host"
	TextHostKeyType       tui.TextID = "snippetmanage.hostkey.type"
	TextHostKeyPrint      tui.TextID = "snippetmanage.hostkey.fingerprint"
	TextKindName          tui.TextID = "snippetmanage.kind.name"
	TextStepOtherName     tui.TextID = "snippetmanage.step.other-name"
)

func kindText(k snippetsource.Kind) tui.TextID { return tui.TextID("snippetmanage.kind." + string(k)) }

func stepText(s snippetsource.Step) tui.TextID { return tui.TextID("snippetmanage.step." + string(s)) }

// running is the line of each job that runs.
var running = map[jobKind]tui.TextID{
	jobSync:       TextRunningSync,
	jobConnect:    TextRunningConnect,
	jobAdd:        TextRunningAdd,
	jobSwitch:     TextRunningSwitch,
	jobDisconnect: TextRunningDisconnect,
	jobRemove:     TextRunningRemove,
	jobToken:      TextRunningToken,
	jobImpact:     TextRunningImpact,
	jobAbandon:    TextRunningAbandon,
	jobSetToken:   TextRunningSetToken,
	jobDeployKey:  TextRunningDeployKey,
	jobAccept:     TextRunningAccept,
}

// Catalog returns the texts of the panel in English and German, for tui.NewTranslator or a catalog of the application.
func Catalog() i18n.Catalogs[tui.TextID] {
	return i18n.Catalogs[tui.TextID]{
		i18n.English: {
			TextTitle:                               "Snippet sources",
			TextOwnTitle:                            "Your snippets",
			TextOwnLocal:                            "Only on this device. Connect a private repository to have them on all of yours.",
			TextOthersTitle:                         "More snippets",
			TextOthersLead:                          "From other repositories. What changes there arrives by itself.",
			TextCountOne:                            "%s snippet in %s",
			TextCountMany:                           "%s snippets in %s",
			TextAccessRead:                          "read only",
			TextAccessWrite:                         "read and write",
			TextStateLocal:                          "Only on this device.",
			TextStateNew:                            "Connected, not transferred yet.",
			TextStateUpToDate:                       "Up to date.",
			TextStatePending:                        "Changes wait to be sent.",
			TextStateOff:                            "Off.",
			TextReading:                             "Reading the sources…",
			TextBusy:                                "Another action runs for this source.",
			TextSwitchOn:                            "on",
			TextSwitchOff:                           "off",
			TextButtonConnect:                       "Connect repository",
			TextButtonSync:                          "Sync now",
			TextButtonDisconnect:                    "Disconnect",
			TextButtonRemove:                        "Remove",
			TextButtonAdd:                           "Add repository",
			TextButtonCancel:                        "Cancel",
			TextButtonRetry:                         "Try again",
			TextButtonGiveUp:                        "Give up",
			TextButtonLater:                         "Later",
			TextButtonDoConnect:                     "Connect",
			TextButtonDoAdd:                         "Add",
			TextButtonDiscard:                       "Delete anyway",
			TextRunningSync:                         "Syncing…",
			TextRunningConnect:                      "Connecting…",
			TextRunningAdd:                          "Adding the repository…",
			TextRunningSwitch:                       "Switching…",
			TextRunningDisconnect:                   "Disconnecting…",
			TextRunningRemove:                       "Removing…",
			TextRunningToken:                        "Removing the token…",
			TextRunningImpact:                       "Checking what would stay…",
			TextRunningAbandon:                      "Taking it back…",
			TextConnected:                           "Connected.",
			TextSynced:                              "Synced.",
			TextDisconnected:                        "Disconnected.",
			TextRemoved:                             "Removed.",
			TextTokenRemoved:                        "Token removed from this device.",
			TextGivenUp:                             "Taken back.",
			TextCancelled:                           "Cancelled.",
			TextFormConnect:                         "Connect repository",
			TextFormAdd:                             "Add repository",
			TextLeadConnect:                         "Use a private one, empty or with snippets from another device of yours. Every git server works.",
			TextLeadAdd:                             "You can use its snippets here, and change them if you may write to it.",
			TextFieldAddress:                        "Address",
			TextFieldAddressHint:                    "Such as git@example.com:you/snippets.git",
			TextFieldName:                           "Name in the list",
			TextFieldNameHint:                       "Letters, digits, hyphens and underscores",
			TextSameAddress:                         "%s has this address already. Send it again to go on.",
			TextAskDisconnect:                       "Disconnect the repository?",
			TextDisconnectKeeps:                     "Your snippets stay on this device (%d in %s). What was sent stays in the repository.",
			TextAskRemove:                           "Remove %s?",
			TextRemoveLoses:                         "Its folder is deleted from this device (%s, snippets: %d). The repository stays as it is.",
			TextImpactUnsent:                        "There are changes that were not sent.",
			TextImpactOwnStay:                       "Your own versions of its snippets stay.",
			TextImpactKeyStays:                      "The deploy key stays on this device.",
			TextImpactKeyGoes:                       "Its deploy key is deleted from this device.",
			TextImpactTokenStays:                    "The token for %s stays on this device.",
			TextAskDiscard:                          "Delete the changes that were not sent?",
			TextDiscardLoses:                        "The changes of %s exist on this device only and are lost for good.",
			TextTokenTitle:                          "Token for %s",
			TextTokenNote:                           "Kept on this device only, used for every repository there it may open.",
			TextAskToken:                            "Remove the token for %s?",
			TextTokenGoes:                           "It is deleted from this device. It stays valid at the server until you revoke it there.",
			TextButtonAccess:                        "Give access",
			TextButtonShowKey:                       "Show deploy key",
			TextButtonHostKey:                       "Check server key",
			TextButtonToken:                         "Token",
			TextButtonDeployKey:                     "Deploy key",
			TextButtonCopyKey:                       "Copy key",
			TextButtonCheckAgain:                    "Check again",
			TextButtonTrust:                         "Trust this key",
			TextButtonBack:                          "Back",
			TextRunningSetToken:                     "Storing the token…",
			TextRunningDeployKey:                    "Reading the deploy key…",
			TextRunningAccept:                       "Saving the key of the server…",
			TextAccessChoose:                        "Choose how this device gets access.",
			TextAccessTokenStored:                   "A token for %s is stored here. Check at the server what it may, or enter another one.",
			TextAccessKeyStored:                     "A deploy key lies on this device. Check that it is added at the server.",
			TextFormToken:                           "Access with a token",
			TextFieldUser:                           "User name (optional)",
			TextFieldUserHint:                       "Most servers do not need one",
			TextTokenEmpty:                          "No token was entered.",
			TextTokenEnter:                          "Type or paste it.",
			TextTokenAgain:                          "Enter the token again.",
			TextKeyAdd:                              "Add this key to the repository as a deploy key. It opens nothing else, and its private half stays on this device.",
			TextKeyAddWrite:                         "Add this key to the repository as a deploy key, with write access. It opens nothing else, and its private half stays on this device.",
			TextHostKeyHost:                         "Server: %s",
			TextHostKeyType:                         "Key type: %s",
			TextHostKeyPrint:                        "Fingerprint: %s",
			"snippetmanage.kind.cancelled":          "The action was cancelled.",
			"snippetmanage.kind.unreachable":        "The server cannot be reached.",
			"snippetmanage.kind.no-access":          "This device may not open the repository.",
			"snippetmanage.kind.read-only":          "This device may not write to the repository.",
			"snippetmanage.kind.unknown-host-key":   "The key of the server is not known yet.",
			"snippetmanage.kind.changed-host-key":   "The key of the server changed, which can mean that someone is in between.",
			"snippetmanage.kind.token-store":        "The store of the tokens cannot be used.",
			"snippetmanage.kind.rejected":           "The server refused the changes.",
			"snippetmanage.kind.diverged":           "The changes of this device and of the repository do not fit together.",
			"snippetmanage.kind.unfinished":         "The folder holds unfinished Git work.",
			"snippetmanage.kind.other-branch":       "The folder is on another branch.",
			"snippetmanage.kind.detached":           "The folder is on no branch.",
			"snippetmanage.kind.git-busy":           "Git works in the folder or left a lock.",
			"snippetmanage.kind.no-git":             "Git is not installed.",
			"snippetmanage.kind.no-repository":      "The folder has no Git repository yet.",
			"snippetmanage.kind.no-remote":          "No repository is connected.",
			"snippetmanage.kind.has-remote":         "Another repository is connected already.",
			"snippetmanage.kind.own":                "This is your own collection, which is not removed.",
			"snippetmanage.kind.provided":           "This source belongs to the tool and cannot be removed.",
			"snippetmanage.kind.unsent":             "Changes on this device were not sent yet.",
			"snippetmanage.kind.unknown-source":     "The source is not in the list.",
			"snippetmanage.kind.name":               "This name cannot be used.",
			"snippetmanage.kind.name-taken":         "A source has this name already.",
			"snippetmanage.kind.folder-in-use":      "A folder with this name holds files already.",
			"snippetmanage.kind.address":            "This address cannot be used.",
			"snippetmanage.kind.credentials":        "The address holds a password or token.",
			"snippetmanage.kind.no-token":           "There is no token for this host.",
			"snippetmanage.kind.newer-version":      "A file was written by a newer version.",
			"snippetmanage.kind.damaged-file":       "A file is damaged.",
			"snippetmanage.kind.busy":               "Another action runs for this source.",
			"snippetmanage.kind.other":              "It failed.",
			"snippetmanage.step.retry":              "Try again.",
			"snippetmanage.step.wait":               "Wait until it is done.",
			"snippetmanage.step.give-access":        "Give it access with a token or a deploy key.",
			"snippetmanage.step.allow-writing":      "Allow writing at the server, or use another token or key.",
			"snippetmanage.step.accept-host-key":    "Compare its fingerprint and accept it.",
			"snippetmanage.step.inspect-host-key":   "Check the server with the tools of ssh before you go on.",
			"snippetmanage.step.unlock-token-store": "Unlock the store and try again.",
			"snippetmanage.step.check-branch-rules": "Check the rules of the branch at the server.",
			"snippetmanage.step.rename-file":        "Rename one of the files named below, then sync.",
			"snippetmanage.step.finish-git-work":    "Finish or abort that work with Git, then try again.",
			"snippetmanage.step.switch-branch":      "Switch to the branch of the repository with Git.",
			"snippetmanage.step.clear-git-lock":     "Wait, or delete the lock file named below.",
			"snippetmanage.step.install-git":        "Install Git and try again.",
			"snippetmanage.step.connect":            "Connect a repository first.",
			"snippetmanage.step.disconnect-first":   "Disconnect it first.",
			"snippetmanage.step.turn-off":           "Turn it off instead.",
			"snippetmanage.step.sync-first":         "Sync first, or delete the changes.",
			"snippetmanage.step.reload":             "Open this page again.",
			"snippetmanage.step.other-name":         "Choose another name.",
			"snippetmanage.step.fix-address":        "Correct the address.",
			"snippetmanage.step.update-program":     "Update this program.",
			"snippetmanage.step.repair-file":        "Repair the file named below.",
			"snippetmanage.step.read-detail":        "The text below says why.",
		},
		i18n.German: {
			TextTitle:                               "Snippet-Quellen",
			TextOwnTitle:                            "Deine Snippets",
			TextOwnLocal:                            "Nur auf diesem Gerät. Verbinde ein privates Repository, um sie auf allen deinen Geräten zu haben.",
			TextOthersTitle:                         "Weitere Snippets",
			TextOthersLead:                          "Aus anderen Repositorys. Was sich dort ändert, kommt von selbst an.",
			TextCountOne:                            "%s Snippet in %s",
			TextCountMany:                           "%s Snippets in %s",
			TextAccessRead:                          "nur lesen",
			TextAccessWrite:                         "lesen und schreiben",
			TextStateLocal:                          "Nur auf diesem Gerät.",
			TextStateNew:                            "Verbunden, noch nicht übertragen.",
			TextStateUpToDate:                       "Aktuell.",
			TextStatePending:                        "Änderungen warten auf die Übertragung.",
			TextStateOff:                            "Aus.",
			TextReading:                             "Die Quellen werden gelesen…",
			TextBusy:                                "Für diese Quelle läuft gerade eine andere Aktion.",
			TextSwitchOn:                            "an",
			TextSwitchOff:                           "aus",
			TextButtonConnect:                       "Repository verbinden",
			TextButtonSync:                          "Jetzt abgleichen",
			TextButtonDisconnect:                    "Trennen",
			TextButtonRemove:                        "Entfernen",
			TextButtonAdd:                           "Repository hinzufügen",
			TextButtonCancel:                        "Abbrechen",
			TextButtonRetry:                         "Erneut versuchen",
			TextButtonGiveUp:                        "Aufgeben",
			TextButtonLater:                         "Später",
			TextButtonDoConnect:                     "Verbinden",
			TextButtonDoAdd:                         "Hinzufügen",
			TextButtonDiscard:                       "Trotzdem löschen",
			TextRunningSync:                         "Abgleich läuft…",
			TextRunningConnect:                      "Verbindung wird hergestellt…",
			TextRunningAdd:                          "Repository wird hinzugefügt…",
			TextRunningSwitch:                       "Wird umgeschaltet…",
			TextRunningDisconnect:                   "Wird getrennt…",
			TextRunningRemove:                       "Wird entfernt…",
			TextRunningToken:                        "Token wird entfernt…",
			TextRunningImpact:                       "Es wird geprüft, was bleibt…",
			TextRunningAbandon:                      "Wird zurückgenommen…",
			TextConnected:                           "Verbunden.",
			TextSynced:                              "Abgeglichen.",
			TextDisconnected:                        "Getrennt.",
			TextRemoved:                             "Entfernt.",
			TextTokenRemoved:                        "Token von diesem Gerät entfernt.",
			TextGivenUp:                             "Zurückgenommen.",
			TextCancelled:                           "Abgebrochen.",
			TextFormConnect:                         "Repository verbinden",
			TextFormAdd:                             "Repository hinzufügen",
			TextLeadConnect:                         "Nimm ein privates, leer oder mit Snippets von einem deiner anderen Geräte. Jeder Git-Server geht.",
			TextLeadAdd:                             "Du kannst seine Snippets hier nutzen und sie ändern, wenn du hineinschreiben darfst.",
			TextFieldAddress:                        "Adresse",
			TextFieldAddressHint:                    "Zum Beispiel git@example.com:you/snippets.git",
			TextFieldName:                           "Name in der Liste",
			TextFieldNameHint:                       "Buchstaben, Ziffern, Bindestriche und Unterstriche",
			TextSameAddress:                         "%s hat diese Adresse schon. Sende erneut, um fortzufahren.",
			TextAskDisconnect:                       "Repository trennen?",
			TextDisconnectKeeps:                     "Deine Snippets bleiben auf diesem Gerät (%d in %s). Was übertragen wurde, bleibt im Repository.",
			TextAskRemove:                           "%s entfernen?",
			TextRemoveLoses:                         "Ihr Ordner wird von diesem Gerät gelöscht (%s, Snippets: %d). Das Repository bleibt, wie es ist.",
			TextImpactUnsent:                        "Es gibt Änderungen, die nicht übertragen wurden.",
			TextImpactOwnStay:                       "Deine eigenen Versionen seiner Snippets bleiben.",
			TextImpactKeyStays:                      "Der Deploy-Key bleibt auf diesem Gerät.",
			TextImpactKeyGoes:                       "Ihr Deploy-Key wird von diesem Gerät gelöscht.",
			TextImpactTokenStays:                    "Das Token für %s bleibt auf diesem Gerät.",
			TextAskDiscard:                          "Nicht übertragene Änderungen löschen?",
			TextDiscardLoses:                        "Die Änderungen von %s gibt es nur auf diesem Gerät. Sie sind dann endgültig verloren.",
			TextTokenTitle:                          "Token für %s",
			TextTokenNote:                           "Nur auf diesem Gerät gespeichert und für jedes Repository dort verwendet, das es öffnen darf.",
			TextAskToken:                            "Token für %s entfernen?",
			TextTokenGoes:                           "Es wird von diesem Gerät gelöscht. Beim Server bleibt es gültig, bis du es dort widerrufst.",
			TextButtonAccess:                        "Zugang geben",
			TextButtonShowKey:                       "Deploy-Key anzeigen",
			TextButtonHostKey:                       "Serverschlüssel prüfen",
			TextButtonToken:                         "Token",
			TextButtonDeployKey:                     "Deploy-Key",
			TextButtonCopyKey:                       "Schlüssel kopieren",
			TextButtonCheckAgain:                    "Erneut prüfen",
			TextButtonTrust:                         "Diesem Schlüssel vertrauen",
			TextButtonBack:                          "Zurück",
			TextRunningSetToken:                     "Token wird hinterlegt…",
			TextRunningDeployKey:                    "Deploy-Key wird gelesen…",
			TextRunningAccept:                       "Schlüssel des Servers wird gespeichert…",
			TextAccessChoose:                        "Wähle, wie dieses Gerät Zugang bekommt.",
			TextAccessTokenStored:                   "Für %s ist hier ein Token hinterlegt. Prüfe beim Server, was es darf, oder gib ein anderes ein.",
			TextAccessKeyStored:                     "Auf diesem Gerät liegt ein Deploy-Key. Prüfe, ob er beim Server hinterlegt ist.",
			TextFormToken:                           "Zugang mit Token",
			TextFieldUser:                           "Benutzername (freiwillig)",
			TextFieldUserHint:                       "Die meisten Server brauchen keinen",
			TextTokenEmpty:                          "Es wurde kein Token eingegeben.",
			TextTokenEnter:                          "Tippe oder füge es ein.",
			TextTokenAgain:                          "Gib das Token erneut ein.",
			TextKeyAdd:                              "Hinterlege diesen Schlüssel beim Repository als Deploy-Key. Er öffnet nichts anderes, und seine private Hälfte bleibt auf diesem Gerät.",
			TextKeyAddWrite:                         "Hinterlege diesen Schlüssel beim Repository als Deploy-Key mit Schreibrecht. Er öffnet nichts anderes, und seine private Hälfte bleibt auf diesem Gerät.",
			TextHostKeyHost:                         "Server: %s",
			TextHostKeyType:                         "Schlüsselart: %s",
			TextHostKeyPrint:                        "Fingerabdruck: %s",
			"snippetmanage.kind.cancelled":          "Die Aktion wurde abgebrochen.",
			"snippetmanage.kind.unreachable":        "Der Server ist nicht erreichbar.",
			"snippetmanage.kind.no-access":          "Dieses Gerät darf das Repository nicht öffnen.",
			"snippetmanage.kind.read-only":          "Dieses Gerät darf nicht in das Repository schreiben.",
			"snippetmanage.kind.unknown-host-key":   "Der Schlüssel des Servers ist noch nicht bekannt.",
			"snippetmanage.kind.changed-host-key":   "Der Schlüssel des Servers hat sich geändert. Das kann heißen, dass sich jemand dazwischengeschaltet hat.",
			"snippetmanage.kind.token-store":        "Der Speicher der Tokens ist nicht nutzbar.",
			"snippetmanage.kind.rejected":           "Der Server hat die Änderungen abgelehnt.",
			"snippetmanage.kind.diverged":           "Die Änderungen dieses Geräts und des Repositorys passen nicht zusammen.",
			"snippetmanage.kind.unfinished":         "Im Ordner liegt nicht abgeschlossene Git-Arbeit.",
			"snippetmanage.kind.other-branch":       "Der Ordner ist auf einem anderen Branch.",
			"snippetmanage.kind.detached":           "Der Ordner ist auf keinem Branch.",
			"snippetmanage.kind.git-busy":           "Git arbeitet im Ordner oder hat eine Sperre hinterlassen.",
			"snippetmanage.kind.no-git":             "Git ist nicht installiert.",
			"snippetmanage.kind.no-repository":      "Der Ordner hat noch kein Git-Repository.",
			"snippetmanage.kind.no-remote":          "Es ist kein Repository verbunden.",
			"snippetmanage.kind.has-remote":         "Es ist schon ein anderes Repository verbunden.",
			"snippetmanage.kind.own":                "Das ist deine eigene Sammlung. Sie wird nicht entfernt.",
			"snippetmanage.kind.provided":           "Diese Quelle gehört zum Werkzeug und lässt sich nicht entfernen.",
			"snippetmanage.kind.unsent":             "Änderungen auf diesem Gerät wurden noch nicht übertragen.",
			"snippetmanage.kind.unknown-source":     "Die Quelle steht nicht in der Liste.",
			"snippetmanage.kind.name":               "Dieser Name geht nicht.",
			"snippetmanage.kind.name-taken":         "Eine Quelle hat diesen Namen schon.",
			"snippetmanage.kind.folder-in-use":      "Ein Ordner mit diesem Namen enthält schon Dateien.",
			"snippetmanage.kind.address":            "Diese Adresse geht nicht.",
			"snippetmanage.kind.credentials":        "Die Adresse enthält ein Passwort oder Token.",
			"snippetmanage.kind.no-token":           "Für diesen Host gibt es kein Token.",
			"snippetmanage.kind.newer-version":      "Eine Datei stammt von einer neueren Version.",
			"snippetmanage.kind.damaged-file":       "Eine Datei ist beschädigt.",
			"snippetmanage.kind.busy":               "Für diese Quelle läuft gerade eine andere Aktion.",
			"snippetmanage.kind.other":              "Es ist fehlgeschlagen.",
			"snippetmanage.step.retry":              "Versuche es erneut.",
			"snippetmanage.step.wait":               "Warte, bis sie fertig ist.",
			"snippetmanage.step.give-access":        "Gib Zugang mit einem Token oder einem Deploy-Key.",
			"snippetmanage.step.allow-writing":      "Erlaube das Schreiben beim Server oder nimm ein anderes Token oder einen anderen Schlüssel.",
			"snippetmanage.step.accept-host-key":    "Vergleiche den Fingerabdruck und bestätige ihn.",
			"snippetmanage.step.inspect-host-key":   "Prüfe den Server mit den Werkzeugen von ssh, bevor du weitermachst.",
			"snippetmanage.step.unlock-token-store": "Entsperre den Speicher und versuche es erneut.",
			"snippetmanage.step.check-branch-rules": "Prüfe die Regeln des Branches beim Server.",
			"snippetmanage.step.rename-file":        "Benenne eine der unten genannten Dateien um und gleiche dann ab.",
			"snippetmanage.step.finish-git-work":    "Schließe die Arbeit mit Git ab oder brich sie ab und versuche es erneut.",
			"snippetmanage.step.switch-branch":      "Wechsle mit Git auf den Branch des Repositorys.",
			"snippetmanage.step.clear-git-lock":     "Warte oder lösche die unten genannte Sperrdatei.",
			"snippetmanage.step.install-git":        "Installiere Git und versuche es erneut.",
			"snippetmanage.step.connect":            "Verbinde zuerst ein Repository.",
			"snippetmanage.step.disconnect-first":   "Trenne es zuerst.",
			"snippetmanage.step.turn-off":           "Schalte sie stattdessen aus.",
			"snippetmanage.step.sync-first":         "Gleiche zuerst ab oder lösche die Änderungen.",
			"snippetmanage.step.reload":             "Öffne diese Seite erneut.",
			"snippetmanage.step.other-name":         "Wähle einen anderen Namen.",
			"snippetmanage.step.fix-address":        "Korrigiere die Adresse.",
			"snippetmanage.step.update-program":     "Aktualisiere dieses Programm.",
			"snippetmanage.step.repair-file":        "Repariere die unten genannte Datei.",
			"snippetmanage.step.read-detail":        "Der Text darunter nennt den Grund.",
		},
	}
}
