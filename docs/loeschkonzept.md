# Löschkonzept (Entwurf)

Stand: 2026-12-11. Grundlage sind DSGVO Art. 5 und 17 sowie das Löschkonzept nach DIN 66398. Der Entwurf muss vor dem Produktivbetrieb mit Datenschutz und Betriebsrat abgestimmt werden.

## Personenbezogene Daten im System

| Datenkategorie | Ort | Zweck | Löschregel |
|---|---|---|---|
| Benutzerkonten (Name, E-Mail, Rollen) | Keycloak | Anmeldung, Berechtigung | Löschung im IdP bei Austritt; Mandanten-Offboarding |
| Personenverzeichnis (Benutzername, Anzeigename, Rollen, letzte Anmeldung; keine E-Mail) | Tabelle `benutzer` | Zuweisung von Anforderungen | wird bei jeder Anmeldung aktualisiert; bei Austritt Eintrag löschen (Zuweisungen bleiben als Benutzername im Umsetzungsstand und im Änderungsprotokoll); Mandanten-Offboarding |
| Kommentare (Text, Verfasser, erwähnte Benutzernamen) | Tabelle `kommentar` | Rückfragen zur Dokumentation | mit dem kommentierten Objekt bzw. dem Verbund; einzeln durch Verfasser oder ISB; Mandanten-Offboarding |
| Benutzerkennung (`sub`, pseudonym) | Audit-Trail `change_event.actor_sub`, `created_by` | Nachvollziehbarkeit (ISMS-Nachweispflicht) | Aufbewahrung gemäß Frist (s. u.), danach Archivierung bzw. Löschung |
| Anzeigename im Audit-Trail | `change_event.actor_name` | Lesbarkeit | **anonymisierbar** auf Antrag, ohne die Hash-Kette zu brechen (`[anonymisiert]`) |
| Personen/Rollen als Zielobjekte | `zielobjekt` (Typ `person`) und deren Historie | Strukturanalyse, Verantwortlichkeiten | Löschung des Objekts; Historie: siehe offene Punkte |
| Technische Logs (IP, Pfad, Request-ID) | stdout → Log-System | Betrieb, Sicherheit | Frist im Log-System, empfohlen 90 Tage |

## Mechanismen

1. **Anonymisierung im Audit-Trail:** `UPDATE change_event SET actor_name = '[anonymisiert]' WHERE actor_sub = …`. Die Laufzeitrolle darf nur genau diese Änderung durchführen (Trigger). Die Hash-Kette bleibt gültig, weil sie nur `actor_sub` enthält.
2. **Benutzerkennung (`sub`)** ist ein zufälliger Keycloak-Identifier. Ohne Keycloak-Konto ist er nicht mehr einer Person zuordenbar (Pseudonymisierung).
3. **Wiederherstellbarkeit:** Gelöschte Fachobjekte lassen sich aus dem Audit-Trail wiederherstellen. Das ist gewollt (Schutz vor Fehlbedienung), heißt aber auch: Fachlich gelöschte Daten bleiben bis zum Ablauf der Aufbewahrungsfrist im Audit-Trail.

## Offene Punkte

- **Aufbewahrungsfrist** des Audit-Trails festlegen (Vorschlag: 10 Jahre für ISMS-Nachweise oder Dauer der Zertifizierung plus 3 Jahre).
- **Archivierung mit Checkpoint-Verfahren (umgesetzt):** `grc audit-archiv <mandant> <JJJJ-MM-TT> <archiv.jsonl> [--ausfuehren]` (Eigentümerrolle) prüft die Kette, schreibt alle Ereignisse vor dem Stichtag vollständig als JSON-Zeilen in die Archivdatei (fsync), legt einen Checkpoint an (letzte archivierte ID, deren Hash, Anzahl, SHA-256 der Archivdatei) und löscht erst dann die archivierten Ereignisse – alles in einer Transaktion, danach wird die verbleibende Kette gegen den Checkpoint geprüft. Ohne `--ausfuehren` ist es ein Probelauf. Das jüngste Ereignis bleibt immer erhalten. Die Laufzeitrolle kann nicht löschen; der Lösch-Trigger lässt nur durch Checkpoints gedeckte Ereignisse zu. Archivdatei und SHA-256 (auch im Log-Ereignis `audit_archiv`) gehören revisionssicher aufbewahrt; nach Ablauf der Frist wird die Archivdatei gelöscht. Wiederherstellen aus archivierten Ereignissen ist in der Anwendung nicht mehr möglich.
- **Mandanten-Offboarding (umgesetzt):** `grc mandant-offboarding <mandant> <zielverzeichnis> [--ausfuehren]` (Eigentümerrolle, `GRC_MIGRATE_DATABASE_URL`) löscht alle Daten eines Mandanten in einer Transaktion:
  1. Hash-Kette prüfen (Abbruch bei Defekt).
  2. Alle Zeilen aller Tabellen mit `tenant_id` als JSON-Zeilen nach `daten.jsonl` exportieren (Herausgabe an den Mandanten, SHA-256 im Protokoll).
  3. Löschen in Abhängigkeitsreihenfolge; die Löschungen landen noch im Änderungsprotokoll.
  4. Das vollständige Änderungsprotokoll nach `audit.jsonl` schreiben, Checkpoint setzen, Ereignisse, Checkpoints und Kettenkopf löschen.
  5. Prüfen, dass keine Zeile des Mandanten übrig ist; `loeschprotokoll.json` mit Zeilen je Tabelle und Prüfsummen schreiben.

  Ohne `--ausfuehren` werden Export und Protokoll geschrieben und nichts gelöscht. Das Zielverzeichnis muss neu sein (Rechte 0700). Systemkataloge und andere Mandanten bleiben unberührt. **Nicht enthalten:** Benutzerkonten im Identity Provider – Benutzer bzw. Gruppe des Mandanten in Keycloak löschen. Export und Protokoll nach Übergabe an den Mandanten bzw. nach Ablauf der Nachweisfrist löschen.
- **Personenobjekte in Snapshots:** Personenbezogene Freitexte in `before`/`after` lassen sich nur über das Checkpoint-Verfahren entfernen. Bis dahin sollte die Oberfläche bei Personenobjekten auf Rollen statt Namen hinweisen.
