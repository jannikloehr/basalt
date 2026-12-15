# Dokumentation

Basalt ist ein Open-Source-ISMS nach BSI IT-Grundschutz (200-2, 200-3, 200-4) mit Grundschutz++, NIS2, DORA, ISO/IEC 27001 und TISAX.

## Für Anwenderinnen und Anwender

Das Benutzerhandbuch ist auch in Basalt selbst enthalten: **Hilfe** unten in der Navigation oder im Benutzermenü. Es wird beim Build aus diesen Dateien erzeugt und passt damit immer zur installierten Version.

| Kapitel | Inhalt |
|---|---|
| [1 Einstieg](handbuch/01-einstieg.md) | Anmeldung, Aufbau der Oberfläche, Sprache, Darstellung & Barrierefreiheit |
| [2 Informationsverbund](handbuch/02-informationsverbund.md) | Anlegen mit Regelwerken, Vorgehensweise, Stammdaten, Löschen |
| [3 Strukturanalyse](handbuch/03-strukturanalyse.md) | Zielobjekte, Gruppen, Abhängigkeiten, Netzplan |
| [4 Schutzbedarf](handbuch/04-schutzbedarf.md) | Feststellung, Vererbung, Kumulations- und Verteilungseffekt |
| [5 Modellierung & Check](handbuch/05-modellierung-check.md) | Kataloge wählen, automatische Modellierung, Umsetzungsstand |
| [6 Risikoanalyse](handbuch/06-risikoanalyse.md) | Bedarf, Gefährdungen, Bewertung, Behandlung (BSI 200-3) |
| [7 BCM](handbuch/07-bcm.md) | Business-Impact-Analyse, RTO/RPO, Wiederanlauf (BSI 200-4) |
| [8 Weitere Regelwerke](handbuch/08-regelwerke.md) | ISO 27001 (SoA), TISAX, NIS2-Betroffenheit, DORA |
| [9 Reports & Export](handbuch/09-reports-export.md) | Reports, Branding, Archiv, OSCAL |
| [10 Import](handbuch/10-import.md) | verinice, verinice.veo, OSCAL, eigene Kataloge und Gefährdungslisten |
| [11 Kataloge & Gefährdungen](handbuch/11-kataloge-gefaehrdungen.md) | Kataloge, Zuordnungen, Kreuzreferenzen, Gefährdungen |
| [14 Personen & Rechte](handbuch/14-personen-rechte.md) | Wer darf was, Herkunft der Rechte, Access Reviews |
| [15 Sicherheitsvorfälle](handbuch/15-sicherheitsvorfaelle.md) | Vorfälle erfassen, Erheblichkeit, Meldefristen nach § 32 BSIG und Art. 33 DSGVO, Meldungen |
| [16 Schnittstellen](handbuch/16-schnittstellen.md) | API-Tokens für CMDB, Ticketsystem und Skripte; Webhooks bei Änderungen |
| [Beispieldateien](beispiele/README.md) | eigener Katalog, Gefährdungsliste und Musterverbund als JSON zum Anpassen |
| [12 Änderungsprotokoll](handbuch/12-aenderungsprotokoll.md) | Nachvollziehbarkeit, Wiederherstellen, Integritätsprüfung |
| [Rollen](rollen.md) | Wer darf was: ISB, Bearbeitung, Berater, Auditor, Lesen, Administration |
| [13 Audits](handbuch/13-audits.md) | Audits planen, Stichprobe, Vorbereitungsstand, Feststellungen, Checkliste |
| [Methodik-Check](handbuch/05-modellierung-check.md#methodik-check) | Prüfung der Vorgehensweise vor dem Audit |
| [English user guide](en/user-guide.md) | Short guide and glossary in English |

## Für Betrieb und Sicherheit

- [Installation auf Kubernetes](kubernetes.md) – Schritt für Schritt bei einem beliebigen Anbieter (AKS, EKS, GKE, STACKIT, IONOS …)
- [Basalt auf AKS](aks.md) – Azure: Gateway API, Flexible Server, Key Vault, Keycloak mit Entra ID
- [Betriebshandbuch](betrieb.md) – Datenbank, Keycloak, Kommunikationsmatrix, Backup, Updates, Wartungsbefehle
- [Sicherheitskonzept](security/README.md) – Bedrohungsmodell, Härtung, Mandantentrennung
- [Löschkonzept](loeschkonzept.md) – Aufbewahrung, Archivierung, Mandanten-Offboarding
- [MCP-Schnittstelle](mcp.md) – lesender Zugriff für KI-Assistenten
- [Barrierefreiheit](barrierefreiheit.md) – Stand, Prüfverfahren, bekannte Einschränkungen
- [Performance](performance.md) – eingebaute Optimierungen, Messwerte, Stellschrauben
- Importformate: [verinice VNA](import/verinice-vna.md), [verinice.veo](import/verinice-veo.md)

## Für die Entwicklung

- [README](../README.md) – Schnellstart, Architektur, Tests
- [Ausblick](../README.md#ausblick) – zurückgestellte und offene Punkte
- [Änderungen](../CHANGELOG.md) – je Version
