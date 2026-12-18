# 5 Modellierung & IT-Grundschutz-Check

## Kataloge wählen

*Modellierung & Check → Kataloge wählen.* Mehrere Kataloge lassen sich kombinieren, z. B. Grundschutz++ mit AIC4 oder A5. Die Auswahl bestimmt auch, welche Bereiche (ISO 27001, TISAX) und Reports angeboten werden.

### Katalog wechseln (z. B. Kompendium → Grundschutz++)

Wechselst du die Kataloge eines Verbunds, bleiben die Bewertungen des bisherigen Katalogs gespeichert, werden aber nicht mehr angezeigt. Die Check-Seite bietet dann **„Bewertungen aus dem bisherigen Katalog“** an: Über die veröffentlichte BSI-Zuordnung (Kompendium Edition 2023 → Grundschutz++, derzeit ein Teilmapping im Entwurfsstand) belegt Grisma offene Anforderungen des neuen Katalogs vor:

- **„ja“** nur, wenn alle zugeordneten Anforderungen umgesetzt sind und die Zuordnung gleichwertig ist (*equal-to*, *equivalent-to*)
- **„teilweise“** bei Teilüberdeckung (*subset-of*, *superset-of*, *intersects-with*) oder wenn nur ein Teil umgesetzt ist
- **„nein“**, wenn keine der zugeordneten Anforderungen umgesetzt ist

Vorhandene Bewertungen werden nie überschrieben. Jeder vorbelegte Wert nennt in der Begründung seine Quelle („Aus ITGS2023 übernommen (APP.1.1.A2: ja; teilweise überdeckt) – bitte prüfen“). Eine Vorschau zeigt vorher, was vorbelegt wird. Anforderungen ohne Zuordnung bleiben offen und sind wie gewohnt im Check zu bewerten.

## Modellierung

Grisma ordnet Anforderungen **automatisch** zu: über die Kategorie des Zielobjekts (z. B. Webserver, Active Directory) und, bei Grundschutz++, über Schutzbedarf und Sicherheitsniveau. Kategorien eines Zielobjekts ergänzt du in dessen Seitenleiste. Hinweise oben auf der Seite zeigen
- **Kategorien ohne passendes Zielobjekt** – die Anforderungen hängen dann am Verbund, damit nichts verloren geht;
- **nicht modellierte Bausteine** – prüfen, ob sie zutreffen.

Ausnahmen: Trifft eine Anforderung grundsätzlich nicht zu, nimmst du sie mit Begründung aus der Modellierung („ausschließen“). Fehlt eine, ordnest du sie manuell zu.

## Umsetzungsstand erfassen

Links wählst du das Zielobjekt (oder „Informationsverbund (übergreifend)“), rechts setzt du je Anforderung den Status:

| Status | Bedeutung |
|---|---|
| offen | noch nicht bewertet |
| umgesetzt | vollständig umgesetzt |
| teilweise | teilweise umgesetzt – Rest im Realisierungsplan |
| nicht umgesetzt | fehlt – im Realisierungsplan mit Verantwortlichen und Termin |
| entbehrlich | begründet nicht erforderlich |

Die Seitenleiste einer Anforderung enthält Text, Umsetzungsbeschreibung, Verantwortliche, Termin, Prüfdatum und die Zuordnungen zu anderen Frameworks. Mehrere Zeilen lassen sich markieren und gemeinsam setzen.

### Zuständige Personen und „Meine Aufgaben“

Die Umsetzung einer Anforderung weist du einer Person zu, die sie dokumentiert:
- **Einzeln:** in der Seitenleiste unter „Zuständig“.
- **Für mehrere Anforderungen:** markieren, dann „Zuweisen an …“ in der Auswahlleiste.

Zuweisen kannst du Personen deines Mandanten mit Bearbeitungsrecht, die sich schon einmal angemeldet haben. Die Zuweisung steht im Änderungsprotokoll. Der Filter „Zuständig“ zeigt dir nur deine eigenen oder nur noch nicht zugewiesene Anforderungen.

Die Zuständigen finden ihre Anforderungen unter **Meine Aufgaben** (Navigation mit Anzahl, auch im Cockpit), über alle Verbünde und mit Termin. Ein Klick öffnet die Anforderung im Check. Dort dokumentieren sie Umsetzung und Nachweise. Eine Aufgabe ist erledigt, sobald sie „umgesetzt“ oder „entbehrlich“ ist.

### Kommentare und Rückfragen

Unten in der Seitenleiste einer Anforderung schreibst du Kommentare und Rückfragen. Dasselbe gibt es an Zielobjekten (Reiter „Kommentare“), an Risiken und an Audit-Prüfpunkten.
- Mit `@benutzername` fragst du jemanden direkt. Die Rückfrage erscheint bei dieser Person unter **Meine Aufgaben**, bis sie erledigt ist.
- Antworten bleiben beim Kommentar. „Erledigt“ schließt die Rückfrage; „wieder öffnen“ holt sie zurück.
- Die Check-Liste zeigt an jeder Anforderung die Zahl der offenen Kommentare.
- Kommentieren dürfen alle Rollen außer „Lesen“, also auch Auditoren. Eigene Kommentare löschst du selbst; der ISB kann alle löschen.

### Nachweise

Unten in der Seitenleiste hängst du **Nachweise** an, also Belege für die Umsetzung, etwa Richtlinien, Konfigurationsauszüge oder Protokolle. Jeder Nachweis gilt je Anforderung und Zielobjekt.

- **Erlaubt:** PDF, PNG, JPEG, DOCX, XLSX, PPTX und Text, höchstens 10 MB. Den Dateityp prüft Grisma am Inhalt, nicht am Dateinamen.
- **Herunterladen:** Die Datei wird immer heruntergeladen und nie im Browser geöffnet. Ihre Prüfsumme (SHA-256) wird dabei nachgerechnet.
- **Protokoll:** Hochladen und Entfernen stehen im Änderungsprotokoll, und zwar Dateiname, Größe und Prüfsumme, nicht der Inhalt.
- **Löschen:** Wird der Informationsverbund gelöscht, gehen seine Nachweise mit.

## Modellierung auf Baustein-Ebene

Über der Anforderungstabelle eines Zielobjekts bzw. des Verbunds zeigt **Modellierung** die angewendeten Bausteine mit Titel und Fortschritt („12 von 13 erledigt“). Nach BSI 200-2 Kap. 8.3 prüfst du jeden Baustein auf Relevanz:

- **Nicht relevant:** Die Entscheidung gilt für den Baustein als Ganzes und wird mit Begründung, Person und Datum gespeichert. Sie schließt alle Anforderungen des Bausteins für dieses Ziel aus, auch solche, die später hinzukommen, etwa bei höherem Schutzbedarf, anderer Vorgehensweise oder nach einem Katalog-Update. Die Begründung erscheint bei jeder Anforderung, im Check, in den Reports und im Änderungsprotokoll.
- **Aufnehmen:** hebt die Entscheidung auf. Einzeln ausgeschlossene Anforderungen bleiben davon unberührt.
- **Grenzen:**
  - ISMS.1 und ORP.1 bis ORP.5 gelten für jeden Verbund und lassen sich nicht ausschließen.
  - Hast du eine Anforderung eines Bausteins bewusst manuell ergänzt, entfernst du sie zuerst, bevor der Baustein als nicht relevant gelten kann.

Typisch auf dem Verbund: Situative Prozess-Bausteine wie OPS.3.2 „Anbieten von Outsourcing“, CON.11.1 „Geheimschutz VS-NfD“ oder CON.7 „Auslandsreisen“ schließt du aus, wenn sie nicht zutreffen. Welche Bausteine ein Objekt bekommt, legst du über seine Kategorien fest, z. B. „SYS.1.3 Server unter Linux und Unix“.

## Methodik-Check

**Methodik-Check** prüft die Vorgehensweise nach BSI 200-2/200-3 auf Vollständigkeit und Schlüssigkeit – von der Strukturanalyse bis zum Realisierungsplan – und zeigt je Schritt eine Ampel mit Fundstellen (z. B. Zielobjekte ohne Beziehung, MUSS-Anforderungen nicht bewertet, Risiken über der Akzeptanzgrenze ohne Behandlung, Maßnahmen ohne Termin). Er ersetzt keine fachliche Prüfung, zeigt aber Lücken vor einem Audit. Der vollständige Befund steht im Report „Methodik-Check“.

Der Methodik-Check gilt nur für Verbünde nach IT-Grundschutz, also mit Kompendium, Grundschutz++ oder Bausteinen aus verinice. Ein Verbund nur nach ISO 27001, TISAX, NIS2 oder DORA hat kein 200-2-Vorgehen. Dort fehlen Menüpunkt und Prüfung. Bewertet werden nur die Grundschutz-Anforderungen: MUSS-Anforderungen anderer Regelwerke im selben Verbund gelten nicht als Basis-Anforderungen. Geschäftsprozesse und Informationen ohne eigenen Baustein sind kein Befund, weil die Prozess-Bausteine (ISMS, ORP, CON, OPS) für den ganzen Verbund gelten.

Die Übersicht des Verbunds zeigt oben den **nächsten Schritt**: den ersten Schritt des Vorgehens mit Mangel, die wichtigste Prüfung mit der Zahl der Fundstellen und einen direkten Link dorthin.
