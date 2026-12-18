# Performance

Diese Seite beschreibt, welche Optimierungen in Grisma eingebaut sind, wie man sie misst und welche Stellschrauben der Betrieb hat. Gemessen wurde im Dev-Stack am 13.12.2026 mit einem Verbund nach Kompendium: 9 Zielobjekte, 713 Anforderungen, Risikoanalyse für 9 Objekte.

## Frontend

| Maßnahme | Wirkung |
|---|---|
| Code-Splitting je Seite (`lazyRouteComponent`, `React.lazy` in der Shell) | Der Start lädt nur Shell und Bibliotheken; jede Seite kommt beim ersten Aufruf |
| Vendor-Chunks (`vite.config.ts`, `manualChunks`): React, Mantine, TanStack, i18n, OIDC, Icons | Ändern sich selten und bleiben über Releases im Browser-Cache |
| Graph-Bibliothek (React Flow, dagre) nur auf Abhängigkeits- und Netzplanseite | 310 KB weniger beim Start |
| Englisches Wörterbuch nur bei Englisch (`src/i18n.ts`) | Deutsche Nutzer laden es nie |
| Benutzerhandbuch als eigener Chunk | wird erst mit der Hilfe geladen |
| Vorkomprimierte Assets (`scripts/vorkomprimieren.mjs`, `.gz` neben jeder Datei) | nginx liefert ohne Rechenaufwand je Anfrage komprimiert aus |
| Lange Listen in Seiten (`components/Blaettern.tsx`) | weniger DOM-Knoten: Grundschutz-Check 28.000 px → 4.000 px |
| TanStack Query: 30 s `staleTime`, kein Wiederholen bei 4xx | weniger doppelte Anfragen |

**Startgröße**, übertragen mit gzip: vorher ein Bündel mit 1,65 MB unkomprimiert, jetzt 304 KB in 11 Dateien.

## Auslieferung (nginx im Web-Image)

`web/nginx.conf.template`:
- `gzip_static on` für die vorkomprimierten Assets, `gzip on` für den Rest (CSS, JS, JSON, SVG ab 1 KB)
- `Cache-Control: public, max-age=31536000, immutable` für `/assets/` (Dateinamen enthalten einen Hash), `no-cache` für `index.html`
- `open_file_cache` für häufig gelesene Dateien

## API

| Maßnahme | Wirkung |
|---|---|
| Kompression für JSON, Problem-JSON, CSV, iCal, Text und XML (`middleware.Compress`, Stufe 5) | Modellierung 767 → 136 KB, Risikoanalyse 392 → 67 KB, Gefährdungen 103 → 33 KB |
| Binär-Downloads (PDF, XLSX, DOCX) nicht erneut komprimiert | keine CPU für schon komprimierte Formate |
| Portfolio: Mandanten parallel (höchstens 4 gleichzeitig), je Person und API-Instanz 20 Abfragen pro Minute (Zähler im Speicher; bei 2 Instanzen also bis zu 40) | begrenzt die Last bei vielen Kunden |
| Verbindungspool mit `GRC_DB_MAX_CONNS` | an CPU und Datenbank anpassbar |

**Antwortzeiten** im Dev-Stack, jeweils inklusive Datenbank:

| Abfrage | Zeit |
|---|---|
| Cockpit | ~130 ms |
| Portfolio über 2 Mandanten | ~290 ms |
| Modellierung | ~70 ms |
| Risikoanalyse | ~70 ms |
| Methodik-Check | ~80 ms |

**Lasttest mit 10.000 Zielobjekten** (GSPP, ein Verbund, Dev-Rechner, 14.12.2026; `GRC_LASTTEST=10000 go test ./internal/httpapi -run TestLast -v`):

| Abfrage | Zeit | Antwort (unkomprimiert) |
|---|---|---|
| Strukturanalyse | ~40 ms | 3,5 MB |
| Schutzbedarf | ~60 ms | 6 MB |
| Modellierung, ganzer Verbund | ~290 ms (vorher 1,3 s) | 54 MB |
| Modellierung, ein Zielobjekt (Oberfläche) | ~150 ms | 2,5 MB |
| Methodik-Check | ~770 ms (vorher 2,8 s) | 0,2 MB |
| Risikoanalyse, ganzer Verbund | ~720 ms (vorher 1,75 s) | 118 MB |
| Risikoanalyse, ein Zielobjekt (Oberfläche) | ~420 ms | 2,4 MB |
| Leser: Strukturanalyse | ~50 ms (vorher 1,2 s) | 3,5 MB |
| Leser: Modellierung, ein Zielobjekt | ~130 ms (vorher 1,3 s) | 2,5 MB |
| Leser: Risikoanalyse, ein Zielobjekt | ~410 ms (vorher 1,5 s) | 2,4 MB |
| Cockpit | ~730 ms (vorher 3,0 s) | – |
| Report Check XLSX / DOCX | ~4,4 s / ~1,9 s | 13 / 15 MB |

Die Zeilen „Leser“ gelten für alle, die nicht sämtliche Verbünde sehen (Bearbeiter, Leser, API-Tokens): Bis Migration 00048 prüfte die Zeilensicherheit die Sichtbarkeit mit einem Funktionsaufruf je Zeile, den PostgreSQL nicht auflösen kann (rund 0,1 ms je Zeile). Ein Test (`TestRLSOhneFunktionJeZeile`) verhindert, dass neue Tabellen das alte Muster übernehmen.

Die Verbesserung kam aus einer quadratischen Suche beim Aufbau der Modellierung (`check.go`). Die Oberfläche lädt in Modellierung und Risikoanalyse nur das ausgewählte Zielobjekt mit seinen Einträgen bzw. Gefährdungen, für alle anderen nur Kennzahlen (`?ziel=`); die Zielobjektliste ist durchsuchbar und seitenweise. Berechnet wird weiterhin der ganze Verbund, damit Zahlen in Oberfläche und Reports übereinstimmen; die Antwortzeit hängt deshalb weiter von der Größe ab. Ohne Parameter liefern beide Abrufe wie bisher den ganzen Verbund (Reports, MCP, eigene Skripte). Für sehr große Verbünde bleibt die Gruppierung gleichartiger Objekte (BSI 200-2, Kap. 8.1.4) der methodisch bessere Weg.

**Lasttest mit k6** (`deploy/k6/last.js`, nächtlich in der CI, `.github/workflows/last.yml`): 20 virtuelle Personen arbeiten zwei Minuten in einem Verbund mit 2.000 Zielobjekten – Zielobjektliste, Modellierung und Risikoanalyse eines zufälligen Zielobjekts, Cockpit, Umsetzung dokumentieren – mit zwei Sekunden Denkzeit. Der Lauf schlägt fehl, wenn mehr als 1 % der Anfragen scheitern oder das 95. Perzentil überschritten wird (Liste und Schreiben 0,5 s, Modellierung 1,5 s, Risikoanalyse und Cockpit 2 s). Angemeldet wird mit API-Tokens aus `deploy/k6/seed.sql`, ohne Identity Provider; die Tokens sind öffentlich, das Skript gehört nie auf eine echte Instanz. Lokal: leere Datenbank anlegen, `grc migrate`, `psql -v tokens=40 -f deploy/k6/seed.sql`, dann `grc serve` (die Betriebsart wird beim Start zwischengespeichert) und `k6 run deploy/k6/last.js` mit `BASE`, `VUS`, `DAUER`, `OBJEKTE`. Auf einem Rechner mit wenig Speicher für Docker verfälschen Speicherengpässe die Zeiten.

## Stellschrauben für den Betrieb

| Variable | Standard | Hinweis |
|---|---|---|
| `GRC_DB_MAX_CONNS` | 20 | etwa 2–4 × CPU-Kerne der API; nie mehr als `max_connections` der Datenbank geteilt durch die Zahl der API-Instanzen |
| `GRC_METRICS_ADDR` | leer (aus) | eigener Port für `/metrics`, z. B. `:9090` |
| `GRC_RATE_LIMIT_PER_MINUTE` | 600 | Anfragen je Client-IP; hinter einem Proxy muss die echte Client-IP ankommen (siehe Betriebshandbuch) |
| Helm `api.replicas` | 2 | die API ist zustandslos und skaliert horizontal |

PostgreSQL: Für Mandanten mit vielen Verbünden helfen `shared_buffers` (25 % RAM) und `work_mem` 16–32 MB. Die Abfragen nutzen die Indizes auf `(tenant_id, verbund_id)`.

## Messen

- **Frontend:** `cd web && npm run build` zeigt die Chunk-Größen. Die Startgröße steht im Browser unter Netzwerk, gefiltert auf JS, Spalte „Übertragen“.
- **API, Log:** Jede Anfrage steht im JSON-Log (Ereignis `http`) mit `duration_ms`, Pfad und Status. So lassen sich einzelne langsame Anfragen mit Loki, Elastic oder `jq` finden.
- **API, Prometheus:** Mit `GRC_METRICS_ADDR` (z. B. `:9090`; Helm `api.metrics.enabled`) liefert die API unter `/metrics` auf diesem eigenen Port:

  | Metrik | Typ | Inhalt |
  |---|---|---|
  | `grc_http_requests_total` | Counter | Anfragen je `method`, `route` (Routen-Muster wie `/api/v1/verbuende/{id}`, nie die konkrete ID; nicht zugeordnete Pfade als `unmatched`) und `status` |
  | `grc_http_request_duration_seconds` | Histogramm | Laufzeit mit denselben Labels, Grenzen 5 ms bis 30 s |
  | `grc_db_pool_acquired_connections`, `_idle_connections`, `_total_connections`, `_max_connections` | Gauge | Zustand des Verbindungspools |
  | `grc_db_pool_acquire_total`, `_empty_acquire_total`, `_acquire_duration_seconds_total` | Counter | Verbindungsanforderungen, davon mit Warten, und die Wartezeit insgesamt |

  Beispiele:
  - 95-%-Laufzeit je Route: `histogram_quantile(0.95, sum by (route, le) (rate(grc_http_request_duration_seconds_bucket[5m])))`
  - Fehlerquote: `sum(rate(grc_http_requests_total{status=~"5.."}[5m])) / sum(rate(grc_http_requests_total[5m]))`
  - Pool zu klein für `GRC_DB_MAX_CONNS`: `rate(grc_db_pool_empty_acquire_total[5m]) > 0` über längere Zeit, oder `grc_db_pool_acquired_connections` dauerhaft nahe `grc_db_pool_max_connections`

  Die Werte gelten je API-Instanz; Prometheus summiert über die Pods. Die Metriken sind ohne eigene Bibliothek im Textformat 0.0.4 geschrieben und kommen ohne zusätzliche Abhängigkeiten im Image aus.
- **Regression:** Wer eine neue Seite hinzufügt, bindet sie im Router per `lazyRouteComponent` ein und importiert große Bibliotheken nur dort, wo sie gebraucht werden. Auf keinen Fall gehört so ein Import in `main.tsx`: Schon ein CSS-Import zieht die ganze Bibliothek in den Start.
