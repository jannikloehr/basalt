# 5 Modellierung & IT-Grundschutz-Check

## Kataloge wählen

*Modellierung & Check → Kataloge wählen.* Mehrere Kataloge lassen sich kombinieren, z. B. Grundschutz++ mit AIC4 oder A5. Die Auswahl bestimmt auch, welche Bereiche (ISO 27001, TISAX) und Reports angeboten werden.

## Modellierung

Basalt ordnet Anforderungen **automatisch** zu: über die Kategorie des Zielobjekts (z. B. Webserver, Active Directory) und, bei Grundschutz++, über Schutzbedarf und Sicherheitsniveau. Kategorien eines Zielobjekts ergänzt du in dessen Seitenleiste. Hinweise oben auf der Seite zeigen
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

## Methodik-Check

**Methodik-Check** prüft die Vorgehensweise nach BSI 200-2/200-3 auf Vollständigkeit und Schlüssigkeit – von der Strukturanalyse bis zum Realisierungsplan – und zeigt je Schritt eine Ampel mit Fundstellen (z. B. Zielobjekte ohne Beziehung, MUSS-Anforderungen nicht bewertet, Risiken über der Akzeptanzgrenze ohne Behandlung, Maßnahmen ohne Termin). Er ersetzt keine fachliche Prüfung, zeigt aber Lücken vor einem Audit. Der vollständige Befund steht im Report „Methodik-Check“.
