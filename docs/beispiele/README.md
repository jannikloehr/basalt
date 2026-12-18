# Beispieldateien

Vorlagen zum Anpassen. Jede Datei wird in den Tests importiert (`backend/internal/httpapi/beispiele_integration_test.go`), sie bleibt also mit dem Import von Grisma verträglich. Die Beispiele enthalten keine Inhalte des BSI oder anderer Herausgeber.

| Datei | Import über | Wofür |
|---|---|---|
| [eigener-katalog-ki.oscal.json](eigener-katalog-ki.oscal.json) | *Kataloge → Katalog importieren* | eigener Anforderungskatalog mit eigenen Gefährdungen (wie A5) |
| [gefaehrdungen-ki.oscal.json](gefaehrdungen-ki.oscal.json) | *Kataloge → Katalog importieren*, Typ „Gefährdungsliste“ | eigenständige Gefährdungsliste |
| [musterverbund-handwerk.grisma.json](musterverbund-handwerk.grisma.json) | *Import → Grisma-Archiv* | Musterverbund als Ausgangspunkt für einen Kunden |

## Eigener Katalog (OSCAL)

Aufbau nach OSCAL 1.1 (`catalog` → `groups` → `controls`). Grisma liest:

- **Gruppe = Baustein.** `id` ist die Kennung (`KI.1`), `title` der Titel. Modelliert wird der Baustein über die Zielobjekt-Kategorie „KI.1 KI-Betrieb“, die du am Zielobjekt wählst.
- **Control = Anforderung.** `id` ist die Kennung (`KI.1.A1`), `title` der Titel, der Teil `statement` der Anforderungstext, `guidance` die Erläuterung.
- **Props der Anforderung:**

  | Name | Werte | Wirkung |
  |---|---|---|
  | `modal_verb` | MUSS, SOLLTE, KANN (auch MUST/SHOULD/MAY) | Methodik-Check und Reports |
  | `sec_level` | `normal-SdT`, `erhöht` | „erhöht“ wird nur bei Schutzbedarf hoch/sehr hoch modelliert |
  | `threats` | Kennungen, kommagetrennt (`KI-G 1, G 0.28`) | Gefährdungen in Risikoanalyse und Kreuzreferenz |
  | `confidentiality`, `integrity`, `availability` | `1` | Grundwerte, auf die die Anforderung wirkt |
  | `target_object_categories` | Kategorien, kommagetrennt | statt Baustein-Modellierung: Anforderung gilt für diese Zielobjekte |
  | `effort_level`, `tags`, `documentation` | frei | werden übernommen und angezeigt |

- **Eigene Gefährdungen:** eine Gruppe mit `"class": "threat"`. Jeder Control darin ist eine Gefährdung; die Kennung steht in der Prop `label` (sonst gilt `id`), die Beschreibung im Teil `description`. Diese Gefährdungen gehören zum Katalog, erscheinen in der Gefährdungsübersicht neben den elementaren und werden mit dem Katalog gelöscht.

Der Import zeigt erst einen Probelauf (Anzahl Anforderungen, Bausteine, Gefährdungen, Warnungen). Eine neue Fassung importierst du mit demselben Kürzel und einer neuen Version; danach hilft *Katalog-Updates* beim Umstellen der Verbünde.

## Gefährdungsliste (OSCAL)

Wie oben, aber nur Gruppen mit `"class": "threat"`. Beim Import den Typ **Gefährdungsliste** wählen. Alternativ als CSV mit den Spalten `Kennung;Titel;Text`.

## Musterverbund (Grisma-Archiv)

Das Format, das *Export → Grisma-Archiv* erzeugt. Für eine eigene Vorlage am einfachsten einen Verbund in Grisma anlegen und exportieren. Von Hand gilt:

- `kataloge`: mitgelieferte Kataloge mit `"system": true` und ihrem Kürzel (`GSPP`, `NIS2`, `DORA`, `AISVS`); Grisma ordnet die aktuelle Fassung zu. Eigene Kataloge werden vollständig eingebettet (wie im Export).
- `objekte`: `id` ist nur eine Referenz innerhalb der Datei; `typ` aus der Objekttyp-Liste (`geschaeftsprozess`, `information`, `anwendung`, `it_system`, `netz`, `raum`, …); `anzahl` > 1 für gleichartige Objekte.
- `beziehungen`: `nutzt`, `laeuft_auf`, `angebunden_an`, `befindet_sich_in` usw.; unzulässige Kombinationen werden übersprungen und im Probelauf gemeldet.
- `schutzbedarf`: Werte 2 = normal, 3 = hoch, 4 = sehr hoch, je Grundwert mit Begründung; vererbt wird nach dem Maximumprinzip.
- `vorgehensweise`: `basis`, `standard` oder `kern`; ohne IT-Grundschutz-Katalog setzt Grisma „keine“.

- `vorlage` (optional): `titel`, `herausgeber`, `version`, `quelle`, `hinweis`. Mit diesem Block wird die Datei beim Import zur gekennzeichneten Vorlage und erscheint unter *Aus Vorlage* zuerst.

Aus einem importierten Musterverbund legst du Kundenverbünde mit *Informationsverbünde → Aus Vorlage* an; dort lässt sich die Datei auch direkt über *Vorlage importieren (JSON)* hochladen. Mitgelieferte Vorlagen liegen in `backend/catalogs/vorlagen`.

- [struktur-cmdb.csv](struktur-cmdb.csv) – Zielobjekte mit Netzen, Räumen und Abhängigkeiten zum Import in die Strukturanalyse (CMDB-Export).
