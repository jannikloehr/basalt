# grc-tool

Open-Source-ISMS für **BSI IT-Grundschutz** (Kompendium 2023 und Grundschutz++), erweiterbar um ISO 27001, NIS2 und BCM. Läuft auf Kubernetes, Benutzerverwaltung über Keycloak.

> Status: **M0 – Walking Skeleton.** Login, Mandantentrennung und Verwaltung von Informationsverbünden funktionieren. Den vollständigen Plan findest du in [docs/PLAN.md](docs/PLAN.md).

## Schnellstart (lokal)

Voraussetzung: Docker mit Compose.

```sh
docker compose -f deploy/compose/docker-compose.yml up --build
```

| Dienst | URL | Zugang |
|---|---|---|
| Anwendung | http://localhost:8081 | `alice`/`alice` (ISB, Mandant acme), `bob`/`bob` (Leser, acme), `carol`/`carol` (ISB, globex) |
| Keycloak | http://localhost:8180 | `admin`/`admin` |
| API | http://localhost:8080 | Bearer-Token |

## Entwicklung

```sh
# Infrastruktur
docker compose -f deploy/compose/docker-compose.yml up postgres keycloak

# Backend (Go ≥ 1.27)
cd backend
export GRC_DATABASE_URL=postgres://grc:grc@localhost:5432/grc?sslmode=disable
export GRC_OIDC_ISSUER=http://localhost:8180/realms/grc
go run ./cmd/grc serve
go test ./...
sqlc generate            # nach Änderungen an internal/store/queries oder migrations

# Frontend (Node ≥ 24)
cd web && npm install && npm run dev   # http://localhost:5173, /api wird zum Backend weitergeleitet
```

## Architektur in Kürze

- `backend/`: Go, modularer Monolith (chi, pgx, sqlc, goose). Jede Abfrage läuft in einer Transaktion mit `app.tenant_id`. PostgreSQL-**Row-Level-Security** trennt die Mandanten.
- `web/`: React + TypeScript (Vite, Mantine, TanStack Router/Query). Login per OIDC mit PKCE.
- `api/openapi.yaml`: der API-Vertrag.
- `deploy/`: Compose für die Entwicklung, Helm-Chart für Kubernetes, Keycloak-Dev-Realm.

### Mandanten und Rollen (Keycloak)

- Mandant = Mitgliedschaft in genau einer Gruppe `/tenants/<name>`. Das Token enthält dafür einen `groups`-Claim (Mapper mit vollem Pfad).
- Rollen sind Realm-Rollen: `grc-admin`, `isb`, `editor`, `auditor`, `reader`.
- Access-Tokens müssen die Audience `grc-api` tragen (Audience-Mapper am Client `grc-web`).

### Kubernetes

```sh
helm install grc deploy/helm/grc-tool \
  --set host=grc.example.com \
  --set oidc.issuer=https://sso.example.com/realms/grc \
  --set database.existingSecret=grc-db-app
```

Der Datenbanknutzer darf **kein Superuser** sein, weil Superuser Row-Level-Security umgehen. Das Secret `<cluster>-app` von CloudNativePG erfüllt diese Anforderung.

## Lizenz

[AGPL-3.0](LICENSE). Kataloginhalte des BSI (Kompendium, Grundschutz++) unterliegen den Nutzungsbedingungen des BSI.
