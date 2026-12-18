# Mitmachen

Danke, dass du Grisma verbessern willst. Fehlerberichte, Verbesserungsvorschläge, Übersetzungen und Code sind willkommen.

## Bevor du loslegst

- **Sicherheitslücken** bitte nie als Issue melden, sondern vertraulich ([SECURITY.md](SECURITY.md)).
- **Fehler und Wünsche** als Issue mit der passenden Vorlage. Für größere Änderungen erst ein Issue eröffnen und den Ansatz abstimmen, bevor du Zeit in Code steckst.
- **Methodik:** Grisma soll BSI 200-2, 200-3 und 200-4 korrekt abbilden. Ein Vorschlag, der vom Standard abweicht, braucht eine Begründung mit Fundstelle.

## Entwicklungsumgebung

Die Einrichtung steht im [README](README.md#architektur) unter *Entwicklung*. Kurz:

```sh
docker compose -f deploy/compose/docker-compose.yml up postgres keycloak
cd backend && go test ./...
cd web && npm install && npm run dev
```

Integrationstests laufen gegen ein echtes PostgreSQL (`GRC_TEST_ADMIN_URL`), die Tests der Benutzerverwaltung zusätzlich gegen Keycloak (`GRC_TEST_KEYCLOAK_URL=http://localhost:8180`).

## Pull Requests

- Ein Pull Request behandelt ein Thema. Tests gehören dazu, bei Datenbankänderungen eine neue Migration (bestehende Migrationen werden nie geändert).
- Nach Änderungen an Abfragen oder Migrationen `sqlc generate` ausführen und das Ergebnis mit einchecken.
- Neue Texte in der Oberfläche brauchen die englische Übersetzung in `web/src/locales/en/`; `python3 scripts/i18n_pruefen.py` im Ordner `web` prüft das.
- Nutzerseitige Änderungen kommen in den [CHANGELOG](CHANGELOG.md), oben in einen Abschnitt *Unveröffentlicht*.
- Die CI muss grün sein: Tests, `gofmt` und `go vet`, Typprüfung und Build, Übersetzungen, Schwachstellenprüfung.

### Sprache

Oberfläche, Handbuch und Commit-Nachrichten sind deutsch, Code-Kommentare englisch. Fachbegriffe folgen dem BSI (Informationsverbund, Zielobjekt, Baustein, Anforderung).

## Developer Certificate of Origin

Grisma steht unter der [AGPL-3.0](LICENSE). Beiträge werden unter derselben Lizenz aufgenommen. Mit jedem Commit bestätigst du das [Developer Certificate of Origin 1.1](https://developercertificate.org/): dass du den Beitrag selbst geschrieben hast oder ihn unter einer passenden Open-Source-Lizenz weitergeben darfst.

Dazu bekommt jeder Commit eine Zeile `Signed-off-by` mit deinem Namen und deiner E-Mail-Adresse:

```sh
git commit -s -m "Netzplan: Zonen farbig darstellen"
```

Vergessen? `git commit --amend -s` für den letzten Commit oder `git rebase --signoff main` für alle Commits des Branches. Die CI prüft die Zeile in jedem Pull Request.

Inhalte Dritter (Kataloge, Profile, Mustertexte) nur mit nachgewiesener Lizenz, die die Weitergabe erlaubt. Die Quelle und die Lizenz gehören in eine README neben den Dateien, wie bei `backend/catalogs/bsi/`.

## Verhaltenskodex

Es gilt der [Verhaltenskodex](CODE_OF_CONDUCT.md).
