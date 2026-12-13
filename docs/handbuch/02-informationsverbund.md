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

Die Vorgehensweise folgt den Katalogen. Mit einem IT-Grundschutz-Katalog wählst du Basis-, Standard- oder Kern-Absicherung:
- **Basis:** nur MUSS-Anforderungen.
- **Standard und Kern:** alle Basis- und Standard-Anforderungen. Anforderungen für erhöhten Schutzbedarf kommen nur bei Zielobjekten mit entsprechendem Schutzbedarf hinzu.
- **Kern-Absicherung:** Du grenzt den Verbund bewusst auf die Kronjuwelen und ihre Abhängigkeiten ein.

Ordnest du nur Kataloge anderer Regelwerke zu, wird der Verbund automatisch „Ohne IT-Grundschutz“ geführt. Kommt ein Grundschutz-Katalog hinzu, gilt wieder die Standard-Absicherung.

## Löschen

*Stammdaten & Historie → Löschen*: Der Dialog zeigt, was mitgelöscht wird (Zielobjekte, Beziehungen, Umsetzungsstände, Risiken). Zur Bestätigung gibst du den Namen ein, optional einen Grund. Jede Löschung steht im Änderungsprotokoll; eigene Kataloge bleiben erhalten. Nur ISB und Administration dürfen löschen.

## Zugriff

„Zugriff beschränken“ beim Anlegen (Voreinstellung) macht den Verbund nur für dich sowie ISB, Administration und Auditoren sichtbar. Weitere Personen oder ganze **Gruppen** trägst du in den **Stammdaten** unter „Zugriff“ ein, mit „lesen“ oder „bearbeiten“. Unter „Regelwerke“ beschränkst du einen Eintrag auf einzelne Regelwerke, etwa nur TISAX für das Werksteam oder nur ISO 27001 für den Zertifizierungsauditor. Ein Schloss-Symbol neben dem Namen zeigt beschränkte Verbünde. Einzelheiten stehen in [Rollen](../rollen.md).

## Mehrere Kunden (Mandanten)

Arbeitest du für mehrere Kunden, wählst du den Mandanten oben in der Kopfzeile. Deine Rolle kann je Kunde verschieden sein, zum Beispiel Berater bei einem Kunden und ISB bei einem anderen.

Das **Mandanten-Portfolio** (Navigation *Mandanten*) zeigt alle deine Kunden auf einen Blick:
- Kennzahlen über alle Kunden: durchschnittlicher Umsetzungsgrad, Risiken über der Akzeptanzgrenze, überfällige Maßnahmen, offene Freigaben
- je Kunde: deine Rollen, Zahl der Verbünde, Umsetzungsgrad, Risiken, überfällige Maßnahmen, Freigaben und das nächste Audit
- **Termine und Fristen**: Audits und Maßnahmentermine aller Kunden, wahlweise die nächsten 90 Tage oder alle. Ein Klick wechselt in den Kunden und öffnet das Audit bzw. den Grundschutz-Check.
- **Termine als Kalender (.ics)**: lädt alle datierten Termine als Kalenderdatei für Outlook, Thunderbird oder Apple Kalender.

Kennzahlen siehst du nur für Kunden, in denen du mindestens Leserechte hast. Jeder Kunde wird getrennt mit deinen dortigen Rechten gelesen, beschränkte Verbünde zählen also nur mit, wenn du sie sehen darfst.
