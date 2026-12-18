# 10 Import

*Import* (ISB/Administration). Jeder Import zeigt zuerst eine **Vorschau** (Probelauf) und speichert erst nach Bestätigung – in einer Transaktion und protokolliert.

| Quelle | Was übernommen wird |
|---|---|
| verinice (VNA) | Zielobjekte, Abhängigkeiten, Schutzbedarf, modellierte Bausteine, Umsetzungsstand, eigene Gefährdungen (z. B. KI-Gefährdungen) und Risikobewertungen – [Details](../import/verinice-vna.md) |
| verinice.veo | je Informationsverbund zusätzlich Risiken (JSON oder ZIP) – [Details](../import/verinice-veo.md) |
| OSCAL SSP | Komponenten als Zielobjekte mit Schutzbedarf, Umsetzung je Komponente |
| Zielobjekte aus CMDB, Inventar, Netzwerkscan | CSV oder Excel in einen bestehenden Verbund, *Strukturanalyse → Importieren* (Kapitel 3) |
| Eigene Bausteine / Kataloge | Excel/CSV nach Vorlage oder OSCAL-Katalog, z. B. A5, AIC4, C5, Maßnahmen aus der Risikoanalyse |
| Grisma-Archiv | ein exportierter Verbund als neuer Verbund |

**Vorhandene Kataloge werden genutzt:** Bausteine und Anforderungen, die es schon gibt (Kompendium, Grundschutz++, eigene Kataloge), werden per Kennung zugeordnet und der Katalog an den Verbund gehängt; nur Unbekanntes landet in einem neuen mandanteneigenen Katalog.

## Eigene Kataloge

Die *Excel-Vorlage* hat die Spalten Kennung, Titel, Text, Modalverb, Sicherheitsniveau, Zielobjekte, Gefährdungen u. a. Die Spalte **Gefährdungen** verknüpft jede Anforderung mit den Gefährdungen, die sie mindert – die Risikoanalyse nutzt sie als Maßnahmen. **Modellierung:** „automatisch“ (über Zielobjekt-Angaben) oder „als Bausteine“ (wie benutzerdefinierte Bausteine in verinice im Check bewusst zuordnen).

Bringt ein Katalog **eigene Gefährdungen** mit (OSCAL-Klasse `threat` bzw. ein Blatt „Gefährdungen“ in Excel), entsteht dazu eine Gefährdungsliste, die zum Katalog gehört und mit ihm gelöscht wird.

**Exportieren:** Eigene Kataloge lassen sich im Katalog oben rechts *als Excel* (im Layout der Import-Vorlage, zum Bearbeiten und erneuten Import als neue Version) oder *als OSCAL* (Katalog nach OSCAL 1.1.3, für andere GRC-Werkzeuge) exportieren. Der OSCAL-Export lässt sich wieder importieren; Kennungen, die keine gültigen OSCAL-IDs sind (z. B. „1.2.A1“), bleiben dabei erhalten. Mitgelieferte Kataloge stehen unter der Lizenz ihres Herausgebers und werden nicht exportiert.

## Berater-Bibliothek

Pflegst du eigene Kataloge (etwa Bausteine deiner Beratung oder eine KI-Gefährdungsliste) in einem Mandanten, kannst du sie in jeden anderen deiner Mandanten übernehmen: *Import → Eigene Bausteine / Kataloge → Aus der Berater-Bibliothek*. Angeboten werden die eigenen Kataloge aus Mandanten, in denen du **ISB oder Administration** bist – mit Berater- oder Leserechten lassen sich die Kataloge eines Kunden nicht zu einem anderen Kunden tragen. Übernommen wird eine unabhängige Kopie mit Gruppen, Anforderungen und den dazugehörigen eigenen Gefährdungen; als Herkunft steht „Berater-Bibliothek“, der Quell-Mandant wird im Ziel nicht genannt. Titel und Texte des Katalogs werden aber unverändert kopiert – stammt ein Katalog aus einem Kundenprojekt (etwa aus einem verinice-Import mit dem Verbundnamen im Titel), benenne ihn vorher um oder lege eine bereinigte Fassung an. Gibt es Kürzel und Version schon, steht der Katalog als „bereits vorhanden“ da; eine neue Fassung legst du mit einer neuen Version an. Liegt in der Quelle eine **neuere Version** als hier, zeigt die Bibliothek das an („neuere Version (hier: 1.0)“); nach dem Übernehmen führt der Hinweis zur Katalogaktualisierung die Verbünde auf die neue Version. **Zuordnungen** des Katalogs (etwa zu ISO 27001 oder Grundschutz++) werden mitkopiert, soweit es den anderen Katalog hier gibt; Zuordnungen zu weiteren eigenen Katalogen des Quell-Mandanten bleiben zurück.

## Eigene Gefährdungslisten

*Gefährdungen → Eigene Gefährdungsliste importieren*: Excel/CSV mit Kennung, Titel, Text (z. B. KI-spezifische Gefährdungen).
