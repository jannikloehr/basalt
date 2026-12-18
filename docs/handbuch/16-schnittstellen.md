# 16 Schnittstellen

*Verwaltung → Schnittstellen* (ISB und Administration): andere Systeme an Grisma anbinden, etwa eine CMDB, ein Ticketsystem, ein SIEM oder eigene Skripte. Mit einem **API-Token** fragen sie Grisma ab oder schreiben hinein – über dieselbe REST-API unter `/api/v1` wie die Oberfläche oder die MCP-Schnittstelle für KI-Assistenten ([mcp.md](../mcp.md)). Mit einem **Webhook** meldet Grisma ihnen Änderungen.

## API-Tokens

Ein API-Token ist ein Geheimnis, mit dem sich ein anderes System bei Grisma anmeldet, ohne Person und ohne Keycloak. Beim Anlegen legst du fest:

- **Name:** wofür der Token gedacht ist, z. B. „CMDB-Abgleich“. Unter diesem Namen erscheinen seine Änderungen im Änderungsprotokoll („API-Token „CMDB-Abgleich““).
- **Rolle:** *Lesen* oder *Bearbeiten* (wie Bearbeiter: Strukturanalyse, Umsetzung, Nachweise, Risiken dokumentieren). Ein Lese-Token ändert nichts, auch dort nicht, wo Personen mit der Rolle Leser etwas erfassen dürfen (z. B. Sicherheitsvorfälle). Rollen mit Zugriff auf alles (ISB, Administration, Auditor) gibt es für Tokens nicht.
- **Gültigkeit:** bis zu einem Jahr (Auswahl 30 Tage bis ein Jahr). Danach muss ein neuer Token angelegt werden.

Der Token wird **nur einmal** angezeigt. Grisma speichert nur eine Prüfsumme (SHA-256); geht der Token verloren, legst du einen neuen an und widerrufst den alten. Das andere System schickt ihn bei jeder Anfrage im Header mit:

```sh
curl -H "Authorization: Bearer bas_…" https://grisma.example.org/api/v1/verbuende
```

### Was ein Token darf

- Er gehört zu **einem Mandanten**; der Header `X-Mandant` kann keinen anderen wählen.
- **Eingeschränkte Informationsverbünde sieht er nicht**, auch wenn die Person, die ihn angelegt hat, Zugriff hat. Er kann auch keinen eingeschränkten Verbund anlegen und keinen Verbund aus einer Vorlage (die sind zunächst eingeschränkt). Sollen Daten eines eingeschränkten Verbunds angebunden werden, hebe die Einschränkung bewusst auf oder nutze die Oberfläche.
- Persönliche Funktionen (Einstellungen, Kalender-Abo, Testmail), die Verwaltung von Tokens sowie Ersteinrichtung und Betrieb sind mit einem Token gesperrt.
- Je Token höchstens 300 Anfragen pro Minute; zusätzlich gilt das allgemeine Limit je IP-Adresse. Nach 30 fehlgeschlagenen Anmeldungen mit Token in einer Minute weist Grisma weitere Versuche von dieser Adresse kurz ab.

### Widerrufen

**Widerrufen** sperrt den Token sofort. Widerrufene und abgelaufene Tokens bleiben in der Liste stehen (mit Datum), damit das Änderungsprotokoll sie weiter zuordnen kann; ein Widerruf lässt sich nicht zurücknehmen. Anlegen und Widerrufen stehen im Änderungsprotokoll, die einzelnen Abrufe nicht – die Liste zeigt nur, wann der Token zuletzt genutzt wurde.

Verlässt die Person, die einen Token angelegt hat, die Organisation, bleibt der Token gültig: Er gehört zur Anbindung, nicht zur Person. Prüfe die Liste deshalb regelmäßig und widerrufe, was nicht mehr gebraucht wird.

## Webhooks

Ein Webhook meldet Änderungen an eine Adresse des anderen Systems, etwa damit die CMDB erfährt, dass ein Zielobjekt angelegt wurde, oder das Ticketsystem, dass sich ein Umsetzungsstand geändert hat. Beim Anlegen gibst du einen Namen, die Adresse (https) und auf Wunsch die **Objekttypen** an, die gemeldet werden sollen (ohne Auswahl: alle). Je Mandant sind höchstens zehn Webhooks möglich.

**Was gemeldet wird:** nur *welches* Objekt *welchen Typs* in *welchem Informationsverbund* angelegt, geändert oder gelöscht wurde – keine Inhalte und nicht, wer es geändert hat. Das Änderungsprotokoll mit Namen sehen nur ISB, Administration und Auditoren; ein Webhook darf das nicht umgehen. Einzelheiten holt das andere System mit einem API-Token und dessen Rechten. Gemeldet werden nur Inhalte von Informationsverbünden (Verbund, Zielobjekte, Beziehungen, Schutzbedarf, Umsetzung, Nachweise, Risiken, Audits, BCM, TISAX, SoA, Stände); Sicherheitsvorfälle, Gruppen, Kommentare und Einstellungen nie. **Eingeschränkte Informationsverbünde werden nicht gemeldet**, maßgeblich ist der Stand bei der Zustellung.

Eine Meldung sieht so aus (mehrere Änderungen in einer Anfrage, höchstens 100):

```json
{
  "webhook": "3f2c…",
  "zustellung": "b81e…",
  "typ": "ereignisse",
  "ereignisse": [
    {"id": "5f1c0a…", "zeit": "2026-12-15T13:05:12Z", "typ": "zielobjekt",
     "objektId": "9a0d…", "aktion": "create", "verbundId": "51c7…"}
  ]
}
```

**Chat-Kanäle (Teams, Slack, Mattermost, Rocket.Chat):** Mit dem **Format** *Microsoft Teams* bzw. *Slack, Mattermost, Rocket.Chat* schickt Grisma statt JSON eine kurze Nachricht in den Kanal, etwa „Grisma: 3 Änderungen in einem Informationsverbund – Zielobjekte: 2 neu; Risiko: 1 geändert“ mit einem Link auf den Verbund (`GRC_APP_URL` muss gesetzt sein). Auch hier stehen keine Namen, Inhalte oder Personen in der Nachricht – ein Kanal hat ein eigenes Publikum. In Teams legst du im Kanal unter *Workflows* den Ablauf „Send webhook alerts to a channel“ an und trägst dessen Adresse ein (die alten Office-365-Connectors gibt es seit Mai 2026 nicht mehr); Grisma schickt eine Adaptive Card. In Slack, Mattermost und Rocket.Chat nimmst du die Adresse eines Incoming Webhooks. Mit **Test** prüfst du die Verbindung.

**Signatur:** Jede Anfrage trägt den Header `X-Grisma-Signatur: t=<Unix-Zeit>,v1=<HMAC>`. Das andere System berechnet HMAC-SHA256 mit dem Geheimnis über `<Unix-Zeit>.<Anfragetext>`, vergleicht in konstanter Zeit und verwirft Anfragen mit alter Zeit (z. B. älter als fünf Minuten). Das Geheimnis wird nur beim Anlegen angezeigt; zum Wechseln legst du den Webhook neu an.

**Zustellung:** Grisma schickt Änderungen alle 30 Sekunden (bei Rückstand mehrere Anfragen nacheinander) und erwartet eine Antwort 2xx innerhalb von fünf Sekunden; Weiterleitungen werden nicht verfolgt. Schlägt die Zustellung fehl, versucht Grisma es mit wachsendem Abstand erneut (1, 2, 4 … Minuten, höchstens sechs Stunden) und schaltet den Webhook nach 15 Fehlversuchen in Folge ab (nach etwa zwei Tagen). Beim Wiedereinschalten werden die aufgelaufenen Änderungen nachgeliefert. Eine Änderung kann ausnahmsweise doppelt ankommen; das andere System erkennt das an der `id` (eine Kennung ohne Reihenfolge; die Reihenfolge ergibt sich aus der Zeit). Fehlermeldungen nennen nur die Art des Fehlers (z. B. „Zeitüberschreitung“, „TLS-Fehler“, „Antwort 503“); Einzelheiten stehen im Server-Log. Wird das Änderungsprotokoll archiviert (Löschkonzept), bleiben Änderungen, die ein aktiver Webhook noch nicht zugestellt hat, erhalten; für abgeschaltete Webhooks gilt das nicht. Wird ein Verbund in den Sekunden zwischen Lesen und Senden eingeschränkt, kann eine letzte Meldung noch hinausgehen. **Test** schickt sofort eine Meldung vom Typ `ping`.

**Ziele:** Adressen im eigenen Netz (private Adressen, localhost) und http sind nur erlaubt, wenn der Betrieb das freigibt (`GRC_WEBHOOK_INTERN`, siehe [Betriebshandbuch](../betrieb.md)); Link-lokale Adressen, bekannte Metadatendienste der Cloud-Anbieter und reservierte Adressen nie; IPv6-Formen mit eingebetteter IPv4-Adresse (NAT64, 6to4, Teredo) werden nach dieser beurteilt. Geprüft wird bei jeder Verbindung, nach der Namensauflösung. Schreibe keine Geheimnisse in die Adresse: Sie steht im Änderungsprotokoll.

## Sicherheitshinweise

- Behandle Tokens wie Passwörter: in einem Secret-Store ablegen, nie in Repositories, Tickets oder Chats.
- Lege je System einen eigenen Token an; dann lässt sich einer widerrufen, ohne die anderen zu stören, und das Änderungsprotokoll zeigt, welches System was geändert hat.
- Gib nur *Bearbeiten*, wenn das System wirklich schreiben muss.
- Fehlgeschlagene Anmeldungen mit Token protokolliert Grisma als Sicherheitsereignis (`authn_failed`), ohne den Token selbst.
