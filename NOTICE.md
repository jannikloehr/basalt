# Hinweise zu Urheberrecht und Lizenzen

Basalt – Open-Source-ISMS für BSI IT-Grundschutz
Copyright © 2026 Jannik Löhr und die Mitwirkenden

Der Programmcode von Basalt steht unter der [GNU Affero General Public License 3.0](LICENSE). Beiträge werden nach dem Developer Certificate of Origin unter derselben Lizenz aufgenommen ([CONTRIBUTING.md](CONTRIBUTING.md)).

Basalt enthält Inhalte und Software Dritter. Sie stehen unter ihren eigenen Lizenzen, nicht unter der AGPL; diese Seite führt sie auf. Die Lizenzhinweise neben den Dateien gehen vor.

## Mitgelieferte Daten

| Pfad | Inhalt | Rechteinhaber | Lizenz | Bearbeitung |
|---|---|---|---|---|
| `backend/catalogs/bsi/` | Grundschutz++ sowie die Zuordnungen IT-Grundschutz-Kompendium 2023 → Grundschutz++ und ISO/IEC 27001 Anhang A → Grundschutz++, aus der [Stand-der-Technik-Bibliothek](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek) (Commit `685defc`) | Bundesamt für Sicherheit in der Informationstechnik (BSI) | [CC BY-SA 4.0](backend/catalogs/bsi/LICENSE) | unverändert, nur umbenannt ([Hinweise](backend/catalogs/bsi/README.md)) |
| `backend/catalogs/owasp/` | OWASP AI Security Verification Standard (AISVS) 1.01 | OWASP Foundation | [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) | nach OSCAL umgesetzt, Kurztitel abgeleitet, Texte unverändert; die Fassung steht unter derselben Lizenz ([Hinweise](backend/catalogs/owasp/README.md)) |
| `backend/catalogs/vorlagen/profil-kommunalverwaltung-basis.basalt.json` | IT-Grundschutz-Profil „Basis-Absicherung Kommunalverwaltung“, Version 4.0 (2023) | Arbeitsgruppe kommunale Basis-Absicherung (AG koBA) der kommunalen Spitzenverbände | [CC BY-SA 3.0 DE](https://creativecommons.org/licenses/by-sa/3.0/de/) | nur Referenzarchitektur und Baustein-Zuordnung übernommen; die Vorlage steht unter derselben Lizenz ([Hinweise](backend/catalogs/vorlagen/README.md)) |
| `backend/catalogs/eu/` | Pflichten aus NIS2 (Richtlinie (EU) 2022/2555) und DORA (Verordnung (EU) 2022/2554) | Europäische Union | Wiederverwendung nach [Beschluss 2011/833/EU](https://eur-lex.europa.eu/eli/dec/2011/833/oj) | eigene, verkürzte Zusammenfassungen mit Artikelbezug; maßgeblich ist der amtliche Wortlaut ([Hinweise](backend/catalogs/eu/README.md)) |

Die Titel der elementaren Gefährdungen (G 0.1 bis G 0.47) werden als Bezeichnungen aus dem IT-Grundschutz-Kompendium des BSI zitiert, die englischen Titel aus dem „Threats Catalogue – Elementary Threats“ des BSI. Maßgeblich sind die deutschen Titel des BSI.

**Nicht mitgeliefert** werden das IT-Grundschutz-Kompendium, die Kreuzreferenztabellen und die übrigen IT-Grundschutz-Profile. Sie unterliegen den [Nutzungsbedingungen des BSI](https://www.bsi.bund.de/DE/Service/Nutzungsbedingungen/Nutzungsbedingungen_node.html) oder den Rechten ihrer Herausgeber. Wer sie nutzt, lädt sie selbst beim BSI herunter und importiert sie.

Die Beispiele unter `docs/beispiele/` und die Vorlage `beispiel-handwerk.basalt.json` sind eigene Inhalte von Basalt und stehen unter der AGPL.

## Schriften

Die Web-Oberfläche enthält folgende Schriften, jeweils unter der [SIL Open Font License 1.1](https://openfontlicense.org/), eingebunden über die Pakete von [Fontsource](https://fontsource.org/):

| Schrift | Rechteinhaber |
|---|---|
| Atkinson Hyperlegible Next und Atkinson Hyperlegible Mono | Braille Institute of America |
| IBM Plex Sans und IBM Plex Mono | IBM Corp. |
| Lexend | The Lexend Project Authors |

## Software in den Images

**API (`ghcr.io/jannikloehr/api`):** Go-Module unter MIT-, BSD- und Apache-2.0-Lizenz, unter anderem chi, pgx, goose, go-oidc, go-jose, excelize, OpenTelemetry und das MCP-SDK für Go; die vollständige Liste steht in `backend/go.mod` und `backend/go.sum`. Basis-Image: [distroless/static](https://github.com/GoogleContainerTools/distroless) (Apache-2.0, mit den Debian-Paketen und deren Lizenzen).

**Web (`ghcr.io/jannikloehr/web`):** npm-Pakete unter MIT-, Apache-2.0-, ISC-, BSD-, OFL-1.1-, 0BSD-, CC0- und Unlicense-Lizenz, unter anderem React, Mantine, TanStack Router und Query, React Flow, i18next und oidc-client-ts; die vollständige Liste steht in `web/package-lock.json`. Basis-Image: [nginx-unprivileged](https://github.com/nginxinc/docker-nginx-unprivileged) (nginx unter der 2-Klausel-BSD-Lizenz, Alpine Linux mit den Lizenzen seiner Pakete).

Jedes Image eines Releases trägt eine SBOM im SPDX-Format mit allen enthaltenen Paketen und ihren Lizenzen ([SECURITY.md](SECURITY.md#signierte-artefakte)).

Keycloak, PostgreSQL, Gotenberg und Mailpit laufen als eigene Dienste neben Basalt und sind nicht Teil des Programmcodes; für sie gelten ihre eigenen Lizenzen.

## Namen und Marken

IT-Grundschutz, verinice, ISO/IEC 27001, TISAX, OSCAL, Kubernetes und weitere Namen gehören ihren Inhabern. Basalt nennt sie nur, um Methodik und Austauschformate zu beschreiben. Basalt ist kein Produkt des BSI und wird vom BSI weder geprüft noch empfohlen; es steht in keiner Verbindung zu den genannten Herstellern.
