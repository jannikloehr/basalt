# Betriebshandbuch

Was der Betreiber einer Grisma-Installation einrichten muss. Die Anwendung erzwingt sichere Voreinstellungen, Infrastruktur und Identity Provider liegen aber in der Hand des Betreibers.

## Datenbank (PostgreSQL ≥ 15)

**Rollenmodell** (Pflicht – die API startet sonst nicht):

```sql
-- einmalig als Administrator
CREATE ROLE grc_owner LOGIN PASSWORD '…' NOSUPERUSER NOBYPASSRLS;   -- Schema-Eigentümer, nur für Migrationen
CREATE ROLE grc_runtime NOLOGIN;                                    -- Rechtegruppe der Laufzeit
CREATE ROLE grc_app LOGIN PASSWORD '…' NOSUPERUSER NOBYPASSRLS IN ROLE grc_runtime;  -- Login der API
CREATE DATABASE grc OWNER grc_owner;
```

- `grc migrate` (im Helm-Chart ein Init-Container) läuft mit `grc_owner` und vergibt die Rechte an `grc_runtime`.
- Die API läuft mit `grc_app`. Sie prüft beim Start, dass die Rolle weder Superuser noch BYPASSRLS noch CREATEROLE noch Eigentümer ist.
- **CloudNativePG:** `grc_owner` als Owner der Datenbank (`spec.bootstrap.initdb.owner`), `grc_runtime` und `grc_app` als `managed.roles`.
- **Azure Database for PostgreSQL (Flexible Server):** Dort gehört das Schema `public` der Rolle `azure_pg_admin`, und jede Rolle darf darin Objekte anlegen. Als Server-Administrator nach `CREATE DATABASE` in der Datenbank `grc` einmalig ausführen:
  ```sql
  GRANT CREATE, USAGE ON SCHEMA public TO grc_owner;
  GRANT USAGE ON SCHEMA public TO grc_runtime;
  REVOKE CREATE ON SCHEMA public FROM PUBLIC;
  ```
  Ohne das `REVOKE` startet die API nicht (die Laufzeitrolle dürfte Objekte anlegen). Bei PostgreSQL 16 muss der Administrator Mitglied von `grc_owner` sein, um `CREATE DATABASE … OWNER grc_owner` auszuführen (`GRANT grc_owner TO <admin>`). Als CA für `sslrootcert` die Wurzeln *DigiCert Global Root G2* und *Microsoft RSA Root CA 2017* in eine PEM-Datei legen (keine Zwischen- oder Serverzertifikate); der Hostname ist `<server>.postgres.database.azure.com`, auch über Private Endpoint.
- **TLS ist Pflicht:** Die Verbindungs-URIs brauchen `sslmode=verify-full&sslrootcert=/etc/grc/db-ca/ca.crt`. Das CA-Secret wird über `database.caSecret` gemountet.

## Keycloak

Die Vorlage `deploy/keycloak/grc-realm.json` enthält die gehärtete Realm-Konfiguration. Zusätzlich richtet der Betreiber ein:

- **MFA:** Die Vorlage bringt den Browser-Flow `browser-mfa` mit: Wer die Realm-Rolle `mfa-pflicht` trägt (Teilrolle von `grc-admin`, `isb` und `berater`), meldet sich nur mit zweitem Faktor (TOTP, SHA-256) an. Bei eigener Föderation prüfen, dass die Rolle über das Gruppen-Mapping ankommt; Grisma weist Änderungen dieser Rollen ohne zweiten Faktor zusätzlich ab (`GRC_MFA_PFLICHT`).
- **Föderation:** Entra ID, OIDC- und SAML-Anbieter bindet der Betrieb in Grisma an (*Betrieb → Anmeldung über Identity Provider*, mit Gruppenzuordnung auf Rollen); AD/LDAP als User Federation direkt in Keycloak. Nach einer Anmeldung über einen Anbieter verlangt der Ablauf `post-broker-mfa` für Rollen mit `mfa-pflicht` einen zweiten Faktor – neue Realms aus der Vorlage haben ihn, bestehende ergänzt `deploy/keycloak/post-broker-mfa.sh`.
- **Redirect-URIs** des Clients `grc-web` auf die echte Domain setzen (exakt, ohne Wildcards).
- **Events** an das SIEM weiterleiten (Event Listener) und die Admin-Konsole nur aus dem Admin-Netz erreichbar machen.
- **Keycloak selbst** härten: Produktionsmodus, TLS, eigene Datenbank, regelmäßige Updates.
- **Anmeldeseite im Grisma-Design** (optional): Das Login-Theme `grisma` (`deploy/keycloak/themes/grisma`, Ableitung von Keycloaks `keycloak.v2`, nur CSS und Texte, deshalb update-fest) zeigt Logo, Claim und die Grisma-Farben, deutsch und englisch. Installation entweder als Verzeichnis unter `/opt/keycloak/themes/grisma` oder als JAR: `sh deploy/keycloak/theme-jar.sh` erzeugt `grisma-keycloak-theme.jar` für `/opt/keycloak/providers/` (danach `kc.sh build`, beim Keycloak-Operator über ein eigenes Image oder ein Volume). Die Realm-Vorlage wählt das Theme bereits aus (`loginTheme`); fehlt es, nimmt Keycloak das Standard-Theme und meldet das im Log. Für einen bestehenden Realm: *Realm-Einstellungen → Themes → Login-Theme: grisma*.

## Ersteinrichtung und Betriebsmodell

Beim ersten Start legt der Betreiber fest, wer Grisma betreibt:

| Betriebsmodell | Wann | Mandanten | Zugehörigkeit |
|---|---|---|---|
| **Eigenbetrieb** | Die Organisation betreibt Grisma selbst (eigener Server, eigene Cloud) | genau einer | alle Personen des Identity Providers, Rollen als Realm-Rollen |
| **Dienstleister** | Eine Beratung oder ein IT-Dienstleister betreibt Grisma für mehrere Kunden | je Kunde einer, im Register | Gruppen `/tenants/<kennung>` und Rollen-Untergruppen (siehe `docs/rollen.md`) |

Zwei Wege:

1. **In der Web-App:** Mit der Realm-Rolle `grc-admin` anmelden (der Betreiber). Der Assistent fragt Betriebsmodell, Organisation und Mandant ab und verlangt den Einrichtungscode. Den Code setzt die Helm-Installation als Secret `<release>-grc-einrichtung` (`kubectl get secret … -o jsonpath='{.data.code}' | base64 -d`), sonst `GRC_EINRICHTUNGSCODE`. Fehlt beides, schreibt der Server einmalig einen Code ins Log (Ereignis `einrichtung_code`); bei mehreren Replikas deshalb immer das Secret nutzen. Der Code schützt davor, dass die erste beliebige Anmeldung mit Admin-Rolle die Instanz an sich zieht.
2. **Per Konfiguration (GitOps):** `betrieb.modus`, `betrieb.organisation`, `betrieb.mandant` (und optional `betrieb.mandantName`) in den Helm-Values, bzw. `GRC_BETRIEBSMODUS`, `GRC_ORGANISATION`, `GRC_MANDANT`, `GRC_MANDANT_NAME`. Der Server richtet beim Start ein, falls noch nicht geschehen.

Bis zur Einrichtung beantwortet die API fachliche Anfragen mit 409 „Ersteinrichtung ausstehend“. Bestehende Installationen gelten nach dem Update als eingerichtet: ein Mandant ergibt Eigenbetrieb, mehrere ergeben Dienstleister.

Unter **Betrieb** verwaltet der Betreiber danach:

- den Namen der Organisation bzw. des Dienstleisters,
- im Dienstleister-Betrieb das Mandantenregister: Kunden anlegen (Kennung = Gruppe `/tenants/<kennung>`), deaktivieren und wieder aktivieren. Deaktivierte Mandanten sind für niemanden erreichbar, die Daten bleiben. Endgültig löschen: `grc mandant-offboarding`.
- den Wechsel des Betriebsmodells. Übernimmt ein Dienstleister den Betrieb, bleibt der bisherige Mandant mit allen Daten; danach zählt aber nur noch die Gruppenmitgliedschaft, die Gruppen also vorher im Identity Provider anlegen. Zurück zum Eigenbetrieb geht es, wenn genau ein Mandant aktiv ist.

### Keycloak-Gruppen neuer Mandanten

Jeder Kunde braucht in Keycloak die Gruppe `/tenants/<kennung>` mit den Rollen-Untergruppen `grc-admin`, `isb`, `editor`, `berater`, `auditor`, `reader`; `grc-admin`, `isb` und `berater` tragen die Realm-Rolle `mfa-pflicht`. Zwei Wege:

- **Skript (Standard, ohne Rechte für Grisma):** Auf der Seite **Betrieb** je Mandant `keycloak-<kennung>.sh` herunterladen und mit einer Admin-Sitzung von `kcadm.sh` ausführen (`REALM=…` und `KCADM=…` optional). Das Skript ist idempotent.
- **Automatisch:** Grisma legt die Gruppen beim Anlegen des Mandanten selbst an (und auf Knopfdruck nachträglich). Dafür einen Service-Account mit `deploy/keycloak/provisioning-client.sh` anlegen und `GRC_KEYCLOAK_ADMIN_URL`, `GRC_KEYCLOAK_CLIENT_ID`, `GRC_KEYCLOAK_CLIENT_SECRET` setzen (Helm: `betrieb.keycloakProvisioning`). Der Account braucht `query-groups`, `view-realm` und `manage-users` aus `realm-management`, für die Anbindung von Identity Providers aus Grisma zusätzlich `manage-identity-providers` und `view-identity-providers` (Standard des Skripts; `IDP=0` lässt sie weg). Das Skript legt ihn ohne „Full scope allowed“ an, sodass nur diese Rollen im Token stehen. Mit dem Account verwalten Administration und ISB die Personen ihres Mandanten in Grisma (*Personen & Rechte → Benutzer verwalten*), der Betrieb die Identity Provider (*Betrieb*). **Abwägung:** `manage-users` erlaubt auch Benutzer- und Rollenänderungen im Realm; wird der API-Server kompromittiert, reicht das bis in Keycloak. Wer das nicht will, bleibt beim Skript oder schränkt den Account mit den feingranularen Admin-Berechtigungen von Keycloak (v2) auf Gruppen ein. HTTPS ist Pflicht, außer mit `GRC_OIDC_ALLOW_INSECURE_JWKS` im Cluster.

**Ab Keycloak 26.8.2** nimmt die Admin-API nur Tokens an, die über den eingebauten Client-Scope `kc-admin-api` ausgestellt wurden (sonst 401). Das Skript ordnet den Scope dem Service-Account als Standard-Scope zu; bei einem bereits angelegten Account das Skript erneut ausführen oder den Scope in der Admin-Konsole unter *Clients → grc-provisioning → Client scopes* hinzufügen.

Angelegte Gruppen protokolliert Grisma als Sicherheitsereignis `keycloak_gruppen_angelegt`. Personen ordnet der Betreiber weiterhin in Keycloak (oder im angebundenen Verzeichnis) zu.

Der Betreiber braucht keine Mitgliedschaft in einem Kunden-Mandanten, um das Register zu pflegen; Kundendaten sieht er nur über eine solche Mitgliedschaft. Änderungen protokolliert der Server als Sicherheitsereignisse `einrichtung_abgeschlossen`, `einrichtung_code_falsch`, `mandant_angelegt`, `mandant_geaendert` und `betrieb_geaendert`. Andere Replikas übernehmen Änderungen am Register nach spätestens 15 Sekunden.

## Kommunikationsmatrix

| Quelle | Ziel | Port | Zweck |
|---|---|---|---|
| Ingress-Controller | web | 8080/TCP | Auslieferung der Oberfläche |
| Ingress-Controller | api | 8080/TCP | REST-API unter `/api` |
| web | api | 8080/TCP | nur in Compose (nginx-Proxy) |
| api | PostgreSQL | 5432/TCP (TLS) | Datenhaltung |
| api | Keycloak | 8080/8443/TCP | JWKS (Schlüssel für die Token-Prüfung) |
| api | gotenberg | 3000/TCP | PDF-Erzeugung |
| api | Zeitstempeldienst (TSA) | `api.timestamp.port`, Standard 443/TCP | RFC-3161-Zeitstempel, nur mit `api.timestamp.url` |
| Prometheus (Namespace `networkPolicy.monitoringNamespaceSelector`) | api | 9090/TCP | Metriken, nur mit `api.metrics.enabled` |
| alle | kube-dns | 53/UDP+TCP | Namensauflösung |
| gotenberg | – | – | **kein** ausgehender Verkehr |
| Browser | Keycloak | 443/TCP | Login (OIDC) |

Das Helm-Chart setzt diese Matrix als NetworkPolicies um (`networkPolicy.*`). Die Selektoren für Datenbank, Keycloak und Ingress-Namespace müssen zur Umgebung passen.

## Ingress und TLS

- TLS ab Version 1.2, bevorzugt 1.3. Zulässige Cipher Suites stehen in der Krypto-Freigabeliste des Betreibers. Zertifikate z. B. über cert-manager.
- `api.trustedProxies` auf die Adressen des Ingress-Controllers setzen (Pflicht bei aktivem Ingress, sonst bricht `helm install` ab). Nur Anfragen von dort dürfen `X-Forwarded-For` setzen; die Angabe wird für Logs und Rate-Limit verwendet.
- Größenlimits und Timeouts am Ingress spiegeln die Werte der Anwendung: Body ≤ 2 MB (bis auf künftige Upload-Endpunkte), Timeout 60 s.

## E-Mail-Benachrichtigungen

Optional. Grisma verschickt Text-Mails bei Zuweisungen, bei @Erwähnungen in Kommentaren und als Erinnerung an überfällige oder bald fällige Aufgaben sowie an ein fälliges Access Review. Jede Person stellt unter *Einstellungen → E-Mail-Benachrichtigungen* ein, was sie bekommt (Standard: Zuweisung und Erwähnung an, Erinnerung wöchentlich), und kann sich eine Testnachricht schicken.

| Variable | Standard | Bedeutung |
|---|---|---|
| `GRC_SMTP_HOST` | leer (aus) | SMTP-Relay der Organisation |
| `GRC_SMTP_PORT` | 587 | |
| `GRC_SMTP_TLS` | `starttls` | `starttls`, `tls` (implizit, meist Port 465) oder `none` (nur Entwicklung; Sicherheitsereignis `relaxed_config`) |
| `GRC_SMTP_FROM` | – (Pflicht) | Absender, z. B. `Grisma <grisma@example.org>` |
| `GRC_SMTP_USER`, `GRC_SMTP_PASSWORD` bzw. `GRC_SMTP_PASSWORD_FILE` | leer | Anmeldung am Relay (PLAIN, nur über TLS) |
| `GRC_APP_URL` | leer | öffentliche Adresse der Oberfläche für Links in Mails (Helm setzt `https://<host>`) |
| `GRC_ERINNERUNG_INTERVALL` | `1h` | wie oft Erinnerungen geprüft werden |
| `GRC_ZEITZONE` | `Europe/Berlin` | Zeitzone für „heute“ (Fristen, Überfälligkeit, befristete Zugänge) – gilt für die API und die Datenbank-Sitzungen; Helm `api.zeitzone` |

Helm: `mail.host`, `mail.from`, `mail.port`, `mail.tls`, `mail.user`, `mail.existingSecret` (Schlüssel `password`); die NetworkPolicy erlaubt dann ausgehend den SMTP-Port.

- **Adressen** kommen aus dem Identity Provider (Claim `email`) und werden bei jeder Anmeldung aktualisiert – nur wenn er sie als bestätigt meldet (`email_verified`). Sonst könnte jemand Benachrichtigungen an eine beliebige Adresse umleiten. Wer sich seit der Einrichtung nicht angemeldet hat, bekommt erst danach Mails; wer sich 90 Tage nicht angemeldet hat, bekommt keine Erinnerungen mehr.
- **Erwähnungen** erreichen nur Personen, die den Verbund sehen dürfen; die Mail nennt Verbund und Autor, nicht den Kommentartext. Je Person und Verbund geht höchstens eine Erwähnungs-Mail in 15 Minuten raus.
- **Inhalt:** Titel, Verbund und Link, keine Kommentartexte, keine Anlagen, kein HTML, kein Tracking; Kopfzeile `Auto-Submitted: auto-generated` gegen Abwesenheitsnotizen.
- **Zustellung** asynchron über eine Warteschlange mit drei Versuchen; Anfragen warten nie auf den Mailserver. Das Log nennt Art und Ergebnis, nicht Empfänger oder Inhalt.
- **Erinnerungen** gehen je Person höchstens einmal pro Tag bzw. Woche raus, auch mit mehreren API-Instanzen (Vermerk in `mail_versand`).
- **Entwicklung:** Compose startet Mailpit; alle Mails landen unter http://localhost:8025.

## Logging und Monitoring

- Alle Komponenten loggen JSON auf stdout. Sicherheitsrelevante Ereignisse haben `"msg":"security"` und ein Feld `event`: `authn_failed`, `authz_denied`, `rate_limited`, `relaxed_config`, `mfa_required`, `rls_denied`, `verbund_zugriff_geaendert`, `gruppe_mitglieder_geaendert`, `audit_anker`, `verbund_aus_vorlage` (Übernahme eines Verbunds aus einem anderen Mandanten, mit `quelle_mandant`). Eine verweigerte Übernahme erscheint als `authz_denied` mit `reason` „vorlage: …“. Ein Zugriff außerhalb der freigegebenen Regelwerke erscheint als `authz_denied` mit `reason=regelwerk`; ein Wechsel in einen fremden Mandanten als `authn_failed` mit `reason="not a member of the requested tenant"`.
- Empfehlung für das SIEM: Alarm bei gehäuften `authn_failed`/`authz_denied` einer Person (Ausprobieren fremder Mandanten oder Verbünde), bei `rls_denied` (Client umgeht die Oberfläche) und bei jeder Änderung von Zugriff und Gruppen außerhalb der Geschäftszeiten.
- Fachliche Änderungen stehen im Audit-Trail der Anwendung (Änderungsprotokoll). Seine Integrität lässt sich über `GET /api/v1/audit/verify` prüfen; das sollte regelmäßig automatisiert geschehen.
- Health-Endpunkte sind `/healthz` (Liveness) und `/readyz` (Readiness mit DB-Prüfung).
- Prometheus-Metriken liefert die API auf einem eigenen Port, wenn `GRC_METRICS_ADDR` gesetzt ist (Helm: `api.metrics.enabled: true`, Port `api.metrics.port`, Standard 9090). Der Port ist weder über den Ingress noch über den nginx-Proxy des Web-Images erreichbar; die NetworkPolicy lässt nur den Monitoring-Namespace zu. Die Metriken selbst stehen in [Performance](performance.md#messen).
- **Traces (OpenTelemetry):** Ist `OTEL_EXPORTER_OTLP_ENDPOINT` gesetzt (Helm: `api.tracing.endpoint`), erzeugt die API einen Span je Anfrage und schickt ihn per OTLP/HTTP an den Collector. Der Name ist das Routenmuster (`GET /api/v1/verbuende/{id}/check`), Inhalte und Personendaten stehen nicht darin. Eingehende `traceparent`-Header werden übernommen. Die Trace-ID steht im Anfrage-Log (`trace_id`), so führen Logs und Traces zusammen. Stichprobe über `api.tracing.sampleRatio` (Standard 10 %). Weitere Einstellungen über die üblichen `OTEL_*`-Variablen. Die NetworkPolicy gibt den Collector frei (`networkPolicy.tracingCollector`, Port 4318).

## Kalender-Abo

Kalender-Apps rufen `GET /api/v1/kalender/<geheimnis>.ics` ohne Anmeldung ab; die Adresse selbst authentifiziert. Grisma speichert nur den SHA-256 des Geheimnisses, schwärzt es im eigenen Log und begrenzt Abrufe auf 60 je Minute und IP. **Der Ingress-Controller protokolliert die volle URL:** dort den Pfad `/api/v1/kalender/` maskieren oder die Zugriffslogs entsprechend schützen. Abos enden 30 Tage nach der letzten Anmeldung der Person; beim Offboarding entfernt das Löschen des Mandanten sie mit.

## Backup und Wiederherstellung

- PostgreSQL-Backups (z. B. CNPG Barman nach S3) mit verschlüsseltem Ziel. Die Wiederherstellung regelmäßig testen.
- Nach einer Wiederherstellung `audit/verify` ausführen, um die Integrität zu bestätigen.

## Updates

- Images werden per Digest gepinnt. Signaturen vor dem Deployment prüfen (siehe SECURITY.md), z. B. per Kyverno- oder Policy-Controller-Regel.
- Datenbank-Migrationen laufen automatisch im Init-Container. Vor Major-Updates ein Backup anlegen.

## Webhooks

ISB und Administration richten Webhooks unter *Verwaltung → Schnittstellen* ein (Handbuch Kapitel 16). Der API-Server stellt sie zu; bei mehreren Replikas übernimmt das jeweils eine (Advisory Lock).

| Variable | Helm | Bedeutung |
|---|---|---|
| `GRC_WEBHOOK_INTERVALL` | `api.webhooks.interval` | Abstand der Zustellrunden (Standard `30s`, mindestens `5s`). |
| `GRC_WEBHOOK_INTERN` | `api.webhooks.internal` | `an` erlaubt Empfänger im eigenen Netz (private Adressen, localhost) und http. Link-lokale Adressen (Cloud-Metadaten 169.254.0.0/16) bleiben gesperrt. |
| – | `api.webhooks.egressPorts` | Ports der Empfänger für die NetworkPolicy (z. B. `[443]`); leer heißt: Zustellung blockiert. Freigegeben werden nur öffentliche Adressen, mit `api.webhooks.internal` auch private; Link-lokal nie. |

Je Mandant und Runde hat die Zustellung höchstens 30 Sekunden, damit ein Mandant mit langsamen Empfängern die anderen nicht aufhält. Ein Proxy aus der Umgebung (`HTTPS_PROXY`) wird für Webhooks nicht verwendet, damit die Zielprüfung die tatsächlich angesprochene Adresse sieht.

## Externe Verankerung des Änderungsprotokolls

Der API-Server meldet den Kopf der Hash-Kette je Mandant (letzte Ereignis-ID, Hash, Anzahl) beim Start und danach im Abstand von `GRC_AUDIT_ANCHOR_INTERVAL` (Standard `1h`, `0` schaltet ab) als Sicherheitsereignis `audit_anker` ins Log. Wird das Log unveränderlich ins SIEM übernommen, lässt sich eine nachträglich neu berechnete Kette erkennen: Der aktuelle Kopf (`GET /api/v1/audit/anker`) muss mit dem zuletzt protokollierten übereinstimmen oder auf ihm aufbauen (höhere ID, `GET /api/v1/audit/verify` fehlerfrei).

### RFC-3161-Zeitstempel

Zusätzlich zum SIEM kann ein Zeitstempeldienst (Time Stamp Authority, TSA) jeden neuen Kettenkopf signieren. Damit ist belegt, dass das Änderungsprotokoll zu diesem Zeitpunkt genau so aussah, unabhängig von Log und Datenbank: Rechnet jemand die Kette nachträglich neu, auch mit Superuser-Rechten, passt der signierte Hash nicht mehr.

| Variable | Helm | Bedeutung |
|---|---|---|
| `GRC_TSA_URL` | `api.timestamp.url` | Adresse des Dienstes; leer schaltet ab. http genügt, die Antwort ist signiert. |
| `GRC_TSA_INTERVAL` | `api.timestamp.interval` | Abstand der Runden (Standard `24h`, mindestens `1m`). Je Runde wird jeder Mandant gestempelt, dessen Kopf sich bewegt hat. |
| `GRC_TSA_CA` | `api.timestamp.caSecret` (Schlüssel `ca.pem`) | Wurzelzertifikate des Dienstes. Ohne sie prüft Grisma nur die Signatur mit dem mitgelieferten Zertifikat („Zertifikat nicht gegen CA geprüft“). |
| `GRC_TSA_USER`, `GRC_TSA_PASSWORD` | `api.timestamp.credentialsSecret` (`username`, `password`) | für Dienste mit Konto (Basic Auth) |

Für Prüfungen in Deutschland ist ein **qualifizierter Zeitstempeldienst nach eIDAS** (z. B. von einem Vertrauensdiensteanbieter der EU-Vertrauensliste) der stärkste Nachweis; zum Ausprobieren genügen freie Dienste wie `https://freetsa.org/tsr` oder `http://timestamp.digicert.com`. An den Dienst geht nur ein SHA-256-Hash, keine Inhalte.

Bei mehreren Repliken fragt nur eine den Dienst an (Advisory Lock). Ist der Dienst nicht erreichbar, steht `audit time stamp failed` im Log, und die nächste Runde versucht es erneut. Jeder gespeicherte Stempel erscheint als Sicherheitsereignis `audit_zeitstempel`.

**Prüfen ohne Grisma:** Im Änderungsprotokoll unter *Alle Zeitstempel* je Stempel *Antwort* (`.tsr`) und *Daten* (`.txt`) herunterladen. Die Daten sind der Text `basalt-audit-v1|<Mandant>|<Ereignis-ID>|<Hash hex>`.

```sh
openssl ts -verify -in grisma-zeitstempel-123.tsr -data grisma-zeitstempel-123.txt -CAfile tsa-ca.pem
```

Grisma vergleicht jeden Stempel zusätzlich mit der Kette, wie sie heute in der Datenbank steht: **bestätigt** (gleicher Hash an derselben Stelle), **Kette weicht ab** oder **Eintrag fehlt** (Manipulation), **archiviert** (mit `grc audit-archiv` ausgelagert; der Stempel bestätigt dann die Archivdatei). Stempel bleiben bei der Archivierung erhalten; das Offboarding eines Mandanten löscht sie mit.

## Zwei-Faktor-Anmeldung

Das mitgelieferte Realm (`deploy/keycloak/grc-realm.json`) verwendet den Login-Ablauf `browser-mfa`: Benutzer mit der Rolle `mfa-pflicht` – sie ist Teil von `grc-admin`, `isb` und `berater` und hängt an den gleichnamigen Mandanten-Untergruppen (`/tenants/<mandant>/isb` usw.) – müssen nach dem Passwort ein Einmalpasswort (TOTP) eingeben und richten es bei der ersten Anmeldung ein. Der Token enthält die Anmeldemethoden im Claim `amr`. Mit `GRC_MFA_PFLICHT=true` (Helm: `api.mfaPflicht`, Standard `true`) lehnt die API ändernde Anfragen dieser Rollen ohne zweiten Faktor ab. Wer einen eigenen Identity Provider nutzt, muss den `amr`-Claim (z. B. `otp`, `mfa`, `hwk`) liefern oder die Prüfung bewusst abschalten.

## Wartungsbefehle (Eigentümerrolle)

Alle Befehle brauchen `GRC_MIGRATE_DATABASE_URL` (Schema-Eigentümer) und laufen ohne `--ausfuehren` als Probelauf.

| Befehl | Zweck |
|---|---|
| `grc audit-archiv <mandant> <JJJJ-MM-TT> <archiv.jsonl> [--ausfuehren]` | Ereignisse des Änderungsprotokolls vor dem Stichtag archivieren und löschen (Checkpoint-Verfahren) |
| `grc mandant-offboarding <mandant> <zielverzeichnis> [--ausfuehren]` | Alle Daten eines Mandanten exportieren und löschen, inklusive Änderungsprotokoll, mit Löschprotokoll; siehe [Löschkonzept](loeschkonzept.md) |
| `grc import-kompendium <xml>` / `grc import-krt <xlsx>` | Lizenzierte BSI-Quellen als Systemkataloge einspielen |

Im Cluster als einmaliger Job mit dem Image der API, z. B. `kubectl run grc-offboarding --rm -it --image=<api-image> --env=GRC_MIGRATE_DATABASE_URL=… -- mandant-offboarding acme /export/acme`. Das Zielverzeichnis muss auf einem persistenten Volume liegen.
