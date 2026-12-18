<p align="center">
  <img src="web/public/favicon.svg" width="88" alt="">
</p>

<h1 align="center">Grisma</h1>

<p align="center">
  <strong>Open-Source-ISMS für BSI IT-Grundschutz</strong><br>
  Von der Strukturanalyse bis zum Audit – mit ISO 27001, NIS2, DORA, TISAX und BCM im selben Werkzeug.
</p>

<p align="center">
  <a href="https://github.com/jannikloehr/grisma/actions/workflows/ci.yml"><img src="https://github.com/jannikloehr/grisma/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/jannikloehr/grisma/releases"><img src="https://img.shields.io/github/v/release/jannikloehr/grisma?label=Version" alt="Version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/Lizenz-AGPL--3.0-blue" alt="Lizenz AGPL-3.0"></a>
  <img src="https://img.shields.io/badge/Kubernetes-Helm-326ce5" alt="Kubernetes mit Helm">
</p>

<p align="center">
  <a href="#schnellstart">Schnellstart</a> ·
  <a href="docs/README.md">Dokumentation</a> ·
  <a href="INSTALL.md">Installation</a> ·
  <a href="CHANGELOG.md">Änderungen</a> ·
  <a href="docs/en/user-guide.md">English</a>
</p>

---

Grisma führt durch das Vorgehen nach **BSI-Standard 200-2**: Zielobjekte erfassen, Schutzbedarf vererben, Bausteine automatisch modellieren, den IT-Grundschutz-Check erheben und die Risikoanalyse nach **200-3** durchführen. Jede Änderung ist nachvollziehbar und hash-verkettet protokolliert. Grisma läuft mandantenfähig auf Kubernetes, die Anmeldung übernimmt Keycloak.

![Cockpit mit Umsetzungsgrad, Risiken und fälligen Maßnahmen](docs/bilder/cockpit.png)

## Was Grisma kann

**IT-Grundschutz von Anfang bis Ende**
- Strukturanalyse mit Abhängigkeitsgraph, bereinigtem Netzplan und Import aus CMDB, draw.io und Visio
- Schutzbedarf mit Maximumprinzip, Kumulations- und Verteilungseffekt
- Modellierung nach Kompendium 2023 und Grundschutz++, IT-Grundschutz-Check je Zielobjekt
- Risikoanalyse nach 200-3 mit elementaren und eigenen Gefährdungen (z. B. für KI), BCM nach 200-4
- Methodik-Check vor dem Audit, Audits mit Stichprobe und Feststellungen, Stände und Vergleich

**Weitere Regelwerke im selben Verbund**
- ISO/IEC 27001 mit Statement of Applicability, TISAX, NIS2 mit Betroffenheitsprüfung und Meldefristen, DORA
- Eigene Kataloge (z. B. C5, AIC4, A5) per Excel, CSV oder OSCAL

**Für Teams und Dienstleister**
- Mandanten mit Row-Level-Security in PostgreSQL, Rollen von ISB bis Auditor, Rechte je Verbund
- Benutzerverwaltung in der Oberfläche, Anmeldung über Entra ID, OIDC oder SAML, MFA-Pflicht
- Vorlagen und Berater-Bibliothek: Verbünde aus bewährten Mustern anlegen

**Austausch und Nachweise**
- Reports als PDF, Word, Excel und CSV, Kataloge auch als OSCAL, mit eigenem Branding
- Import aus verinice (VNA), verinice.veo und OSCAL, Export nach verinice
- REST-API mit Tokens, Webhooks (auch Teams und Slack) und eine MCP-Schnittstelle für KI-Assistenten
- Änderungsprotokoll append-only und per SHA-256 verkettet, optional mit RFC-3161-Zeitstempeln

<table>
  <tr>
    <td width="50%"><img src="docs/bilder/abhaengigkeiten.png" alt="Abhängigkeitsgraph der Zielobjekte"></td>
    <td width="50%"><img src="docs/bilder/check.png" alt="Modellierung und IT-Grundschutz-Check"></td>
  </tr>
  <tr>
    <td align="center"><sub>Abhängigkeiten als Grundlage der Schutzbedarfsvererbung</sub></td>
    <td align="center"><sub>Modellierung und IT-Grundschutz-Check je Zielobjekt</sub></td>
  </tr>
</table>

## Schnellstart

Voraussetzung: Docker mit Compose.

```sh
git clone https://github.com/jannikloehr/grisma.git && cd grisma
docker compose -f deploy/compose/docker-compose.yml up --build
```

| Dienst | Adresse | Zugang |
|---|---|---|
| Grisma | http://localhost:8081 | zuerst `olga` / `Olga-Dev-2026!` (Betreiberin) mit dem Einrichtungscode `dev-einrichtung`, danach z. B. `alice` / `Alice-Dev-2026!` (ISB) oder `bob` / `Bob-Dev-2026!` (Lesen) |
| Keycloak | http://localhost:8180 | `admin` / `admin` |
| API | http://localhost:8080 | Bearer-Token |

Beim ersten Anmelden richtet Keycloak einen zweiten Faktor ein (TOTP-App). Die Zugangsdaten gelten nur für die lokale Entwicklung.

## Installation auf Kubernetes

Das Helm-Chart läuft auf jedem konformen Cluster ab Kubernetes 1.29 und setzt keine anbieterspezifischen Dienste voraus.

```sh
helm install grisma oci://ghcr.io/jannikloehr/charts/grc-tool \
  --set host=grisma.example.com \
  --set oidc.issuer=https://sso.example.com/realms/grc \
  --set api.trustedProxies=10.0.0.0/8 \
  --set database.existingSecret=grc-db-app \
  --set database.migrateSecret=grc-db-owner \
  --set database.caSecret=grc-db-ca
```

Welcher Weg passt, was du bereitstellst und die ersten Schritte danach: **[INSTALL.md](INSTALL.md)**. Schritt für Schritt: [allgemein](docs/kubernetes.md) und [für Azure AKS](docs/aks.md). Datenbank, Keycloak, Backup und Updates: [Betriebshandbuch](docs/betrieb.md). Images und Chart sind mit cosign signiert und kommen mit SBOM ([SECURITY.md](SECURITY.md)).

## Kataloge

| Katalog | Herkunft | Lizenz |
|---|---|---|
| Grundschutz++ und die BSI-Zuordnungen Kompendium 2023 → GS++ und ISO 27001 → GS++ | mitgeliefert, aus der [Stand-der-Technik-Bibliothek](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek) des BSI | CC BY-SA 4.0 |
| NIS2 und DORA | mitgeliefert | EU-Rechtstexte |
| IT-Grundschutz-Kompendium 2023 | beim BSI herunterladen, dann importieren | Nutzungsbedingungen des BSI |
| Kreuzreferenztabellen für die Risikoanalyse | beim BSI herunterladen, dann importieren | Nutzungsbedingungen des BSI |
| Eigene Kataloge, z. B. C5, AIC4, A5, VDA ISA | *Import → Eigene Bausteine* | je nach Herausgeber |

```sh
GRC_MIGRATE_DATABASE_URL=… grc import-kompendium XML_Kompendium_2023.xml
GRC_MIGRATE_DATABASE_URL=… grc import-krt krt2023_Excel.xlsx
```

Einzelheiten: [Handbuch, Kataloge und Gefährdungen](docs/handbuch/11-kataloge-gefaehrdungen.md).

## Dokumentation

| Für | Inhalt |
|---|---|
| Anwenderinnen und Anwender | [Benutzerhandbuch](docs/README.md), auch direkt in Grisma unter *Hilfe*; [Rollen](docs/rollen.md); [English user guide](docs/en/user-guide.md) |
| Betrieb | [Kubernetes](docs/kubernetes.md), [AKS](docs/aks.md), [Betriebshandbuch](docs/betrieb.md), [Löschkonzept](docs/loeschkonzept.md), [Messwerte](docs/performance.md) |
| Sicherheit | [Sicherheitskonzept](docs/security/README.md), [Schwachstellen melden](SECURITY.md) |
| Integration | [API-Vertrag](api/openapi.yaml), [Schnittstellen](docs/handbuch/16-schnittstellen.md), [MCP](docs/mcp.md) |

## Architektur

```mermaid
flowchart LR
  B[Browser] -->|OIDC mit PKCE| KC[Keycloak]
  B --> W[Web<br>React, Mantine]
  W -->|/api| A[API<br>Go, chi]
  A -->|JWT prüfen| KC
  A -->|TLS, RLS je Mandant| PG[(PostgreSQL)]
  A --> G[Gotenberg<br>PDF]
  A -.->|optional| T[RFC-3161-Zeitstempel]
```

- `backend/`: Go, modularer Monolith (chi, pgx, sqlc, goose). Jede Abfrage läuft in einer Transaktion mit gesetztem Mandanten; PostgreSQL-Row-Level-Security trennt die Mandanten.
- `web/`: React und TypeScript (Vite, Mantine, TanStack Router und Query).
- `api/openapi.yaml`: der API-Vertrag.
- `deploy/`: Compose für die Entwicklung, Helm-Chart, Keycloak-Realm und Login-Theme.

Die API startet nur mit TLS zur Datenbank und mit einer Laufzeitrolle ohne Schema-Rechte. Migrationen laufen mit einer getrennten Eigentümerrolle.

<details>
<summary><strong>Entwicklung</strong></summary>

```sh
# Infrastruktur
docker compose -f deploy/compose/docker-compose.yml up postgres keycloak

# Backend (Go ≥ 1.27)
cd backend
export GRC_DATABASE_URL=postgres://grc_app:grc_app@localhost:5432/grc?sslmode=disable   # Laufzeitrolle
export GRC_MIGRATE_DATABASE_URL=postgres://grc:grc@localhost:5432/grc?sslmode=disable    # Schema-Eigentümer
export GRC_OIDC_ISSUER=http://localhost:8180/realms/grc
export GRC_DB_ALLOW_INSECURE=true GRC_OIDC_ALLOW_INSECURE_JWKS=true                      # nur lokal
go run ./cmd/grc serve

# Tests; Integrationstests legen Wegwerf-Datenbanken an
GRC_TEST_ADMIN_URL=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable go test ./...
sqlc generate            # nach Änderungen an internal/store/queries oder migrations

# Frontend (Node ≥ 24)
cd web && npm install && npm run dev   # http://localhost:5173
```

</details>

## Mitmachen

Fehlerberichte, Vorschläge und Pull Requests sind willkommen: [CONTRIBUTING.md](CONTRIBUTING.md). Es gilt der [Verhaltenskodex](CODE_OF_CONDUCT.md). Sicherheitslücken bitte vertraulich melden ([SECURITY.md](SECURITY.md)).

## Name

„Grisma“ ist ein Arbeitstitel. Technische Bezeichner (Go-Modul, Binary `grc`, Variablen `GRC_*`, Realm `grc`) bleiben bis zur endgültigen Namenswahl unverändert.

## Lizenz

Der Programmcode steht unter der [GNU Affero General Public License 3.0](LICENSE). Mitgelieferte Inhalte Dritter (Grundschutz++ und OWASP AISVS unter CC BY-SA 4.0, ein Grundschutz-Profil unter CC BY-SA 3.0 DE, Schriften, Bibliotheken) stehen unter ihren eigenen Lizenzen: [NOTICE.md](NOTICE.md). Inhalte des IT-Grundschutz-Kompendiums unterliegen den [Nutzungsbedingungen des BSI](https://www.bsi.bund.de/DE/Service/Nutzungsbedingungen/Nutzungsbedingungen_node.html). Grisma ist kein Produkt des BSI und wird vom BSI weder geprüft noch empfohlen.
