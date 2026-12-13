# Performance

Diese Seite beschreibt, welche Optimierungen in Basalt eingebaut sind, wie man sie misst und welche Stellschrauben der Betrieb hat. Gemessen wurde im Dev-Stack am 13.12.2026 mit einem Verbund nach Kompendium: 9 Zielobjekte, 713 Anforderungen, Risikoanalyse für 9 Objekte.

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

## Stellschrauben für den Betrieb

| Variable | Standard | Hinweis |
|---|---|---|
| `GRC_DB_MAX_CONNS` | 20 | etwa 2–4 × CPU-Kerne der API; nie mehr als `max_connections` der Datenbank geteilt durch die Zahl der API-Instanzen |
| `GRC_RATE_LIMIT_PER_MINUTE` | 600 | Anfragen je Client-IP; hinter einem Proxy muss die echte Client-IP ankommen (siehe Betriebshandbuch) |
| Helm `api.replicas` | 2 | die API ist zustandslos und skaliert horizontal |

PostgreSQL: Für Mandanten mit vielen Verbünden helfen `shared_buffers` (25 % RAM) und `work_mem` 16–32 MB. Die Abfragen nutzen die Indizes auf `(tenant_id, verbund_id)`.

## Messen

- **Frontend:** `cd web && npm run build` zeigt die Chunk-Größen. Die Startgröße steht im Browser unter Netzwerk, gefiltert auf JS, Spalte „Übertragen“.
- **API:** Jede Anfrage steht im JSON-Log (Ereignis `http`) mit `duration_ms`, Pfad und Status. So lassen sich langsame Routen mit Loki, Elastic oder `jq` auswerten. Einen Prometheus-Endpunkt gibt es noch nicht (siehe PLAN).
- **Regression:** Wer eine neue Seite hinzufügt, bindet sie im Router per `lazyRouteComponent` ein und importiert große Bibliotheken nur dort, wo sie gebraucht werden. Auf keinen Fall gehört so ein Import in `main.tsx`: Schon ein CSS-Import zieht die ganze Bibliothek in den Start.
