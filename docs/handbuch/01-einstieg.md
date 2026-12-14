# 1 Einstieg

## Anmeldung

Basalt meldet dich über den Identity Provider deiner Organisation an (Keycloak, OpenID Connect). Rollen bestimmen, was du siehst und ändern darfst:

| Rolle | Darf |
|---|---|
| Lesen (`reader`) | alles ansehen, Reports erzeugen |
| Auditor (`auditor`) | wie Lesen, zusätzlich Änderungsprotokoll |
| Bearbeitung (`editor`) | Inhalte pflegen |
| ISB (`isb`) | alles im Mandanten inkl. Import, Kataloge, Löschen |
| Administration (`grc-admin`) | wie ISB, zusätzlich Mandanteneinstellungen |

Für Änderungen mit den Rollen ISB und Administration verlangt Basalt in der Regel eine Anmeldung mit zweitem Faktor.

## Ersteinrichtung

Beim allerersten Start meldet sich der Betreiber (Realm-Rolle `grc-admin`) an und beantwortet eine Frage: **Wer betreibt Basalt?**

- **Eigenbetrieb**: Ihre Organisation betreibt Basalt selbst. Es gibt einen Mandanten, alle Personen Ihres Identity Providers gehören dazu. Externe Berater bekommen bei Ihnen ein Konto.
- **Dienstleister**: Eine Beratung betreibt Basalt für mehrere Kunden. Jeder Kunde ist ein eigener, strikt getrennter Mandant; Kunden legt der Betreiber unter **Betrieb** an.

Zur Bestätigung fragt der Assistent den Einrichtungscode ab, den die IT bei der Installation erhalten hat. Bis dahin zeigt Basalt allen anderen nur den Hinweis, dass die Einrichtung aussteht. Das Modell lässt sich später unter **Betrieb** umstellen, z. B. wenn ein Dienstleister den Betrieb übernimmt.

## Aufbau der Oberfläche

- **Kopfzeile:** Bildmarke mit dem Namen des aktiven Mandanten (zurück zur Startseite), Mandantenauswahl (bei mehreren Kunden), Farbmodus, Benutzermenü.
- **Navigation links** zeigt immer nur eine Ebene:
  - *Im Mandanten:* Mandanten-Portfolio (bei mehreren Kunden), Cockpit, Meine Aufgaben, Informationsverbünde und darunter die **Bibliothek** (Kataloge, Gefährdungen, NIS2-Betroffenheit).
  - *In einem Informationsverbund:* nur dessen Arbeitsschritte, gruppiert nach **Analyse** (Strukturanalyse, Abhängigkeiten, Netzplan, Schutzbedarf), **Anforderungen** (Modellierung & Check, Risikoanalyse, ISO 27001, BCM, TISAX) und **Prüfen & Berichten** (Methodik-Check, Audits, Reports). Bereiche, die einen bestimmten Katalog voraussetzen, erscheinen nur, wenn dieser Katalog dem Verbund zugeordnet ist. „Alle Verbünde“ führt zurück; ein Klick auf den Verbundnamen wechselt in einen anderen Verbund und bleibt dabei im selben Arbeitsschritt.
  - *Verwaltung* (unten, aufklappbar): Import, Gruppen, Einstellungen, Änderungsprotokoll und für den Betreiber **Betrieb**.
- **Inhalt:** Seitentitel, darunter die Arbeitsfläche. Lange Listen (Grundschutz-Check, Strukturanalyse, Schutzbedarf, Termine) sind in Seiten aufgeteilt; wie viele Einträge eine Seite zeigt, stellst du unten an der Liste ein. Detailansichten öffnen sich als Seitenleiste.

## Cockpit und Funktionssuche

Die Startseite **Cockpit** zeigt den Stand über alle Informationsverbünde:
- Kennzahlen: Umsetzungsgrad, Risiken über der Akzeptanzgrenze, überfällige Maßnahmen
- Umsetzung je Verbund und je Regelwerk
- Umsetzungsgrad je Bereich, wahlweise als Netzdiagramm oder Tabelle
- fällige Maßnahmen mit Termin
- für berechtigte Rollen die letzten Änderungen

Die Verbundliste liegt unter *Informationsverbünde*.

Mit **Cmd/Ctrl+K** oder dem Suchfeld oben in der Navigation findest du jede Funktion, jede Seite des geöffneten Verbunds und jeden Verbund. Mit den Pfeiltasten wählst du einen Treffer aus, mit Enter öffnest du ihn.

## Hilfe

**Hilfe** unten in der Navigation öffnet dieses Handbuch in Basalt, mit Suche über alle Kapitel. Es gehört immer zur installierten Version.

## Sprache

Benutzermenü → **Sprache / Language**: Deutsch oder English. Die Wahl gilt sofort und bleibt im Browser gespeichert. Inhalte aus Katalogen (z. B. BSI-Anforderungstexte) bleiben in ihrer Originalsprache.

## Darstellung & Barrierefreiheit

Benutzermenü → **Darstellung & Barrierefreiheit**. Alle Einstellungen gelten persönlich in diesem Browser und wirken sofort:

| Einstellung | Wirkung |
|---|---|
| Farbmodus | hell, dunkel oder wie das Betriebssystem |
| Schriftgröße | 100 bis 175 % – die ganze Oberfläche wächst mit |
| Schriftart | Atkinson Hyperlegible (Standard, gut unterscheidbare Zeichen wie I/l/1 und O/0), Lexend (flüssiges Lesen), OpenDyslexic (bei Legasthenie), Systemschrift |
| Kontrast erhöhen | kräftigere Texte und Rahmen, unterstrichene Links, deutlicher gelber Fokusrahmen |
| Mehr Zeilen- und Zeichenabstand | Abstände nach WCAG 1.4.12 |
| Links immer unterstreichen | Links auch ohne Farbe erkennbar |
| Bewegungen reduzieren | keine Animationen und Übergänge |

**Tastatur:** Mit der Tabulatortaste erscheint zuerst „Zum Inhalt springen“. Alle Bedienelemente und Tabellenzeilen sind per Tab erreichbar und mit Enter bzw. Leertaste bedienbar; Dialoge schließen mit Escape.

## E-Mail-Benachrichtigungen

*Einstellungen → E-Mail-Benachrichtigungen* (wenn der Betrieb den Mailversand eingerichtet hat). Du bekommst eine Mail, wenn dir jemand eine Anforderung zuweist oder dich in einem Kommentar mit @Name erwähnt, und auf Wunsch täglich oder wöchentlich eine Erinnerung an überfällige und in den nächsten 14 Tagen fällige Aufgaben – als ISB oder Administration auch an ein fälliges Access Review und an befristete Zugänge zu Informationsverbünden, die in den nächsten 14 Tagen enden. Endet dein eigener befristeter Zugriff, steht das ebenfalls in der Erinnerung. ISB, Administration und Auditoren erinnert sie außerdem an Audits, die in den nächsten 14 Tagen beginnen, auch an TISAX-Assessments. Jede Art lässt sich einzeln abschalten. Die Adresse kommt aus deinem Konto; mit *Testnachricht senden* prüfst du, ob Mails ankommen.

**Kalender abonnieren** (*Einstellungen*): Basalt erzeugt eine geheime Adresse für Outlook, Apple oder Google Kalender. Das Abo enthält deine zugewiesenen Anforderungen mit Termin, als ISB, Administration oder Auditor auch Audits, und zwar nur aus Informationsverbünden, die du sehen darfst. Die Adresse wird einmal angezeigt. Eine neue Adresse ersetzt die alte, *Abo widerrufen* beendet es. Nach 30 Tagen ohne Anmeldung liefert die Adresse nichts mehr.

## Cockpit anpassen

„Anpassen“ oben rechts im Cockpit schaltet in den Bearbeitungsmodus:
- Pfeile verschieben einen Block nach oben oder unten.
- „schmal / breit / voll“ ändert seine Breite.
- Das Auge blendet ihn aus. Ausgeblendete Blöcke holst du unten wieder zurück.

Die Anordnung gilt nur für dich und wird sofort auf dem Server gespeichert. Sie folgt dir also auf jedes Gerät. „Standard wiederherstellen“ setzt sie zurück. Blöcke ohne Inhalt, etwa „Meine Aufgaben“ ohne offene Aufgaben, erscheinen außerhalb des Anpassen-Modus nicht.
