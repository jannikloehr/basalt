# Betriebshandbuch

Was der Betreiber einer Basalt-Installation einrichten muss. Die Anwendung erzwingt sichere Voreinstellungen, Infrastruktur und Identity Provider liegen aber in der Hand des Betreibers.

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
- **TLS ist Pflicht:** Die Verbindungs-URIs brauchen `sslmode=verify-full&sslrootcert=/etc/grc/db-ca/ca.crt`. Das CA-Secret wird über `database.caSecret` gemountet.

## Keycloak

Die Vorlage `deploy/keycloak/grc-realm.json` enthält die gehärtete Realm-Konfiguration. Zusätzlich richtet der Betreiber ein:

- **MFA:** Für `grc-admin` und `isb` ist ein zweiter Faktor Pflicht (WebAuthn oder TOTP): Authentication → Flows → Browser-Flow kopieren → „Conditional OTP“ bzw. „Condition – User Role“ mit Aktion „Configure OTP/WebAuthn“ für diese Rollen.
- **Föderation:** Anbindung an AD/LDAP bzw. Entra ID über Identity Provider oder User Federation, dazu Gruppen-Mapping auf `/tenants/<mandant>`.
- **Redirect-URIs** des Clients `grc-web` auf die echte Domain setzen (exakt, ohne Wildcards).
- **Events** an das SIEM weiterleiten (Event Listener) und die Admin-Konsole nur aus dem Admin-Netz erreichbar machen.
- **Keycloak selbst** härten: Produktionsmodus, TLS, eigene Datenbank, regelmäßige Updates.

## Kommunikationsmatrix

| Quelle | Ziel | Port | Zweck |
|---|---|---|---|
| Ingress-Controller | web | 8080/TCP | Auslieferung der Oberfläche |
| Ingress-Controller | api | 8080/TCP | REST-API unter `/api` |
| web | api | 8080/TCP | nur in Compose (nginx-Proxy) |
| api | PostgreSQL | 5432/TCP (TLS) | Datenhaltung |
| api | Keycloak | 8080/8443/TCP | JWKS (Schlüssel für die Token-Prüfung) |
| api | gotenberg | 3000/TCP | PDF-Erzeugung |
| alle | kube-dns | 53/UDP+TCP | Namensauflösung |
| gotenberg | – | – | **kein** ausgehender Verkehr |
| Browser | Keycloak | 443/TCP | Login (OIDC) |

Das Helm-Chart setzt diese Matrix als NetworkPolicies um (`networkPolicy.*`). Die Selektoren für Datenbank, Keycloak und Ingress-Namespace müssen zur Umgebung passen.

## Ingress und TLS

- TLS ab Version 1.2, bevorzugt 1.3. Zulässige Cipher Suites stehen in der Krypto-Freigabeliste des Betreibers. Zertifikate z. B. über cert-manager.
- `api.trustedProxies` auf die Adressen des Ingress-Controllers setzen. Nur Anfragen von dort dürfen `X-Forwarded-For` setzen; die Angabe wird für Logs und Rate-Limit verwendet.
- Größenlimits und Timeouts am Ingress spiegeln die Werte der Anwendung: Body ≤ 2 MB (bis auf künftige Upload-Endpunkte), Timeout 60 s.

## Logging und Monitoring

- Alle Komponenten loggen JSON auf stdout. Sicherheitsrelevante Ereignisse haben `"msg":"security"` und ein Feld `event`: `authn_failed`, `authz_denied`, `rate_limited`, `relaxed_config`, `mfa_required`, `rls_denied`, `verbund_zugriff_geaendert`, `gruppe_mitglieder_geaendert`, `audit_anker`. Ein Zugriff außerhalb der freigegebenen Regelwerke erscheint als `authz_denied` mit `reason=regelwerk`; ein Wechsel in einen fremden Mandanten als `authn_failed` mit `reason="not a member of the requested tenant"`.
- Empfehlung für das SIEM: Alarm bei gehäuften `authn_failed`/`authz_denied` einer Person (Ausprobieren fremder Mandanten oder Verbünde), bei `rls_denied` (Client umgeht die Oberfläche) und bei jeder Änderung von Zugriff und Gruppen außerhalb der Geschäftszeiten.
- Fachliche Änderungen stehen im Audit-Trail der Anwendung (Änderungsprotokoll). Seine Integrität lässt sich über `GET /api/v1/audit/verify` prüfen; das sollte regelmäßig automatisiert geschehen.
- Health-Endpunkte sind `/healthz` (Liveness) und `/readyz` (Readiness mit DB-Prüfung).

## Backup und Wiederherstellung

- PostgreSQL-Backups (z. B. CNPG Barman nach S3) mit verschlüsseltem Ziel. Die Wiederherstellung regelmäßig testen.
- Nach einer Wiederherstellung `audit/verify` ausführen, um die Integrität zu bestätigen.

## Updates

- Images werden per Digest gepinnt. Signaturen vor dem Deployment prüfen (siehe SECURITY.md), z. B. per Kyverno- oder Policy-Controller-Regel.
- Datenbank-Migrationen laufen automatisch im Init-Container. Vor Major-Updates ein Backup anlegen.

## Externe Verankerung des Änderungsprotokolls

Der API-Server meldet den Kopf der Hash-Kette je Mandant (letzte Ereignis-ID, Hash, Anzahl) beim Start und danach im Abstand von `GRC_AUDIT_ANCHOR_INTERVAL` (Standard `1h`, `0` schaltet ab) als Sicherheitsereignis `audit_anker` ins Log. Wird das Log unveränderlich ins SIEM übernommen, lässt sich eine nachträglich neu berechnete Kette erkennen: Der aktuelle Kopf (`GET /api/v1/audit/anker`) muss mit dem zuletzt protokollierten übereinstimmen oder auf ihm aufbauen (höhere ID, `GET /api/v1/audit/verify` fehlerfrei).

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
