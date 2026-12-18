# Changelog

Alle wesentlichen Änderungen an Grisma (bis Version 1.5.1: Basalt). Versionierung nach [Semantic Versioning](https://semver.org/lang/de/).

## [1.6.0] – 2026-12-18

### Geändert

- **Neuer Name: Grisma** (vorher Basalt), weil es auf GitHub schon ein bekannteres Projekt namens Basalt gibt. Oberfläche, E-Mails, Berichte, Dokumentation, Helm-Chart-Texte und Login-Theme heißen jetzt Grisma, das GitHub-Repository `jannikloehr/grisma` (alte Links leiten weiter); der Go-Modulpfad ist `github.com/jannikloehr/grisma`.
- Neues Logo: ein Schild aus vier Bausteinen statt der Basaltsäulen (Favicon, App-Icons, Login-Seite mit Baustein-Hintergrund).
- Bestehende Daten und Exporte bleiben gültig: Archive (`basalt-archiv`), OSCAL-Namensräume (`urn:basalt:…`), die Daten der Audit-Zeitstempel (`basalt-audit-v1|…`, sonst ließen sich ausgestellte Zeitstempel nicht mehr prüfen), API-Werte wie `format=basalt` und `/import/basalt` sowie Kalender-UIDs behalten ihre Kennungen. draw.io- und Struktur-Importe lesen weiterhin `basalt_*`-Attribute und die Spalte „Basalt-ID“.
- Webhooks senden `X-Grisma-Signatur` und `X-Grisma-Zustellung`; die alten Header `X-Basalt-*` kommen mit gleichem Wert noch mit und entfallen in 2.0.

### Beim Update beachten

- **Login-Theme:** Es heißt jetzt `grisma` (Verzeichnis `deploy/keycloak/themes/grisma`, JAR über `deploy/keycloak/theme-jar.sh`). In bestehenden Realms unter *Realm-Einstellungen → Themes* auf `grisma` umstellen; bis dahin zeigt Keycloak das Standard-Theme.
- **Helm:** Die Installationsbeispiele nutzen jetzt Release und Namespace `grisma`. Bestehende Installationen behalten beim `helm upgrade` ihren bisherigen Release-Namen und Namespace (z. B. `helm upgrade basalt … -n basalt`); ein neuer Name würde eine zweite Installation anlegen. Geänderte Standardwerte (z. B. `serviceName: grisma-api`, OTel-Dienstname `grisma-api`) ändern beim `helm upgrade` Namen von Ressourcen und Metriken; wer die alten Namen behalten will, setzt sie in den eigenen Values.
- Die Oberfläche merkt sich gewählten Mandanten und Seitengröße unter neuen Schlüsseln; beides einmal neu wählen.

## [1.5.1] – 2026-12-16

### Behoben

- verinice-Import: Anforderungen aus verschachtelten eigenen Katalogen (z. B. A5, KI-Kriterienkatalog, AIC4) landen wieder in ihrem Baustein und auf den Zielobjekten, auf denen sie in verinice modelliert waren. Bisher kamen sie in einen Sammelbaustein „Anforderungen ohne Baustein“ und wurden dem ganzen Informationsverbund zugeordnet; der Export nach verinice gab sie so zurück. Bereits importierte Verbünde neu importieren.
- Netzplan: Die Seite stürzte ab, sobald der Verbund Geschäftsprozesse oder Anwendungen enthielt.

### Dokumentation

- Neues README mit Bildschirmfotos, `INSTALL.md` mit Wegen, Voraussetzungen, ersten Schritten und Fehlerbildern.
- Mitmachen: `CONTRIBUTING.md` mit Developer Certificate of Origin (die CI prüft `Signed-off-by` in Pull Requests), Verhaltenskodex, Vorlagen für Issues und Pull Requests; Sicherheitslücken über GitHub Private Vulnerability Reporting.
- Images und Chart sind öffentlich; Pull-Secrets und Registry-Login entfallen in den Anleitungen.

## [1.5.0] – 2026-12-16

- Benutzerverwaltung in Basalt (*Personen & Rechte → Benutzer verwalten*): Administration und ISB legen Personen an (Startkennwort oder Einladung per E-Mail), fügen bestehende Konten hinzu, ändern Rollen, entfernen Personen aus dem Mandanten, setzen Kennwort und zweiten Faktor zurück und sperren Konten – mit Regeln für Administration, eigenes Konto und Personen mehrerer Mandanten.
- Anmeldung über Identity Provider (*Betrieb*): Microsoft Entra ID, OpenID Connect und SAML anbinden, Gruppen auf Rollen und Mandanten abbilden; nach der Anmeldung über einen Anbieter fragt Keycloak für Rollen mit `mfa-pflicht` einen zweiten Faktor ab (Ablauf `post-broker-mfa`, Skript für bestehende Realms). Der Service-Account erhält dafür `manage-identity-providers` und `view-identity-providers`.
- Fehlt einer Sitzung der zweite Faktor (etwa direkt nach dem Einrichten von TOTP), bietet die Web-App „Neu anmelden“ an, statt nur den Fehler zu zeigen; die API kennzeichnet diese Ablehnung mit dem Problem-Typ `urn:basalt:problem:mfa-erforderlich`.
- Helm: `gateway.infrastructure` (Annotationen und `parametersRef` des erzeugten Gateways). AKS-Anleitung: IP-Allowlist am Gateway und Erhalt der Client-Adressen mit `externalTrafficPolicy: Local` samt passenden Health-Probes – auf einem AKS-Cluster gemessen.

## [1.4.0] – 2026-12-15

- Helm-Chart: Gateway API (`gateway.enabled`, HTTPRoute an ein bestehendes Gateway oder eigenes Gateway mit TLS aus Secret oder Azure Key Vault) als Nachfolger von Ingress. Anleitung für AKS (`docs/aks.md`) mit Beispielwerten (`deploy/aks/values-aks.yaml`), in der CI gegen die Gateway-API-Schemas geprüft.
- Englische Titel der elementaren Gefährdungen in Oberfläche und Reports (nach dem englischen „Threats Catalogue – Elementary Threats“ des BSI; G 0.47 eigene Übersetzung). Gespeichert und maßgeblich bleiben die deutschen Titel.
- Benachrichtigungen in Chat-Kanäle: Webhooks mit Format Microsoft Teams (Workflows, Adaptive Card) oder Slack/Mattermost/Rocket.Chat; die Nachricht nennt nur Art und Zahl der Änderungen mit Link (Migration 00053).
- Netzplan aus Visio (`.vsdx`) importieren: Typ aus dem Master der Form, Container als Netze, Verbinder als Linien, wie beim draw.io-Import.
- Vorlagen-Aktualisierung übernimmt auch Modellierungsentscheidungen (Ausnahmen, nicht relevante Bausteine) mit neutraler Begründung und funktioniert für Musterverbünde aus anderen Mandanten – nur für Personen mit Lesezugriff dort, ohne deren Namen zu zeigen, mit Weitergabe-Vermerk in der Quelle (Migrationen 00052, 00054: Angaben zur fremden Quelle stehen in einer eigenen Tabelle außerhalb des Änderungsprotokolls). Übernommen werden nur Entscheidungen in Katalogen, die die Person in diesem Verbund bearbeiten darf, und nur für Bausteine, die dort modelliert sind.
- Härtung: Die API startet nicht, wenn die Laufzeitrolle im Schema `public` Objekte anlegen darf (etwa bei Azure Database for PostgreSQL, wo `public` allen offensteht); Einrichtung für Azure im Betriebshandbuch.
- Vorlagen mit Branche: gekennzeichnete und mitgelieferte Vorlagen nennen ihre Branche, die Auswahl „Aus Vorlage“ filtert danach.
- Vorlagen: Verbünde aus einer mitgelieferten oder einer Vorlage des eigenen Mandanten erfahren von einer neueren Version und übernehmen neue Zielobjekte und Beziehungen (Vorschau, nichts wird gelöscht); die Herkunft merkt sich den Musterverbund (Migration 00051), übernommen wird genau die Version der Vorschau.
- Netzplan aus draw.io importieren (auch komprimierte Dateien): Formen → Zielobjekte mit Typ aus der Form, Container → Netze, Linien → Verbindungen; ein aus Basalt exportierter Netzplan kommt genau zurück. Struktur-Import mit Spalte „Kommuniziert mit“.
- Korrektur: Verbund aus einer mitgelieferten Vorlage anlegen scheiterte mit „invalid JSON body“ (leere Quell-Angaben wurden abgewiesen).
- Berater-Bibliothek: Zuordnungen eines Katalogs und seiner Gefährdungslisten (zu mitgelieferten Katalogen) werden mitkopiert; eine neuere Version in der Quelle wird als Aktualisierung angezeigt (Versionen werden in Zahlen- und Textteilen verglichen: „v10“ nach „v2“, „1.0“ gleich „1.0.0“).
- Export nach verinice (VNA): Zielobjekte in Gruppen, Schutzbedarf mit Methode und Begründung, Abhängigkeiten, Modellierung und Umsetzungsstand aller Kataloge; gültig gegen die verinice-Schemas, Namen aus dem verinice-Typmodell; erneuter Import in verinice aktualisiert. Der Import in verinice selbst ist noch nicht bestätigt.
- Korrektur VNA-Import: Kern-Absicherung (`bp_itnetwork_qualifier_high`, in verinice „KERN“) wurde nicht erkannt.
- Import von Zielobjekten aus CMDB, Inventar oder Netzwerkscan (CSV/Excel) in einen bestehenden Verbund: Vorschau, Abgleich über CMDB-ID, Kürzel oder Name und Typ (erneuter Import aktualisiert statt zu verdoppeln), Beziehungen aus den Spalten Netz, Raum, Läuft auf und Hängt ab von; Basalt löscht nichts und nennt, was in der Datei fehlt.
- Referenzdokument A.1 (Strukturanalyse) enthält den bereinigten Netzplan mit Kommunikationsverbindungen und Vollständigkeitsprüfung (BSI 200-2).
- Netzplan-Ausschnitt je Geschäftsprozess oder Anwendung: nur was davon abhängt (entlang der Vererbungsbeziehungen), mit Netzen und Verbindungen; auch für draw.io- und SVG-Export.
- Anmeldeseite im Basalt-Design: Keycloak-Login-Theme `basalt` (Basaltfeld mit Logo und Claim, Farben der Anwendung, hell und dunkel, deutsch und englisch), als Verzeichnis oder JAR (`deploy/keycloak/theme-jar.sh`); die Realm-Vorlage wählt es aus und schaltet Deutsch/Englisch ein.
- Eigene Kataloge als OSCAL 1.1.3 exportieren (gegen das NIST-Schema geprüft, wieder importierbar; Kennungen, die keine OSCAL-ID sind, bleiben erhalten).
- Favicon und App-Icon (drei Basaltsäulen auf Petrol, abgeleitet vom Logo), Web-App-Manifest für „Zum Startbildschirm hinzufügen“.
- TISAX-Label je Verbund: Scope-ID, Assessment-Level, Assessment-Ziele, Assessment-Datum und Gültigkeit (Standard drei Jahre); Erinnerung 90 Tage vor dem Ablauf, im Portfolio und im Kalender-Abo; im Basalt-Archiv enthalten, nicht in Vorlagen.
- Basalt-Archiv (Version 2) vollständiger: BCM (BIA, Ressourcen), Anwendbarkeitserklärung, TISAX-Reifegrade, Netzplan-Layout, Audits mit Prüfpunkten und Verfolgung der Feststellungen, Kommentare und die Freigabe akzeptierter Risiken reisen mit; geprüft wie bei der Eingabe (Vier-Augen-Prinzip bei Wirksamkeitsprüfung und Freigabe). Zuweisungen, Erwähnungen und Zugriffe werden nicht übertragen. Archive der Version 1 bleiben importierbar.
- Korrektur: Ein eingeschränkter Informationsverbund wurde nach Export und Import für den ganzen Mandanten sichtbar; die Kopie ist jetzt zunächst nur für die importierende Person sichtbar.
- Leistung: Die Zeilensicherheit der Verbund-Inhalte ruft keine Funktion mehr je Zeile auf (Migration 00048, gleiche Regeln). Für alle ohne Zugriff auf sämtliche Verbünde (Bearbeiter, Leser, API-Tokens) bei 10.000 Zielobjekten: Strukturanalyse 1,2 s → 0,05 s, Modellierung eines Zielobjekts 1,3 s → 0,13 s; das Anlegen von Zielobjekten wurde mit wachsendem Verbund nicht mehr langsamer. Gefunden mit dem neuen Lasttest.
- Lasttest mit k6 (`deploy/k6`), nächtlich in der CI (`.github/workflows/last.yml`): viele Personen arbeiten gleichzeitig in einem großen Verbund (Struktur, Modellierung, Risikoanalyse, Cockpit, Umsetzung dokumentieren), Schwellwerte für Fehlerrate und Antwortzeiten.
- Große Informationsverbünde: Modellierung und Risikoanalyse laden nur noch das ausgewählte Zielobjekt mit allen Einträgen, für die übrigen nur Kennzahlen (10.000 Zielobjekte: 54 MB → 2,5 MB bzw. 118 MB → 2,4 MB je Abruf); die Zielobjektliste ist durchsuchbar und seitenweise. API: `GET …/modellierung?ziel=<id|verbund|keins>`, `GET …/risikoanalyse?ziel=…` bzw. `?risiko=<id>`; ohne Parameter wie bisher der ganze Verbund.
- Härtung: Der Keycloak-Service-Account für die Gruppenanlage (`provisioning-client.sh`) erhält kein „Full scope allowed“ mehr, sondern nur die drei benötigten Rollen als Scope-Mapping. Bestehende Installationen: Skript erneut ausführen.

## [1.3.0] – 2026-12-15

- API-Tokens für Integrationen (CMDB, Ticketsystem, Skripte, MCP): je Mandant, Rolle Lesen (streng lesend) oder Bearbeiten, höchstens ein Jahr gültig (auch in der Datenbank erzwungen), nur einmal angezeigt (gespeichert wird die SHA-256-Prüfsumme, außerhalb des Änderungsprotokolls), Widerruf endgültig; Tokens sehen und erzeugen keine eingeschränkten Informationsverbünde und nutzen keine persönlichen Funktionen; Änderungen stehen im Änderungsprotokoll unter dem Namen des Tokens; Sperre nach wiederholten Fehlversuchen je Adresse. Verwaltung → Schnittstellen.
- Webhooks: Meldung von Änderungen an Inhalten von Informationsverbünden (Objekttyp, ID, Aktion, Verbund – ohne Inhalte und Personen), HMAC-SHA256-Signatur, Filter nach Objekttyp, Zustellung mindestens einmal mit wachsendem Abstand und Abschalten nach 15 Fehlversuchen, Testmeldung; eingeschränkte Verbünde werden nicht gemeldet; Zielprüfung bei jeder Verbindung (keine Link-lokalen und Metadaten-Adressen, NAT64/6to4/Teredo nach eingebetteter IPv4-Adresse, interne Adressen nur mit `GRC_WEBHOOK_INTERN`), höchstens zehn je Mandant, Zeitbudget je Mandant, undurchsichtige Ereignis-IDs, Fehler nur als Kategorie; Archivierung behält noch nicht zugestellte Ereignisse; das Offboarding-Export enthält keine Geheimnisse. Helm: `api.webhooks` (NetworkPolicy nur öffentliche Ziele).
- Korrektur: Automatische Anlage der Keycloak-Gruppen scheiterte ab Keycloak 26.8.2 mit 401 (neue Audience-Prüfung der Admin-API); `provisioning-client.sh` ordnet jetzt den Client-Scope `kc-admin-api` zu.
- Härtung: Benutzernamen mit „#“ aus dem Identity Provider werden abgewiesen (reserviert für Integrationen); `kalender_abo_aufloesen` mit geschütztem `search_path`.

## [1.2.0] – 2026-12-15

- Sicherheitsvorfälle: erfassen (alle), Erheblichkeit mit Begründung (ISB/Administration), Meldefristen nach § 32 BSIG für wichtige und besonders wichtige Einrichtungen (24 h, 72 h, Abschluss einen Monat nach der Meldung bzw. Fortschrittsmeldung) und nach Art. 33 DSGVO, Entwurf des Meldetexts, übermittelte Meldungen unveränderlich festgehalten, sofortige Benachrichtigung, Hinweis bei offenen Fristen, Meldefristen im Portfolio-Cockpit, Vorfallbericht.

- Stände eines Informationsverbunds: festhalten (auch aus einem Audit), unveränderlich mit Prüfsumme in der Hash-Kette, Vergleich mit einem anderen Stand oder mit heute (Kennzahlen, Zielobjekte, Schutzbedarf, Umsetzung, Risiken; Export PDF/Word/Excel/CSV), Download als Basalt-Archiv, Trend seit dem letzten Stand in der Management Summary.
- Korrektur: Der Basalt-Archiv-Export eines Verbunds ohne eigene Katalogauswahl enthielt keine Umsetzungen, Ausnahmen und Risiko-Anforderungen (Standardkatalog fehlte).
- Härtung: Die Laufzeitrolle darf Kettenkopf, Archiv-Checkpoints, Zeitstempel und Weitergaben nicht mehr ändern oder löschen; die Default-Privilegien hatten das zugelassen.

- Nachverfolgung von Audit-Feststellungen (ISO/IEC 27001 10.2): Zuweisung an eine Person, Ursache, Umsetzung, Wirksamkeitsprüfung durch die Auditseite (nicht durch die umsetzende Person), Liste über alle Audits, Einbindung in Meine Aufgaben, Cockpit, Erinnerungen und Kalender-Abo; Spalte „Nachverfolgung“ in der Auditcheckliste.

## [1.1.0] – 2026-12-15

- RFC-3161-Zeitstempel für das Änderungsprotokoll: Ein Zeitstempeldienst (`GRC_TSA_URL`, Helm `api.timestamp`) signiert neue Kettenköpfe; das Änderungsprotokoll zeigt, ob die Kette noch zu den Stempeln passt, und bietet Antwort und Daten für `openssl ts -verify` an.

## [1.0.2] – 2026-12-14

- Release: Helm-Chart wird signiert (cosign fehlte die Anmeldung an der Registry). 1.0.1 hat Images, aber ein unsigniertes Chart.

## [1.0.1] – 2026-12-14

- Release: Build-Attestation von GitHub nur bei öffentlichen Repositories; Provenance, SBOM und cosign-Signatur wie bisher. 1.0.0 wurde deshalb nicht vollständig veröffentlicht (kein Helm-Chart).

## [1.0.0] – 2026-12-14

Erste stabile Version.

### IT-Grundschutz (BSI 200-2, 200-3, 200-4)
- Informationsverbünde mit Basis-, Standard- und Kern-Absicherung, Strukturanalyse mit Gruppierung und Abhängigkeiten, bereinigter Netzplan (draw.io/SVG)
- Schutzbedarfsfeststellung mit Vererbung nach dem Maximumprinzip, Kumulations- und Verteilungseffekt
- Regelbasierte Modellierung über Grundschutz++ und das IT-Grundschutz-Kompendium (Import der BSI-XML), Baustein-Entscheidungen und Ausnahmen mit Begründung
- IT-Grundschutz-Check mit Nachweisen, Zuweisung, Freigaben und Kommentaren
- Risikoanalyse nach 200-3 mit konfigurierbarer Matrix, Kreuzreferenztabellen, Realisierungsplan
- Business-Impact-Analyse nach 200-4
- Methodik-Check vor Audits

### Weitere Regelwerke
- ISO/IEC 27001:2022 Erklärung zur Anwendbarkeit, NIS2 (Betroffenheitsprüfung und Pflichtenkatalog), DORA, TISAX (VDA-ISA-Import mit Reifegraden), OWASP AISVS
- Eigene Kataloge (CSV/XLSX/OSCAL) mit eigenen Gefährdungen

### Reports und Austausch
- Referenzdokumente A.1–A.6, Management Summary, SoA, ISA-Ergebnis, BIA, Methodik-Check, Portfolio- und Audit-Berichte als PDF, Word, Excel und CSV, auf Deutsch und Englisch, mit Branding
- Import aus verinice (VNA und veo), OSCAL SSP/POA&M, Basalt-Archiv (verlustfrei, auch als Vorlage)
- Lesende MCP-Schnittstelle für KI-Assistenten

### Betrieb und Sicherheit
- Eigenbetrieb oder Dienstleister-Betrieb mit strikt getrennten Mandanten (Row-Level-Security), Berater mit mehreren Mandanten, Portfolio-Cockpit
- Rollen, Gruppen und Regelwerks-Scopes je Verbund, befristete Zugänge, Access Reviews
- OIDC-Anmeldung (Keycloak), Pflicht-MFA für privilegierte Rollen
- Hash-verkettetes Änderungsprotokoll mit externer Verankerung, Wiederherstellung alter Stände
- E-Mail-Benachrichtigungen, iCal-Export
- Helm-Chart mit NetworkPolicies und Pod Security „restricted“, signierte Images mit SBOM
- Oberfläche auf Deutsch und Englisch, Barrierefreiheit (WCAG 2.1 AA als Ziel)
