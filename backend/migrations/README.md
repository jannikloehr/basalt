# Migrationen

goose-Migrationen, ausgeführt vom Schema-Eigentümer (`grc_owner`, ohne BYPASSRLS).

## Datenänderungen in Migrationen

Alle Mandantentabellen haben `FORCE ROW LEVEL SECURITY`. Das gilt auch für den Eigentümer: Ohne gesetztes `app.tenant_id` sieht eine Migration **keine Zeile**. Ein `UPDATE` oder `INSERT … SELECT` läuft dann ohne Fehler, ändert aber nichts.

Daten deshalb mandantenweise ändern:

1. Akteur für das Änderungsprotokoll setzen: `set_config('app.actor_sub', 'migration:000NN', true)`. Ohne Akteur lehnt der Audit-Trigger die Änderung ab.
2. Nur zum Aufzählen der Mandanten `FORCE` aufheben (`ALTER TABLE … NO FORCE ROW LEVEL SECURITY`). Danach wieder setzen.
3. In einer Schleife je Mandant `set_config('app.tenant_id', t, true)` setzen und dessen Zeilen ändern. So prüfen RLS und das Änderungsprotokoll weiter.

Beispiele: `00022_brandings.sql`, `00023_risiko_updated_by.sql`.

Testen mit vorhandenen Daten: `storetest.NewBis(t, <letzte Version davor>)` legt eine Datenbank bis zu dieser Version an. Dann Zeilen einfügen und `store.Migrate` aufrufen (siehe `internal/store/migration_daten_test.go`).
