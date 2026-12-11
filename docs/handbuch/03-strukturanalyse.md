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

## Netzplan

**Netzplan** erzeugt den bereinigten Netzplan aus der Strukturanalyse: Netze sind Bereiche, Systeme liegen im angebundenen Netz, gleichartige Komponenten erscheinen als Gruppe. Zone eines Netzes (intern, DMZ, extern) und Merkmale von Verbindungen (Protokoll, verschlüsselt, Außenverbindung) pflegst du direkt dort. Export als SVG oder draw.io; der Report „Bereinigter Netzplan“ enthält zusätzlich eine Vollständigkeitsprüfung.
