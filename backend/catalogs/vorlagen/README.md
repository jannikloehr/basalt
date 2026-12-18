# Mitgelieferte Vorlagen

Jede Datei `*.grisma.json` ist ein Grisma-Archiv mit einem Block `vorlage` (Titel, Herausgeber, Version, Quelle, Hinweis). Grisma bietet sie unter *Informationsverbünde → Aus Vorlage* als „Mitgeliefert“ an.

Vorlagen aus IT-Grundschutz-Profilen enthalten nur die **Struktur** des Profils: Zielobjekt-Arten, Abhängigkeiten, Kataloge und Vorgehensweise sowie die im Profil genannten Schutzbedarfsannahmen. Texte aus den Profilen werden nicht übernommen; die Quelle (Herausgeber, Version, Link) steht in jeder Vorlage und in jedem daraus angelegten Verbund.

Format und Felder: [docs/beispiele/README.md](../../../docs/beispiele/README.md).

## Enthaltene Vorlagen

| Datei | Quelle | Lizenz |
|---|---|---|
| `beispiel-handwerk.grisma.json` | Beispiel aus `docs/beispiele` | wie Grisma |
| `profil-kommunalverwaltung-basis.grisma.json` | IT-Grundschutz-Profil „Basis-Absicherung Kommunalverwaltung“, Version 4.0 (13.11.2023), Arbeitsgruppe kommunale Basis-Absicherung (AG koBA) der kommunalen Spitzenverbände, veröffentlicht vom BSI | **CC BY-SA 3.0 DE**, © AG koBA. Bearbeitet: nur Referenzarchitektur und Baustein-Zuordnung übernommen, erzeugt mit `profil_koba_konvertieren.py`. Die Vorlage steht unter derselben Lizenz. |

## Weitere Profile

Die IT-Grundschutz-Profile auf der Seite des BSI stammen von verschiedenen Herausgebern. Vor dem Übernehmen eines Profils die Lizenz im Dokument prüfen (Abschnitt „Formalien“ oder „Urheberrecht“): Nur Profile mit einer Lizenz, die Bearbeitung und Weitergabe erlaubt (z. B. CC BY-SA), kommen hierher. Für andere Profile kann jede Beratung die Vorlage für sich selbst anlegen (*Stammdaten → Vorlage & Herkunft*) – ohne sie mit Grisma weiterzugeben.

**Stand der Prüfung (14.12.2026):** Die Profilliste des BSI umfasst 28 weitere Profile (u. a. Hochschulen/ZKI, Chemie/NAMUR, Papierfabriken/VDP, Reedereien/VHT, Leitstellen, 5G-Campusnetze, Weltrauminfrastrukturen, UAS). Weder die Profilseiten noch die Liste nennen eine offene Lizenz. Die [Nutzungsbedingungen des BSI](https://www.bsi.bund.de/DE/Service/Nutzungsbedingungen/Nutzungsbedingungen_node.html) erlauben Änderungen von IT-Grundschutz-Downloads nur zur Umsetzung interner Sicherheitsmaßnahmen und verlangen für kommerzielle Nutzung eine Lizenzvereinbarung; für Profile von Verbänden gelten zudem deren Rechte. Diese Profile werden deshalb nicht mitgeliefert. Wer eines als Vorlage bereitstellen möchte, klärt die Rechte mit dem Herausgeber bzw. über it-grundschutz@bsi.bund.de und trägt das Ergebnis hier ein.
