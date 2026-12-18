# verinice-Import (VNA)

Stand: 2026-12-11 · Grundlage: ein echter Export aus verinice mit modernisiertem IT-Grundschutz (`vna-1.2`). Die Datei selbst liegt **nicht** im Repository.

## Container

`.vna` ist ein ZIP-Archiv mit folgendem Inhalt:

| Datei | Inhalt |
|---|---|
| `verinice.xml` | `syncRequest` mit `syncData` (Objekte und Links), `syncMapping`, `syncVnaSchemaVersion` |
| `sync.xsd`, `data.xsd`, `mapping.xsd`, `risk.xsd` | Schemata |
| `verinice-risk-analysis.xml` | optional, Risikoanalysen nach altem BSI 100-3 |
| `files/<EXT_ID>_<NAME>` | Anhänge (im Beispiel keine) |

Datenmodell (aus `data.xsd`):

- `syncObject`: `extId`, `extObjectType`, `icon`, n × `syncAttribute` (`name` + 0..n `value`), rekursive `children`, `file`.
- `syncLink`: `dependant` → `dependency` mit `relationId` und optionalem `comment`.
- Attributwerte sind **immer Strings**, auch Zahlen und Datumswerte. Datumswerte sind Epoch-Millisekunden (z. B. `1792065600000`). Mehrfachwerte kommen vor, z. B. `bp_requirement_change_type`.

## Struktur des Beispiels

1.202 Objekte, 3.295 Links, maximale Tiefe 6, keine fehlerhaften Referenzen.

```
bp_itnetwork (Informationsverbund)
├── bp_businessprocess_group → bp_businessprocess
├── bp_application_group     → bp_application (5)
├── bp_itsystem_group        → bp_itsystem (3)
├── bp_network_group         → bp_network (2)
├── bp_requirement_group     (8 Bausteine direkt am Verbund, z. B. ISMS, ORP, CON)
└── bp_threat_group

<Zielobjekt> (z. B. bp_application)
├── bp_requirement_group  = modellierter Baustein (Kopie aus dem Kompendium)
│   └── bp_requirement_group (Unterebenen) → bp_requirement (694 insgesamt)
└── bp_threat_group → bp_threat (368, elementare Gefährdungen pro Zielobjekt)
```

**Wichtig für das Mapping:** In verinice wird die Modellierung über die **Baumposition** ausgedrückt (der Baustein hängt als Kind am Zielobjekt) **und zusätzlich** über Links `rel_bp_requirement_<zielobjekt>`. Der Importer nutzt die Links als maßgebliche Zuordnung und die Baumposition als Fallback.

### Link-Typen

| Anzahl | Link | Bedeutung bei uns |
|---:|---|---|
| 2544 | `bp_requirement -[rel_bp_requirement_bp_threat]→ bp_threat` | Anforderung ↔ Gefährdung (Kreuzreferenztabelle) |
| 290 / 146 / 113 / 90 / 55 | `bp_requirement → bp_application / bp_itnetwork / bp_itsystem / bp_network / bp_businessprocess` | Modellierung: Anforderung gilt für Zielobjekt |
| 48 | `bp_requirement → bp_requirement` | Querverweise zwischen Anforderungen |
| 3 | `bp_itsystem → bp_network` | Strukturbeziehung „angebunden an“ (→ Netzplan) |
| 2 | `bp_businessprocess → bp_application` | Abhängigkeit (→ Schutzbedarfsvererbung) |
| 2 | `bp_application → bp_itsystem` | Abhängigkeit „läuft auf“ |
| 2 | `bp_application → bp_application` | Schnittstelle zwischen Anwendungen |

## Attribute (Auswahl)

Präfix ist immer der Objekttyp. Viele Felder pro Typ, z. B. 80 bei Anforderungen und 66 beim Verbund.

| Bereich | Attribute | Beobachtete Werte |
|---|---|---|
| Identität | `*_name`, `*_abbr`, `*_id`, `*_tag` | Freitext, `tag` z. B. „KI“ |
| Umsetzung | `bp_requirement_implementation_status` | `…_yes` (75), `…_partially` (32), `…_no` (10), `…_na` (9), leer (304 = nicht bearbeitet) |
| | `bp_requirement_implementation_deduce` | `0`/`1` |
| | `bp_requirement_implementation_date`, `…_revision_next_revision_date` | Epoch-ms |
| Anforderungskategorie | `bp_requirement_qualifier` | `…_basic` (164), `…_standard` (185), `…_high` (121), leer (224) |
| Katalogstand | `*_release` | `2023-1` = Kompendium Edition 2023; leer = benutzerdefiniert |
| Änderungsverfolgung | `bp_requirement_change_type` | `…_new`, `…_changed`, `…_reordered` |
| Schutzbedarf | `bp_<typ>_value_confidentiality / _integrity / _availability` | im Beispiel nur `0` |
| | `bp_<typ>_value_method_*`, `bp_<typ>_method_*` | `0`/`1` |
| Risiko | `bp_threat_risk_{without_safeguards, without_additional_safeguards, with_additional_safeguards}_{frequency, impact, risk}`, `bp_threat_risk_treatment_option` | im Beispiel leer |
| **BCM** | `*_bcm_mtpd1`, `*_bcm_mtpd2`, `*_bcm_mtpdMIN`, `*_bcm_rpo`, `*_bcm_erhebungsart`, `*_bcm_time24h/3d/7d/14d/30d`, `*_schadensszenario_value_1..5` | `-1` = nicht erhoben |
| **Datenschutz** | `bp_requirement_data_protection_objectives_eugdpr_*` | |
| Verbund | `bp_itnetwork_pl_{normal,high,very_high}_*` (Schutzbedarfsdefinitionen), Kontaktdaten, Datenschutzbehörde | |

**Konsequenz für unser Modell:** verinice hängt BCM- und DSGVO-Felder direkt an die Grundschutz-Zielobjekte. Das bestätigt den Ansatz, dass **alle Module denselben Strukturgraphen** nutzen. Beim Import landen diese Felder im jeweiligen Modul (BCM → BIA-Daten, DSGVO → Datenschutzziele) und gehen nicht verloren.

## Bedeutung der Codes

Quelle: `SNCA.xml` im verinice-Quellcode (`sernet.gs.server/WebContent/WEB-INF/SNCA.xml`, Commit 09d0417 vom 18.11.2025) sowie die Java-Klassen unter `sernet.verinice.model.bp`. Umgesetzt in `backend/internal/importer/vna/codes.go`. Gegen die Beispieldatei sind **6.669 kodierte Werte ohne Fehler dekodiert**.

| Attribut | Kodierung |
|---|---|
| `bp_X_value_{confidentiality,integrity,availability}` | **0 = unbearbeitet**, 1 = unkritisch, 2 = normal, 3 = hoch, 4 = sehr hoch. ⚠️ `0` ist **nicht** „normal“! |
| `bp_X_value_method_<grundwert>` | 1 = per Maximumprinzip abgeleitet, 0 = manuell (Standard 1; bei `bp_businessprocess` 0) |
| `bp_X_method_<grundwert>` | nur bei manuell: 0 = ohne, 1 = Verteilungseffekt, 2 = Kumulationseffekt |
| `bp_requirement_implementation_status` | Option-IDs `…_yes/_partially/_no/_na`; leer = noch nicht bewertet |
| `bp_requirement_implementation_deduce` | 1 (Standard) = Status wird aus verknüpften **Maßnahmen** (`bp_safeguard`) abgeleitet; 0 = manuell |
| `bp_requirement_qualifier` | `…_basic`, `…_standard`, `…_high` |
| `bp_{requirement,threat}_value_method_<grundwert>` | **Relevanz-Flag** („betrifft Vertraulichkeit“), keine Ableitungsmethode |
| `bp_threat_risk_*_{frequency,impact,risk}` | IDs `frequency01…`, `impact01…`, `risk01…`. Die Matrix ist **pro Verbund konfigurierbar** (`bp_itnetwork_risk_configuration`); Standard 4×4: selten…sehr häufig / vernachlässigbar…existenzbedrohend / gering…sehr hoch |
| `bp_threat_risk_treatment_option` | `…_risk_avoidance`, `…_risk_reduction`, `…_transfer_of_risk`, `…_risk_acceptance` |
| `bp_X_bcm_mtpd1/2/MIN` | -1 = nicht erhoben, 0 = keine MTPD, 1 = 24 h, 2 = 3 T, 3 = 7 T, 4 = 14 T, 5 = 30 T (mtpd2: 6 = „-“) |
| `bp_X_bcm_rpo` | -1 = nicht erhoben, 0 = „-“, 1 = transaktionsgenau … 9 = jährlich |
| `bp_X_bcm_erhebungsart` | 0 = unbearbeitet, 1 = Selbstauskunft, 2 = Einzelinterviews, 3 = Workshops |
| Datumsfelder | Epoch-Millisekunden als String |

**Vollständige Typliste** (jeweils mit `_group`): `bp_businessprocess`, `bp_application`, `bp_itsystem`, `bp_icssystem`, `bp_device`, `bp_network`, `bp_room`, `bp_person`, `bp_requirement`, `bp_safeguard`, `bp_threat`, `bp_document`, `bp_incident`, `bp_record`; Wurzel `bp_itnetwork`.

**Relationen** folgen dem Muster `rel_bp_<von>_bp_<nach>[_suffix]`:
- Modellierung: `rel_bp_requirement_bp_<zielobjekt>`, Gefährdungen: `rel_bp_threat_bp_<zielobjekt>`.
- Abhängigkeiten („hängt ab von“, maßgeblich für die Vererbung): Prozess → Anwendung/IT-System/ICS/Gerät/Netz/Prozess, Anwendung → Anwendung/IT-System/ICS/Gerät/Netz usw.
- Räume: `rel_bp_X_bp_room` („befindet sich in“).
- Virtualisierung: `rel_bp_itsystem_bp_itsystem_virtualized`.
- Notfall-Abhängigkeiten zwischen Prozessen (BCM): `rel_bp_businessprocess_bp_businessprocess{2,3,4}`.
- Verantwortlichkeiten (RACI): `rel_bp_person_*`, `rel_bp_application_bp_person_{accountable,consulted,informed}`, `rel_bp_requirement_{implementation_by,next_revision_by,last_revision_by}`.
- Achtung Tippfehler im Original: `rel_bp_itnetwork_bp_businessproces`.

### Konsequenzen für unser Datenmodell

1. **Schutzbedarfsskala konfigurierbar**: Standard sind die BSI-Stufen normal/hoch/sehr hoch. Für verinice-Daten muss die zusätzliche Stufe **„unkritisch“** abbildbar sein, ebenso „unbearbeitet“ als eigener Zustand (nicht als Wert).
2. **Maßnahmen als eigene Objekte** (`bp_safeguard`): Der Status einer Anforderung kann aus verknüpften Maßnahmen abgeleitet werden. Das übernehmen wir als Option „Status aus Maßnahmen ableiten“.
3. **Risikomatrix pro Verbund** mit frei definierbaren Stufen und Beschriftungen, plus Import der verinice-Konfiguration.
4. **Relevanz von Gefährdungen und Anforderungen für Grundwerte** (C/I/A-Flags) als Attribut übernehmen. Das ist wichtig für die Risikoanalyse.
5. **RACI-Verantwortlichkeiten** als typisierte Beziehungen zu Personen.

## Importablauf (geplant, M6)

1. Upload → `vna.Read` mit Größen- und Pfadlimits (Zip-Slip, Zip-Bomb, Verschachtelungstiefe).
2. **Analyse/Dry-Run**: Statistik wie `grc vna-inspect`, Abgleich der Katalogbausteine mit dem installierten Katalog (`release=2023-1` → Kompendium 2023), Liste unbekannter Typen und Attribute.
3. **Mapping** (konfigurierbar, YAML): verinice-Typ → Objekttyp, Attribut → Feld, Optionswert → Enum. Unbekannte Attribute werden als Custom Fields übernommen.
4. **Katalogabgleich**: Modellierte Bausteine werden über ihre ID (z. B. `APP.1.1`) mit dem Katalog verknüpft, statt sie als Kopie anzulegen. Benutzerdefinierte Bausteine (`release` leer) werden als eigener Katalog angelegt.
5. Import in einer Transaktion; `extId` wird als `external_id` gespeichert, sodass ein erneuter Import aktualisiert statt dupliziert.

## Werkzeug

```sh
cd backend && go run ./cmd/grc vna-inspect /pfad/zur/datei.vna
```

Gibt nur Struktur und Zählwerte aus, keine Inhalte. Damit können Nutzer ihre Exporte prüfen und anonym an das Projekt melden, welche Typen bei ihnen vorkommen.

## Gefährdungen und Risikoanalyse

Gefährdungen hängen in verinice unter den Zielobjekten, in Gruppen wie „Gefährdungen“ oder „KI-Gefährdungen (A5.bd)“. Grisma übernimmt sie so:

- **Eigene Gefährdungen**, also alle außer den elementaren G 0.1–G 0.47 (z. B. `KI-G 0.1` oder `KI-G.03`), werden je Verbund zu einer Gefährdungsliste. Die Liste gehört zum Katalog „Eigene Bausteine aus verinice“ und wird mit ihm gelöscht. Als Titel dient `bp_threat_name`. Als Text dient `bp_threat_desc`, ersatzweise der Inhalt des Objektbrowsers als Klartext.
- **Kennungen** werden bereinigt: verinice exportiert teils „G 0.18 –“, Grisma speichert „G 0.18“.
- **Jede eigene Gefährdung an einem Objekt** wird ein Eintrag der Risikoanalyse dieses Objekts. Das Objekt wird für die Risikoanalyse vorgemerkt, mit der Begründung „Zusätzliche Gefährdungen aus verinice“.
- **Bewertungen** werden übernommen:
  - Häufigkeit und Auswirkung „ohne zusätzliche Maßnahmen“; fehlen sie, die Werte „ohne Maßnahmen“.
  - Als Restrisiko die Werte „mit zusätzlichen Maßnahmen“.
  - Die Behandlung (Vermeidung, Reduktion, Transfer, Übernahme) mit Begründung.
  - Stufen über 4 aus einer eigenen Risikomatrix in verinice werden mit Hinweis ausgelassen.
- **Elementare Gefährdungen ohne Bewertung** werden nicht als Eintrag angelegt, Grisma leitet sie ohnehin aus der Modellierung ab.

Ein Eintrag ohne Einstufung und ohne Entscheidung erscheint in der Gefährdungsübersicht, zählt aber nicht als bewertet.


## Export nach verinice

*Reports → Export des Informationsverbunds → verinice-Archiv (VNA)* schreibt den Verbund im Format, das verinice beim Export erzeugt (`verinice.xml`, Schema vna-1.2, modernisierter IT-Grundschutz):

- Informationsverbund (`bp_itnetwork`) mit Vorgehensweise (Basis, Standard, Kern = `bp_itnetwork_qualifier_high`), darunter die Gruppen je Zielobjekttyp.
- Geschäftsprozesse, Anwendungen, IT-Systeme, ICS-Systeme, Geräte, Netze und Räume mit Kürzel, Name, Beschreibung, Anzahl und Schutzbedarf (Vererbungsmethode, manueller Wert, Kumulation/Verteilung, Begründung). Vererbte Werte berechnet verinice selbst.
- Abhängigkeiten als verinice-Verknüpfungen (`rel_bp_<abhängig>_bp_<Abhängigkeit>`), soweit verinice sie zwischen den Typen kennt.
- Modellierung aller Kataloge als Bausteine (`bp_requirement_group`) mit Anforderungen, Text, Vorgehensweise, Umsetzungsstatus, Beschreibung und Termin; Grundschutz++ und eigene Kataloge erscheinen in verinice wie benutzerdefinierte Bausteine.

Bausteine eigener Kataloge übernimmt der Import aus der tiefsten Anforderungsgruppe mit Kennung (z. B. `A5.bd.2.1` unter „A5“ → `A5.bd.2`); der Export legt sie ohne die übergeordneten Gruppen direkt unter das Zielobjekt.

**Prozess-Bausteine nach dem Import:** Grisma wendet alle Prozess-Bausteine des Kompendiums (ISMS, ORP, CON, OPS, DER) auf den Informationsverbund an, bis sie mit Begründung als nicht relevant ausgeschlossen werden (BSI 200-2). Was in verinice nicht modelliert war, erscheint deshalb nach dem Import als offen, und der Methodik-Check fordert eine Entscheidung. Erst danach entspricht ein erneuter Export dem verinice-Stand; ORP.1, ORP.2, ORP.3, ORP.5 und ISMS.1 bleiben immer modelliert.

Nicht exportiert werden Informationen, Gebäude, Dienstleister und Personen (kein bzw. anderes Gegenstück im modernisierten Modell), „kommuniziert mit“ und die Risikoanalyse; die `readme.txt` im Archiv zählt auf, was fehlt. Die Kennungen sind die von Grisma (`sourceId` „grisma:<Verbund>“): Ein erneuter Import desselben Verbunds aktualisiert die Objekte in verinice, statt sie zu verdoppeln.

Geprüft: Die Datei ist gültig gegen die Schemas aus einem verinice-Export (sync.xsd, data.xsd, mapping.xsd); alle Attribut- und Verknüpfungsnamen stammen aus dem verinice-Typmodell (SNCA); Grismas eigener VNA-Import liest den Export wieder ein (Test). verinice importiert den Export. Eine Rundreise mit einem echten verinice-Verbund (11 Zielobjekte, 76 Bausteine, eigene Kataloge A5, AIC4, KI-Kriterienkatalog und ZTNA) ergab für jedes Zielobjekt dieselben Bausteine, Anforderungen und Umsetzungsstände; am Verbund kamen nur die Prozess-Bausteine hinzu, die in verinice nicht modelliert waren (siehe oben).
