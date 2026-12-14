# 9 Reports & Export

## Reports

*Reports* bietet nur an, was zu den Katalogen des Verbunds passt. Jeder Report ist als PDF, Word (DOCX), Excel (XLSX) und CSV verfügbar und zeigt den aktuellen Stand.

**Sprache:** Reports kommen in der Sprache, die du oben rechts für die Oberfläche gewählt hast (Deutsch oder Englisch). Übersetzt werden Überschriften, Spalten, Kennzahlen, Statuswerte und erklärende Texte. Katalogtexte (Bausteine, Anforderungen, elementare Gefährdungen) und alles, was ihr selbst eingetragen habt, bleiben in der Sprache, in der sie erfasst wurden. Eine selbst eingegebene Einstufung bleibt unverändert.

| Report | Inhalt |
|---|---|
| Management Summary | Umsetzungsgrad, Risiken, Entscheidungsbedarf |
| A.1 Strukturanalyse | Zielobjekte, Gruppen, Abhängigkeiten (mit Grafik) |
| A.2 Schutzbedarfsfeststellung | je Grundwert mit Begründung und Vererbung |
| A.3 Modellierung | Zuordnung der Anforderungen bzw. Bausteine, Ausschlüsse |
| A.4 IT-Grundschutz-Check | Umsetzungsstand aller Anforderungen |
| A.5 Risikoanalyse | Bewertung und Behandlung nach 200-3 |
| A.6 Realisierungsplan | offene Anforderungen und Maßnahmen mit Verantwortlichen und Terminen |
| Erklärung zur Anwendbarkeit, ISA-Ergebnis | nur mit ISO- bzw. ISA-Katalog |
| Business-Impact-Analyse, Bereinigter Netzplan, Kreuzreferenztabellen, Methodik-Check | |

## Branding

*Einstellungen → Branding* (ISB/Administration): Organisation, Logo (PNG/JPEG, max. 512 KB), Primärfarbe, Standard-Einstufung (z. B. VS-NfD) und Fußzeile prägen die Reports.

Du kannst mehrere Brandings speichern, z. B. eines je Kunde, wenn du als Beratung für mehrere Organisationen arbeitest (Brandings aus deinen anderen Mandanten, in denen du ISB oder Administration bist, übernimmst du unten in der Branding-Karte als unabhängige Kopie mit Logo):
- **Neues Branding** legt ein weiteres an. Der Name ist Pflicht und muss eindeutig sein.
- Ein Branding ist der **Standard**. Er gilt für alle Verbünde ohne eigene Wahl. Mit „Als Standard setzen“ wechselst du ihn. Den Standard selbst kannst du nicht löschen.
- In den **Stammdaten** eines Informationsverbunds wählst du unter „Branding für Reports“, welches Branding seine PDF-, Word- und Excel-Reports tragen.
- Löschst du ein Branding, das ein Verbund nutzt, gilt dort wieder der Standard.

Änderungen an Brandings stehen im Änderungsprotokoll. Für das Logo steht dort nur die Prüfsumme, nicht das Bild.

## Export des Informationsverbunds

| Format | Zweck |
|---|---|
| Basalt-Archiv (JSON) | verlustfreie Sicherung bzw. Umzug in eine andere Basalt-Instanz, mit Nachweisdateien (bis 40 MB zusammen, darüber nur die Angaben zum Nachweis; das Archiv sagt dann, welche fehlen); Import unter *Import → Archiv*. Vorlagen und Musterverbünde nehmen nie Nachweise mit |
| OSCAL System Security Plan | Austausch mit anderen GRC-Werkzeugen (OSCAL 1.1.3) |
| OSCAL Plan of Action and Milestones | offene Maßnahmen im OSCAL-Format |
