# 11 Kataloge & Gefährdungen

## Kataloge

*Kataloge* listet alle Anforderungskataloge. Mitgelieferte Kataloge (Grundschutz++, NIS2, DORA, OWASP AISVS; Kompendium nach Import durch den Betrieb) sind schreibgeschützt. Eigene Kataloge gehören dem Mandanten und lassen sich löschen, sobald sie in keinem Verbund mehr gewählt sind. Ein Klick auf einen Katalog öffnet den **Katalogbrowser**:
- **Links** die Gliederung als Baum (Gruppen, Anforderungen, Unteranforderungen) mit Anzahlen. Der farbige Punkt zeigt das Modalverb: rot MUSS, orange SOLLTE, grau KANN. Suche und Filter (Modalverb, Niveau, Zielobjekt-Kategorie) klappen die passenden Gruppen automatisch auf.
- **Rechts** ohne Auswahl der Steckbrief: Beschreibung, Anzahlen, Verteilung nach Modalverb und Niveau, Quelle, Lizenz. Mit Auswahl die Anforderung mit Text, Erläuterung, Zielobjekt-Kategorien, Gefährdungen und den **Zuordnungen zwischen Frameworks** (identisch mit, gleichwertig zu, Teilmenge, Obermenge, überschneidet sich) – Grundlage für „einmal umsetzen, mehrfach nachweisen“.

## Gefährdungen

*Gefährdungen* ist die Bezugsliste für Kreuzreferenzen und Risikoanalyse – kein Anforderungskatalog. Sie enthält drei Abschnitte, jeweils mit Kennung, Quelle und Zahl der Anforderungen, die eine Gefährdung mindern:
- die 47 **elementaren Gefährdungen** (G 0.x),
- gleichrangig daneben die **KI-Gefährdungen** (KI-G 0.x, KI-G.01 …, z. B. aus A5 oder dem verinice-Import),
- **weitere Gefährdungen** aus importierten Bausteinen, eigenen Listen und Risikoanalysen.

Der Filter oben zeigt einen Abschnitt allein.

### Eigene Kataloge und Gefährdungen in Reports

Eigene Kataloge und Gefährdungen erscheinen überall wie die mitgelieferten:

| Report | Inhalt aus eigenen Katalogen |
|---|---|
| A.3 Modellierung | eigene Bausteine je Zielobjekt (über die Kategorie, z. B. „KI.1 KI-Betrieb“) |
| A.4 IT-Grundschutz-Check | jede eigene Anforderung mit Umsetzungsstand |
| A.5 Risikoanalyse | eigene Gefährdungen (z. B. KI-G 1) neben den elementaren, mit Einstufung und Behandlung |
| A.6 Realisierungsplan | Maßnahmen aus eigenen Anforderungen und aus Risiken mit eigenen Gefährdungen |
| Kreuzreferenz | eigene Anforderungen × eigene und elementare Gefährdungen |

Der Methodik-Check bewertet nur IT-Grundschutz-Anforderungen; eigene Anforderungen zählen dort nicht als Mangel, erscheinen aber in Check und Reports. Ein Szenario-Test prüft das bei jeder Änderung.

Beispieldateien zum Anpassen (eigener Katalog mit Gefährdungen, Gefährdungsliste, Musterverbund) liegen im Repository unter `docs/beispiele`.

## OWASP AISVS (KI-Sicherheit)

Der mitgelieferte Katalog **OWASP AI Security Verification Standard 1.01** (CC BY-SA 4.0) enthält 213 überprüfbare Anforderungen an KI-Systeme in 12 Kapiteln: Trainingsdaten, Eingabevalidierung, Modelllebenszyklus, Infrastruktur, Zugriff, Lieferkette, Modellverhalten, Vektordatenbanken, Agenten, MCP, Robustheit, Überwachung. Die Anforderungstexte sind englisch.

So wendest du ihn an:
1. Wähle den Katalog im Verbund unter *Kataloge wählen* oder beim Anlegen unter „Normen und Branchenstandards“.
2. Gib den Anwendungen oder IT-Systemen, die KI-Systeme sind, im Check die Kategorie **„KI-System (AISVS)“**.
3. Nur diese Zielobjekte erhalten die Anforderungen:
   - Level 1 als MUSS
   - Level 2 als SOLLTE
   - Level 3 nur bei hohem Schutzbedarf

## Katalog-Updates

Es gibt zwei Wege zu einer neuen Katalogversion:
- Eine neue Grisma-Version bringt z. B. eine neue Ausgabe von Grundschutz++ mit.
- Du importierst einen eigenen Katalog mit gleichem Kürzel und neuer Version erneut.

Die neue Version gilt dann als „aktuell“. Bestehende Informationsverbünde bleiben auf ihrer bisherigen Version, bis du sie umstellst. So ändert sich nichts unbemerkt.

Gibt es für einen Katalog eines Verbunds eine neuere Version, erscheint ein Hinweis über dem Check und die Karte **Katalog-Updates** in den Stammdaten. „Ansehen und umstellen“ zeigt die Änderungen:
- **unverändert / geändert / neu / entfallen:** der Vergleich der beiden Versionen über die Kennung der Anforderungen.
- **Geändert:** Anforderungen mit neuem Titel, Text oder Modalverb, zu denen der Verbund schon etwas dokumentiert hat. Ihre Umsetzung wird übernommen und mit „bitte prüfen“ markiert.
- **Entfallen:** Anforderungen ohne Nachfolger, zu denen der Verbund etwas dokumentiert hat. Die Dokumentation bleibt gespeichert, erscheint aber nicht mehr im Check.

Beim Umstellen (Bearbeitungsrecht nötig) übernimmt Grisma über die Kennung:
- Umsetzung, Zuständigkeit und Nachweise
- Ausnahmen der Modellierung
- TISAX-Bewertungen
- Audit-Prüfpunkte
- die Maßnahmenbezüge der Risiken

Das geschieht in einem Schritt und steht im Änderungsprotokoll. Erteilte Risikofreigaben bleiben bestehen, weil sich nur der Bezug auf die neue Version ändert, nicht der Inhalt des Risikos. Neue Anforderungen erscheinen im Check als offen.

Die Markierung „bitte prüfen“ siehst du in der Check-Liste und in der Seitenleiste der Anforderung. Sie verschwindet, sobald du die Umsetzung speicherst.
