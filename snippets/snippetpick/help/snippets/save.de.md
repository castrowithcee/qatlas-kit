---
title: Snippet anlegen oder ändern
keywords: [Snippets, Skripte, Neu, Ändern, Speichern, Name, Tags, Variablen, Auswahl, Shell, bash, zsh, Syntaxfehler, Muster, Taste, eigene Fassung, Passwort]
---
# Snippet anlegen oder ändern

Gib einen Namen ein, wähle die Art und schreibe den Text, der mehrere Zeilen haben darf. Ein Befehl läuft in einer Shell, ein Text wird nur übergeben, und ein Skript ist eine Datei mit Inhalt und Argumenten. Tags helfen, den Eintrag später zu finden. Vorhandene werden vorgeschlagen, und Enter oder ein Komma fügt eines hinzu.

{save} oder ein Klick auf „Speichern“ schreibt den Eintrag. Enter speichert nie. Was nicht stimmt, steht an seinem Feld, und bis es stimmt, wird nichts geschrieben. {back} führt zur Liste zurück und fragt vorher, wenn du etwas geändert hast.

## Variablen

Schreibe einen Namen wie `wer` in doppelten geschweiften Klammern, und das Formular zeigt sofort einen Teil dafür. Der Kommentar oder das Beispiel steht bei der Verwendung unter dem Feld, die Vorgabe steht schon darin, und die Auswahl wird neben jedem anderen Wert angeboten. Nimmst du den Namen aus dem Text, verschwindet der Teil. Schreibst du ihn wieder, sind deine Eingaben wieder da, solange das Formular offen ist. Bei einem Skript stehen die Namen in den Argumenten, nicht im Inhalt.

Der Name darf mit und ohne Anführungszeichen stehen, auch mit Text davor und danach. Kopierst du einen fertigen Befehl, ersetze nur den Wert und lass die Anführungszeichen, wie sie sind. All das geht:

- `echo {{Version}}`
- `echo "{{Version}}"`
- `curl -O 'https://example.com/{{Version}}/file'`

Das Programm bekommt immer genau den Wert, egal was er enthält. Führt das Programm seinen Text selbst als Befehl aus, wie `sh -c`, `ssh` und `eval`, dann auch einen Wert in diesem Text. Übergib den Wert bei `sh -c` als eigenes Argument: `sh -c 'rm -- "$1"' sh {{File}}`.

`{}` steht für die Einträge, die das Werkzeug übergibt, etwa gewählte Dateien. Es steht ohne Anführungszeichen, denn jeder Eintrag bekommt eigene.

Eine Shell kann einen Kommentar in einer getippten Zeile als Code lesen und ein `!` neben einem Wert auf ihren Verlauf beziehen. Das Formular warnt in beiden Fällen. Speichern kannst du trotzdem, in der Eingabezeile einer Shell wird der Befehl aber nicht verwendet.

Hat der Befehl einen Syntaxfehler für die gewählte Shell, nennt das Formular Zeile und Zeichen. Versteht ihn nur bash oder zsh, sagt das Formular, was du bei Shell wählen sollst. Speichern kannst du in beiden Fällen. Befehle für PowerShell und sehr lange Befehle werden nicht geprüft.

In PowerShell braucht ein Name direkt neben einem anderen, neben Anführungszeichen oder hinter einem Wort wie `:text` ein einziges Paar Anführungszeichen um alles zusammen, etwa `"{{Name}}{{Version}}"`. Dasselbe gilt in sh, bash und zsh für einen Namen direkt hinter `$$`. Ohne sie lässt sich das Snippet nicht speichern.

## Wo der Eintrag erscheint

Ist kein System angekreuzt, wird der Eintrag für jedes System angeboten. Shell ist die Shell, für die ein Befehl geschrieben ist. Wähle „Allgemein (sh)“ für einen, der in sh, bash und zsh läuft, und bash oder zsh für einen, den nur diese Shell versteht. Ein Befehl für PowerShell wird nur angeboten, wo PowerShell läuft, jeder andere nur, wo sh, bash oder zsh läuft. Unter „Mehr“ stehen ein Muster für Dateinamen wie `*.log`, mit dem das Snippet nur angeboten wird, wo ein Eintrag dazu passt, die Rückfrage vor jeder Verwendung und in manchen Werkzeugen eine Taste.

## Speicherort und eigene Fassung

Darfst du in mehrere Quellen schreiben, wählst du bei „Ablegen in“ eine davon. Deine eigene ist vorausgewählt. Was du in einer gemeinsamen Quelle speicherst, bekommen alle, die sie verwenden.

Änderst du einen Eintrag von anderen, den du nicht schreiben darfst, entsteht beim Speichern deine eigene Fassung. Sie ersetzt in deiner Liste das Original, und das Original bleibt, wie es ist. Führt sie Skripte der anderen Quelle aus, nennt das Formular sie: Wähle eigene Skripte, oder ändere zuerst jene Skripte, wodurch von jedem deine eigene Fassung entsteht.

## Skripte

Datei ist der Ort unterhalb des Ordners der Skripte, etwa `backup/notes.sh`. Ein vergebener Name wird abgelehnt, und die Datei dort bleibt. Änderst du den Dateinamen eines vorhandenen Skripts, wird jedes Snippet derselben Quelle angepasst, das es verwendet. Der Inhalt eines Skripts, das kein Text ist, wird nicht gezeigt und bleibt, wie er ist.

Verweist ein Snippet auf ein Skript, das es nicht mehr gibt, warnt das Formular und lässt dich eines der vorhandenen wählen.

## Damit nichts verloren geht

Was wie ein Passwort oder ein Token aussieht, wird erst nach einer Rückfrage gespeichert, denn es stünde lesbar in der Datei. Schreibe an seine Stelle den Namen `token` in doppelten geschweiften Klammern, und es wird jedes Mal abgefragt.

Hat sich die Datei geändert, seit du sie geöffnet hast, wird nichts geschrieben, und deine Eingaben bleiben. Das Formular zeigt dann, was neu ist und was ihr beide geändert habt. Sieh es dir an und speichere erneut. Ließ sich nur ein Teil eines Skripts speichern, sagt das Formular es, und erneutes Speichern schließt es ab.

Was das Formular nicht zeigt, etwa Kommentare in der Datei, bleibt, wie es ist.
