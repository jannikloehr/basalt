# Rollen

Basalt kennt sechs Rollen. Du vergibst sie in Keycloak als Realm-Rollen. Eine Person kann mehrere Rollen haben; dann gelten alle Rechte zusammen. Der Server prüft jede Anfrage, die Oberfläche blendet nur aus, was nicht erlaubt ist.

| Recht | ISB | Bearbeitung | Berater | Auditor | Lesen | Administration |
|---|:-:|:-:|:-:|:-:|:-:|:-:|
| alles lesen | ✓ | ✓ | ✓ | ✓ | ✓ | ✓ |
| dokumentieren: Struktur, Schutzbedarf, Umsetzung, Nachweise, Risiken | ✓ | ✓ | ✓ | – | – | ✓ |
| Kataloge und Daten importieren, Brandings pflegen | ✓ | – | ✓ | – | – | ✓ |
| Audits planen, Prüfpunkte wählen | ✓ | – | ✓ | ✓ | – | ✓ |
| Audit-Ergebnis und Feststellung erfassen | ✓ | – | – | ✓ | – | ✓ |
| Korrekturmaßnahmen zu Feststellungen pflegen | ✓ | ✓ | ✓ | ✓ | – | ✓ |
| Risikoübernahmen freigeben (Vier-Augen-Prinzip) | ✓ | – | – | – | – | ✓ |
| Verbünde, Kataloge, Risiken und Audits löschen; Risikomatrix, NIS2 | ✓ | – | – | – | – | ✓ |
| Änderungsprotokoll des Mandanten lesen | ✓ | – | – | ✓ | – | ✓ |
| Anmeldung nur mit zweitem Faktor (wenn MFA aktiv) | ✓ | – | ✓ | – | – | ✓ |

Keycloak-Namen: `isb`, `editor`, `berater`, `auditor`, `reader`, `grc-admin`.

## Warum so

- **Bearbeitung** (`editor`): Fachverantwortliche dokumentieren ihre Umsetzung und Nachweise. Ihnen werden Anforderungen zugewiesen („Meine Aufgaben“).
- **Berater** (`berater`): Eine externe Beratung baut das ISMS mit auf: Sie importiert Kataloge und Altdaten, pflegt Brandings je Kunde und bereitet Audits vor. Ein Risiko darf sie nicht im Namen der Organisation akzeptieren, und sie darf nichts löschen.
- **Auditor** (`auditor`): Die Auditseite muss unabhängig sein. Sie liest alles einschließlich Änderungsprotokoll, plant Audits und erfasst Ergebnisse und Feststellungen. Umsetzung und Nachweise ändert sie nicht. Umgekehrt dürfen Bearbeitung und Berater kein Audit-Ergebnis setzen, also ihre eigene Arbeit nicht selbst bewerten.
- **ISB** (`isb`): Verantwortet das ISMS im Mandanten und darf alles. Dazu gehört die Freigabe akzeptierter Risiken, aber nie die eigene Änderung (Vier-Augen-Prinzip).
- **Administration** (`grc-admin`): technische Verwaltung des Mandanten, mit den Rechten des ISB.
- **Änderungsprotokoll:** Es zeigt, wer was geändert hat. Weil das eine Leistungs- und Verhaltenskontrolle ermöglicht, sehen es nur ISB, Administration und Auditoren (Betriebsrat, DSGVO).

## Zugriff je Informationsverbund

Die Rolle legt fest, *was* jemand darf. Der Zugriff je Informationsverbund legt fest, *in welchen Verbünden*.

- **Offen:** Alle Personen des Mandanten sehen den Verbund und arbeiten darin nach ihrer Rolle. So verhalten sich bestehende Verbünde.
- **Beschränkt:** Nur die eingetragenen Personen sehen den Verbund, jeweils mit „lesen“ oder „bearbeiten“. ISB, Administration und Auditoren sehen alle Verbünde.
- Neue Verbünde aus der Oberfläche sind standardmäßig beschränkt. Die anlegende Person bekommt „bearbeiten“. Über die API und bei Importen entstehen offene Verbünde; beschränken kannst du sie danach.
- Den Zugriff pflegen ISB und Administration in den **Stammdaten** des Verbunds. Änderungen stehen im Änderungsprotokoll.
- Wer nur „lesen“ hat, sieht den Verbund wie mit der Rolle Lesen, auch wenn die Rolle mehr erlaubt.
- Anforderungen lassen sich nur Personen zuweisen, die den Verbund bearbeiten dürfen.

Die Datenbank setzt das durch: Zeilenrechte (Row Level Security) gelten für jede Tabelle eines Verbunds, zusätzlich zur Trennung der Mandanten. Das betrifft Listen, Cockpit, „Meine Aufgaben“, Reports, Exporte, Kommentare und MCP gleichermaßen.

Für eine strikte Trennung zwischen Kunden einer Beratung, bei der auch ISB und Auditoren nur einen Kunden sehen, nutze getrennte Mandanten (siehe unten).

## Gruppen

ISB und Administration legen unter **Gruppen** Personengruppen an, z. B. „TISAX-Team“ oder „Externe Auditoren ISO“. Im Zugriff eines Verbunds trägst du dann die Gruppe statt jeder einzelnen Person ein.

- **In der App gepflegt:** Mitglieder wählst du aus den Personen, die sich schon einmal angemeldet haben.
- **Aus dem Identity Provider:** Trage den vollständigen Gruppenpfad aus dem Token ein (z. B. `/tenants/acme/teams/tisax` oder eine per LDAP/AD synchronisierte Gruppe). Wer in dieser Gruppe ist, wird bei der Anmeldung Mitglied und fällt heraus, sobald er die Gruppe verlässt. So bleibt das Verzeichnis die führende Quelle (Joiner/Mover/Leaver).
- Beides lässt sich kombinieren. Wird eine Gruppe gelöscht, verschwinden auch ihre Zugriffe.

## Regelwerke je Zugriff (Scopes)

Jeder Eintrag im Zugriff eines Verbunds (Person oder Gruppe) lässt sich auf Regelwerke beschränken: IT-Grundschutz, ISO 27001, TISAX, NIS2, DORA, BCM und eigene Kataloge. Ohne Auswahl gilt der Eintrag für alles.

- Wer nur „TISAX“ hat, sieht im Check, in „Meine Aufgaben“, in den Reports und über MCP nur Anforderungen aus TISAX-Katalogen. Die Seiten anderer Regelwerke (SoA, BCM, Risikoanalyse nach 200-3, Methodik-Check) sind gesperrt. Strukturanalyse, Schutzbedarf und Netzplan bleiben sichtbar, weil alle Regelwerke auf ihnen aufbauen.
- Mehrere Einträge einer Person, direkt und über Gruppen, zählen zusammen. „bearbeiten“ gilt nur für die Regelwerke des Eintrags mit „bearbeiten“: „lesen: alles“ plus „bearbeiten: NIS2“ heißt alles sehen, nur NIS2 dokumentieren.
- Den vollständigen Export eines Verbunds (Basalt-Archiv, OSCAL) bekommt nur, wer ohne Einschränkung auf Regelwerke zugreift.
- Die Datenbank setzt die Regelwerke für die Modultabellen (SoA, TISAX-Bewertung, BIA, BCM-Ressourcen) über Zeilenrechte durch, die API zusätzlich für Anforderungen und Umsetzung je Katalog.
- ISB, Administration und Auditoren sehen alle Verbünde und alle Regelwerke ihres Mandanten.

## Mehrere Mandanten (Beratungen)

Mehrere Mandanten gibt es nur im Betriebsmodell **Dienstleister** (siehe Betriebshandbuch, „Ersteinrichtung“). Im **Eigenbetrieb** betreibt eine Organisation Basalt für sich: Es gibt genau einen Mandanten, alle Personen des Identity Providers gehören mit ihren Realm-Rollen dazu, Gruppen `/tenants/…` sind nicht nötig. Externe Berater bekommen dort ein Konto, etwa mit der Rolle Berater.

Im Dienstleister-Betrieb zählen nur Mandanten, die der Betreiber unter **Betrieb** registriert und aktiv geschaltet hat. Gruppen unbekannter oder deaktivierter Mandanten verleihen nichts; ein Tippfehler im Identity Provider legt also keinen Mandanten an.

Eine Person kann mehreren Mandanten angehören, z. B. eine Beraterin mit mehreren Kunden. Sie wählt den Mandanten oben in der Kopfzeile oder unter **Mandanten**. Diese Übersicht zeigt je Kunde ihre Rollen, die Zahl der Informationsverbünde und ihre offenen beziehungsweise überfälligen Aufgaben. Beim Wechsel lädt die Anwendung neu, damit keine Daten des vorigen Mandanten im Browser bleiben.

Die Rolle kann je Mandant verschieden sein. In Keycloak gilt:

| Gruppe | Wirkung |
|---|---|
| `/tenants/acme` | Mitglied im Mandanten `acme`, Rollen aus den Realm-Rollen |
| `/tenants/acme/berater` | Mitglied in `acme` mit der Rolle Berater, nur dort |
| `/tenants/globex/isb` | Mitglied in `globex` mit der Rolle ISB, nur dort |
| `/tenants/acme/teams/…` | keine Mitgliedschaft; nutzbar als IdP-Gruppe (siehe oben) |

Realm-Rollen gelten in **jedem** Mandanten der Person. Für Beratungen deshalb keine Realm-Rollen vergeben, sondern nur die Rollen-Untergruppen. Erlaubte Untergruppen sind `grc-admin`, `isb`, `editor`, `berater`, `auditor` und `reader`. Die Untergruppen `isb`, `grc-admin` und `berater` tragen im mitgelieferten Realm die Rolle `mfa-pflicht`, damit Keycloak auch dort den zweiten Faktor verlangt.

Technisch wählt der Header `X-Mandant` den Mandanten einer Anfrage. Ohne Header gilt bei genau einem Mandanten dieser; bei mehreren antwortet die API mit 400, außer `/me` und `/mandanten`. Ein Mandant, dem die Person nicht angehört, ergibt 403 und das Sicherheitsereignis `authn_failed`. Jeder Mandant wird in einer eigenen Transaktion mit den dort geltenden Rollen gelesen; die Trennung über Zeilenrechte bleibt dieselbe.
