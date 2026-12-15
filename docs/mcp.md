# MCP-Schnittstelle (Model Context Protocol)

Basalt stellt unter `/api/v1/mcp` einen MCP-Server bereit (Streamable HTTP, zustandslos, JSON-Antworten). KI-Assistenten wie Claude können damit die ISMS-Daten **des angemeldeten Mandanten lesen** – etwa um den Stand des IT-Grundschutz-Checks zusammenzufassen, offene MUSS-Anforderungen zu finden oder Risiken zu erläutern.

## Sicherheit

- **Gleiche Anmeldung wie die API:** Jeder Aufruf braucht ein gültiges OIDC-Zugriffstoken (Keycloak) oder einen API-Token von Basalt (*Verwaltung → Schnittstellen*, siehe [Handbuch Kapitel 16](handbuch/16-schnittstellen.md)) im Header `Authorization: Bearer …`. Ohne Token antwortet der Server mit 401.
- **Rollen:** alle Lese-Rollen (`reader`, `auditor`, `editor`, `isb`, `grc-admin`).
- **Mandantentrennung:** Je Anfrage wird ein eigener MCP-Server erzeugt, der an den Aufrufer gebunden ist; jede Abfrage läuft in dessen Mandanten mit Row-Level-Security. Ein Werkzeug kann keine Daten eines anderen Mandanten sehen (getestet).
- **Nur lesend:** Alle Werkzeuge sind als `readOnlyHint` markiert und ändern nichts. Deshalb gilt die MFA-Pflicht für Änderungen hier nicht. Ein künftiges schreibendes Werkzeug muss MFA selbst prüfen.
- **Protokollierung:** Jeder Werkzeugaufruf erzeugt ein Sicherheits-Logereignis `mcp_tool` (Werkzeug, Benutzer, Mandant).
- **Grenzen:** Anfragen höchstens 1 MB, Ergebnisse gekappt (Check 500 Zeilen, Suche 100 Treffer), Request-Timeout und Rate-Limit der API gelten.
- **Abschalten:** `GRC_MCP=aus` (Helm: `api.mcp.enabled: false`).

## Werkzeuge

| Werkzeug | Eingabe | Ergebnis |
|---|---|---|
| `verbuende_auflisten` | – | Informationsverbünde (ID, Name, Vorgehensweise) |
| `verbund_uebersicht` | `verbund_id` | Zielobjekte je Typ, Beziehungen, Kataloge, Stand des Checks, aktive Module |
| `zielobjekte_auflisten` | `verbund_id`, optional `typ` | Zielobjekte mit effektivem Schutzbedarf je Grundwert |
| `grundschutz_check` | `verbund_id`, optional `status`, `zielobjekt_id`, `suche` | Umsetzungsstand je Anforderung und Zielobjekt |
| `risiken_auflisten` | `verbund_id` | Risiken nach BSI 200-3 mit Kategorie und Behandlung |
| `methodik_check` | `verbund_id` | Ampel und Fundstellen der Methodik-Prüfung |
| `anforderungen_suchen` | `suche`, optional `katalog` (Kürzel) | Treffer in den aktuellen Katalogen |
| `kataloge_auflisten` | – | Kataloge mit Kürzel, Version, Anzahl |

## Einrichten

Am einfachsten ist ein API-Token mit der Rolle *Lesen* (*Verwaltung → Schnittstellen*); er sieht keine eingeschränkten Informationsverbünde. Alternativ holt man ein Zugriffstoken über einen Keycloak-Client des Realms (eigener öffentlicher Client mit kurzer Token-Laufzeit, z. B. per Device-Flow); dann gelten die Rechte der Person. Beispiel für Claude Code:

```sh
claude mcp add --transport http basalt https://basalt.example.org/api/v1/mcp \
  --header "Authorization: Bearer $BASALT_TOKEN"
```

Andere MCP-Clients werden analog mit der URL und dem Header konfiguriert. Tokens nie in Repositories oder geteilte Konfigurationen schreiben.
