---
title: Snippet wählen
keywords: [Snippets, gespeicherte Befehle, Filter, Platzhalter, Muster]
---
# Snippet wählen

Die Liste zeigt jeden gespeicherten Befehl mit Name, Befehl und Tags. Tippe, um zu filtern: Die Liste behält die Snippets, deren Name, Befehl oder Tags das Getippte enthalten, ohne Rücksicht auf Groß- und Kleinschreibung. Die Pfeiltasten oder die Maus wählen eines, Enter nimmt es, und {back} löscht den Filter und schließt die Liste, wenn keiner steht.

Ein Snippet, das für eine Liste von Einträgen steht, geschrieben `{}`, wird mit den Einträgen angeboten, die das Werkzeug übergeben hat. Hat es ein Muster, zählen nur die Einträge, deren Name zum Muster passt, und ohne Treffer wird das Snippet nicht angeboten.

Nach der Wahl fragt der Picker nach dem Wert jedes Namens in doppelten geschweiften Klammern im Befehl, für jeden Namen einmal. {back} geht einen Schritt zurück. Ein Snippet, das erst fragt, zeigt die fertige Zeile und wartet auf deine Antwort.

Das Ergebnis ist der Befehl als Skript mit seinen Argumenten. Kein Wert wird je als Teil des Befehls gelesen, und der Picker führt nichts aus: Das tut das Werkzeug.

Ein Snippet mit ungültigem Muster oder mit einem Platzhalter in Anführungszeichen wird nicht angeboten, und die Liste zählt sie über den Zeilen. Eine Sammlung, die sich nicht lesen lässt oder die eine neuere Version geschrieben hat, zeigt statt der Zeilen den Grund.
