# 2 Informationsverbund

Ein Informationsverbund (IV) ist der Geltungsbereich, für den du Sicherheit nachweist – etwa eine Organisation, ein Standort oder ein Fachverfahren.

## Anlegen

**Informationsverbünde → Neuer Informationsverbund**

1. **Name** vergeben.
2. **Regelwerke** wählen – nach welchen Anforderungen sich der Verbund richtet. Mehrfachauswahl ist möglich:
   - *IT-Grundschutz (BSI):* Grundschutz++ oder IT-Grundschutz-Kompendium
   - *Gesetze und Aufsicht:* NIS2, DORA
   - *Normen und Branchenstandards:* ISO/IEC 27001, TISAX (nach Import des ISA)
   - *Eigene Kataloge:* z. B. A5, AIC4, importierte Bausteine
3. **Vorgehensweise** nach BSI-Standard 200-2 (Basis-, Standard- oder Kern-Absicherung) – nur wenn ein IT-Grundschutz-Katalog gewählt ist. Ohne ihn wird der Verbund „Ohne IT-Grundschutz“ geführt, z. B. ein Zahlungsdienst nur nach DORA und NIS2.
4. **Beschreibung / Abgrenzung des Geltungsbereichs.**

Ohne Auswahl entsteht ein IT-Grundschutz-Verbund; Kataloge lassen sich jederzeit unter *Modellierung & Check → Kataloge wählen* ändern.

## Übersicht

Bei IT-Grundschutz-Verbünden zeigt die Übersicht das Vorgehen nach 200-2 als Säulenband: Eine volle Säule ist erledigt, eine halb gefüllte in Arbeit, eine schraffierte offen. Jede Säule führt zum jeweiligen Schritt. Darunter steht der **Bestand** an Zielobjekten je Kategorie und an Beziehungen.

## Stammdaten & Historie

Name, Vorgehensweise und Beschreibung ändern; jede Änderung erscheint in der Historie und lässt sich dort wiederherstellen.

## Löschen

*Stammdaten & Historie → Löschen*: Der Dialog zeigt, was mitgelöscht wird (Zielobjekte, Beziehungen, Umsetzungsstände, Risiken). Zur Bestätigung gibst du den Namen ein, optional einen Grund. Jede Löschung steht im Änderungsprotokoll; eigene Kataloge bleiben erhalten. Nur ISB und Administration dürfen löschen.

## Zugriff

„Zugriff beschränken“ beim Anlegen (Voreinstellung) macht den Verbund nur für dich sowie ISB, Administration und Auditoren sichtbar. Weitere Personen trägst du in den **Stammdaten** unter „Zugriff“ ein, mit „lesen“ oder „bearbeiten“. Ein Schloss-Symbol neben dem Namen zeigt beschränkte Verbünde. Einzelheiten stehen in [Rollen](../rollen.md).
