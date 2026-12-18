# 13 Audits vorbereiten

*Informationsverbund → Audits*

Hier bereitest du interne Audits, Zertifizierungs-, Überwachungs- und Lieferantenaudits vor und hältst ihre Ergebnisse fest.

## Audit planen

„Audit planen“ legt ein Audit an. Dabei gibst du an:
- Titel und Art des Audits
- Status: Planung, Vorbereitung, Durchführung oder Abgeschlossen
- Zeitraum
- auditierende Stelle
- Umfang und Ziele
- optional einen Katalog; dann kommen die Prüfpunkte nur aus diesem Katalog

Die Prüfpunkte übernimmst du aus dem IT-Grundschutz-Check. Jeder Prüfpunkt ist eine Anforderung an einem Zielobjekt oder am Verbund. Für die Auswahl gibt es drei Möglichkeiten:
- **Stichprobe:** eine zufällige Auswahl in der gewünschten Größe. Sie wird mit einem kryptografischen Zufallsgenerator gezogen, die auditierte Stelle kann sie also nicht vorhersehen.
- **Alle:** alle Anforderungen aus dem Check, höchstens 5.000.
- **Keine:** Du fügst die Prüfpunkte später hinzu.

„Nur umgesetzte und teilweise umgesetzte Anforderungen“ beschränkt die Auswahl auf Anforderungen, zu denen es etwas zu prüfen gibt. Über „Prüfpunkte hinzufügen“ kannst du später weitere übernehmen, z. B. um die Stichprobe zu erweitern. Bereits enthaltene Prüfpunkte werden nicht doppelt angelegt.

## Vorbereitungsstand

Für jeden Prüfpunkt zeigt Grisma, wie weit er vorbereitet ist:

| Stand | Bedeutung |
|---|---|
| bereit | umgesetzt mit mindestens einem Nachweis, oder begründet entbehrlich |
| Nachweis fehlt | umgesetzt, aber noch kein Nachweis hochgeladen |
| nicht umgesetzt | offen, teilweise oder nicht umgesetzt |

Ein Klick auf die Kennung öffnet die Anforderung im Check. Dort pflegst du Umsetzung und Nachweise oder weist die Anforderung einer Person zu (siehe Kapitel 5). Die Kennzahlen oben filtern die Liste.

## Im Audit

Ein Klick auf das Ergebnis öffnet den Prüfpunkt. Dort erfasst du:
- **Ergebnis:** konform, Hinweis/Empfehlung, Nebenabweichung, Hauptabweichung oder nicht anwendbar
- **Feststellung:** bei einer Abweichung Pflicht
- **Korrekturmaßnahme** mit verantwortlicher Person und Termin

Alle Änderungen stehen im Änderungsprotokoll.

## Feststellungen nachverfolgen

Haupt- und Nebenabweichungen sowie Hinweise mit Korrekturmaßnahme werden nachverfolgt, auch über das Audit hinaus (ISO/IEC 27001 Abschnitt 10.2). Im Prüfpunkt unter **Nachverfolgung**:

- **Zuständig in Grisma:** eine Person mit Bearbeitungsrecht am Verbund. Sie bekommt eine E-Mail, sieht die Feststellung in *Meine Aufgaben* und im Cockpit, in der Erinnerung und im Kalender-Abo. Das Feld *Verantwortlich* bleibt für Externe, etwa einen Dienstleister.
- **Status:** offen → in Umsetzung → umgesetzt. Für *umgesetzt* beschreibst du, was getan wurde, und bei einer Abweichung die **Ursache**.
- **Wirksam, schließen:** Sobald eine Maßnahme umgesetzt ist, verschwindet sie aus den Aufgaben der zuständigen Person und erscheint bei Auditoren, ISB und Administration unter *Meine Aufgaben* und in der Erinnerung als „Wirksamkeit prüfen“. Sie halten das Ergebnis der **Wirksamkeitsprüfung** fest und schließen die Feststellung. Ursache und Umsetzung bleiben dabei, wie gemeldet; wer die Maßnahme umgesetzt hat (oder ihren Bericht zuletzt geändert hat), kann ihre Wirksamkeit nicht selbst bestätigen.
- Eine Feststellung in Nachverfolgung bleibt eine: Ergebnis oder Maßnahme lassen sich nicht so ändern, dass sie verschwindet, solange Status oder Zuweisung gesetzt sind. Während die Wirksamkeit geprüft wird, ist sie eingefroren; geschlossen erst recht. Bei Bedarf **wieder öffnen** (zurück auf „in Umsetzung“, die alte Wirksamkeitsprüfung bleibt im Änderungsprotokoll).

Die Seite *Audits* zeigt unter der Liste alle Feststellungen aus allen Audits des Verbunds, standardmäßig die offenen, mit überfälligen Terminen in Rot. So beginnt das nächste Audit mit dem Stand der letzten Feststellungen. Ein Audit mit offenen Feststellungen lässt sich nicht löschen, ebenso wenig ein Zielobjekt, an dem eine Feststellung in Nachverfolgung hängt.

## Stand zum Audit

**Stand festhalten** im Audit speichert den Informationsverbund so, wie er zum Audit war, verknüpft mit dem Audit. Später zeigt der Vergleich unter *Stammdaten & Historie → Stände*, was sich seitdem geändert hat.

## Checkliste exportieren

„Checkliste“ exportiert das Audit als PDF, Word, Excel oder CSV, im Branding des Verbunds. Die Checkliste enthält den Vorbereitungsstand, die Ergebnisse, die Feststellungen und ihren Stand der Nachverfolgung. Vor dem Audit dient sie als Prüfliste für das Auditteam, danach als Grundlage für den Auditbericht.

## Hinweise

- Löschst du ein Audit, gehen seine Prüfpunkte, Ergebnisse und Feststellungen verloren. Umsetzung und Nachweise im Check bleiben erhalten.
- Löschst du den Informationsverbund, werden seine Audits mit gelöscht.
- Audits sind noch nicht Teil des Grisma-Archivs, also des Exports und Imports eines Verbunds.
