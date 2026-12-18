# 12 Änderungsprotokoll

Jede Änderung wird mit Benutzer, Zeitpunkt, Grund sowie Stand vorher und nachher protokolliert. Einträge können nicht geändert oder gelöscht werden; sie sind über eine Hash-Kette verbunden.

- **Änderungsprotokoll** (ISB, Administration, Auditor): filtern nach Objekt, Aktion und Benutzer; **Integrität prüfen** rechnet die Kette nach.
- **Zeitstempel (RFC 3161)**, wenn der Betrieb einen Zeitstempeldienst eingerichtet hat: Ein unabhängiger Dienst signiert regelmäßig den aktuellen Stand der Kette. *Alle Zeitstempel* zeigt je Stempel, ob die Kette heute noch denselben Stand hat (**bestätigt**), und bietet Antwort und Daten zum Download, damit Prüfer den Nachweis mit `openssl` ohne Grisma nachvollziehen.
- **Historie** eines Objekts (Seitenleiste bzw. Stammdaten): jeden früheren Stand ansehen und **wiederherstellen** – auch gelöschte Objekte mit ihrer ursprünglichen ID. Die Wiederherstellung ist selbst eine neue, protokollierte Version.
- Aufbewahrung, Archivierung und externe Verankerung beschreibt das [Löschkonzept](../loeschkonzept.md) bzw. das [Betriebshandbuch](../betrieb.md).
