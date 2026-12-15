# 3 Strukturanalyse

Die Strukturanalyse (BSI 200-2, Kap. 8.1) erfasst alles, was zum Informationsverbund gehört, und wie es zusammenhängt.

## Zielobjekte

*Strukturanalyse → Zielobjekt anlegen.* Typen und Kategorien:

| Kategorie | Typen |
|---|---|
| Prozesse & Informationen | Geschäftsprozess, Information |
| Anwendungen | Anwendung |
| IT-, ICS- & IoT-Systeme | IT-System, ICS-System, Gerät / IoT |
| Netze | Netz, Kommunikationsverbindung |
| Infrastruktur | Raum, Gebäude / Standort |
| Personen & Dienstleister | Person / Rolle, Dienstleister |

Gleichartige Objekte erfasst du als **Gruppe mit Anzahl** (z. B. „Windows-Clients Verwaltung, 40“). Kürzel, Verantwortliche und Beschreibung erleichtern Reports und Audits.

## Abhängigkeiten

In der Seitenleiste eines Zielobjekts → *Beziehung hinzufügen*. Basalt bietet nur fachlich sinnvolle Beziehungen an (z. B. *Anwendung läuft auf IT-System*, *IT-System ist angebunden an Netz*, *befindet sich in Raum*). Durchgezogene Kanten sind für die Schutzbedarfsvererbung relevant, gestrichelte informativ. Zyklen werden verhindert.

**Abhängigkeiten** zeigt alle Objekte als Graph; Positionen lassen sich verschieben und speichern.

## Import aus CMDB, Inventar oder Netzwerkscan

*Importieren* (oben rechts) übernimmt Zielobjekte aus einer CSV- oder Excel-Datei in den geöffneten Verbund, etwa einem Export aus i-doit, ServiceNow, dem Inventar oder einem Netzwerkscan. Pflichtspalten sind **Name** und **Typ** (Objekttyp wie „IT-System“, „Anwendung“, „Netz“, „Raum“ oder gängige Bezeichnungen wie „Server“, „Client“, „VLAN“, „Switch“). Optional: **CMDB-ID**, Kürzel, Beschreibung, Anzahl, Verantwortlich sowie **Netz**, **Raum**, **Läuft auf** und **Hängt ab von** – diese Spalten legen die Beziehungen an (mehrere Einträge mit Komma getrennt, Verweis über CMDB-ID, Kürzel oder Name). Bei Geschäftsprozessen wird aus „Hängt ab von“ die Beziehung „nutzt“, bei IT-Systemen aus „Läuft auf“ (virtuelle Maschine auf Host) „hängt ab von“. Beispiel: [struktur-cmdb.csv](../beispiele/struktur-cmdb.csv).

Erst zeigt eine **Vorschau**, was neu angelegt, aktualisiert oder übersprungen würde; übernommen wird erst danach. Vorhandene Zielobjekte erkennt Basalt an der CMDB-ID, am Kürzel oder an Name und Typ – ein erneuter Import aktualisiert also, statt Doppelte anzulegen; leere Zellen ändern nichts. **Basalt löscht nichts:** Zielobjekte aus einem früheren Import, die in der Datei fehlen, werden nur aufgeführt. Beziehungen, die einen Zyklus bilden würden oder für die Objekttypen nicht vorgesehen sind, legt Basalt nicht an und nennt sie. Zusätzlich gibt es die Spalte **Kommuniziert mit** (Kommunikationsverbindungen im Netzplan).

**Netzplan aus draw.io:** Statt einer Tabelle nimmt *Importieren* auch eine draw.io-Datei (`.drawio`, auch komprimiert gespeichert). Formen werden Zielobjekte, Container (Swimlanes, Gruppen) und Wolken Netze; was in einem Container liegt, ist an dieses Netz angebunden; Linien zwischen Systemen werden „kommuniziert mit“. Den Typ leitet Basalt aus der Form ab (Server, Client, Firewall, Switch, Drucker …); Formen ohne erkennbaren Typ werden IT-Systeme und in der Vorschau genannt, Textfelder übersprungen. Gelesen wird die erste Seite. Ein aus Basalt exportierter Netzplan kommt genau zurück (Objekte werden an ihrer ID erkannt), etwa nachdem du ihn in draw.io ergänzt hast – auch in einen anderen Verbund. Benennst du eine Form in draw.io um, übernimmt Basalt den neuen Namen; eine kopierte Form wird ein neues Objekt. Protokoll und Verschlüsselung der Verbindungen pflegst du danach im Netzplan. **Visio** (`.vsdx`) liest Basalt direkt: Den Typ nimmt es aus dem Master der Form (Server, Firewall, Router, PC, Wolke …), Visio-Container werden Netze mit den Formen, die darin liegen, Verbinder werden Linien; einfache Gruppen werden aufgelöst, Hintergrundseiten übersprungen. Das ältere Format `.vsd` speicherst du vorher in Visio als `.vsdx`.

Je Datei höchstens 5.000 Zeilen; größere Bestände teilst du auf (z. B. je Standort). Für einen regelmäßigen Abgleich ohne Datei eignet sich ein API-Token (Kapitel 16).

## Netzplan

**Netzplan** erzeugt den bereinigten Netzplan aus der Strukturanalyse: Netze sind Bereiche, Systeme liegen im angebundenen Netz, gleichartige Komponenten erscheinen als Gruppe. Zone eines Netzes (intern, DMZ, extern) und Merkmale von Verbindungen (Protokoll, verschlüsselt, Außenverbindung) pflegst du direkt dort. Export als SVG oder draw.io; der Report „Bereinigter Netzplan“ und das Referenzdokument A.1 enthalten ihn mit Kommunikationsverbindungen und Vollständigkeitsprüfung.

**Ausschnitt je Geschäftsprozess:** Über die Auswahl oben zeigt der Netzplan nur, wovon ein Geschäftsprozess (oder eine Anwendung) abhängt – entlang derselben Beziehungen wie bei der Schutzbedarfsvererbung („nutzt“, „läuft auf“, „ist angebunden an“ …) –, dazu die Netze dieser Systeme und die Verbindungen dazwischen. Das hilft bei großen Verbünden, bei der Stichprobe im Audit und in Gesprächen mit der Fachseite. Exporte (draw.io, SVG) übernehmen den Ausschnitt; das Layout bearbeitest du im ganzen Verbund.
