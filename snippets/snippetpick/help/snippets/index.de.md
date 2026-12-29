---
title: Snippet wählen
keywords: [Snippets, Skripte, gespeicherte Befehle, Quellen, Filter, Platzhalter, Muster]
---
# Snippet wählen

Die Liste zeigt zuerst deine gespeicherten Befehle, Texte und Skripte und danach die jeder weiteren Quelle. Hinter dem Namen stehen die Art, die erste Zeile, die Zahl weiterer Zeilen wie `+2` und die Tags. Zuletzt Benutztes steht oben. Aus den weiteren Quellen erscheint nur, was du schon benutzt hast, und eine Zeile über der Liste nennt, wie viele die Suche noch findet.

Tippe, um in Name, Text und Tags zu suchen. Die Pfeiltasten oder die Maus markieren einen Eintrag, Enter oder ein Doppelklick nimmt ihn, und {back} löscht die Suche und schließt die Liste, wenn keine steht.

## Filter

Unter der Suche stehen die Filter für Quelle, Tag und System, soweit sie etwas ändern. Klicke einen an und wähle einen Wert, oder drücke die unten genannte Taste für die Filter, ändere den Wert mit Links und Rechts oder öffne die Werte mit Enter. „alle“ hebt einen Filter auf. Das System ist das des Ziels, und „alle“ zeigt auch, was für andere Systeme ist.

## Werte und Ergebnis

Ein Befehl mit `{}` bekommt die Einträge, die das Werkzeug übergeben hat. Hat er ein Muster, zählen nur die Einträge, deren Name dazu passt, und ohne Treffer wird er nicht angeboten.

Für jeden Namen in doppelten geschweiften Klammern hat eine Seite ein Feld, alle untereinander. Eine Vorgabe steht schon darin. Der Kommentar und die Auswahl darunter stammen aus dem Eintrag, und jeder andere Wert ist ebenso möglich. Klicke einen Wert der Auswahl an, oder drücke Pfeil nach unten, markiere ihn mit Links und Rechts und übernimm ihn mit Enter. Über den Feldern steht die fertige Zeile, die sich mit jeder Eingabe ändert. Ein Name in doppelten geschweiften Klammern steht dort für einen Wert, der noch leer ist.

Enter geht ins nächste Feld und nimmt im letzten den Eintrag. Bis dahin kannst du jeden Wert ändern. {back} führt zur Liste und behält deine Eingaben, solange die Auswahl offen ist.

Kein Wert wird je als Teil eines Befehls gelesen, und der Picker führt nichts aus: Das tut das Werkzeug. Ein Eintrag mit ungültigem Muster oder mit einem Platzhalter an einer Stelle, an der sein Wert nicht für sich bliebe, wird nicht angeboten.

Ein Eintrag mit dem Hinweis „Skript fehlt“ verweist auf ein Skript, das seine Quelle nicht mehr hat. Er lässt sich erst verwenden, wenn das Skript wieder da ist oder das Snippet auf ein anderes verweist. Darfst du das Snippet hier ändern, öffnet sich das Formular, sobald du es nimmst, und du wählst dort eines der vorhandenen Skripte.

## Neue und geänderte Snippets

Bietet das Werkzeug es an, öffnet „Neu“ das Formular für ein neues Snippet oder Skript und „Bearbeiten“ das für den markierten Eintrag. Beide sind in einem Fenster Schaltflächen und haben je eine Taste, die die Übersicht aller Aktionen nennt. Nach dem Speichern markiert die Liste den Eintrag. Aus einem Snippet von anderen, das du nicht ändern darfst, macht „Bearbeiten“ deine eigene Fassung.

## Vor der Verwendung

Manche Einträge fragen jedes Mal und zeigen die fertige Zeile. {back} führt von dort zu den Werten. Führt das Werkzeug das Ergebnis sofort aus, wird von anderen Geschriebenes vor der ersten Verwendung und nach jeder Änderung ganz gezeigt, mit jedem Skript, das es ausführt. Zustimmen kannst du, sobald du alles gesehen hast. Vorher zeigt die Taste für Ja den nächsten Teil.

## In der Shell

Bietet ein Werkzeug die Auswahl unter der Eingabezeile der Shell an, belegt sie dort einige Zeilen und lässt den Bildschirm darüber, wie er war. Die Wörter, die du dem Werkzeug gegeben hast, sind der Anfang der Suche. Ein einzelner Treffer ist nur markiert, und Enter nimmt ihn.

Auch hier stehen alle Werte auf einer Seite, jeder in einer Zeile. Reicht der Platz nicht, zeigt nur das aktuelle Feld seine Auswahl und seinen Kommentar, und die Seite scrollt.

Manche Shells, etwa zsh, lesen einen Kommentar in einer getippten Zeile als Code. Ein Befehl mit einem Anführungszeichen, einer Klammer oder einem ähnlichen Zeichen in einem Kommentar vor einem Wert wird dort deshalb nicht verwendet, denn der Wert könnte als Befehl gelesen werden. Nimm das Zeichen aus dem Kommentar, oder setze den Kommentar hinter den letzten Wert.

Dasselbe gilt für ein `!` vor einem Wert, etwa in `"Fertig!"`, denn eine solche Shell bezieht es womöglich auf ihren Verlauf. Es gilt auch für eines hinter einem Wert, das ihn wiederholen kann, etwa `!!`, und für ein `^` am Anfang einer Zeile. Setze diesen Text in einfache Anführungszeichen oder ein Leerzeichen hinter das `!`.

Danach steht die fertige Zeile zum Ändern da. Ist sie länger als der Platz, zeigt Enter zuerst die Zeilen außer Sicht. Enter gibt die Zeile an das Werkzeug, {back} endet ohne Zeile.
