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
