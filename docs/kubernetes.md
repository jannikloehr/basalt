# Installation auf Kubernetes (beliebiger Anbieter)

Basalt läuft auf jedem konformen Kubernetes ab Version 1.29: AKS, EKS, GKE, STACKIT SKE, IONOS, Open Telekom Cloud oder ein eigener Cluster. Das Helm-Chart setzt keine anbieterspezifischen Dienste voraus. Was es braucht, stellst du selbst bereit oder nimmst als Managed Service.

Die betrieblichen Details (Rollenmodell der Datenbank, Keycloak-Härtung, Ingress, Mail, Backups) stehen im [Betriebshandbuch](betrieb.md). Diese Seite ist die Schrittfolge. Für Azure gibt es eine eigene Anleitung: [aks.md](aks.md).

## Was im Cluster läuft und was nicht

| Komponente | Woher | Hinweis |
|---|---|---|
| API (`ghcr.io/jannikloehr/api`) | Chart | 2 Replikas, Migrationen im Init-Container |
| Web (`ghcr.io/jannikloehr/web`) | Chart | 2 Replikas, statisch (nginx) |
| Gotenberg (PDF) | Chart (`gotenberg.enabled`) | ohne Netzzugang, per NetworkPolicy abgeschottet |
| PostgreSQL ≥ 15 | **du** | Managed Service oder CloudNativePG, TLS Pflicht |
| OIDC-Anbieter (Keycloak) | **du** | Keycloak-Operator, Bitnami-Chart oder vorhandenes Keycloak |
| Ingress oder Gateway API, Zertifikate | **du** | Gateway API (`gateway.enabled`, z. B. Istio, Envoy Gateway, Cilium, AKS Application Routing) oder ein Ingress-Controller; cert-manager |
| SMTP (optional) | **du** | für E-Mail-Benachrichtigungen |

Basalt speichert alles in PostgreSQL, auch hochgeladene Nachweise. Es braucht weder Persistent Volumes noch Objektspeicher noch einen Message Broker. Hintergrundaufgaben laufen in der API. Bei mehreren Replikas geht trotzdem nichts doppelt raus: Jede Erinnerung wird über einen Eintrag in der Datenbank genau einmal beansprucht, Migrationen laufen nacheinander (Advisory Lock), und die Verankerung des Änderungsprotokolls schreibt auf jeder Replik dieselben Kettenköpfe ins Log.

## 1. Datenbank

Managed PostgreSQL ≥ 15 anlegen und darin das Rollenmodell aus dem [Betriebshandbuch](betrieb.md#datenbank-postgresql--15). Beispiele:

| Anbieter | Dienst |
|---|---|
| Azure | Azure Database for PostgreSQL – Flexible Server |
| AWS | Amazon RDS / Aurora PostgreSQL |
| Google Cloud | Cloud SQL for PostgreSQL |
| STACKIT | PostgreSQL Flex |
| ohne Managed Service | CloudNativePG im Cluster |

Die Datenbank sollte nur aus dem Cluster erreichbar sein (Private Endpoint oder VPC-Peering). Zwei Secrets im Namespace:

```sh
kubectl create namespace basalt
kubectl -n basalt create secret generic grc-db-app   --from-literal=uri='postgres://grc_app:…@db.intern:5432/grc?sslmode=verify-full&sslrootcert=/etc/grc/db-ca/ca.crt'
kubectl -n basalt create secret generic grc-db-owner --from-literal=uri='postgres://grc_owner:…@db.intern:5432/grc?sslmode=verify-full&sslrootcert=/etc/grc/db-ca/ca.crt'
kubectl -n basalt create secret generic grc-db-ca    --from-file=ca.crt=./db-ca.pem
```

Das CA-Zertifikat stellt der Anbieter bereit (z. B. das RDS-Bundle oder die DigiCert-Root bei Azure).

## 2. OIDC / Keycloak

Basalt meldet Personen über OpenID Connect an (Authorization Code mit PKCE). Die API prüft die Tokens gegen die JWKS des Ausstellers. Empfohlen ist Keycloak, das Entra ID, ADFS, Okta oder LDAP anbinden kann.

1. Realm aus `deploy/keycloak/grc-realm.json` importieren. Er enthält keine Nutzer und keine Mandanten, nur Rollen, Clients und den MFA-Ablauf.
2. Im Client `grc-web` die Redirect-URI und Web Origin auf `https://<deine-domain>/` setzen. Die Vorlage enthält nur localhost-Adressen.
3. Rollen (`grc-admin`, `isb`, `editor`, `berater`, `auditor`, `reader`) und bei Dienstleister-Betrieb die Gruppen `/tenants/<mandant>` vergeben. Einzelheiten stehen in [Rollen](rollen.md).
4. Mindestens eine Person mit `grc-admin` für die Ersteinrichtung anlegen.
5. Optional: Service-Account für die automatische Gruppenanlage (`betrieb.keycloakProvisioning`).

Ein anderer OIDC-Anbieter funktioniert, wenn er die Claims `realm_access.roles` (oder Gruppen), `groups`, `email`, `email_verified` und für die MFA-Pflicht `amr` liefert. Sonst Keycloak als Vermittler davorschalten.

## 3. Images aus dem privaten Repository

Die Images liegen privat in GHCR. Für den Zugriff aus dem Cluster ein GitHub-Token (fine-grained oder classic mit `read:packages`) anlegen:

```sh
kubectl -n basalt create secret docker-registry ghcr-pull \
  --docker-server=ghcr.io --docker-username=<github-user> --docker-password=<token>
```

Alternativ die Images in die Registry des Anbieters spiegeln (ACR, ECR, Artifact Registry, STACKIT Container Registry) und `image.registry` darauf setzen.

## 4. Werte-Datei

```yaml
# basalt-values.yaml
host: basalt.example.org
image:
  registry: ghcr.io/jannikloehr
  pullSecrets: [{ name: ghcr-pull }]
  # Für reproduzierbare Deployments per Digest pinnen (aus dem Release):
  # apiDigest: sha256:…
  # webDigest: sha256:…
oidc:
  issuer: https://sso.example.org/realms/grc
database:
  existingSecret: grc-db-app
  migrateSecret: grc-db-owner
  caSecret: grc-db-ca
api:
  trustedProxies: "10.0.0.0/8"     # Pflicht: Pod-Netz des Ingress-Controllers (z. B. AKS 10.244.0.0/16)
ingress:
  className: nginx                  # bzw. die Klasse des Anbieters
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt
  tlsSecretName: basalt-tls
networkPolicy:
  enabled: true
  ingressNamespaceSelector:          # Namespace des Ingress-Controllers
    kubernetes.io/metadata.name: ingress-nginx
  database:                          # Managed DB außerhalb des Clusters
    - ipBlock: { cidr: 10.20.0.0/24 }
  keycloak:
    - namespaceSelector:
        matchLabels: { kubernetes.io/metadata.name: keycloak }
mail:
  host: smtp.example.org
  from: "Basalt <basalt@example.org>"
  existingSecret: basalt-smtp
web:
  privacyUrl: https://example.org/datenschutz
  imprintUrl: https://example.org/impressum
```

Die NetworkPolicies erlauben standardmäßig nur den Verkehr, den Basalt braucht. Bei einer Datenbank außerhalb des Clusters gehört ihr Adressbereich als `ipBlock` unter `networkPolicy.database`, Keycloak entsprechend unter `networkPolicy.keycloak`. Der Port des SMTP-Servers wird automatisch freigegeben, sobald `mail.host` gesetzt ist. Alle Schalter stehen kommentiert in `deploy/helm/grc-tool/values.yaml`.

## 5. Installieren

```sh
helm registry login ghcr.io -u <github-user>        # Token mit read:packages
helm install basalt oci://ghcr.io/jannikloehr/charts/grc-tool --version 1.4.0 \
  -n basalt -f basalt-values.yaml
kubectl -n basalt rollout status deploy/basalt-grc-api
```

Die Signatur der Images und des Charts prüfst du vor der Installation mit cosign (siehe [SECURITY.md](../SECURITY.md)).

## 6. Ersteinrichtung

1. Den Einrichtungscode auslesen:
   ```sh
   kubectl -n basalt get secret basalt-grc-einrichtung -o jsonpath='{.data.code}' | base64 -d
   ```
2. `https://<deine-domain>` öffnen und mit der `grc-admin`-Person anmelden. Der Assistent fragt Betriebsmodell (Eigenbetrieb oder Dienstleister), Organisation, Mandant und den Code ab.
3. Unter *Kataloge* das IT-Grundschutz-Kompendium importieren, falls gewünscht. Grundschutz++, NIS2, DORA und OWASP AISVS sind mitgeliefert.

Bis zur Einrichtung beantwortet die API fachliche Anfragen mit 409 „Ersteinrichtung ausstehend“.

## 7. Betrieb

- **Updates:** `helm upgrade` mit der neuen Chart-Version. Migrationen laufen automatisch und sind rückwärtsverträglich (expand/contract). Vorher ein Backup anlegen.
- **Backups:** Point-in-Time-Recovery des Managed Service einschalten. Die Wiederherstellung regelmäßig testen, danach `audit/verify` ausführen.
- **Monitoring:** Prometheus-Metriken auf Port 9090 der API (`api.metrics`), strukturierte JSON-Logs auf stdout, Traces per OpenTelemetry an einen Collector (`api.tracing.endpoint`, z. B. für Grafana Tempo, Jaeger oder den Tracing-Dienst des Anbieters).
- **Skalierung:** API und Web sind zustandslos. Replikas erhöhen genügt, Sitzungen hängen am Token. Automatisch skalieren: `api.autoscaling.enabled` bzw. `web.autoscaling.enabled` (HorizontalPodAutoscaler auf CPU, braucht den metrics-server).
