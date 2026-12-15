# 2 Informationsverbund

Ein Informationsverbund (IV) ist der Geltungsbereich, für den du Sicherheit nachweist – etwa eine Organisation, ein Standort oder ein Fachverfahren.

## Anlegen

**Informationsverbünde → Neuer Informationsverbund**

1. **Name** vergeben.
2. **Regelwerke** wählen – nach welchen Anforderungen sich der Verbund richtet. Mehrfachauswahl ist möglich:
   - *IT-Grundschutz (BSI):* Grundschutz++ oder IT-Grundschutz-Kompendium
   - *Gesetze und Aufsicht:* NIS2, DORA
   - *Normen und Branchenstandards:* ISO/IEC 27001, TISAX (nach Import des ISA)
   - *Eigene Kataloge:* z. B. A5, AIC4, importierte Bausteine
3. **Vorgehensweise** nach BSI-Standard 200-2 (Basis-, Standard- oder Kern-Absicherung) – nur wenn ein IT-Grundschutz-Katalog gewählt ist. Ohne ihn wird der Verbund „Ohne IT-Grundschutz“ geführt, z. B. ein Zahlungsdienst nur nach DORA und NIS2.
4. **Beschreibung / Abgrenzung des Geltungsbereichs.**

Ohne Auswahl entsteht ein IT-Grundschutz-Verbund; Kataloge lassen sich jederzeit unter *Modellierung & Check → Kataloge wählen* ändern.

## Aus Vorlage anlegen (Musterverbund)

**Informationsverbünde → Aus Vorlage**

Wer mehrere Kunden betreut, pflegt einen Musterverbund einmal – etwa „Logistik nach Kompendium“ in einem eigenen Mandanten der Beratung – und legt daraus den Verbund eines neuen Kunden an. Als Vorlage taugt jeder Verbund, den du vollständig lesen darfst, auch aus einem anderen Mandanten, in dem du arbeitest. Im Ziel-Mandanten brauchst du eine bearbeitende Rolle (ISB, Bearbeitung, Beratung oder Administration).

Übernommen werden:
- Zielobjekte (Typ, Kürzel, Name, Anzahl) und Beziehungen
- Kataloge und Vorgehensweise; eigene Kataloge werden im Ziel-Mandanten angelegt, wenn es sie dort noch nicht gibt
- Modellierung: Baustein-Entscheidungen und Ausnahmen mit Begründung

Nicht übernommen werden Umsetzungsstand, Risikoanalyse, Verantwortliche und Kennungen aus Fremdsystemen. Zwei Teile sind wählbar, weil sie Angaben über den Kunden der Vorlage enthalten können: **Schutzbedarf mit Begründungen** sowie **Beschreibungen, Detailangaben und Begründungen** (Zielobjekte, Beziehungen, Modellierungsentscheidungen). Ohne die zweite Option bleiben die Entscheidungen erhalten, ihre Begründung lautet „Aus Vorlage übernommen – Begründung prüfen und anpassen“.

Der neue Verbund ist zunächst **nur für dich sichtbar** (und für ISB, Administration und Auditoren, die alle Verbünde sehen) – auch wenn die Vorlage offen war. So kann niemand Inhalte, die er nur lesen darf, per Kopie im ganzen Mandanten verbreiten. Gib den Verbund unter *Stammdaten → Zugriff* frei. Verwendet die Vorlage eigene Kataloge, die es im Ziel-Mandanten noch nicht gibt, legt Basalt sie dort an; das dürfen nur ISB, Beratung und Administration.

**Neuere Version der Vorlage:** Erhält die Vorlage, aus der ein Verbund angelegt wurde, eine höhere Version, zeigt die Übersicht des abgeleiteten Verbunds einen Hinweis; *Vorschau anzeigen* nennt, was hinzukäme. Das gilt für mitgelieferte Vorlagen, für gekennzeichnete Musterverbünde im selben Mandanten und für Musterverbünde aus einem anderen Mandanten. *Neue Inhalte übernehmen* ergänzt Zielobjekte und Beziehungen, die in der Vorlage neu sind (erkannt an Typ und Name), und Modellierungsentscheidungen (Ausnahmen, nicht relevante Bausteine), die der Verbund noch nicht hat – mit der Begründung „Aus Vorlage übernommen – Begründung prüfen und anpassen“. Nichts wird gelöscht oder überschrieben, eigene Ergänzungen und Entscheidungen bleiben. Basalt folgt genau dem Musterverbund, aus dem der Verbund angelegt wurde – eine andere Vorlage mit gleichem Titel zählt nicht. Übernommen wird die Version, die die Vorschau gezeigt hat; hat sich die Vorlage inzwischen geändert, lädst du die Vorschau neu. Schutzbedarf, Beschreibungen und Beziehungen wie „verantwortlich für“ übernimmst du bei Bedarf von Hand (die Vorschau nennt solche Beziehungen).

Bei einer Vorlage aus einem **anderen Mandanten** bleibt deren Name verborgen; den Hinweis sieht nur, wer die Vorlage dort vollständig lesen darf (etwa die Beratung, die beide Mandanten betreut). Der Quell-Mandant vermerkt jede Übernahme als Weitergabe.

### Vorlagen und IT-Grundschutz-Profile

Die Auswahl zeigt drei Arten von Quellen, in dieser Reihenfolge:

1. **Mitgeliefert:** Vorlagen, die mit Basalt kommen, darunter das IT-Grundschutz-Profil „Basis-Absicherung Kommunalverwaltung“ (Referenzarchitektur mit 37 Zielobjekten und Baustein-Zuordnung nach Kompendium 2023; setzt den importierten Kompendium-Katalog voraus). Sie enthalten keine Kundendaten und werden vollständig übernommen. Abhängigkeiten und Schutzbedarf legt das Profil nicht fest – die ergänzt du nach der Übernahme.
2. **Gekennzeichnete Vorlagen (★)** deiner Mandanten: In den *Stammdaten* unter **Vorlage & Herkunft** kennzeichnen ISB, Beratung und Administration einen Verbund als Vorlage – mit Titel, Herausgeber, Version, Branche, Quelle und Hinweis. Mit der Branche (etwa „Handwerk“ oder „Öffentliche Verwaltung“) filterst du die Auswahl, wenn du viele Vorlagen pflegst. Kennzeichne nur Verbünde ohne Kundendaten, etwa einen Musterverbund in einem eigenen Mandanten der Beratung. Hast du einen Verbund versehentlich gekennzeichnet oder sind die Angaben falsch, wähle ihn in der Auswahl aus: Unter den Angaben stehen **Angaben bearbeiten** (öffnet die Stammdaten) und **Kennzeichnung entfernen**. Entfernen nimmt nur die Kennzeichnung weg, der Verbund selbst bleibt erhalten. Eine importierte Vorlage, die du gar nicht brauchst, löschst du wie jeden Verbund.
3. **Alle anderen Verbünde**, die du vollständig lesen darfst.

**Vorlage importieren (JSON):** Im Dialog lädst du eine Vorlagen-Datei hoch – ein Basalt-Archiv mit einem Block `vorlage` (Aufbau: `docs/beispiele/README.md`). Sie wird als gekennzeichnete Vorlage im aktuellen Mandanten angelegt. Eine exportierte Vorlage behält ihre Kennzeichnung beim erneuten Import.

**Herkunft:** Jeder aus einer Vorlage angelegte Verbund zeigt in den Stammdaten „Basiert auf …“ mit Version, Herausgeber und Quelle – so, wie BSI 200-2 es für die Anwendung eines IT-Grundschutz-Profils verlangt. Abweichungen dokumentierst du in der Modellierung als Ausnahme oder Baustein-Entscheidung. Stammt die Vorlage aus einem anderen Mandanten und ist nicht gekennzeichnet, steht dort nur „Verbund aus einem anderen Mandanten“, damit kein Kundenname im Ziel-Mandanten erscheint.

Die **Vorschau** zeigt vor dem Anlegen, wie viele Objekte, Beziehungen und Entscheidungen übernommen werden und wie die Kataloge zugeordnet werden. Jede Übernahme steht im Änderungsprotokoll des neuen Verbunds (Grund „Neuer Verbund aus Vorlage“, ohne den Quell-Kunden zu nennen) und als Sicherheitsereignis `verbund_aus_vorlage` im Log des Betriebs, mit Quell-Mandant und Quell-Verbund. Der Quell-Mandant vermerkt jede Verwendung als **Weitergabe** in seinem Änderungsprotokoll (ob in einen anderen Mandanten, mit welchem Umfang, durch wen) – ohne den anderen Kunden zu nennen. Ebenso erscheint dort jeder Export des ganzen Verbunds (Basalt-Archiv, OSCAL).

## Übersicht

Bei IT-Grundschutz-Verbünden zeigt die Übersicht das Vorgehen nach 200-2 als Säulenband: Eine volle Säule ist erledigt, eine halb gefüllte in Arbeit, eine schraffierte offen. Die Schritte bauen aufeinander auf: Ein Schritt gilt erst als erledigt, wenn alle vorherigen erledigt sind. Jede Säule führt zum jeweiligen Schritt. Darunter steht der **Bestand** an Zielobjekten je Kategorie und an Beziehungen.

## Stammdaten & Historie

Name, Vorgehensweise und Beschreibung ändern; jede Änderung erscheint in der Historie und lässt sich dort wiederherstellen.

Die Vorgehensweise folgt den Katalogen. Mit einem IT-Grundschutz-Katalog wählst du Basis-, Standard- oder Kern-Absicherung:
- **Basis:** nur MUSS-Anforderungen.
- **Standard und Kern:** alle Basis- und Standard-Anforderungen. Anforderungen für erhöhten Schutzbedarf kommen nur bei Zielobjekten mit entsprechendem Schutzbedarf hinzu.
- **Kern-Absicherung:** Du grenzt den Verbund bewusst auf die Kronjuwelen und ihre Abhängigkeiten ein.

Ordnest du nur Kataloge anderer Regelwerke zu, wird der Verbund automatisch „Ohne IT-Grundschutz“ geführt. Kommt ein Grundschutz-Katalog hinzu, gilt wieder die Standard-Absicherung.

## Stände festhalten und vergleichen

*Stammdaten & Historie → Stände*: **Stand festhalten** speichert den ganzen Informationsverbund, wie er gerade ist, etwa „Stand Zertifizierungsaudit 2027“. Das geht auch direkt aus einem Audit. Ein Stand ist unveränderlich; seine Prüfsumme steht in der Hash-Kette des Änderungsprotokolls (und damit in einem Zeitstempel, wenn der Betrieb einen Zeitstempeldienst eingerichtet hat).

- **Mit heute vergleichen** oder zwei Stände gegeneinander: Kennzahlen mit Veränderung (Umsetzungsgrad, nicht umgesetzte MUSS-Anforderungen, Risiken, offene Audit-Feststellungen) und die Änderungen an Zielobjekten, Schutzbedarf, Umsetzung und Risiken. Der Vergleich lässt sich als PDF, Word, Excel oder CSV exportieren.
- **Archiv** lädt den Stand als Basalt-Archiv herunter; die Prüfsumme der Datei entspricht der im Änderungsprotokoll. Über *Import* wird daraus bei Bedarf ein eigener Verbund.
- Die **Management Summary** zeigt die Entwicklung seit dem letzten Stand.

Stände sehen und anlegen nur Personen mit Zugriff auf den ganzen Verbund (alle Regelwerke), denn ein Stand enthält alles. Sie gehen mit dem Verbund; die Löschvorschau nennt ihre Anzahl. Nachweisdateien selbst sind nicht Teil eines Stands.

## Löschen

*Stammdaten & Historie → Löschen*: Der Dialog zeigt, was mitgelöscht wird (Zielobjekte, Beziehungen, Umsetzungsstände, Risiken). Zur Bestätigung gibst du den Namen ein, optional einen Grund. Jede Löschung steht im Änderungsprotokoll; eigene Kataloge bleiben erhalten. Nur ISB und Administration dürfen löschen.

## Zugriff

„Zugriff beschränken“ beim Anlegen (Voreinstellung) macht den Verbund nur für dich sowie ISB, Administration und Auditoren sichtbar. Weitere Personen oder ganze **Gruppen** trägst du in den **Stammdaten** unter „Zugriff“ ein, mit „lesen“ oder „bearbeiten“. Unter „Regelwerke“ beschränkst du einen Eintrag auf einzelne Regelwerke, etwa nur TISAX für das Werksteam oder nur ISO 27001 für den Zertifizierungsauditor. Mit **„Gültig bis“** befristest du einen Eintrag, etwa für einen externen Prüfer bis zum Ende des Audits: Der Zugriff gilt einschließlich dieses Tages und endet danach automatisch. Die Datenbank setzt das durch, nicht nur die Oberfläche. Abgelaufene Einträge bleiben zur Nachvollziehbarkeit sichtbar (Kennzeichen „abgelaufen“), gewähren aber nichts mehr und tauchen in „Personen & Rechte“ und im Access Review nicht mehr auf. Zwei Wochen vor dem Ende erinnert die E-Mail-Erinnerung (sofern eingeschaltet, also täglich oder wöchentlich) ISB und Administration sowie die betroffene Person (bei Gruppen nur ISB und Administration). Ein Schloss-Symbol neben dem Namen zeigt beschränkte Verbünde. Einzelheiten stehen in [Rollen](../rollen.md).

## Mehrere Kunden (Mandanten)

Arbeitest du für mehrere Kunden, wählst du den Mandanten oben in der Kopfzeile. Deine Rolle kann je Kunde verschieden sein, zum Beispiel Berater bei einem Kunden und ISB bei einem anderen.

Das **Mandanten-Portfolio** (Navigation *Mandanten*) zeigt alle deine Kunden auf einen Blick:
- Kennzahlen über alle Kunden: durchschnittlicher Umsetzungsgrad, Risiken über der Akzeptanzgrenze, überfällige Maßnahmen, offene Freigaben
- je Kunde: deine Rollen, Zahl der Verbünde, Umsetzungsgrad, Risiken, überfällige Maßnahmen, Freigaben und das nächste Audit
- **Termine und Fristen**: Audits und Maßnahmentermine aller Kunden, wahlweise die nächsten 90 Tage oder alle. Ein Klick wechselt in den Kunden und öffnet das Audit bzw. den Grundschutz-Check.
- **Termine als Kalender (.ics)**: lädt alle datierten Termine als Kalenderdatei für Outlook, Thunderbird oder Apple Kalender.
- **Management-Report** (PDF, Word oder Excel): Kennzahlen, eine Zeile je Kunde und alle Termine und Fristen in einem Dokument, etwa für die Geschäftsführung der Beratung. Er ist als „Vertraulich“ eingestuft, weil er mehrere Kunden nebeneinander nennt; gib ihn nicht an einzelne Kunden weiter.

Kennzahlen siehst du nur für Kunden, in denen du mindestens Leserechte hast. Jeder Kunde wird getrennt mit deinen dortigen Rechten gelesen, beschränkte Verbünde zählen also nur mit, wenn du sie sehen darfst.
