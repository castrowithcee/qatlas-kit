---
title: Snippet wählen
keywords: [Snippets, gespeicherte Befehle, Filter, Platzhalter, Muster]
---
# Snippet wählen

Die Liste zeigt jeden gespeicherten Befehl mit Name, Befehl und Tags. Tippe, um zu filtern: Die Liste behält die Snippets, deren Name, Befehl oder Tags das Getippte enthalten, ohne Rücksicht auf Groß- und Kleinschreibung. Die Pfeiltasten oder die Maus markieren eines, Enter oder ein Doppelklick nimmt es, und {back} löscht den Filter und schließt die Liste, wenn keiner steht.

Ein Snippet, das für eine Liste von Einträgen steht, geschrieben `{}`, wird mit den Einträgen angeboten, die das Werkzeug übergeben hat. Hat es ein Muster, zählen nur die Einträge, deren Name zum Muster passt, und ohne Treffer wird das Snippet nicht angeboten.

Nach der Wahl fragt der Picker nach dem Wert jedes Namens in doppelten geschweiften Klammern im Befehl, für jeden Namen einmal. {back} geht einen Schritt zurück. Ein Snippet, das erst fragt, zeigt die fertige Zeile und wartet auf deine Antwort.

Das Ergebnis ist der Befehl als Skript mit seinen Argumenten. Kein Wert wird je als Teil des Befehls gelesen, und der Picker führt nichts aus: Das tut das Werkzeug.

Ein Snippet mit ungültigem Muster oder mit einem Platzhalter in Anführungszeichen, in einem Kommentar oder an einer anderen Stelle, an der sein Wert nicht für sich bliebe, wird nicht angeboten, und die Liste zählt sie über den Zeilen. Eine Sammlung, die sich nicht lesen lässt oder die eine neuere Version geschrieben hat, zeigt statt der Zeilen den Grund.

## In der Shell

Bietet ein Werkzeug die Auswahl unter der Eingabezeile der Shell an, belegt sie einige Zeilen unter der Schreibmarke und nicht den Bildschirm. Was darüber stand, bleibt, wie es war, und die Zeilen verschwinden am Ende. Die Wörter, die du dem Werkzeug gegeben hast, sind der Anfang des Filters. Ein einzelner Treffer wird nicht von selbst genommen: Er ist markiert, und Enter nimmt ihn.

Nach der Wahl und den Fragen steht die fertige Zeile zum Ändern da, mit der Schreibmarke dort, wo die Einträge hinkommen. Ändere sie wie in jedem Textfeld. Eine Zeile, die länger als das Terminal ist, bricht um, und Enter zeigt zuerst die Zeilen außer Sicht, bevor es sie nimmt, damit nichts übergeben wird, was du nicht ganz gesehen hast. Enter gibt die Zeile an das Werkzeug, {back} beendet ohne Zeile.
