# Sicherheit und Härtung

Das Projekt folgt dem Prinzip „Security by Design“. Maßgeblich sind öffentliche Standards: **OWASP ASVS** (Level 2), **BSI IT-Grundschutz** (u. a. APP.3.1 Webanwendungen, APP.4.3 Datenbanken, APP.4.4 Kubernetes, SYS.1.6 Container, CON.8 Software-Entwicklung), **BSI TR-02102** (Kryptographie), **CIS Benchmarks** und **SLSA** für die Lieferkette. Ergänzend hat der Maintainer die Anforderungen gegen einen internen, nicht öffentlichen Anforderungskatalog abgeglichen. Dieser Abgleich ist nicht Teil des Repositorys.

Die Verantwortung teilt sich zwischen Projekt (Code, Images, Helm-Chart, Keycloak-Vorlage, CI) und Betreiber (Infrastruktur, Identity Provider, Betrieb); siehe [../betrieb.md](../betrieb.md).

## Umsetzungsstand der P1-Punkte

| Thema | Umsetzung | Status |
|---|---|---|
| **DB-Rollentrennung** | Migrationsrolle besitzt das Schema; die Laufzeitrolle (`grc_runtime`) hat nur DML und auf das Audit-Log nur INSERT/SELECT. Die API startet nicht mit Superuser-, BYPASSRLS-, CREATEROLE- oder Eigentümerrolle. Getestet: Die Laufzeitrolle kann RLS, Policies und Trigger nicht ändern. Tabellen, die die Nachvollziehbarkeit sichern (Kettenkopf, Checkpoints, Zeitstempel, Weitergaben, Stände), darf sie nur lesen bzw. ergänzen; Default-Privilegien werden dafür ausdrücklich zurückgenommen (Migration 00044, `TestRechteNurLesen`). | ✅ |
| **DB-TLS** | Die API und `grc migrate` lehnen Verbindungen ohne TLS (bzw. mit Klartext-Fallback) ab. Ausnahmen gibt es nur für localhost/Unix-Socket oder per `GRC_DB_ALLOW_INSECURE` (wird im Log gewarnt). Das Helm-Chart mountet die CA. | ✅ |
| **Audit-Trail / Löschung** | Die Hash-Kette deckt nur die pseudonyme `actor_sub` ab. Namen sind anonymisierbar, ohne die Kette zu brechen (getestet). | ✅ Löschkonzept: [../loeschkonzept.md](../loeschkonzept.md) |
| **HTTP-Härtung** | Read-, Write-, Idle- und Header-Timeouts sowie MaxHeaderBytes; Handler-Timeout; Überlastschutz (503); Rate-Limit pro IP (429); `X-Forwarded-For` nur von konfigurierten Proxys; `statement_timeout` und Pool-Limit in PostgreSQL | ✅ |
| **Security-Header** | API: `no-store`, `nosniff`, CSP `default-src 'none'`, HSTS, CORP. Web: strikte CSP mit Keycloak-Origin, HSTS, `X-Frame-Options`, Permissions-Policy; `server_tokens off`; nur GET/HEAD für statische Inhalte | ✅ (CSP im Browser ohne Verletzungen geprüft) |
| **Fehlermeldungen** | Keine Parser- oder Interna in Antworten; interne Fehler werden nur mit Request-ID geloggt | ✅ |
| **JWT-Prüfung** | Erlaubte Algorithmen RS256/PS256/ES256; nur Access-Tokens (`typ=Bearer`); `azp`-Allowlist; maximales Token-Alter; JWKS wird regelmäßig neu aufgebaut; JWKS-URL nur per HTTPS | ✅ |
| **Sitzung** | Automatische Abmeldung nach Inaktivität (Standard 30 min, konfigurierbar); Tokens nur in `sessionStorage` | ✅ |
| **Keycloak-Realm** | Passwortrichtlinie (≥ 12 Zeichen, Komplexität, Historie 12, Argon2), Brute-Force-Schutz, Session 30 min idle / 10 h max, Access-Token 5 min, Refresh-Token-Rotation, PS256 mit RSA-3072, TOTP mit HmacSHA256, Events und Admin-Events, exakte Redirect-URIs, Implicit-, Password- und Device-Flow aus, `fullScopeAllowed=false`. Testbenutzer liegen getrennt in `deploy/compose/keycloak/`. | ✅ MFA-Pflicht für ISB/Admin: Betreiber, siehe betrieb.md |
| **Security-Logging** | JSON-Logs mit `service`, `version` und `instance`; Ereignisse `authn_failed`, `authz_denied`, `rate_limited`, `relaxed_config`; fachliche Änderungen im Audit-Trail | ✅ |
| **Helm** | Default-Deny-NetworkPolicies plus Kommunikationsmatrix; Gotenberg ohne Egress (SSRF-Schutz) und mit Chromium-Allow-List; eigene ServiceAccounts ohne Token; securityContext mit nonroot, read-only Root-FS, ohne Capabilities, seccomp; PDB `maxUnavailable`; Liveness- und Readiness-Probes; Image-Digests; Migration als Init-Container. Mit kubeconform gegen die Schemata validiert. | ✅ (Deployment in einem echten Cluster steht noch aus) |
| **Images** | distroless (API); nginx-unprivileged mit `apk upgrade` (Web). Trivy: 0 behebbare HIGH/CRITICAL (vorher 71 im Web-Image) | ✅ |
| **CI / Supply Chain** | Actions auf Commit-SHA gepinnt; govulncheck, `npm audit`, gitleaks (gesamte Historie), CodeQL, Dependency-Review, Trivy-Image-Scan, kubeconform; nächtlicher Re-Scan; Release mit SBOM (SPDX), Build-Provenance und cosign-Signatur (keyless) für Images und Chart; Renovate | ✅ (nur lokal ausgeführt, Pipeline-Lauf steht aus) |
| **Governance** | [SECURITY.md](../../SECURITY.md) mit Meldeweg | ✅ Branch-Schutz und CODEOWNERS folgen, sobald ein Remote existiert |

## Offene Punkte (P2)

- ~~Pflicht-MFA für `grc-admin` und `isb`~~ umgesetzt: ausgelieferter Keycloak-Flow `browser-mfa` (TOTP bedingt über Rolle `mfa-pflicht`, Teilrolle von `grc-admin`/`isb`), `amr`-Claim im Token; das Backend lehnt mit `GRC_MFA_PFLICHT=true` (Helm-Standard) Änderungen dieser Rollen ohne zweiten Faktor ab
- ~~Externe Verankerung des Hash-Ketten-Kopfes~~ umgesetzt über SIEM: Kettenkopf je Mandant wird per Trigger fortgeschrieben (`audit_kopf`) und stündlich als Sicherheitsereignis `audit_anker` geloggt (`GRC_AUDIT_ANCHOR_INTERVAL`); Abgleich über `GET /api/v1/audit/anker`. Zusätzlich ~~RFC-3161-Zeitstempel~~ umgesetzt: optionaler Zeitstempeldienst (`GRC_TSA_URL`) signiert neue Kettenköpfe, Prüfung gegen die heutige Kette und Download für `openssl ts -verify` (docs/betrieb.md)
- ~~Archivierung des Audit-Logs (Checkpoint-Verfahren)~~ umgesetzt (`grc audit-archiv`, siehe Löschkonzept); offen: Mandanten-Offboarding
- ~~Policy-Test gegen Pod Security Standard `restricted` in der CI~~ umgesetzt (`deploy/helm/check-pss.py`, zusätzlich read-only Root-FS und automountServiceAccountToken)
- ~~Base-Images per Digest pinnen~~ umgesetzt (Renovate aktualisiert die Digests)
- ~~Link zu Datenschutzerklärung und Impressum in der App~~ umgesetzt (`GRC_PRIVACY_URL`, `GRC_IMPRINT_URL`, nur http/https); offen: Login-Seite (Keycloak-Theme)
- Forgejo: GitHub-spezifische Schritte (CodeQL, Dependency-Review, Attestations) haben dort keine 1:1-Entsprechung; Alternativen sind Semgrep/osv-scanner und cosign-Attestations

## Prüfstand 11.12.2026

| Prüfung | Ergebnis |
|---|---|
| `govulncheck` (Go-Abhängigkeiten und Aufrufpfade) | keine bekannten Schwachstellen |
| `npm audit` (Web) | 0 Schwachstellen |
| `gosec` (statische Analyse) | keine ausnutzbaren Befunde. Ganzzahl-Konvertierungen sind vorher begrenzt (Limits, Stufen, Seitengrößen), alle Multipart-Uploads haben ein `MaxBytesReader`-Limit, Dateipfade im CLI stammen bewusst vom Betreiber (Eigentümerrolle), HTML im PDF-Renderer nur aus geescapten SVG-Texten und festen Farbtabellen |
| Helm Pod Security Standard `restricted` | 0 Abweichungen |
| Geheimnisse im Repository | keine Funde |
| Laufzeit: Authentifizierung | API, MCP und Importe ohne Token bzw. mit unsigniertem `alg=none`-Token → 401 |
| Laufzeit: CORS | keine CORS-Header für fremde Origins |
| Laufzeit: Security-Header | Web: CSP, HSTS, `nosniff`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy`, COOP, CORP; API: eigene strikte CSP (`default-src 'none'`), HSTS, `nosniff`, `no-store` – jeweils genau einmal |

Behoben in diesem Durchgang:

- nginx: Startseite ohne `Permissions-Policy`/COOP, weil `add_header` in einer `location` die geerbten Header ersetzt. API-Antworten hatten doppelte Header (zwei CSPs). Beides korrigiert.
- PDF-Renderer: Primärfarbe wird vor der Ausgabe in CSS erneut als Hex geprüft (zweite Linie neben der API-Validierung).
- veo-Import: Obergrenze für das entpackte JSON von 256 auf 128 MB gesenkt (ZIP-Bomben, Speicherverbrauch).
- Web: persönliche Darstellungseinstellungen aus `localStorage` nur aus erlaubten Werten übernommen.

Neu hinzugekommene Angriffsfläche und ihre Absicherung:

- **MCP** (`/api/v1/mcp`): gleiche OIDC-Prüfung und Lese-Rollen wie die API, je Anfrage ein an den Aufrufer gebundener Server mit RLS, nur lesende Werkzeuge, Ergebnisse gekappt, Logereignis je Aufruf, abschaltbar.
- **Mandanten-Offboarding:** nur per CLI mit Eigentümerrolle, Hash-Kette vor dem Löschen geprüft, Export mit Rechten 0600 in einem neuen Verzeichnis (0700), Probelauf als Standard.
- **Verbund löschen:** nur ISB/Administration, in einer Transaktion, jede Zeile im Änderungsprotokoll.

### Fuzzing der Parser (11.12.2026)

Für alle Eingänge, die Dateien von Nutzerinnen und Nutzern verarbeiten, gibt es Go-Fuzz-Tests (`go test -fuzz=… ./internal/…`). Ihre Startwerte laufen bei jedem `go test` mit.

| Ziel | Durchläufe (je 25 s) | Ergebnis |
|---|---|---|
| OSCAL-Katalog | 1,6 Mio. | ohne Befund |
| CSV-Katalog | 1,5 Mio. | ohne Befund |
| XLSX-Katalog | – | ohne Befund; jede gefundene Eingabe in < 20 ms verarbeitet, die Stillstände im Fuzzer waren Verkleinerungsläufe großer Eingaben |
| verinice VNA (ZIP/XML) | 7,5 Mio. | ohne Befund |
| verinice.veo (JSON/ZIP) | 6,7 Mio. | ohne Befund |
| OSCAL SSP | 6,8 Mio. | ohne Befund |
| Dateiname der Nachweise | 1,4 Mio. | Invarianten halten: kein Pfad, keine Steuerzeichen, höchstens 200 Zeichen |
| Typprüfung der Nachweise | 0,4 Mio. | kein HTML/SVG/Skript zugelassen |

## Schwachstellenscan 13.12.2026

Geprüft wurden HIGH und CRITICAL, mit Trivy und den exportierten Images (kein Docker-Socket), `govulncheck` und `npm audit`.

| Komponente | Ergebnis | Bewertung |
|---|---|---|
| Go-Abhängigkeiten (`govulncheck`) | 0 | – |
| npm-Pakete (`npm audit`) | 0 | – |
| Image `grc-tool-api` (distroless, Go-Binary) | 0 | – |
| Image `grc-tool-web` (nginx-unprivileged, Alpine) | 0 | – |
| Keycloak 26.4 | 73 behebbar | Dev-Stack auf **26.8** angehoben, dort 4 (HIGH). Produktion: aktuelle 26.x-Version betreiben. |
| PostgreSQL 17-alpine | 26 in `gosu` (Go-Stdlib) | `gosu` läuft nur beim Containerstart zum Rechtewechsel und nimmt keine Eingaben von außen an. Restrisiko getragen; nach Upstream-Update erneut prüfen. |
| Gotenberg 8 | über 1.000, fast alle im Chromium-Paket | Gotenberg rendert nur von der API erzeugtes HTML aus `/tmp` (`--chromium-allow-list=^file:///tmp/.*`, Webhooks und LibreOffice-Routen aus). Per NetworkPolicy ist er nur für die API erreichbar. Restrisiko getragen; Image in Produktion per Digest festlegen und monatlich aktualisieren. |

Die CI prüft die eigenen Images bei jedem Lauf und schlägt bei behebbaren HIGH/CRITICAL fehl (`.github/workflows/ci.yml`).
