# Basalt

> Arbeitstitel. Technische Bezeichner (Go-Modul `grc-tool`, Binary `grc`, `GRC_*`-Variablen, Realm `grc`) bleiben bis zur finalen Namenswahl unverändert.

Open-Source-ISMS für **BSI IT-Grundschutz** (Grundschutz++ und Kompendium 2023), erweiterbar um weitere Kataloge wie ISO 27001, NIS2, C5, AIC4, DORA und BCM. Läuft auf Kubernetes, Benutzerverwaltung über Keycloak.

> Status: Version 1.3 (Änderungen: [CHANGELOG.md](CHANGELOG.md)). Vollständiger Ablauf nach BSI 200-2/200-3 von der Strukturanalyse bis zur Risikoanalyse, BCM nach 200-4, ISO 27001 (SoA), TISAX, NIS2 mit Meldefristen, Audits mit Feststellungen, Stände und Vergleich, Reports in allen gängigen Formaten, Import aus verinice, verinice.veo und OSCAL, API-Tokens, Webhooks und MCP. Was noch offen ist: [Ausblick](#ausblick).

## Dokumentation

Benutzerhandbuch, Betrieb, Sicherheit, Löschkonzept, MCP und Barrierefreiheit: siehe [docs/README.md](docs/README.md). English: [docs/en/user-guide.md](docs/en/user-guide.md).

## Kataloge

- **Grundschutz++** (BSI Stand-der-Technik-Bibliothek, CC BY-SA 4.0) und die BSI-Zuordnungen Kompendium 2023 → GS++ sowie ISO 27001 → GS++ werden mitgeliefert und beim Migrieren importiert.
- **IT-Grundschutz-Kompendium**: XML beim BSI herunterladen und importieren (wird wegen unklarer Weitergaberechte nicht mitgeliefert):
  ```sh
  GRC_MIGRATE_DATABASE_URL=… grc import-kompendium XML_Kompendium_2023.xml
  ```
- **NIS2** (Richtlinie (EU) 2022/2555) und **DORA** (Verordnung (EU) 2022/2554): Pflichten als mitgelieferte Kataloge, werden beim Migrieren importiert; dazu eine NIS2-Betroffenheitsprüfung.
- **Kreuzreferenztabellen** (Anforderung ↔ elementare Gefährdung) für die Risikoanalyse nach 200-3; ohne sie werden die Bezüge über die Zuordnung Kompendium → GS++ abgeleitet:
  ```sh
  GRC_MIGRATE_DATABASE_URL=… grc import-krt krt2023_Excel.xlsx
  ```
- **Eigene Bausteine und Kataloge** (z. B. A5, AIC4, C5, den lizenzierten VDA-ISA-Fragebogen für TISAX, Maßnahmen aus der Risikoanalyse) über *Import → Eigene Bausteine*: Excel/CSV nach Vorlage oder OSCAL-Katalog, je Anforderung mit Gefährdungsbezug. Ein Informationsverbund kann mehrere Kataloge gleichzeitig verwenden.

## Schnellstart (lokal)

Voraussetzung: Docker mit Compose.

```sh
docker compose -f deploy/compose/docker-compose.yml up --build
```

| Dienst | URL | Zugang |
|---|---|---|
| Anwendung | http://localhost:8081 | zuerst `olga`/`Olga-Dev-2026!` (Betreiberin) für die Ersteinrichtung, Einrichtungscode `dev-einrichtung`; danach z. B. `alice`/`Alice-Dev-2026!` (ISB), `bob`/`Bob-Dev-2026!` (Leser) |
| Keycloak | http://localhost:8180 | `admin`/`admin` |
| API | http://localhost:8080 | Bearer-Token |

## Entwicklung

```sh
# Infrastruktur
docker compose -f deploy/compose/docker-compose.yml up postgres keycloak

# Backend (Go ≥ 1.27)
cd backend
export GRC_DATABASE_URL=postgres://grc_app:grc_app@localhost:5432/grc?sslmode=disable   # Laufzeitrolle
export GRC_MIGRATE_DATABASE_URL=postgres://grc:grc@localhost:5432/grc?sslmode=disable    # Schema-Eigentümer
export GRC_OIDC_ISSUER=http://localhost:8180/realms/grc
export GRC_DB_ALLOW_INSECURE=true GRC_OIDC_ALLOW_INSECURE_JWKS=true                      # nur lokal!
go run ./cmd/grc serve
go test ./...            # Unit-Tests
# Integrationstests gegen echtes Postgres (legen Wegwerf-Datenbanken an):
GRC_TEST_ADMIN_URL=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable go test ./...
sqlc generate            # nach Änderungen an internal/store/queries oder migrations

# Frontend (Node ≥ 24)
cd web && npm install && npm run dev   # http://localhost:5173, /api wird zum Backend weitergeleitet
```

## Architektur in Kürze

- `backend/`: Go, modularer Monolith (chi, pgx, sqlc, goose). Jede Abfrage läuft in einer Transaktion mit `app.tenant_id`. PostgreSQL-**Row-Level-Security** trennt die Mandanten.
- `web/`: React + TypeScript (Vite, Mantine, TanStack Router/Query). Login per OIDC mit PKCE.
- `api/openapi.yaml`: der API-Vertrag.
- `deploy/`: Compose für die Entwicklung, Helm-Chart für Kubernetes, Keycloak-Dev-Realm.

### Änderungsprotokoll und Wiederherstellen

- Jede Änderung wird per **Datenbank-Trigger** in `change_event` protokolliert: wer (Keycloak-`sub` und Name), wann, Aktion, Stand vorher und nachher sowie optionale Begründung. Änderungen ohne gesetzten Benutzer lehnt die Datenbank ab.
- Das Protokoll ist **append-only** (UPDATE, DELETE und TRUNCATE werden abgewiesen) und pro Mandant **per SHA-256 hash-verkettet**. `GET /api/v1/audit/verify` erkennt nachträglich veränderte oder entfernte Einträge. **Grenze:** Ein DB-Superuser mit Detailwissen könnte ab der manipulierten Stelle alle folgenden Hashes neu berechnen. Dagegen hilft die externe Verankerung des jeweils letzten Hashes mit RFC-3161-Zeitstempeln (`GRC_TSA_URL`, siehe Betriebshandbuch).
- **Wiederherstellen** (`POST /verbuende/{id}/restore`) erzeugt eine neue Version mit dem alten Inhalt. Gelöschte Objekte kommen mit ihrer ursprünglichen ID zurück. Die Historie wird nie umgeschrieben.
- Das mandantenweite Protokoll sehen nur `isb`, `auditor` und `grc-admin`; die Historie eines Objekts sehen alle mit Leserecht. Hinweis für den Betrieb: Das Protokoll zeigt, was Beschäftigte getan haben. Vor dem Produktivbetrieb sind Betriebsrat (§ 87 Abs. 1 Nr. 6 BetrVG) und Datenschutz einzubeziehen.

### Mandanten und Rollen (Keycloak)

- Betriebsmodell **Eigenbetrieb** (ein Mandant, Rollen aus den Realm-Rollen) oder **Dienstleister** (mehrere Mandanten als Gruppen `/tenants/<Mandant>`, Rollen je Mandant als Untergruppen `/tenants/<Mandant>/<Rolle>`). Das Token enthält dafür einen `groups`-Claim (Mapper mit vollem Pfad).
- Rollen: `grc-admin`, `isb`, `editor`, `berater`, `auditor`, `reader`; dazu Zugriffe je Informationsverbund und Regelwerk in Basalt. Einzelheiten: [docs/rollen.md](docs/rollen.md).
- Access-Tokens müssen die Audience `grc-api` tragen (Audience-Mapper am Client `grc-web`). Andere Systeme melden sich mit API-Tokens an ([Handbuch, Kapitel 16](docs/handbuch/16-schnittstellen.md)).

### Kubernetes

Schritt für Schritt für AKS, EKS, GKE, STACKIT, IONOS & Co.: [docs/kubernetes.md](docs/kubernetes.md). Kurzfassung:

```sh
helm install grc deploy/helm/grc-tool \
  --set host=grc.example.com \
  --set oidc.issuer=https://sso.example.com/realms/grc \
  --set api.trustedProxies=10.0.0.0/8 \
  --set database.existingSecret=grc-db-app \
  --set database.migrateSecret=grc-db-owner \
  --set database.caSecret=grc-db-ca
```

Die Datenbank braucht zwei Rollen: einen Schema-Eigentümer für Migrationen und eine Laufzeitrolle mit minimalen Rechten. Die API verweigert den Start mit einer zu mächtigen Rolle oder ohne TLS zur Datenbank. Einrichtung, Kommunikationsmatrix und Keycloak-MFA: [docs/betrieb.md](docs/betrieb.md). Sicherheitskonzept: [docs/security/README.md](docs/security/README.md).

## Ausblick

Bewusst zurückgestellt:

- Benachrichtigungen an Teams, Slack oder andere Chats (heute: E-Mail, Kalender-Abo, Webhooks).
- Englische Titel der elementaren Gefährdungen (die Oberfläche und die Reports sind übersetzt, die Gefährdungstitel des BSI bleiben deutsch).

Kleinere offene Punkte:

- Export: verinice-VNA-Export; eigene Kataloge als OSCAL (als XLSX möglich); draw.io-Netzplan im Report A.1.
- Netzplan: Import aus draw.io oder Visio, Übernahme aus CMDB oder Netzwerkscans, Ansicht je Geschäftsprozess.
- Basalt-Archiv: Audits, Kommentare und Zugriffe je Informationsverbund mitnehmen.
- Berater-Bibliothek: Katalog-Zuordnungen mitnehmen, Hinweis auf eine neuere Version in der Quelle, gekennzeichnete Branchen-Vorlagen, Aktualisieren abgeleiteter Verbünde.
- TISAX: Fristen (Assessment, Gültigkeit des Labels) in Erinnerungen und Kalender.
- verinice.veo-Import: Linknamen der Grundschutz-Domäne an einem Export mit Verknüpfungen prüfen.
- Musterverbünde aus IT-Grundschutz-Profilen: Die Profile nennen keine Lizenz und werden deshalb nicht mitgeliefert.

Offene Fragen: anonymisierte VNA-Dateien aus echten Installationen für Importtests; weitere Importquellen (HiScout, INDITOR, GSTOOL-Altdaten, Excel); endgültiger Projektname. Zielgröße je Instanz: 100 Mandanten, 50.000 Zielobjekte, 1 Mio. Umsetzungseinträge ([Messwerte](docs/performance.md)).

## Lizenz

[AGPL-3.0](LICENSE). Kataloginhalte des BSI (Kompendium, Grundschutz++) unterliegen den Nutzungsbedingungen des BSI.
