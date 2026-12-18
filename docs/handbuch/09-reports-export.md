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
| Grisma-Archiv (JSON) | Sicherung bzw. Umzug in eine andere Grisma-Instanz (siehe unten); Import unter *Import → Archiv* |
| verinice-Archiv (VNA) | Übergabe an verinice (modernisierter IT-Grundschutz): Zielobjekte in Gruppen, Schutzbedarf mit Methode und Begründung, Abhängigkeiten, Modellierung und Umsetzungsstand aller Kataloge; ohne Informationen, Gebäude, Dienstleister, Personen und Risikoanalyse ([Details](../import/verinice-vna.md#export-nach-verinice)) |
| OSCAL System Security Plan | Austausch mit anderen GRC-Werkzeugen (OSCAL 1.1.3) |
| OSCAL Plan of Action and Milestones | offene Maßnahmen im OSCAL-Format |

**Was das Grisma-Archiv enthält:** Struktur, Schutzbedarf, Kataloge (eigene mit Inhalt), Modellierung mit Ausnahmen, Umsetzung, Nachweisdateien (bis 40 MB zusammen, darüber nur die Angaben zum Nachweis; das Archiv sagt, welche fehlen), Risiken mit Freigabe, BCM (BIA und Ressourcen), Anwendbarkeitserklärung, TISAX-Reifegrade, Netzplan-Layout, Audits mit Prüfpunkten und Verfolgung der Feststellungen sowie Kommentare.

Bewusst **nicht** enthalten: das Änderungsprotokoll (es gehört zur Instanz und ist hash-verkettet), Stände, Zugriffsrechte, Zuweisungen von Feststellungen und @-Erwähnungen. Namen und Benutzernamen können in einer anderen Instanz andere Personen sein; Zugriffe und Zuweisungen vergibst du nach dem Import neu. Ein eingeschränkter Verbund ist nach dem Import zunächst nur für dich sichtbar (und für alle, die sämtliche Verbünde sehen). Namen in Audits, Freigaben und Kommentaren bleiben als Text erhalten. Beim Import gelten dieselben Regeln wie bei der Eingabe: Eine Wirksamkeitsprüfung oder Risikofreigabe durch die Person, die selbst umgesetzt bzw. zuletzt geändert hat, wird nicht übernommen. Risikofreigaben übernehmen nur ISB und Administration, Prüfergebnisse und Feststellungen nur ISB, Administration und Auditoren – wer nur beraten darf, bekommt die Checkliste ohne Ergebnisse und einen Hinweis. Übernommene Freigaben und Wirksamkeitsprüfungen tragen den Vermerk „Übernommen aus Grisma-Archiv am … durch …“: Die Namen stammen aus dem Archiv, nicht aus dieser Instanz. Im Änderungsprotokoll steht der Import unter deinem Namen.

Vorlagen und Musterverbünde nehmen nur Struktur und Modellierung mit (auf Wunsch Schutzbedarf und Beschreibungen), nie Umsetzung, Risiken, BCM, Audits, Kommentare oder Nachweise.
