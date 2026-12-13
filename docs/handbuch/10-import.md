# 10 Import

*Import* (ISB/Administration). Jeder Import zeigt zuerst eine **Vorschau** (Probelauf) und speichert erst nach Bestätigung – in einer Transaktion und protokolliert.

| Quelle | Was übernommen wird |
|---|---|
| verinice (VNA) | Zielobjekte, Abhängigkeiten, Schutzbedarf, modellierte Bausteine, Umsetzungsstand, eigene Gefährdungen (z. B. KI-Gefährdungen) und Risikobewertungen – [Details](../import/verinice-vna.md) |
| verinice.veo | je Informationsverbund zusätzlich Risiken (JSON oder ZIP) – [Details](../import/verinice-veo.md) |
| OSCAL SSP | Komponenten als Zielobjekte mit Schutzbedarf, Umsetzung je Komponente |
| Eigene Bausteine / Kataloge | Excel/CSV nach Vorlage oder OSCAL-Katalog, z. B. A5, AIC4, C5, Maßnahmen aus der Risikoanalyse |
| Basalt-Archiv | ein exportierter Verbund als neuer Verbund |

**Vorhandene Kataloge werden genutzt:** Bausteine und Anforderungen, die es schon gibt (Kompendium, Grundschutz++, eigene Kataloge), werden per Kennung zugeordnet und der Katalog an den Verbund gehängt; nur Unbekanntes landet in einem neuen mandanteneigenen Katalog.

## Eigene Kataloge

Die *Excel-Vorlage* hat die Spalten Kennung, Titel, Text, Modalverb, Sicherheitsniveau, Zielobjekte, Gefährdungen u. a. Die Spalte **Gefährdungen** verknüpft jede Anforderung mit den Gefährdungen, die sie mindert – die Risikoanalyse nutzt sie als Maßnahmen. **Modellierung:** „automatisch“ (über Zielobjekt-Angaben) oder „als Bausteine“ (wie benutzerdefinierte Bausteine in verinice im Check bewusst zuordnen).

Bringt ein Katalog **eigene Gefährdungen** mit (OSCAL-Klasse `threat` bzw. ein Blatt „Gefährdungen“ in Excel), entsteht dazu eine Gefährdungsliste, die zum Katalog gehört und mit ihm gelöscht wird.

## Eigene Gefährdungslisten

*Gefährdungen → Eigene Gefährdungsliste importieren*: Excel/CSV mit Kennung, Titel, Text (z. B. KI-spezifische Gefährdungen).
