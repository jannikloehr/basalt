# Basalt (Arbeitstitel) – Projektplan

Open-Source-ISMS-Werkzeug für IT-Grundschutz (BSI-Standards 200-1/-2/-3, Kompendium 2023, Grundschutz++), vergleichbar mit verinice. Betrieb auf Kubernetes, Benutzerverwaltung über Keycloak, Lizenz AGPL-3.0.

Stand: 2026-12-11 · Status: Entwurf v1

---

## 1. Ziele und Nicht-Ziele

**Ziele**
- Vollständiger Grundschutz-Workflow nach BSI 200-2: Strukturanalyse → Schutzbedarfsfeststellung → Modellierung → IT-Grundschutz-Check → Risikoanalyse (200-3) → Realisierungsplan → Revision.
- Zwei mitgelieferte Kataloge: **IT-Grundschutz-Kompendium (Edition 2023)** und **Grundschutz++** (BSI-OSCAL, Stand-der-Technik-Bibliothek). Eigene und benutzerdefinierte Kataloge/Bausteine kommen on top.
- Import aus verinice (VNA), OSCAL, CSV/XLSX-Vorlagen; Export als PDF, DOCX, XLSX, CSV, OSCAL.
- Erstellung der BSI-Referenzdokumente A.1–A.6 auf Knopfdruck (zertifizierungstauglich).
- Mandantenfähig, rollenbasiert, nachvollziehbar (Audit-Trail), Cloud-native (Helm-Chart).
- Moderne, schnelle Weboberfläche (Baum + Tabelle + Graph), Deutsch und Englisch.
- **Erweiterbar über Compliance-Module**: Neben IT-Grundschutz kommen ISO/IEC 27001:2022 (inkl. SoA), NIS2 (Art. 21/23 bzw. NIS2UmsuCG/BSIG), BCM nach BSI 200-4 und ISO 22301, später auch Datenschutz (DSGVO), C5, TISAX und DORA hinzu. Alle nutzen dasselbe Objekt- und Katalogmodell (siehe 2.4).

**Nicht-Ziele (vorerst)**
- Keine Desktop-Anwendung, kein Offline-Client.
- Kein Ticketsystem. Für Maßnahmen gibt es Integrationen (Webhooks) statt eines Nachbaus.

---

## 2. Fachliches Domänenmodell

### 2.1 Kernobjekte

| Objekt | Beschreibung |
|---|---|
| **Mandant** (Tenant) | Organisation; entspricht einer Keycloak-Gruppe/Organisation. Harte Datentrennung. |
| **Informationsverbund** | Scope einer Modellierung. Ein Mandant hat n Verbünde. Optional mit Vorgehensweise (Basis/Standard/Kern) und Katalogversion. |
| **Zielobjekt** | Generisches Objekt mit `typ`: Geschäftsprozess, Anwendung, IT-System (Server/Client/Mobil/TK), ICS, IoT, Netz, Kommunikationsverbindung, Raum, Gebäude, Person/Rolle, Information, Dienstleister. Unterstützt Gruppierung (Zielobjekt-Gruppen wie „Windows-Clients (40 Stk.)“) mit Anzahl. |
| **Beziehung** | Gerichtete Kante `quelle → ziel` mit Typ (`nutzt`, `läuft auf`, `steht in`, `verbunden mit`, `verantwortlich für`). Grundlage für die Vererbung. |
| **Schutzbedarf** | Pro Zielobjekt und Grundwert (Vertraulichkeit/Integrität/Verfügbarkeit): `normal`, `hoch`, `sehr hoch`; Felder `vererbt`, `manuell`, `effektiv` plus Begründung. |
| **Schutzbedarfskategorien** | Pro Verbund konfigurierbare Definitionen (Schadensszenarien je Kategorie). |
| **Katalog** | Versionierte Sammlung: Kompendium 2023, GS++ (Commit-Pin), benutzerdefiniert. Unveränderlich nach Import; neue Version = neuer Katalog. |
| **Baustein / Praktik** | Gruppierung von Anforderungen im Katalog, mit Zuordnung zu Zielobjekttypen (Modellierungsregeln). |
| **Anforderung** | Katalogeintrag: ID, Titel, Text, Kategorie (Basis/Standard/erhöht, bzw. GS++-Modalverb MUSS/SOLLTE/KANN), Verantwortlichkeiten, Bezug zu elementaren Gefährdungen. |
| **Modellierung** | Zuordnung `Baustein ↔ Zielobjekt` (automatisch per Regel vorgeschlagen, manuell bestätigt/ergänzt, Begründung bei Nichtanwendung). |
| **Umsetzung** (Check) | Pro (Zielobjekt × Anforderung): Status `ja/teilweise/nein/entbehrlich/offen`, Umsetzungsbeschreibung, Verantwortliche, Termin, Kosten, Nachweise (Dateien), Prüfer/Prüfdatum. |
| **Gefährdung** | Elementare Gefährdungen G 0.1–G 0.47 plus benutzerdefinierte. |
| **Risikoanalyse** | Pro Zielobjekt (mit hohem/sehr hohem Schutzbedarf oder ohne passenden Baustein): Gefährdungsübersicht, Eintrittshäufigkeit × Schadenshöhe → Risiko (konfigurierbare 4×4-Matrix), Behandlung (vermeiden/reduzieren/transferieren/akzeptieren), zusätzliche Maßnahmen, Restrisiko, Freigabe. |
| **Maßnahme / Realisierungsplan** | Aus offenen Umsetzungen und Risikobehandlungen abgeleitet; Priorität, Budget, Verantwortliche, Fälligkeit. |
| **Dokument / Nachweis** | Dateianhang (S3), an beliebige Objekte verknüpfbar, Versionierung. |
| **Audit-Ereignis** | Unveränderliches Änderungsprotokoll (wer, wann, was, alt/neu). |

### 2.2 Schutzbedarfsvererbung (Kernlogik)

Die Vererbung erfolgt entlang der Abhängigkeitskanten. Die Standardrichtung ist Prozess → Anwendung → IT-System → Raum/Gebäude bzw. Netz:

1. **Maximumprinzip** (Standard): Der effektive Schutzbedarf eines Objekts ist das Maximum der Schutzbedarfe aller Objekte, die von ihm abhängen. Das geschieht für jeden Grundwert separat.
2. **Kumulationseffekt**: Manuelles Hochstufen mit Pflichtbegründung (z. B. viele „normale“ Anwendungen auf einem Server). Das System schlägt es vor, wenn mehr als N abhängige Objekte vorliegen (konfigurierbar).
3. **Verteilungseffekt**: Manuelles Herabstufen (z. B. redundant ausgelegte Systeme bei Verfügbarkeit), ebenfalls mit Pflichtbegründung.
4. Manuelle Werte überschreiben die geerbten. Die UI zeigt immer beide Werte und die **Herkunftskette** („hoch, weil Prozess P-03 → Anwendung A-07“).
5. Berechnung: Die Neuberechnung ist inkrementell bei Kanten- oder Wertänderung und läuft per rekursiver CTE in PostgreSQL. Zyklen werden erkannt und als Validierungsfehler angezeigt.

Die Vererbung ist eine reine Funktion (`Graph + manuelle Werte → effektive Werte + Herkunft`) im Go-Paket `internal/propagation` (generisch, siehe 2.4). Sie wird mit Tabellentests vollständig abgedeckt.

### 2.3 Katalogneutralität (Kompendium vs. GS++)

Kompendium 2023 und Grundschutz++ sind strukturell verschieden: Das Kompendium nutzt Schichten, Bausteine und Anforderungen mit Basis/Standard/Hoch. GS++ arbeitet mit OSCAL-Gruppen, Controls und Properties wie Modalverb, Zielobjektkategorien und Sicherheitsniveau. Deshalb:

- Internes Modell = **OSCAL-nah**: `catalog → group (rekursiv) → control (rekursiv) → parts/props`. Fachspezifische Eigenschaften liegen als typisierte `props` (JSONB mit Schema je Katalogtyp).
- Das Kompendium wird beim Import auf dieses Modell abgebildet (Schicht = Gruppe, Baustein = Gruppe/Control, Anforderung = Control).
- Modellierungsregeln (`Zielobjekttyp → Bausteine`) werden pro Katalog gepflegt. Für GS++ werden sie aus den Zielobjekt-Properties abgeleitet.
- **Mapping-Tabelle** Kompendium ↔ GS++ (wo vorhanden) für die Migration bestehender Verbünde.
- Benutzerdefinierte Kataloge werden im UI-Editor erstellt oder als OSCAL/XLSX importiert. Sie können Bausteine eines Basiskatalogs erweitern (Overlay, z. B. hausinterne Zusatzanforderungen).

### 2.4 Erweiterbarkeit: Compliance-Module (ISO 27001, NIS2, BCM …)

Damit weitere Frameworks ohne Umbau hinzukommen, besteht der Kern aus **generischen Bausteinen**. Ein Modul ist nur eine Konfiguration darauf:

| Generischer Kern | Wofür |
|---|---|
| **Objekttyp-Registry** | Zielobjekt-, Asset-, Prozess- und BCM-Typen werden als Definition hinterlegt (Felder mit JSON Schema, Icons, erlaubte Beziehungen), nicht hart codiert. Ähnlich dem verinice-SNCA, aber im UI pflegbar. Custom Fields pro Mandant. |
| **Katalog** (OSCAL-nah) | Jedes Framework ist ein Katalog: ISO 27001 Annex A, NIS2 Art. 21 Abs. 2 a–j, BSI 200-4-Bausteine, ISO 22301-Klauseln, eigene Policies. |
| **Control-Mappings** | n:m-Abbildung zwischen Anforderungen verschiedener Kataloge mit Beziehungstyp (`entspricht`, `deckt teilweise ab`, `übergeordnet`), z. B. GS++ ↔ ISO 27001 Annex A ↔ NIS2 Art. 21. Quellen: BSI-Zuordnungstabellen sowie OSCAL-Mapping-Modell. **Nutzen:** Einmal umsetzen, mehrfach nachweisen. Der Umsetzungsstatus einer GS-Anforderung zählt als Nachweis für die gemappten ISO- und NIS2-Controls (mit Abdeckungsgrad). |
| **Bewertungsschemata** | Konfigurierbare Skalen: Schutzbedarf (GS), Risikomatrix (200-3 / ISO 27005), Reifegrad (z. B. 0–5 für NIS2-Gap-Analysen), BIA-Schadenskategorien (BCM). |
| **Workflow-Definitionen** | Schrittfolgen je Modul (GS: 200-2-Schritte; ISO: Kontext → Risiko → SoA → Interne Audits → Management-Review; BCM: BIA → Strategie → Pläne → Übungen). |
| **Report-Vorlagen** | Modulbezogen (A.1–A.6, SoA, NIS2-Gap-Report, BIA-Report, Notfallhandbuch). |

**Geplante Module**

| Modul | Spezifische Inhalte | Wann |
|---|---|---|
| **IT-Grundschutz** (Kompendium 2023, GS++) | Strukturanalyse, Schutzbedarf, Modellierung, Check, 200-3 | v1.0 (M1–M7) |
| **ISO/IEC 27001:2022** | Anwendbarkeitserklärung (SoA) mit Begründung für jedes der 93 Annex-A-Controls, Risikobehandlungsplan nach ISO 27005, ISMS-Dokumentenlenkung, interne Audits, Nichtkonformitäten/Korrekturmaßnahmen, Management-Review. ISO-Texte sind urheberrechtlich geschützt, deshalb liefern wir nur Control-IDs und Kurztitel; Volltexte importiert der Nutzer selbst. | M9 |
| **NIS2** | Betroffenheitsprüfung (wichtige/besonders wichtige Einrichtung), Gap-Analyse gegen Art. 21 Abs. 2 und die Durchführungsverordnung (EU) 2024/2690, Meldeprozess nach Art. 23 (Frühwarnung 24 h, Meldung 72 h, Abschlussbericht 1 Monat) als Vorfall-Workflow mit Fristen, Nachweis der Geschäftsleitungsschulung, Lieferkette | M10 |
| **BCM** (BSI 200-4, ISO 22301) | Business-Impact-Analyse (Prozesse, Schadenskategorien über die Zeit, MTPD/RTO/RPO, Mindestnotbetriebsniveau), Ressourcenabhängigkeiten (Wiederverwendung des Strukturgraphen!), Vererbung von RTO-Anforderungen auf Ressourcen (analog zur Schutzbedarfsvererbung), Notfallorganisation, Geschäftsfortführungs- und Wiederanlaufpläne, Übungsplanung/-auswertung, Notfallhandbuch als PDF/DOCX (auch offline lesbar) | M11 |
| Später | DSGVO (VVT, DSFA, TOMs), C5, TISAX/VDA-ISA, DORA, KRITIS-Dachgesetz | Community |

**Synergien**: Der Strukturgraph (Prozess → Anwendung → IT-System → Raum) ist für GS, ISO-Asset-Inventar, NIS2-Scope und BCM-Ressourcenabhängigkeiten **derselbe**. Er wird einmal erfasst und von allen Modulen genutzt. Die Vererbungslogik (`internal/propagation`) wird deshalb generisch gebaut. Schutzbedarf (Maximumprinzip) und BCM-Wiederanlaufzeit (Minimumprinzip: Eine Ressource muss so schnell wieder laufen wie der kritischste abhängige Prozess) sind zwei Konfigurationen desselben Algorithmus.

**Technische Umsetzung von Modulen**: Ein Modul ist ein versioniertes Paket (`modules/<name>/`). Es enthält `module.yaml` (Objekttypen, Bewertungsschemata, Workflows), Kataloge (OSCAL), Mappings, Report-Vorlagen und Übersetzungen. Kern-Module werden mitgeliefert, eigene Module sind per Upload oder Helm-ConfigMap installierbar. Fachlogik, die sich nicht deklarativ abbilden lässt (z. B. NIS2-Meldefristen), liegt als Go-Paket im Kern hinter einem Feature-Flag. Ein Plugin-Laufzeitsystem (WASM) ist erst bei echtem Bedarf vorgesehen.

### 2.5 Referenz: verinice.veo

[verinice.veo](https://github.com/SerNet) ist der Cloud-Nachfolger von verinice. Er steht ebenfalls unter **AGPL-3.0** (Lizenz ist kompatibel) und setzt das Domänen-Konzept bereits um: Pro Domäne (IT-Grundschutz, ISO 27001, NIS2, DS-GVO) gibt es eigene Objekttypen, Eingabemasken, Risikodefinitionen und Kataloge. Wir nutzen veo dreifach:

1. **Fachliche Referenz**: Das veo-Elementmodell (Scope, Process, Asset, Person, Incident, Document, Scenario, Control) und die Domain-Templates sind die Vorlage für die Objekttyp-Registry (2.4). Feldnamen und Prozessschritte werden abgeglichen, damit Anwender sich sofort zurechtfinden und Daten verlustfrei wandern.
2. **Importquelle**: Daten werden über die veo-REST-API bzw. den JSON-Export importiert (Domänen, Elemente, Links, Risiken). Damit gibt es neben VNA (verinice classic) einen zweiten Migrationspfad.
3. **Wiederverwendung**: Domain-Templates und Kataloge aus veo dürfen unter Wahrung der AGPL- und Urheberhinweise übernommen werden. Vorher prüfen wir für jede Datei die Herkunft, z. B. ob sie BSI-Inhalte enthält (siehe Abschnitt 5).

**Abgrenzung zu veo** (warum ein eigenes Tool): Wir setzen auf Grundschutz++ als OSCAL, Control-Mappings über Frameworks hinweg, einen generischen Vererbungsmotor (Schutzbedarf und BCM), anpassbare Reports mit Branding in allen Formaten, einen Kubernetes-nativen Betrieb mit Helm und vollständiges Self-Hosting ohne Abhängigkeit von Herstellerdiensten.

---

## 3. Architektur

```
                ┌───────────────┐      OIDC (PKCE)       ┌──────────────┐
  Browser ───── │  web (React)  │ ─────────────────────▶ │   Keycloak   │
                │  nginx static │                        └──────┬───────┘
                └──────┬────────┘                               │ JWKS
                       │ /api (JWT Bearer)                      │
                ┌──────▼──────────────────────────┐             │
                │ api (Go, modularer Monolith)    │◀────────────┘
                │  http · domain · protection ·   │
                │  catalog · import · report      │──────▶ Gotenberg (HTML→PDF)
                └──┬─────────────┬────────────────┘
                   │             │ Jobs (river, Postgres-Queue)
             ┌─────▼────┐  ┌─────▼──────┐
             │PostgreSQL│  │ worker (Go)│──▶ S3/MinIO (Anhänge, Reports, Importdateien)
             └──────────┘  └────────────┘
```

**Entscheidungen**
- **Modularer Monolith** in Go: ein Binary, zwei Modi (`grc serve`, `grc worker`). Microservices erst bei echtem Bedarf.
- **API spec-first**: `api/openapi.yaml` (OpenAPI 3.1) → Go-Server-Interfaces über `oapi-codegen`, TS-Typen fürs Frontend über `openapi-typescript`. Der Vertrag ist so die einzige Wahrheit.
- **Datenzugriff**: `pgx` + `sqlc` (typsicheres SQL, kein ORM). Migrationen mit `goose`.
- **Jobs**: `riverqueue/river` (Postgres-basiert, kein Redis/RabbitMQ nötig) für Importe, Reports und Neuberechnungen.
- **Mandantentrennung**: `tenant_id` in jeder Tabelle plus PostgreSQL **Row-Level Security** (`SET app.tenant_id` pro Transaktion) als zweite Verteidigungslinie.
- **AuthN**: Keycloak OIDC; das Frontend nutzt Authorization Code + PKCE (`oidc-client-ts`), das Backend validiert JWTs über JWKS. **AuthZ**: Rollen aus Keycloak-Claims (`grc-admin`, `isb`, `editor`, `auditor`, `reader`) und Mandant aus einem Gruppen-/Organisations-Claim. Feinere Rechte pro Informationsverbund liegen in der App-DB.
- **Reports**: Go `html/template` → Gotenberg → PDF. DOCX über Word-Vorlagen mit Platzhaltern, die Nutzer selbst gestalten können. XLSX über `excelize`, CSV über die Standardbibliothek.
- **Frontend**: React 19 + TypeScript + Vite, TanStack Router/Query/Table, **Mantine** UI, React Flow (Abhängigkeitsgraph), i18next (de/en).
- **Observability**: strukturierte Logs (`slog`, JSON), Prometheus-Metriken `/metrics`, OpenTelemetry-Traces optional, Health unter `/healthz` und `/readyz`.

---

## 4. Repository-Struktur

```
grc-tool/
├── api/openapi.yaml            # API-Vertrag (Single Source of Truth)
├── backend/
│   ├── cmd/grc/                # main: serve | worker | migrate | import-catalog
│   ├── internal/
│   │   ├── auth/               # JWT-Validierung, Rollen, Mandanten-Kontext
│   │   ├── httpapi/            # Handler (generiert + Implementierung)
│   │   ├── store/              # sqlc-Code, Queries, Migrationen
│   │   ├── propagation/        # generische Vererbung (Schutzbedarf=max, RTO=min)
│   │   ├── registry/           # Objekttypen, Bewertungsschemata, Module
│   │   ├── catalog/            # Katalogmodell, Importer (OSCAL, Kompendium-XML)
│   │   ├── modeling/           # Modellierungsregeln, Vorschläge
│   │   ├── risk/               # Risikoanalyse 200-3
│   │   ├── importer/           # verinice VNA, CSV/XLSX
│   │   └── report/             # A.1–A.6, Exportformate
│   └── migrations/
├── web/                        # React-Frontend
├── catalogs/                   # Build-Skripte, die Kataloge reproduzierbar ziehen (gepinnt)
├── deploy/
│   ├── compose/                # docker-compose für lokale Entwicklung
│   ├── helm/grc-tool/          # Helm-Chart
│   └── keycloak/               # Realm-Export (Dev)
├── docs/                       # PLAN.md, ADRs, Benutzer-/Admin-Doku
└── .github/workflows/          # CI
```

---

## 5. Kataloge und Lizenzen (vor dem Release zu klären!)

| Quelle | Format | Bezug | Offene Punkte |
|---|---|---|---|
| Grundschutz++ | OSCAL JSON/XML | GitHub `BSI-Bund/Stand-der-Technik-Bibliothek`, auf Commit gepinnt | Lizenz der Inhalte prüfen und in `NOTICE` dokumentieren |
| Kompendium 2023 | BSI-XML (DocBook) / PDF | bsi.bund.de | Weiterverbreitungsrecht in einem AGPL-Repo prüfen, ggf. Download beim ersten Start statt Mitlieferung |
| Elementare Gefährdungen | aus dem Kompendium | – | wie oben |

**Rechtlicher Hinweis:** Der Code steht unter AGPL-3.0. Die Kataloginhalte bleiben unter der Lizenz des BSI. Sie werden über ein reproduzierbares Skript (`catalogs/fetch.sh`, Checksummen) bezogen. Mitgeliefert werden sie im Container-Image nur, wenn die Lizenz das erlaubt.

---

## 6. Import und Export

| Format | Import | Export | Hinweise |
|---|---|---|---|
| verinice **VNA** | ✅ M6 | ⏳ später | ZIP mit `verinice.xml` (Sync-Format: `syncObject` mit `extId`, `extObjectType`, `syncAttribute`, `syncLink`) und Anhängen. Mapping der verinice-Typen (`bpperson`, `bpapplication`, `bpitsystem`, `bp_requirement` …) auf unsere Typen über eine konfigurierbare Mapping-Datei. Unbekannte Attribute landen als Custom Fields. Beispieldateien von Nutzern sammeln. |
| verinice **veo** | ✅ M6 | – | Import über veo-REST-API (Token) oder JSON-Export; Abbildung der veo-Domänen auf unsere Module (GS, ISO, NIS2, DS-GVO), inkl. Risiken und Custom Aspects |
| OSCAL Catalog/Profile | ✅ M2 | ✅ | Grundlage für GS++ und eigene Kataloge |
| OSCAL SSP | ✅ M6 | ✅ M6 | Austausch mit anderen OSCAL-Tools |
| CSV / XLSX (Vorlagen) | ✅ M6 | ✅ M5 | Zielobjekte, Beziehungen, Umsetzungsstatus im Massenimport |
| Kompendium-XML | ✅ M2 | – | Katalogimport |
| PDF / DOCX | – | ✅ M5 | Referenzdokumente A.1–A.6, Management-Report |

Jeder Import läuft als Job mit **Dry-Run-Vorschau** (was wird angelegt/aktualisiert/ignoriert) und idempotent über `external_id`.

### 6.1 OSCAL als zentrales Austauschformat

Mit Grundschutz++ setzt das BSI auf **OSCAL** (NIST Open Security Controls Assessment Language). Deshalb wird OSCAL bei uns ein vollständiges Austauschformat für den ganzen Lebenszyklus, nicht nur für Kataloge. Das interne Modell ist so geschnitten, dass sich jedes OSCAL-Modell verlustfrei abbilden lässt (JSON, XML und YAML; validiert gegen die offiziellen NIST-Schemata).

| OSCAL-Modell | Entspricht bei uns | Import | Export | Wann |
|---|---|---|---|---|
| **Catalog** | Katalog (GS++, Kompendium, ISO, NIS2, eigene) | ✅ | ✅ | M2 |
| **Profile** | Auswahl/Anpassung eines Katalogs (z. B. GS++-Anwenderprofil, Basis-Absicherung, hausinterne Baseline mit `modify`/`set-parameters`) | ✅ | ✅ | M2 |
| **Mapping** (OSCAL ≥ 1.1.3) | Control-Mappings GS++ ↔ ISO ↔ NIS2 (2.4) | ✅ | ✅ | M9 |
| **Component Definition** | Wiederverwendbare Umsetzungsbeschreibungen für Produkte und Dienste („so erfüllt unser Standard-Windows-Server APP.1 / SYS.2.2.3“), die Hersteller oder interne Teams liefern | ✅ | ✅ | M4 |
| **System Security Plan (SSP)** | Informationsverbund: Strukturanalyse (`system-characteristics`, `inventory-items`, `components`), Schutzbedarf (`security-impact-level`), Modellierung und Umsetzung (`implemented-requirements` mit `by-components`) | ✅ | ✅ | M6 |
| **Assessment Plan** | Prüfplanung (IT-Grundschutz-Check, Revision, Audit) | – | ✅ | M8 |
| **Assessment Results** | Ergebnis des Checks bzw. Audits, Feststellungen | ✅ | ✅ | M8 |
| **POA&M** | **Realisierungsplan** (offene Anforderungen, Risiken, Maßnahmen, Termine) | ✅ | ✅ | M7 |

- **Eindeutige IDs**: Jedes Objekt erhält eine stabile UUID, die auch im OSCAL-Export erhalten bleibt. Dadurch sind wiederholte Exporte und Importe (Round-Trip) mit anderen OSCAL-Tools möglich.
- **Katalog-Updates**: Ein neuer GS++-Stand (neuer Commit) wird als neue Katalogversion importiert. Ein Diff-Assistent zeigt neue, geänderte und entfallene Anforderungen pro Verbund und übernimmt den Umsetzungsstand, wo die ID gleich bleibt.
- **Validierung**: Exporte werden in der CI gegen die NIST-Schemata und mit `oscal-cli` geprüft.
- **Ausblick**: Bei OSCAL-basierten Nachweisverfahren (BSI, NIS2-Aufsicht) können SSP und Assessment Results direkt eingereicht werden.

### 6.2 Erkenntnisse aus einem echten verinice-Export (VNA)

Analysiert wurde ein Beispielexport mit modernisiertem IT-Grundschutz (`vna-1.2`, 1.202 Objekte, 3.295 Links). Der Parser (`backend/internal/importer/vna`, CLI `grc vna-inspect <datei.vna>`) existiert bereits, inklusive der verifizierten Wertkodierung aus verinice `SNCA.xml`. Die Details stehen in [docs/import/verinice-vna.md](import/verinice-vna.md).

Folgen für das Domänenmodell (ab M1 berücksichtigen):
- Die Schutzbedarfsskala ist konfigurierbar, inklusive „unkritisch“. „Unbearbeitet“ ist ein eigener Zustand, kein Wert.
- **Maßnahmen** werden eigene Objekte. Der Umsetzungsstatus einer Anforderung kann aus ihnen abgeleitet werden.
- Die Risikomatrix (Stufen, Beschriftungen, Matrix) ist pro Verbund konfigurierbar.
- Anforderungen und Gefährdungen tragen Relevanz-Flags für C/I/A. Verantwortlichkeiten werden als RACI-Beziehungen zu Personen abgebildet.
- Weitere Zielobjekttypen sind ICS-Systeme, Geräte (IoT), Räume, Personen, Dokumente, Vorfälle und Datensätze.

---

## 7. Reports

### 7.0 Report-Katalog

**IT-Grundschutz** (Referenzdokumente nach BSI-Zertifizierungsschema plus Management)

| Report | Inhalt | Formate | Meilenstein |
|---|---|---|---|
| **A.0 Richtlinien** | Leitlinie und Sicherheitsrichtlinien (verknüpfte Dokumente, Freigabestand) | PDF, DOCX | M5 |
| **A.1 Strukturanalyse mit Abhängigkeiten** | Zielobjekte gruppiert nach Typ; **Abhängigkeitsmatrix** (Prozess × Anwendung, Anwendung × IT-System, IT-System × Raum); **Abhängigkeitsgraph** als Grafik; bereinigter Netzplan; Kommunikationsverbindungen; Gruppenbildung mit Begründung | PDF, DOCX, XLSX (je Matrix ein Blatt), CSV | M5 |
| **A.2 Schutzbedarfsfeststellung** | Kategoriendefinitionen; C/I/A je Zielobjekt mit Begründung; **Vererbungskette** (woher kommt „hoch“?); markierte Kumulations- und Verteilungseffekte | PDF, DOCX, XLSX, CSV | M5 |
| **A.3 Modellierung** | Baustein ↔ Zielobjekt; nicht angewendete Bausteine mit Begründung; Zielobjekte ohne passenden Baustein (→ Risikoanalyse) | PDF, DOCX, XLSX, CSV | M5 |
| **A.4 IT-Grundschutz-Check** | Umsetzungsstatus je Anforderung und Zielobjekt, Begründung bei „entbehrlich“, Nachweise, Prüfdatum; Filter nach Basis/Standard/erhöht; Umsetzungsgrad je Baustein | PDF, DOCX, XLSX, CSV | M5 |
| **A.5 Risikoanalyse** | Gefährdungsübersicht je Zielobjekt, Bewertung (Häufigkeit × Auswirkung), **Risikomatrix vorher/nachher**, Behandlungsoption, zusätzliche Maßnahmen, Restrisiko, Risikoakzeptanz mit Freigabevermerk | PDF, DOCX, XLSX, CSV | M7 |
| **A.6 Realisierungsplan** | Offene und teilweise umgesetzte Anforderungen plus Risikomaßnahmen; Priorität, Verantwortliche, Termin, Budget (Personal/Sachmittel); Gantt-Übersicht; überfällige Maßnahmen hervorgehoben | PDF, DOCX, XLSX, CSV | M5/M7 |
| **Management Summary** | 2–4 Seiten für die Geschäftsleitung: Umsetzungsgrad gesamt und nach Schicht (Ampel), Top-10-Risiken, Risiko-Heatmap, Trend seit letztem Stand, kritische offene Maßnahmen, Budgetbedarf, Entscheidungsbedarf (z. B. Risikoakzeptanzen) | PDF, DOCX | M5 |
| **Basis-Check / Gap-Analyse** | Soll-Ist-Vergleich ohne vollständige Modellierung (Einstieg Basis-Absicherung) | PDF, XLSX | M5 |
| **Revisionsbericht** | Prüfung nach Revisionsleitfaden: Prüfumfang, Feststellungen (Abweichungen geringfügig/schwerwiegend), Empfehlungen | PDF, DOCX | M8 |

**ISO/IEC 27001:2022** (M9)

| Report | Inhalt |
|---|---|
| **Anwendbarkeitserklärung (SoA)** | Alle 93 Annex-A-Controls: anwendbar ja/nein, Begründung, Umsetzungsstatus, Verweis auf Maßnahmen und Dokumente; abgeleitet aus GS-Umsetzung über Mappings |
| ISMS-Geltungsbereich | Kontext der Organisation (Kap. 4), interessierte Parteien, Schnittstellen |
| Risikobeurteilung und Risikobehandlungsplan | nach ISO 27005: Risikoregister, Kriterien, Behandlung, Risikoeigentümer-Freigabe |
| Interner Auditbericht | Auditprogramm, Feststellungen, Nichtkonformitäten |
| Nichtkonformitäten und Korrekturmaßnahmen | Register mit Ursache, Maßnahme, Wirksamkeitsprüfung |
| Managementbewertung | Eingaben nach Kap. 9.3 (KPI, Audit-Ergebnisse, Risiken, Verbesserungen), Beschlüsse |
| Sicherheitsziele und KPI | Kap. 6.2/9.1: Ziele, Messgrößen, Zielerreichung |

**NIS2 / NIS2UmsuCG** (M10)

| Report | Inhalt |
|---|---|
| Betroffenheitsanalyse | Sektor, Größe, Einstufung (wichtige/besonders wichtige Einrichtung), Begründung |
| **Gap-Analyse Art. 21** | Maßnahmen a–j bzw. Durchführungsverordnung (EU) 2024/2690 mit Reifegrad, Lücken, Maßnahmenplan; Abdeckung über GS/ISO-Mappings |
| Nachweisdokumentation | Paket für Nachweise gegenüber dem BSI (Risikomanagement, Maßnahmen, Prüfungen) |
| Meldungen Art. 23 | Frühwarnung (24 h), Meldung (72 h), Zwischen- und Abschlussbericht als ausgefüllte Formulare mit Zeitleiste |
| Schulungsnachweis Geschäftsleitung | Teilnahmen, Inhalte, Termine |
| Lieferkettenrisiken | Dienstleister, Kritikalität, Bewertungen, vertragliche Anforderungen |

**BCM – BSI 200-4 / ISO 22301** (M11)

| Report | Inhalt |
|---|---|
| **Business-Impact-Analyse** | Zeitkritische Prozesse, Schadensverlauf über die Zeit, MTPD/RTO/RPO, Notbetriebsniveau, **Ressourcenabhängigkeiten mit vererbter RTO** |
| Soll-Ist-Vergleich | Wiederanlaufzeiten der Ressourcen (Ist) gegen RTO (Soll), Lücken |
| **Notfallhandbuch** | Alarmierung, Notfallorganisation, Kontakte, Sofortmaßnahmen, Geschäftsfortführungs- und Wiederanlaufpläne; druck- und offline-tauglich |
| Übungsbericht | Übungsplan, Szenario, Ergebnisse, Verbesserungen |
| BCMS-Bericht für die Leitung | Reifegrad, kritische Lücken, Übungsabdeckung |

**Datenschutz – DSGVO** (Community-Modul)

| Report | Inhalt |
|---|---|
| Verzeichnis von Verarbeitungstätigkeiten (Art. 30) | |
| Datenschutz-Folgenabschätzung (Art. 35) | |
| TOM-Übersicht (Art. 32) | abgeleitet aus GS/ISO-Maßnahmen |

**Übergreifend**

| Report | Inhalt |
|---|---|
| **Compliance-Abdeckung (Cross-Framework)** | Eine Matrix über alle aktiven Kataloge: Welche Anforderung ist durch welche Umsetzung abgedeckt (GS ↔ ISO ↔ NIS2 ↔ BCM)? |
| Maßnahmenübersicht | alle offenen Maßnahmen über alle Module, nach Verantwortlichen |
| Audit-Trail-Export | Änderungsprotokoll eines Zeitraums (für Prüfer) |
| Stand-Vergleich | Unterschiede zwischen zwei Snapshots eines Verbunds |

- Jeder Report ist als PDF, DOCX, XLSX und CSV verfügbar (soweit sinnvoll) und wird asynchron generiert.

### 7.1 Anpassbare Reports (Corporate Design)

- **Branding pro Mandant**: Logo (SVG/PNG), Primär- und Sekundärfarben, Schriftart (eigene Fonts hochladbar), Deckblatt, Kopf- und Fußzeile, Impressum und Adressblock.
- **Klassifizierung und Dokumentenlenkung**: Einstufungsvermerk („Intern“, „Vertraulich“, „VS-NfD“) in Kopf- und Fußzeile und als Wasserzeichen, Dokumentversion, Freigabevermerk mit Name und Datum, Verteiler, Änderungshistorie.
- **Vorlagen-Ebenen**: Systemvorlage → Mandantenvorlage → Report-Variante. Nutzer passen nur an, was sie wollen; der Rest wird geerbt.
- **PDF**: HTML/CSS-Vorlagen (Go-Templates) mit Paged-Media-CSS für Seitenzahlen und Inhaltsverzeichnis, gerendert über Gotenberg/Chromium. Ein Vorschau-Editor im Browser zeigt Änderungen live.
- **DOCX**: Nutzer laden eine eigene **Word-Vorlage (.dotx/.docx)** mit Platzhaltern (`{{verbund.name}}`, Schleifen für Tabellen) hoch. Formatvorlagen, Logo und Kopfzeilen kommen damit direkt aus dem Corporate Design des Kunden. Das Platzhalterformat wird dokumentiert, und eine Beispielvorlage wird mitgeliefert.
- **XLSX**: Logo und Kopfzeile, eingefrorene Kopfzeilen, Autofilter, bedingte Formatierung (Ampel), mehrere Tabellenblätter.
- **Report-Designer (später)**: Inhalte über Bausteine zusammenstellen (Kapitel, Tabelle, Diagramm, Freitext, Filter) und als eigene Report-Variante speichern.
- **Zeitplanung**: Reports per Zeitplan erzeugen (z. B. monatlich an das Management per E-Mail oder in eine Ablage) und als Snapshots archivieren (revisionssicher, mit Hash).

---

## 8. Benutzeroberfläche

- **Layout**: Links ein Navigationsbaum (Verbund → Zielobjekttypen → Objekte, wie verinice, aber schneller). In der Mitte Tabelle oder Detail, rechts ein Kontextpanel (Beziehungen, Schutzbedarf, Anhänge, Historie).
- **Workflow-Assistent**: Schritte 1 bis 6 des BSI-Vorgehens als geführte Seiten mit Fortschrittsanzeige pro Verbund.
- **Massenbearbeitung**: Inline-Editing in Tabellen, Mehrfachauswahl, Status für viele Anforderungen gleichzeitig setzen.
- **Graph-Ansicht** der Abhängigkeiten mit farblicher Schutzbedarfsanzeige; Kanten werden per Drag & Drop angelegt.
- **Globale Suche** (Ctrl+K), Tastaturbedienung, Dark Mode, WCAG 2.1 AA.
- **Ebenen**: Neue Nutzer sehen einen Assistenten, Profis den Experten-Modus (Tabellen, Bulk).

### 8.1 Netzplan (bereinigter Netzplan nach BSI 200-2)

Der Netzplan ist Pflichtbestandteil der Strukturanalyse (A.1). Er wird nicht als Bild hochgeladen, sondern **aus den Daten erzeugt und bleibt mit ihnen synchron**:

- **Datenbasis**: IT-Systeme, ICS/IoT, Netze und Segmente, Kommunikationsverbindungen (inkl. Außenverbindungen, Übertragungsart, verschlüsselt ja/nein) und Räume bzw. Standorte. Das alles kommt aus der Strukturanalyse, ein separates Zeichenmodell gibt es nicht.
- **Bereinigung** wie im BSI-Standard: Gleichartige Komponenten (gleicher Typ, gleiche Konfiguration, gleiche Anwendungen, gleicher Schutzbedarf) werden zu **Gruppen** zusammengefasst und mit Anzahl dargestellt, z. B. „C-01 Windows-Clients Verwaltung (45)“. Das System **schlägt Gruppierungen vor**, der Nutzer bestätigt sie und begründet sie, falls nötig.
- **Darstellung**: Ein interaktiver Editor (React Flow, Auto-Layout mit ELK) zeigt Netzsegmente/Zonen als Container, z. B. DMZ, Server-LAN, Client-LAN, OT, Internet. Symbole entsprechen dem Zielobjekttyp. Kanten sind Kommunikationsverbindungen mit Beschriftung. Positionen und Layout werden pro Verbund gespeichert und lassen sich manuell anpassen.
- **Overlays umschaltbar**: Schutzbedarf (C/I/A farbig), Umsetzungsgrad pro Objekt, Risiken, Kritikalität (BCM/RTO), Vertraulichkeit der Verbindungen.
- **Vollständigkeitsprüfung**: Objekte ohne Netz- oder Raumzuordnung, Netze ohne Verbindung und isolierte Systeme werden markiert.
- **Ansichten**: bereinigter Gesamtnetzplan, Detailansicht pro Segment, Ansicht pro Geschäftsprozess (nur beteiligte Komponenten), Standortübersicht.
- **Export**: SVG/PNG/PDF (eingebettet in A.1 sowie als eigene Anlage in A3/A4-Formaten), **draw.io/diagrams.net (.drawio)** und Visio-kompatibles SVG zur Weiterbearbeitung.
- **Import**: Vorhandene Netzpläne aus draw.io/Visio (.vsdx) werden als Hintergrund bzw. als Vorlage zur Objekterkennung übernommen (später). Eine CMDB-/Netzwerkscan-Übernahme (z. B. CSV, Nmap-XML, i-doit) legt Objekte und Verbindungen vorab an, und der Nutzer bereinigt anschließend.

Meilenstein: Datenbasis (Verbindungen, Gruppen) in **M1**, Netzplan-Editor und Export in **M5** (zusammen mit A.1).

---

## 9. Sicherheit und Betrieb

- Rollen: `grc-admin` (Mandant/Katalog), `isb` (alles im Mandanten), `editor` (zugewiesene Verbünde), `auditor` (lesen plus Prüfvermerke), `reader`.
- Audit-Trail für jede Änderung (append-only Tabelle), Export für Revisionen.
- Container: distroless, non-root, read-only root FS; SBOM (syft), Signatur (cosign), Trivy-Scan in der CI.
- Helm: Deployment `api` (HPA), Deployment `worker`, Deployment `web`, `gotenberg`. PostgreSQL entweder extern oder über den CloudNativePG-Operator, Keycloak extern (empfohlen) oder als Subchart. Ingress mit TLS, NetworkPolicies, PodSecurity `restricted`.
- Backups: CNPG-Barman nach S3; Anleitung zur Wiederherstellung.

### 9.1 Enterprise-Anforderungen

| Bereich | Umsetzung |
|---|---|
| **Hochverfügbarkeit** | api, worker und web zustandslos mit ≥ 2 Replikas, PodDisruptionBudgets, Anti-Affinity; PostgreSQL-HA über CNPG (Primary plus Replicas, automatisches Failover); Jobs sind über river crash-sicher |
| **Skalierung** | HPA auf CPU/Requests; Ziel: 100 Mandanten, 50.000 Zielobjekte und 1 Mio. Umsetzungseinträge pro Instanz; Lasttests mit k6 in der CI (Nightly) |
| **Identität** | SSO über Keycloak (SAML/OIDC zu Entra ID, ADFS, Okta), LDAP/AD-Föderation, MFA-Pflicht konfigurierbar, SCIM-Provisioning (später), **Service-Accounts und API-Tokens** für Automatisierung |
| **Berechtigungen** | Rollen und objektbezogene Rechte pro Informationsverbund und Modul; **Vier-Augen-Prinzip / Freigabe-Workflows** (z. B. Risikoakzeptanz durch die Geschäftsleitung, Freigabe der Schutzbedarfsfeststellung) |
| **Nachvollziehbarkeit** | Lückenloser Audit-Trail (✅ umgesetzt: DB-Trigger, append-only, hash-verkettet; Wiederherstellen alter Stände und gelöschter Objekte). ~~**externe Verankerung** des Ketten-Kopfes (periodisch per RFC-3161-Zeitstempel bzw. SIEM)~~ umgesetzt (SIEM; RFC 3161 seit 2026-12-14), damit auch ein DB-Superuser die Kette nicht unbemerkt neu berechnen kann; Export an SIEM (syslog/JSON), ~~**Versionsstände und Snapshots** eines Verbunds (z. B. „Stand Zertifizierungsaudit 2027“), Vergleich zwischen zwei Ständen~~ umgesetzt (2026-12-15) |
| **Integration** | Vollständige REST-API (OpenAPI), Webhooks (Jira, ServiceNow, Teams), CMDB-Synchronisation (z. B. i-doit, ServiceNow CMDB) für Zielobjekte |
| **Datenhaltung** | Löschkonzept und Aufbewahrungsfristen, Anhänge verschlüsselt in S3 (SSE), DSGVO-konform, alle Daten im eigenen Cluster |
| **Qualität** | Semantic Versioning, zero-downtime-Migrationen (expand/contract), LTS-Releases, Upgrade-Tests in der CI, Helm-Chart-Tests |
| **Sicherheit** | OWASP ASVS Level 2 als Ziel, regelmäßige Pentests, Security-Policy (`SECURITY.md`) mit Responsible Disclosure, signierte Images und SBOM |
| **Barrierefreiheit** | WCAG 2.1 AA / BITV 2.0 (wichtig für öffentliche Auftraggeber) |

---

## 10. Meilensteine

| # | Meilenstein | Inhalt | Definition of Done |
|---|---|---|---|
| **M0** | Walking Skeleton | Repo, compose (Postgres, Keycloak, api, web, Gotenberg), Login, Verbund-CRUD, CI, Helm-Grundgerüst | `docker compose up` → Login → Verbund anlegen; CI grün |
| **M1** | Strukturanalyse | Zielobjekte (alle Typen, Gruppen), Beziehungen, Baum-/Tabellen-/Graph-UI, Audit-Trail, RLS | Beispielverbund (BSI „RECPLAST“) vollständig erfassbar |
| **M2** | Kataloge | Katalogmodell, Import GS++ (OSCAL) und Kompendium 2023, Katalogbrowser, eigene Kataloge | Beide Kataloge durchsuchbar; Versionen nebeneinander |
| **M3** | Schutzbedarf | Kategorien, Erfassung, Vererbung (Maximum/Kumulation/Verteilung), Herkunftsanzeige | Vererbung mit ≥ 95 % Testabdeckung; RECPLAST-Ergebnis stimmt mit BSI-Beispiel überein |
| **M4** | Modellierung und Check | Modellierungsregeln, Vorschläge, Umsetzungsstatus, Nachweise, Bulk-Edit | IT-Grundschutz-Check für RECPLAST durchführbar |
| **M5** | Reports | A.1–A.6 als PDF/DOCX/XLSX/CSV, Dashboard | Alle Referenzdokumente erzeugbar |
| **M6** | Import/Export | verinice-VNA-Import, CSV/XLSX, OSCAL SSP | Echte VNA-Datei importiert, Dry-Run-Vorschau — **VNA-Import umgesetzt**: Zielobjekte, Beziehungen (gegen Beziehungsmodell geprüft, Zyklen verworfen), Schutzbedarf, Bausteine als Kategorien, Umsetzungsstand; Bausteine/Anforderungen außerhalb des Kompendiums landen in einem mandanteneigenen Katalog (Typ `verinice`); in verinice modellierte, regelseitig nicht getroffene Zuordnungen werden als begründete Ergänzung übernommen. Probelauf in zurückgerollter Transaktion. |
| **M6b** | Eigene Bausteine | Import benutzerdefinierter Bausteine/Kataloge (AIC4, C5, eigene) per XLSX/CSV-Vorlage und OSCAL; Zuordnung Anforderung ↔ Gefährdung und Zielobjekt-Kategorie | Eigene Bausteine sind Ergebnis bzw. Maßnahme der Risikoanalyse und mindern dort referenzierte Gefährdungen — **umgesetzt**: `POST /kataloge/import` (XLSX/CSV nach Vorlage, OSCAL-Katalog; Format nach Inhalt erkannt), Excel-Vorlage mit Auswahllisten, Probelauf, Versionierung je Kürzel; Gefährdungen (G 0.x geprüft, eigene erlaubt) und Grundwerte je Anforderung; Bausteine ohne Zielobjektangabe werden wie im Kompendium über Kategorien modelliert. |
| **M7** | Risikoanalyse | Gefährdungsübersicht, Matrix, Behandlung, Realisierungsplan | A.5/A.6 vollständig — **umgesetzt** (inkl. Report A.5, Risikomaßnahmen in A.6, Matrix-Editor, BSI-Kreuzreferenztabellen): Ermittlung der Zielobjekte nach 200-3 Kap. 3 (Schutzbedarf hoch/sehr hoch, nicht modelliert, besondere Einsatzbedingungen manuell, begründete Übersteuerung); Gefährdungsübersicht aus den modellierten Anforderungen (GS++ und eigene Kataloge direkt, Kompendium über die Zuordnung Kompendium → GS++ abgeleitet) mit Umsetzungsstand der vorhandenen Maßnahmen; zusätzliche elementare und eigene Gefährdungen; Einstufung nach konfigurierbarer 4×4-Matrix (Standard 200-3, monoton geprüft) mit Akzeptanzgrenze; Behandlung (Reduktion, Vermeidung, Transfer, Übernahme – letztere begründungspflichtig), Restrisiko, Verantwortliche, Termin. **Offen**: Report A.5, Übernahme der Risikomaßnahmen in den Realisierungsplan, Matrix-Editor in den Einstellungen, Import der BSI-Kreuzreferenztabellen. |
| **M7b** | Kreuzreferenztabellen | Matrix Anforderungen × elementare Gefährdungen je Baustein (Kompendium, GS++, eigene Bausteine) und je Zielobjekt; Hervorhebung nicht abgedeckter Gefährdungen; Export XLSX/PDF; optional Import der BSI-Kreuzreferenztabellen | Grundlage der Gefährdungsübersicht in 200-3 |
| **M7c** | Bereinigter Netzplan | siehe Abschnitt 8.1 | |
| **M7d** | Methodik-Check | Prüfung je Informationsverbund, ob die Vorgehensweise nach BSI 200-2/200-3 vollständig und schlüssig ist: Strukturanalyse (Objekte ohne Beziehungen, Prozesse ohne Anwendungen), Schutzbedarf (nicht bewertet, ohne Begründung, manuell unter dem Vererbten ohne Begründung), Modellierung (Zielobjekte ohne Baustein, nicht modellierte Bausteine), Check (offene MUSS-Anforderungen, entbehrlich ohne Begründung, veraltete Prüfung), Risikoanalyse (erforderlich, aber nicht durchgeführt; Risiken über Akzeptanz ohne Behandlung; Übernahme ohne Freigabe), Realisierungsplan (ohne Verantwortliche/Termin, überfällig). Ergebnis als Ampel je Schritt, mit Sprung zur Fundstelle; als Report exportierbar | Qualitätssicherung vor Audit/Zertifizierung |
| **M7e** | Export | Informationsverbund vollständig exportieren: OSCAL (SSP mit Komponenten, Umsetzung, Risiken; POA&M), Basalt-Archiv (JSON, verlustfrei, für Sicherung und Umzug zwischen Instanzen, Re-Import), verinice-VNA soweit abbildbar; eigene Kataloge als OSCAL/XLSX | kein Lock-in |
| **M7f** | Import mit vorhandenen Katalogen | **umgesetzt**: Ein importierter Verbund nutzt vorhandene eigene Kataloge (z. B. A5, AIC4, frühere verinice-Bausteine) – Bausteine und Anforderungen werden per Kennung zugeordnet, die Kataloge an den Verbund gehängt; nur Unbekanntes wird neu angelegt. Gilt ebenso für veo- und OSCAL-SSP-Import | |

### Offene Punkte (Stand 2026-12-11)

0. ~~Nachverfolgung von Audit-Feststellungen~~ umgesetzt (2026-12-15, ISO/IEC 27001 10.2): Zuweisung an eine Person, Ursache, Umsetzungsvermerk, Wirksamkeitsprüfung durch die Auditseite und nicht durch die umsetzende Person, Liste über alle Audits, „Meine Aufgaben“/Erinnerung/Kalender, Spalte in der Auditcheckliste, Schutz vor Löschen offener Feststellungen. ~~Stände und Vergleich~~ umgesetzt (2026-12-15: unveränderliches Archiv mit Kennzahlen und Prüfsumme in der Hash-Kette, Vergleich Stand↔Stand/heute mit Report, Trend in der Management Summary, aus dem Audit heraus). ~~Vorfälle mit NIS2-Meldung~~ umgesetzt (2026-12-15: Erheblichkeit mit Begründung, Fristen nach § 32 BSIG und Art. 33 DSGVO, Meldetext-Entwurf, übermittelte Meldungen unveränderlich, Hinweis, Portfolio, Vorfallbericht). ~~API-Tokens und Webhooks~~ umgesetzt (2026-12-15: Tokens je Mandant mit Rolle Lesen/Bearbeiten, ≤ 1 Jahr, Prüfsumme statt Token, endgültiger Widerruf, keine eingeschränkten Verbünde; Webhooks schlank und signiert, mindestens einmal, Zielprüfung gegen SSRF). Nächste Schritte: technische Schulden (serverseitige Paginierung, k6 in CI, Keycloak-Admin-API 401); zurückgestellt: Teams/Slack, englische Gefährdungstitel

0. ~~Zuweisung der Umsetzung an Personen und „Meine Aufgaben“~~ umgesetzt
0. ~~Mehrere Brandings (z. B. je Kunde), Wahl je Informationsverbund~~ umgesetzt; umgesetzt
0. ~~Audit-Vorbereitung (Prüfpunkte aus dem Check, Stichprobe, Vorbereitungsstand, Ergebnisse, Checkliste)~~ umgesetzt; umgesetzt
0. ~~Katalog-Updates: Verbund auf neue Katalogversion umstellen (Vorschau, Übernahme über Kennung, Prüfmarkierung)~~ umgesetzt; umgesetzt
0. ~~Rollenkonzept (Bearbeitung, Berater, Auditor, ISB)~~ und ~~Kommentare/Rückfragen mit @Erwähnung~~ umgesetzt; umgesetzt
0. ~~Anpassbares Cockpit je Person~~ umgesetzt; umgesetzt
0. ~~Zugriff je Informationsverbund (RLS)~~ umgesetzt; offen: Audits, Kommentare und Zugriff im Basalt-Archiv, Musterverbünde, Barrierefreiheit der neuen Seiten, Feldkommentare, Musterverbünde aus IT-Grundschutz-Profilen (Vorlagen-Galerie; Profilinhalte nicht im Repo, solange keine Lizenz geklärt ist: Profile stammen von Verbänden/Arbeitskreisen und nennen keine Lizenz)
0. ~~OWASP AISVS 1.01~~ als mitgelieferter Katalog (213 Anforderungen, Zuordnung über Kategorie „KI-System (AISVS)“, Konverter im Repo); ~~Freigabe-Workflow Risikoübernahme~~ umgesetzt
0. ~~Nachweise je Anforderung und Zielobjekt~~ umgesetzt (Upload mit Typprüfung am Inhalt, 10 MB, SHA-256, sandboxed Download, Protokoll ohne Inhalt); ~~Nachweise im Basalt-Archiv und als Spalte im Report A.4~~ umgesetzt (2026-12-14: Inhalt mit Prüfsumme, Typprüfung beim Import, nie in Vorlagen); ~~Cockpit~~, ~~Funktionssuche~~, ~~Katalogbrowser mit Baum~~ umgesetzt
0. ~~Dokumentation~~ umgesetzt (docs/README.md: Benutzerhandbuch in 12 Kapiteln, englische Kurzfassung mit Glossar, Barrierefreiheit); ~~UI/UX- und Barrierefreiheitsprüfung~~ umgesetzt (WCAG-AA-Kontrast, Überschriften, Tastatur)
0. ~~MCP-Schnittstelle~~ umgesetzt (lesend, /api/v1/mcp, docs/mcp.md); ~~Darstellung & Barrierefreiheit~~ (Schriftgröße, Schriftart, Kontrast, Abstände, Bewegung) und ~~Sprachumschaltung DE/EN~~ (Grundlage, Shell) umgesetzt; alle Seiten übersetzt (Prüfung in der CI: web/scripts/i18n_pruefen.py); ~~Verbund nach Regelwerken anlegen~~ umgesetzt; ~~Reports und Methodik-Texte serverseitig auf Englisch~~ umgesetzt (2026-12-14: alle Reports inkl. Portfolio und Auditcheckliste; Wörterbuch `backend/internal/httpapi/report_en.json`, Sprache aus der Oberfläche; Test prüft, dass keine Überschrift unübersetzt bleibt); offen: englische Titel der elementaren Gefährdungen
0. ~~OSCAL-SSP-Import~~ umgesetzt (Komponenten → Zielobjekte mit Schutzbedarf, Umsetzung je Komponente, Abgleich gegen alle Kataloge inkl. Grundschutz++/NIS2/DORA; Round-Trip mit dem eigenen Export getestet); ~~Gefährdungen aus Katalogen~~ umgesetzt (OSCAL-Klasse „threat“ bzw. Blatt „Gefährdungen“ → Gefährdungsliste, die zum Katalog gehört und mit ihm gelöscht wird; Quelle in der Gefährdungsübersicht)
0. ~~Eigene Gefährdungslisten~~ umgesetzt (Katalogimport mit Typ `gefaehrdungen`: Kennung, Titel, Text; erscheinen in Gefährdungsübersicht, Kreuzreferenzen und Risikoanalyse, nicht als Anforderungskatalog zuordenbar); ~~Verbund mit Inhalt löschen~~ und ~~Bereiche/Reports je nach Katalogen~~ umgesetzt

0. ~~Beratungen mit mehreren Kunden~~ umgesetzt (2026-12-12): eine Person in mehreren Mandanten mit Rolle je Mandant (Keycloak-Untergruppen `/tenants/<m>/<rolle>`), Mandantenwahl (Header `X-Mandant`, Kopfzeile, Übersicht „Mandanten“ mit Rollen, Verbünden, offenen/überfälligen Aufgaben); Gruppen je Mandant (in der App gepflegt oder aus dem IdP, Abgleich bei der Anmeldung); Zugriff je Verbund für Personen und Gruppen mit Regelwerks-Scopes (Grundschutz, ISO 27001, TISAX, NIS2, DORA, BCM, eigene), getrennt nach Lesen und Bearbeiten, durchgesetzt in API und Zeilenrechten; MFA-Pflicht auch über Rollen-Untergruppen; Sicherheitsereignisse für Zugriffs- und Gruppenänderungen.
   Nächste Schritte für Beratungen (Abgleich mit verinice, HiScout, Akarion GRC Cloud):
   - **Berater-Bibliothek:** ~~eigene Kataloge mit Gefährdungen~~ umgesetzt (2026-12-14: Übernahme aus Mandanten, in denen man ISB/Administration ist, als unabhängige Kopie; Versionen über Kürzel+Version) und ~~Vorlagen~~ (siehe unten); ~~Brandings~~ umgesetzt (2026-12-14: Einstellungen → Branding, Kopie mit Logo); offen: Katalog-Mappings mitnehmen, Hinweis auf neuere Version in der Quelle
   - ~~Vorlagen~~ umgesetzt (2026-12-14): Verbund als Vorlage kennzeichnen (Titel, Herausgeber, Version, Quelle), Vorlagen importieren (JSON mit Block `vorlage`), mitgelieferte Vorlagen (`backend/catalogs/vorlagen`), Herkunft „basiert auf“ je Verbund; mitgeliefert: IT-Grundschutz-Profil „Basis-Absicherung Kommunalverwaltung“ 4.0 (CC BY-SA 3.0 DE, nur Struktur, Konverter im Repo); weitere Profile geprüft (14.12.2026): keine offene Lizenz gefunden, daher nicht mitgeliefert (siehe `backend/catalogs/vorlagen/README.md`)
   - ~~Musterverbünde~~ umgesetzt (2026-12-13): Verbund aus einem beliebigen eigenen Mandanten als Vorlage für einen Kunden übernehmen (Struktur, Kataloge, Modellierung; ohne Umsetzungsstand, Risiken, Personen; Schutzbedarf und Details wählbar); offen: gekennzeichnete Branchen-Vorlagen in einer Berater-Bibliothek, Aktualisieren abgeleiteter Verbünde
   - ~~Portfolio-Cockpit~~ umgesetzt (2026-12-13): Kennzahlen je Kunde, Termine und Fristen über alle Kunden, Sprung in den Kunden, iCal-Export; ~~Management-Bericht~~ umgesetzt (2026-12-14: PDF/Word/Excel, „Vertraulich“); ~~NIS2-Fristen~~ umgesetzt (Meldefristen der Sicherheitsvorfälle); offen: TISAX-Fristen
   - **Portfolio-Cockpit (Rest):** Reifegrad, offene MUSS-Anforderungen, nächste Audits und Fristen (NIS2-Meldungen, TISAX-Assessment) über alle Kunden; ~~Export als Management-Bericht~~ umgesetzt
   - ~~Prometheus-Endpunkt `/metrics`~~ umgesetzt (2026-12-13): Laufzeiten und Anzahl je Routen-Muster, DB-Pool; eigener Port (`GRC_METRICS_ADDR`), Helm `api.metrics`, NetworkPolicy nur für den Monitoring-Namespace
   - **Audit-Kalender** über Mandanten: ~~iCal-Export~~ und ~~E-Mail-Benachrichtigungen~~ umgesetzt (2026-12-14: Zuweisung, Erwähnung, Erinnerungen, Access Review; SMTP mit STARTTLS/TLS, Einstellungen je Person, Mailpit im Dev-Stack); ~~Erinnerungen an Audit-Termine~~ umgesetzt (2026-12-14: 14 Tage vorher an ISB/Administration/Auditoren; neue Audit-Art „TISAX-Assessment“ für den TISAX-Termin); ~~abonnierbarer Kalender mit eigenem Token~~ umgesetzt (2026-12-14: Einstellungen, Hash gespeichert, nur sichtbare Verbünde, Widerruf); offen: Teams/Chat
   - ~~Personen & Rechte und Access Reviews~~ umgesetzt (2026-12-14): Übersicht je Person mit Herkunft (Keycloak live oder Stand letzte Anmeldung), Reviews mit Vier-Augen-Prinzip, sofortiger Entzug von Basalt-Rechten, Keycloak-Entzug als Anforderung mit kcadm-Befehl, Fälligkeit in Cockpit/Portfolio/iCal, CSV-Nachweis; Rollen unverändert, aber Betreiber/Administration und Realm-Rollen-Falle dokumentiert und markiert
   - **Offen (Keycloak 26.8):** Die Admin-API antwortet im Dev-Stack auf *jedes* Token außer denen von `admin-cli` mit 401 – Service-Accounts aus `grc` und `master`, auch mit Sitzung (`client_credentials.use_refresh_token`), auch mit Audience `…/admin/realms/grc` und auch ein Benutzer-Token mit direkt vergebenen realm-management-Rollen. `admin-cli`-Tokens sind „lightweight“ (ohne `sub` und Rollen) und funktionieren. Nächster Schritt: Keycloak mit `KC_LOG_LEVEL=org.keycloak.services:debug` starten (setzt die Dev-Daten zurück) bzw. gegen 26.6/26.7 gegenprüfen; Basalt fällt bis dahin sauber zurück (Gruppenanlage per Skript, Personen nach letzter Anmeldung). Die Introspection meldet seit 26.6.2 `active:false`, wenn der prüfende Client nicht im `aud` steht – das ist keine Ursache.
   - ~~Zeitlich befristete Zugänge~~ umgesetzt (2026-12-14): „Gültig bis“ je Personen- und Gruppeneintrag eines Verbunds, durchgesetzt in `meine_verbund_rechte()` (RLS aller Verbund-Tabellen und Regelwerk-Policies); abgelaufene Einträge bleiben gekennzeichnet stehen; ~~Erinnerung vor Ablauf~~ umgesetzt (2026-12-14: 14 Tage vorher in der E-Mail-Erinnerung an ISB/Administration und die betroffene Person)
   - **SCIM-Provisioning** und Keycloak Organizations als Alternative zu `/tenants/…`-Gruppen
   - ~~Ersteinrichtung mit Betriebsmodell~~ umgesetzt (2026-12-12): Eigenbetrieb (ein Mandant, Realm-Rollen) oder Dienstleister (Mandantenregister, nur registrierte, aktive Mandanten zählen); Assistent mit Einrichtungscode oder per Helm/Umgebung; Betreiber-Seite „Betrieb“ zum Anlegen/Deaktivieren von Kunden und zum Wechsel des Modells
   - ~~Keycloak-Gruppen neuer Mandanten~~ umgesetzt: kcadm-Skript je Mandant (ohne Rechte für Basalt) oder automatisch per Service-Account (Admin-API, idempotent, MFA-Rolle auf privilegierten Untergruppen)
   - **Mandant anlegen per Selbstbedienung** weiter ausbauen: Regelwerke und erste Verbünde (Musterverbünde) vorbelegen
1. ~~A.5 Risikoanalyse als Report; Risikomaßnahmen im Realisierungsplan (A.6); Risikolage in der Management Summary~~ umgesetzt
2. ~~Methodik-Check (M7d)~~ umgesetzt: 6 Schritte, 22 Prüfungen mit Ampel und Fundstellen, Seite und Report; Sprung zum Zielobjekt umgesetzt; ~~Prüfung „Risikoübernahme ohne Freigabe“~~ umgesetzt (Freigabe-Workflow mit Vier-Augen-Prinzip)
3. ~~Matrix-Editor für die Risikomatrix in den Einstellungen~~ umgesetzt
4. ~~Kreuzreferenztabellen (M7b)~~ umgesetzt: Import der BSI-Tabellen (`grc import-krt`), Ansicht je Zielobjekt, Report (PDF/DOCX/XLSX/CSV)
4a. ~~A.1 mit Abhängigkeiten~~ umgesetzt: Abhängigkeiten je Zielobjekt (hängt ab von / wird benötigt von), Abhängigkeitsgraph im PDF, SVG-Export; offen: draw.io-Export mit dem Netzplan
5. Export (M7e): ~~Basalt-Archiv (Export/Import, verlustfrei, mandantenübergreifend)~~ und ~~OSCAL SSP 1.1.3 (gegen NIST-Schema validiert)~~ umgesetzt; ~~OSCAL POA&M~~ umgesetzt (NIST-Schema-valide); ~~eigene Kataloge als XLSX~~ umgesetzt (2026-12-14: Layout der Import-Vorlage, Rundreise getestet); offen: verinice-VNA-Export, eigene Kataloge als OSCAL
6. ~~Bereinigter Netzplan (M7c)~~ umgesetzt als eigener Bereich und eigener Report: Netze als Bereiche mit Zone, Systeme/Gruppen darin, Kommunikationsverbindungen mit Protokoll/Verschlüsselung/extern, Overlay Schutzbedarf, speicherbares Layout, Vollständigkeitsprüfung, Export draw.io/SVG; offen: Import aus draw.io/Visio, CMDB-/Scan-Übernahme, Ansicht je Geschäftsprozess
7. ~~verinice.veo-Import~~ umgesetzt (Unit-Export v1/v2, JSON oder ZIP; je SCP_InformationDomain ein Verbund; Untertypen, Bausteine, Anforderungsumsetzung, Schutzbedarf GSRA, Links, Risiken; gemeinsamer Importplan mit VNA, an echtem Export erprobt); offen: Linknamen der Grundschutz-Domäne mit einem Export mit Verknüpfungen prüfen
8. Weitere Module: ~~ISO 27001 Erklärung zur Anwendbarkeit~~ umgesetzt (93 Controls aus Anhang A, Umsetzungsstand aus dem Check über die BSI-Zuordnungen abgeleitet, Ausschluss begründungspflichtig, Report; Titel nur aus selbst importiertem Normkatalog); ~~BCM nach BSI 200-4~~ umgesetzt (BIA mit Schadensmatrix über 6 Zeitfenster und 5 Schadenskategorien, MTA abgeleitet bzw. begründet übersteuert, RTO ≤ MTA, RPO, Notbetrieb, zeitkritisch bis 72 h; RTO/RPO nach Minimumprinzip auf Ressourcen, Abgleich mit WAZ, Report); ~~NIS2~~ als mitgelieferter Katalog umgesetzt (20 Pflichten aus Art. 20, 21, 23, 3/27, eigenständig zusammengefasst; im Check auf Verbund-Ebene); ~~NIS2-Betroffenheitsprüfung~~ umgesetzt (je Mandant: Sektor nach Anhang I/II, Größe nach KMU-Empfehlung, Sonderfälle; Einstufung besonders wichtig/wichtig/nicht betroffen mit Begründung, versioniert und protokolliert); ~~DORA~~ als mitgelieferter Katalog umgesetzt (26 Pflichten aus Art. 5–19, 24–30); TISAX: Import des lizenzierten VDA-ISA-Fragebogens (Excel) über den Katalogimport mit eigener Erkennung (Kapitel → Bausteine, Kontrollen → MUSS, Sollte-/Zusatzanforderungen hoher und sehr hoher Schutzbedarf → Unteranforderungen, Verbund-Ebene); ~~Reifegrade 0–5 je Kontrolle mit Vorschlag aus dem Grundschutz-Check über die ISO-27001-Verweise des ISA~~ umgesetzt (Seite TISAX, Report ISA-Ergebnis)
9. Security P2: ~~externe Verankerung der Hash-Kette (SIEM)~~, ~~PSS-Prüfung in CI~~, ~~Basis-Images per Digest~~, ~~Datenschutz/Impressum in der App~~ umgesetzt; ~~Pflicht-MFA (Keycloak-Flow + Backend-Prüfung)~~ umgesetzt; ~~Aufbewahrung/Checkpoint des Änderungsprotokolls~~ umgesetzt (grc audit-archiv); ~~Mandanten-Offboarding~~ umgesetzt (grc mandant-offboarding: Export, Löschung, Löschprotokoll); ~~RFC-3161-Zeitstempel~~ umgesetzt (2026-12-14)
10. AIC4: maschinenlesbare Fassung fehlt (nur PDF); lokale Umwandlung prüfen (PC-01, PF-06, DQ-04)
| **M8** | Release 1.0 (✅ 2026-12-14) | Härtung, Doku, Helm-Chart veröffentlicht, Demo-Instanz | Security-Review, Last-Test (10k Zielobjekte < 1 s Vererbung) – Stand 14.12.2026: Modellierung 0,29 s, Methodik 0,73 s, Risikoanalyse 0,69 s (`TestLast`, siehe performance.md); offen: serverseitige Seitenaufteilung für Modellierung/Risikoanalyse, k6 in der CI |
| **M9** | ISO 27001-Modul | SoA, Control-Mappings GS ↔ ISO, Audits, Nichtkonformitäten | SoA aus GS-Umsetzungsstand ableitbar |
| **M10** | NIS2-Modul | Betroffenheit, Gap-Analyse, Meldeworkflow mit Fristen | NIS2-Gap-Report erzeugbar |
| **M11** | BCM-Modul | BIA, RTO-Vererbung, Notfallpläne, Übungen | BIA und Notfallhandbuch für Beispielorganisation |

> Wichtig: Die **Objekttyp-Registry, Bewertungsschemata, generische Vererbung und Control-Mappings** werden bereits in M1–M3 angelegt, auch wenn zunächst nur das Grundschutz-Modul sie nutzt. Ein nachträglicher Umbau wäre der teuerste Fehler dieses Projekts.

---

## 11. Offene Fragen

1. Lizenz und Weiterverbreitung der Kataloginhalte (Kompendium, GS++), siehe Abschnitt 5.
2. Anonymisierte Beispiel-VNA-Dateien aus echten verinice-Installationen für den Importtest.
3. Welche weiteren Tools sollen importiert werden? (HiScout, INDITOR, Excel-Altbestände, GSTOOL-Altdaten?)
4. Projektname und Domain für das Open-Source-Projekt.
5. ~~Mandantenmodell in Keycloak~~ entschieden: ein Realm, Mandanten als Gruppen `/tenants/<id>`, Rollen je Mandant als Untergruppen; Keycloak Organizations später als Option (siehe offene Punkte).
