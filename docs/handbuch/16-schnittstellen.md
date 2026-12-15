# 16 Schnittstellen

*Verwaltung → Schnittstellen* (ISB und Administration): andere Systeme an Basalt anbinden, etwa eine CMDB, ein Ticketsystem, ein SIEM oder eigene Skripte. Sie nutzen dieselbe REST-API unter `/api/v1` wie die Oberfläche, und die MCP-Schnittstelle für KI-Assistenten ([mcp.md](../mcp.md)).

## API-Tokens

Ein API-Token ist ein Geheimnis, mit dem sich ein anderes System bei Basalt anmeldet, ohne Person und ohne Keycloak. Beim Anlegen legst du fest:

- **Name:** wofür der Token gedacht ist, z. B. „CMDB-Abgleich“. Unter diesem Namen erscheinen seine Änderungen im Änderungsprotokoll („API-Token „CMDB-Abgleich““).
- **Rolle:** *Lesen* (wie die Rolle Leser) oder *Bearbeiten* (wie Bearbeiter: Strukturanalyse, Umsetzung, Nachweise, Risiken dokumentieren). Rollen mit Zugriff auf alles (ISB, Administration, Auditor) gibt es für Tokens nicht.
- **Gültigkeit:** 30 Tage bis ein Jahr. Danach muss ein neuer Token angelegt werden.

Der Token wird **nur einmal** angezeigt. Basalt speichert nur eine Prüfsumme (SHA-256); geht der Token verloren, legst du einen neuen an und widerrufst den alten. Das andere System schickt ihn bei jeder Anfrage im Header mit:

```sh
curl -H "Authorization: Bearer bas_…" https://basalt.example.org/api/v1/verbuende
```

### Was ein Token darf

- Er gehört zu **einem Mandanten**; der Header `X-Mandant` kann keinen anderen wählen.
- **Eingeschränkte Informationsverbünde sieht er nicht**, auch wenn die Person, die ihn angelegt hat, Zugriff hat. Sollen Daten eines eingeschränkten Verbunds angebunden werden, hebe die Einschränkung bewusst auf oder nutze die Oberfläche.
- Persönliche Funktionen (Einstellungen, Kalender-Abo, Testmail), die Verwaltung von Tokens sowie Ersteinrichtung und Betrieb sind mit einem Token gesperrt.
- Je Token höchstens 300 Anfragen pro Minute; zusätzlich gilt das allgemeine Limit je IP-Adresse.

### Widerrufen

**Widerrufen** sperrt den Token sofort. Widerrufene und abgelaufene Tokens bleiben in der Liste stehen (mit Datum), damit das Änderungsprotokoll sie weiter zuordnen kann; ein Widerruf lässt sich nicht zurücknehmen. Anlegen und Widerrufen stehen im Änderungsprotokoll, die einzelnen Abrufe nicht – die Liste zeigt nur, wann der Token zuletzt genutzt wurde.

Verlässt die Person, die einen Token angelegt hat, die Organisation, bleibt der Token gültig: Er gehört zur Anbindung, nicht zur Person. Prüfe die Liste deshalb regelmäßig und widerrufe, was nicht mehr gebraucht wird.

## Sicherheitshinweise

- Behandle Tokens wie Passwörter: in einem Secret-Store ablegen, nie in Repositories, Tickets oder Chats.
- Lege je System einen eigenen Token an; dann lässt sich einer widerrufen, ohne die anderen zu stören, und das Änderungsprotokoll zeigt, welches System was geändert hat.
- Gib nur *Bearbeiten*, wenn das System wirklich schreiben muss.
- Fehlgeschlagene Anmeldungen mit Token protokolliert Basalt als Sicherheitsereignis (`authn_failed`), ohne den Token selbst.
