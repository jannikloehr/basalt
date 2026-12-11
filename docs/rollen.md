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

Für eine strikte Trennung zwischen Kunden einer Beratung, bei der auch ISB und Auditoren nur einen Kunden sehen, nutze getrennte Mandanten.
