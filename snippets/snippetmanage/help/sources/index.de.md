---
title: Snippet-Quellen
keywords: [Snippets, Quellen, Repository, verbinden, Token, Deploy-Key, Serverschlüssel, Abgleich, Konflikt, trennen, entfernen]
---
# Snippet-Quellen

**Deine Snippets** sind deine eigene Sammlung. Sie liegt in einem Ordner auf diesem Gerät, und ein verbundenes privates Repository hält sie auf all deinen Geräten gleich. **Weitere Snippets** sind weitere Quellen aus anderen Repositorys. Jede kannst du ein- oder ausschalten. Eine Quelle, die das Werkzeug anbietet, ist aus, bis du sie einschaltest, und lässt sich nicht entfernen.

## Verbinden

Verbinde ein Repository mit deiner Sammlung oder füge eines als weitere Quelle hinzu. Gib die Adresse an, etwa `https://example.com/team/snippets.git` oder `git@example.com:team/snippets.git`, und bei einer weiteren Quelle einen Namen für die Liste. Während es läuft, kannst du abbrechen. Hält es an, nennt es den Grund und den nächsten Schritt. Aufgeben nimmt zurück, was begonnen wurde, Später lässt es in der Liste stehen.

## Zugang

Darf dieses Gerät das Repository nicht öffnen oder nur lesen, wo du schreiben willst, wählst du einen von zwei Wegen:

- **Token**: in ein verdecktes Feld getippt. Es liegt nur auf diesem Gerät, nie in einem Repository, und gilt für jedes Repository auf dem Server, das es öffnen darf.
- **Deploy-Key**: Dieses Gerät erzeugt ein Schlüsselpaar. Kopiere den öffentlichen Teil ins Repository, mit Schreibrecht, wenn du schreiben willst, und wähle dann Erneut prüfen. Der private Teil bleibt auf diesem Gerät. Er öffnet nur dieses eine Repository.

## Serverschlüssel

Bei einem unbekannten Server steht der Fingerabdruck seines Schlüssels da. Vergleiche ihn mit dem, den der Server veröffentlicht, und vertraue ihm nur, wenn beide gleich sind. Ein geänderter Schlüssel wird hier nie angenommen. Kläre die Ursache mit den Werkzeugen von ssh.

## Abgleich und Konflikt

Jetzt abgleichen bringt beide Seiten auf denselben Stand. Wurde ein Snippet auf zwei Geräten geändert, bleiben beide Fassungen, die zweite mit einer Nummer im Namen. Lösche die, die du nicht willst.

## Trennen und entfernen

Beides fragt vorher. Trennen behält deine Snippets, ihre Historie und den Deploy-Key auf diesem Gerät, und das Repository behält sie auch. Entfernen löscht eine weitere Quelle samt Deploy-Key von diesem Gerät. Nie gesendete Änderungen gehen dabei verloren, deshalb wirst du ein zweites Mal gefragt. Ein Token bleibt, bis du es in der Liste entfernst.

{back} führt zur Übersicht und verlässt dann die Seite.
