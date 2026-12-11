# 11 Kataloge & Gefährdungen

## Kataloge

*Kataloge* listet alle Anforderungskataloge. Mitgelieferte Kataloge (Grundschutz++, NIS2, DORA, OWASP AISVS; Kompendium nach Import durch den Betrieb) sind schreibgeschützt. Eigene Kataloge gehören dem Mandanten und lassen sich löschen, sobald sie in keinem Verbund mehr gewählt sind. Ein Klick auf einen Katalog öffnet den **Katalogbrowser**:
- **Links** die Gliederung als Baum (Gruppen, Anforderungen, Unteranforderungen) mit Anzahlen. Der farbige Punkt zeigt das Modalverb: rot MUSS, orange SOLLTE, grau KANN. Suche und Filter (Modalverb, Niveau, Zielobjekt-Kategorie) klappen die passenden Gruppen automatisch auf.
- **Rechts** ohne Auswahl der Steckbrief: Beschreibung, Anzahlen, Verteilung nach Modalverb und Niveau, Quelle, Lizenz. Mit Auswahl die Anforderung mit Text, Erläuterung, Zielobjekt-Kategorien, Gefährdungen und den **Zuordnungen zwischen Frameworks** (identisch mit, gleichwertig zu, Teilmenge, Obermenge, überschneidet sich) – Grundlage für „einmal umsetzen, mehrfach nachweisen“.

## Gefährdungen

*Gefährdungen* ist die Bezugsliste für Kreuzreferenzen und Risikoanalyse – kein Anforderungskatalog. Sie enthält die 47 elementaren Gefährdungen (G 0.x) und eigene Gefährdungen aus importierten Bausteinen, eigenen Gefährdungslisten und Risikoanalysen, jeweils mit Quelle und Zahl der Anforderungen, die sie mindern.

## OWASP AISVS (KI-Sicherheit)

Der mitgelieferte Katalog **OWASP AI Security Verification Standard 1.01** (CC BY-SA 4.0) enthält 213 überprüfbare Anforderungen an KI-Systeme in 12 Kapiteln: Trainingsdaten, Eingabevalidierung, Modelllebenszyklus, Infrastruktur, Zugriff, Lieferkette, Modellverhalten, Vektordatenbanken, Agenten, MCP, Robustheit, Überwachung. Die Anforderungstexte sind englisch.

So wendest du ihn an:
1. Wähle den Katalog im Verbund unter *Kataloge wählen* oder beim Anlegen unter „Normen und Branchenstandards“.
2. Gib den Anwendungen oder IT-Systemen, die KI-Systeme sind, im Check die Kategorie **„KI-System (AISVS)“**.
3. Nur diese Zielobjekte erhalten die Anforderungen:
   - Level 1 als MUSS
   - Level 2 als SOLLTE
   - Level 3 nur bei hohem Schutzbedarf
