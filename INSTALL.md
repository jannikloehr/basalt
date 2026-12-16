# Basalt installieren

Diese Seite hilft beim Entscheiden und führt durch die ersten Schritte nach der Installation. Die ausführlichen Anleitungen sind verlinkt.

| Ziel | Weg | Dauer |
|---|---|---|
| Ausprobieren auf dem eigenen Rechner | [Docker Compose](#ausprobieren-mit-docker-compose) | 10 Minuten |
| Betrieb bei einem beliebigen Anbieter oder im eigenen Rechenzentrum | [Kubernetes mit Helm](#betrieb-auf-kubernetes) → [docs/kubernetes.md](docs/kubernetes.md) | ein halber Tag |
| Betrieb auf Microsoft Azure | [docs/aks.md](docs/aks.md) | ein halber Tag |

Die Compose-Umgebung ist nur für Tests und Entwicklung gedacht. Sie verwendet feste Kennwörter und eine Keycloak-Datenbank im Arbeitsspeicher.

## Ausprobieren mit Docker Compose

Voraussetzungen: Docker mit Compose v2, etwa 4 GB freier Arbeitsspeicher, die Ports 8080, 8081 und 8180 frei.

```sh
git clone https://github.com/jannikloehr/basalt.git && cd basalt
docker compose -f deploy/compose/docker-compose.yml up --build
```

1. http://localhost:8081 öffnen und als `olga` / `Olga-Dev-2026!` anmelden. Keycloak verlangt beim ersten Mal einen zweiten Faktor: den QR-Code mit einer TOTP-App scannen (z. B. Microsoft Authenticator, Google Authenticator, FreeOTP).
2. Der Einrichtungsassistent fragt Betriebsmodell, Organisation und Mandant ab. Einrichtungscode: `dev-einrichtung`.
3. Abmelden und als `alice` / `Alice-Dev-2026!` (ISB) weiterarbeiten. Weitere Testpersonen stehen in `deploy/compose/keycloak/grc-users-0.json`.
4. Für einen schnellen Eindruck unter *Informationsverbünde → Aus Vorlage* den mitgelieferten Musterverbund anlegen.

E-Mails der Testumgebung landen in Mailpit unter http://localhost:8025. Beenden mit `docker compose -f deploy/compose/docker-compose.yml down`; mit `-v` werden auch die Daten gelöscht.

## Betrieb auf Kubernetes

### Was du bereitstellst

| Baustein | Anforderung |
|---|---|
| Kubernetes | ab 1.29, mit Ingress-Controller oder Gateway API und cert-manager |
| PostgreSQL | ab 15, mit TLS; zwei Rollen: Schema-Eigentümer für Migrationen, Laufzeitrolle mit minimalen Rechten ([Rollenmodell](docs/betrieb.md#datenbank-postgresql--15)) |
| Keycloak oder anderer OIDC-Anbieter | Realm aus `deploy/keycloak/grc-realm.json`; mindestens eine Person mit der Rolle `grc-admin` |
| DNS und Zertifikate | je ein Name für Basalt und für Keycloak |
| SMTP (optional) | für Erinnerungen und Benachrichtigungen |

Persistent Volumes, Objektspeicher oder ein Message Broker sind nicht nötig: Basalt speichert alles in PostgreSQL.

### Installieren

```sh
kubectl create namespace basalt
# Secrets grc-db-app, grc-db-owner und grc-db-ca anlegen (siehe docs/kubernetes.md, Schritt 1)
helm install basalt oci://ghcr.io/jannikloehr/charts/grc-tool --version 1.5.0 \
  -n basalt -f basalt-values.yaml
kubectl -n basalt rollout status deploy/basalt-grc-api
```

Eine vollständige Werte-Datei mit Erläuterungen steht in [docs/kubernetes.md, Schritt 4](docs/kubernetes.md#4-werte-datei). Pflicht sind `host`, `oidc.issuer`, die drei Datenbank-Secrets und `api.trustedProxies` (Adressbereich der Ingress- oder Gateway-Pods).

Solange die Images in GHCR privat sind, braucht der Cluster ein Pull-Secret ([docs/kubernetes.md, Schritt 3](docs/kubernetes.md#3-images-aus-dem-privaten-repository)).

Vor der Installation kannst du die Signaturen von Images und Chart mit cosign prüfen ([SECURITY.md](SECURITY.md)).

## Nach der Installation

1. **Ersteinrichtung.** Den Einrichtungscode auslesen und mit der `grc-admin`-Person anmelden:
   ```sh
   kubectl -n basalt get secret basalt-grc-einrichtung -o jsonpath='{.data.code}' | base64 -d
   ```
   Der Assistent fragt nach dem Betriebsmodell: *Eigenbetrieb* für eine Organisation, *Dienstleister* für mehrere Mandanten ([Einzelheiten](docs/betrieb.md#ersteinrichtung-und-betriebsmodell)).
2. **Kataloge.** Grundschutz++, NIS2 und DORA sind bereits da. Das IT-Grundschutz-Kompendium und die Kreuzreferenztabellen beim BSI herunterladen und unter *Kataloge* importieren.
3. **Personen.** Unter *Personen & Rechte → Benutzer verwalten* Konten anlegen und Rollen vergeben, oder als Betreiber unter *Betrieb* einen Identity Provider anbinden (Entra ID, OIDC, SAML). Beides braucht einen Keycloak-Service-Account: `deploy/keycloak/provisioning-client.sh`, Helm-Wert `betrieb.keycloakProvisioning` ([Betriebshandbuch](docs/betrieb.md#keycloak-gruppen-neuer-mandanten)). Ohne ihn verwaltest du Personen direkt in Keycloak.
4. **Zweiter Faktor.** Für `grc-admin`, `isb` und `berater` ist er Pflicht. Wer ihn gerade erst eingerichtet hat, wird bei der ersten Änderung gebeten, sich neu anzumelden.
5. **Backup.** Point-in-Time-Recovery der Datenbank einschalten und eine Wiederherstellung testen. Danach `audit/verify` ausführen.

## Updates

```sh
helm upgrade basalt oci://ghcr.io/jannikloehr/charts/grc-tool --version <neue Version> \
  -n basalt -f basalt-values.yaml
```

Migrationen laufen automatisch im Init-Container und sind rückwärtsverträglich. Vorher ein Backup anlegen und den [CHANGELOG](CHANGELOG.md) lesen.

## Wenn etwas nicht klappt

| Meldung | Ursache und Abhilfe |
|---|---|
| `helm install` bricht ab: `api.trustedProxies is required` | Adressbereich der Ingress- oder Gateway-Pods in `api.trustedProxies` eintragen. |
| API startet nicht: `runtime database role is too privileged` | Die Laufzeitrolle darf weder Superuser noch Schema-Eigentümer sein und kein `CREATE` auf `public` haben. Rollen nach dem [Betriebshandbuch](docs/betrieb.md#datenbank-postgresql--15) anlegen. |
| API startet nicht: `database connection without TLS` | In der Verbindungs-URI `sslmode=verify-full` und das CA-Zertifikat angeben. |
| Jede Anfrage endet mit 409 „Ersteinrichtung ausstehend“ | Die Ersteinrichtung ist noch nicht abgeschlossen (siehe oben). |
| Anmeldung schlägt mit „Invalid redirect uri“ fehl | Im Keycloak-Client `grc-web` die Redirect-URI und Web Origin auf die eigene Domain setzen. |
| Keycloak kann einen Identity Provider nicht abrufen | Bei eigener CA Keycloak die CA vertrauen lassen (`KC_TRUSTSTORE_PATHS`, siehe [docs/aks.md](docs/aks.md)). |
| „Für Änderungen mit dieser Rolle ist eine Anmeldung mit zweitem Faktor erforderlich“ | *Neu anmelden* wählen und den Einmalcode eingeben. Ein eigener Identity Provider muss den zweiten Faktor im Claim `amr` melden ([Betriebshandbuch](docs/betrieb.md#zwei-faktor-anmeldung)). |

Weitere Hinweise zu Betrieb, Monitoring und Wartung: [Betriebshandbuch](docs/betrieb.md).

## Deinstallieren

```sh
helm uninstall basalt -n basalt
```

Die Datenbank bleibt dabei unverändert. Einen einzelnen Mandanten löschst du vollständig mit `grc mandant-offboarding` ([Löschkonzept](docs/loeschkonzept.md)).
