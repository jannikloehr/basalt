# Sicherheitsrichtlinie

## Schwachstellen melden

Bitte melde Sicherheitslücken **nicht** über öffentliche Issues, sondern vertraulich über GitHub: im Repository unter **Security → Report a vulnerability** ([direkt zum Formular](https://github.com/jannikloehr/basalt/security/advisories/new)). Die Meldung sehen nur die Maintainer. Hilfreich sind:

- betroffene Version bzw. Commit
- Beschreibung, Auswirkung und Schritte zur Reproduktion
- ggf. Vorschlag zur Behebung

Wir bestätigen den Eingang innerhalb von 3 Werktagen und stimmen den Veröffentlichungszeitpunkt mit dir ab (Coordinated Disclosure, in der Regel ≤ 90 Tage).

## Unterstützte Versionen

Sicherheitsupdates gibt es für die jeweils aktuelle Minor-Version. Nach Version 1.0 kommen LTS-Versionen hinzu.

## Signierte Artefakte

Container-Images und das Helm-Chart werden ab Version 1.0 per cosign (keyless) signiert und mit SBOM und Build-Provenance ausgeliefert:

```sh
cosign verify ghcr.io/jannikloehr/api@sha256:<digest> \
  --certificate-identity-regexp 'https://github.com/jannikloehr/basalt/.github/workflows/release.yml@refs/tags/v.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Einzelheiten zur Härtung stehen in [docs/security/README.md](docs/security/README.md).
