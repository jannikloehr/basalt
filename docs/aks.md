# Basalt auf Azure Kubernetes Service (AKS)

Die allgemeine Schrittfolge steht in [kubernetes.md](kubernetes.md), die betrieblichen Details im [Betriebshandbuch](betrieb.md). Diese Seite ergänzt, was auf Azure anders ist. Beispielwerte: [`deploy/aks/values-aks.yaml`](../deploy/aks/values-aks.yaml).

## Überblick

| Baustein | auf Azure |
|---|---|
| Cluster | AKS Standard (oder Automatic), Kubernetes ≥ 1.29 |
| Netzwerk | Azure CNI Overlay **powered by Cilium** – setzt NetworkPolicies durch |
| Eingang | Application Routing mit **Gateway API** (`approuting-istio`); ingress-nginx wird seit März 2026 nicht mehr gepflegt, das NGINX-Add-on nur noch bis November 2026 |
| Zertifikat | Azure Key Vault über die Gateway-Integration oder cert-manager |
| Datenbank | Azure Database for PostgreSQL – Flexible Server, private Anbindung |
| Images | Azure Container Registry, an den Cluster angebunden |
| Anmeldung | Keycloak im Cluster (Operator), Entra ID als Identity Provider in Keycloak |
| Monitoring | Azure Monitor (Container Insights, verwaltetes Prometheus) |

## 1. Cluster

```sh
az aks create -g $RG -n $CLUSTER \
  --network-plugin azure --network-plugin-mode overlay --network-dataplane cilium \
  --enable-gateway-api --enable-app-routing-istio \
  --enable-oidc-issuer --enable-workload-identity \
  --enable-addons azure-keyvault-secrets-provider \
  --attach-acr $ACR
# Bestehender Cluster: az aks update … --enable-gateway-api --enable-app-routing-istio
az aks approuting enable -g $RG -n $CLUSTER     # Operator für die Key-Vault-/DNS-Integration
kubectl get gatewayclass approuting-istio      # ACCEPTED=True
```

Das Pod-Netz von Azure CNI Overlay ist standardmäßig `10.244.0.0/16`; diesen Bereich trägst du unter `api.trustedProxies` ein (die Gateway-Proxys laufen dort).

## 2. Images in die ACR spiegeln (optional)

Die Images lassen sich direkt aus GHCR ziehen. Wer sie lieber aus der eigenen ACR bezieht (keine Abhängigkeit von GHCR, Scans in Defender for Containers):

```sh
for img in api web; do
  az acr import -n $ACR --source ghcr.io/jannikloehr/$img:1.5.1 --image jannikloehr/$img:1.5.1
done
```

Mit `--attach-acr` braucht der Cluster kein Pull-Secret. `image.registry` zeigt auf `<acr>.azurecr.io/jannikloehr`. Die Signaturen prüfst du vor dem Import mit cosign ([SECURITY.md](../SECURITY.md)).

## 3. Datenbank (Flexible Server)

- Server mit **privatem Zugriff** (VNet-Integration im delegierten Subnetz oder Private Endpoint) im VNet des Clusters, PostgreSQL ≥ 15, Hochverfügbarkeit nach Bedarf, Backup mit Point-in-Time-Recovery.
- Serverparameter `ssl_min_protocol_version` auf `TLSv1.2` oder `TLSv1.3`.
- Rollenmodell als Server-Administrator anlegen ([betrieb.md](betrieb.md#datenbank-postgresql--15)), dann **in der Datenbank `grc`**:
  ```sql
  GRANT CREATE, USAGE ON SCHEMA public TO grc_owner;
  GRANT USAGE ON SCHEMA public TO grc_runtime;
  REVOKE CREATE ON SCHEMA public FROM PUBLIC;
  ```
  Auf Azure gehört `public` der Rolle `azure_pg_admin` und steht allen offen; ohne das `REVOKE` verweigert die API den Start. Bei PostgreSQL 16 vorher `GRANT grc_owner TO <admin>`, damit `CREATE DATABASE grc OWNER grc_owner` gelingt.
- CA-Datei aus den Wurzeln *DigiCert Global Root G2* und *Microsoft RSA Root CA 2017* (keine Zwischen- oder Serverzertifikate – Azure wechselt sie ohne Ankündigung):
  ```sh
  curl -sO https://cacerts.digicert.com/DigiCertGlobalRootG2.crt.pem
  curl -s "https://www.microsoft.com/pkiops/certs/Microsoft%20RSA%20Root%20Certificate%20Authority%202017.crt" \
    | openssl x509 -inform DER -outform PEM > MicrosoftRSARoot2017.pem
  cat DigiCertGlobalRootG2.crt.pem MicrosoftRSARoot2017.pem > db-ca.pem
  kubectl -n basalt create secret generic grc-db-ca --from-file=ca.crt=db-ca.pem
  ```
- Verbindungs-URIs mit dem Servernamen `<server>.postgres.database.azure.com` (auch über die private DNS-Zone), `sslmode=verify-full&sslrootcert=/etc/grc/db-ca/ca.crt`.
- `networkPolicy.database`: der Adressbereich des delegierten Subnetzes bzw. des Private Endpoints als `ipBlock`.

## 4. Keycloak

Keycloak läuft im Namespace `keycloak` (Keycloak-Operator) mit eigener Datenbank auf demselben Flexible Server. Für den Operator die eingebaute Ingress-Erzeugung abschalten (`spec.ingress.enabled: false`) und Keycloak ebenfalls über ein Gateway veröffentlichen (eigene `HTTPRoute`, Hostname z. B. `sso.example.org`). Realm aus `deploy/keycloak/grc-realm.json` importieren, das Login-Theme als JAR einbinden ([betrieb.md](betrieb.md#keycloak)). Entra ID bindest du in Keycloak als OpenID-Connect-Identity-Provider an und bildest Gruppen auf Rollen bzw. `/tenants/<mandant>` ab.

**Eigene Zertifizierungsstelle:** Spricht ein Identity Provider (oder das Gateway, über das Keycloak sich selbst erreicht) mit einem Zertifikat einer firmeneigenen CA, braucht Keycloak deren Wurzel: als ConfigMap einbinden und `KC_TRUSTSTORE_PATHS=/etc/<pfad>/ca.crt` setzen. Sonst scheitert das Verbinden in Basalt mit „Konfiguration des Identity Providers ist nicht abrufbar“ (im Keycloak-Log: `unable to find valid certification path`). Für Entra ID, Okta und andere mit öffentlichen Zertifikaten ist nichts zu tun.

Basalt erreicht Keycloak für die JWKS im Cluster (`oidc.jwksUrl: http://keycloak-service.keycloak:8080/realms/grc/protocol/openid-connect/certs` mit `allowInsecureJwks` nur, wenn Keycloak intern kein TLS spricht; besser über den internen HTTPS-Port).

## 5. Zertifikat

**Variante A – Key Vault (empfohlen auf Azure):** Zertifikat in Key Vault, eine benutzerzugewiesene verwaltete Identität mit der Rolle *Key Vault Secrets User*, eine föderierte Anmeldeinformation für `system:serviceaccount:basalt:basalt-gateway-tls` und ein ServiceAccount dieses Namens mit dem Label `azure.workload.identity/use: "true"`. In den Werten:

```yaml
gateway:
  tlsSecretName: ""
  tlsOptions:
    kubernetes.azure.com/tls-cert-keyvault-uri: https://<vault>.vault.azure.net/certificates/<zertifikat>
    kubernetes.azure.com/tls-cert-service-account: basalt-gateway-tls
```

Der Application-Routing-Operator legt das Secret `kv-gw-cert-<release>-grc-https` an und hält es bei Rotationen aktuell.

**Variante B – cert-manager:** Ein Certificate für den Hostnamen mit Ziel-Secret `basalt-tls` (`gateway.tlsSecretName`).

## 5a. Zugriff beschränken und Client-Adressen erhalten

**Nur bestimmte Netze:** Die Annotation `service.beta.kubernetes.io/azure-allowed-ip-ranges` am Gateway (`gateway.infrastructure.annotations` bzw. `spec.infrastructure.annotations` eines gemeinsamen Gateways) legt die NSG-Regel des Load Balancers auf diese Quellen fest, kommagetrennt als CIDR.

**Client-Adressen:** Der verwaltete Istio-Gateway-Service steht auf `externalTrafficPolicy: Cluster`; dann sieht Basalt nur Knotenadressen (`10.224.x`), und alle teilen sich ein Rate-Limit. Abhilfe ist `Local` – aber nur zusammen mit passenden Health-Probes: Der Controller setzt Probes auf Port 10256, die auf *jedem* Knoten „gesund“ melden, und der Load Balancer schickt Anfragen dann an Knoten ohne Gateway-Pod (Verbindungen werden abgewiesen). Eine ConfigMap im Namespace des Gateways, per `parametersRef` eingebunden, überschreibt beides (Annotationen am Gateway selbst überschreibt der Controller wieder):

```yaml
apiVersion: v1
kind: ConfigMap
metadata: { name: gateway-params, namespace: basalt }
data:
  service: |
    metadata:
      annotations:
        service.beta.kubernetes.io/port_80_health-probe_port: "32578"
        service.beta.kubernetes.io/port_443_health-probe_port: "32578"
        service.beta.kubernetes.io/port_15021_health-probe_port: "32578"
    spec:
      externalTrafficPolicy: Local
      healthCheckNodePort: 32578
```

```yaml
gateway:
  infrastructure:
    parametersRef: { group: "", kind: ConfigMap, name: gateway-params }
    annotations:
      service.beta.kubernetes.io/azure-allowed-ip-ranges: "203.0.113.0/24,198.51.100.7/32"
```

Den Port (30000–32767) wählst du frei; er muss im Cluster unbenutzt sein. Gemessen auf AKS 1.36 mit `approuting-istio`: vorher protokollierte die API `10.224.0.5`, danach die echte Adresse; 15 von 15 Anfragen kamen durch.

## 6. Installieren und prüfen

```sh
helm install basalt oci://ghcr.io/jannikloehr/charts/grc-tool --version 1.5.1 \
  -n basalt -f values-aks.yaml
kubectl -n basalt wait --for=condition=programmed gateway/basalt-grc --timeout=300s
kubectl -n basalt get gateway basalt-grc -o jsonpath='{.status.addresses[0].value}'   # öffentliche IP → DNS-Eintrag
kubectl -n basalt rollout status deploy/basalt-grc-api
```

Danach die Ersteinrichtung wie in [kubernetes.md](kubernetes.md#6-ersteinrichtung).

Prüfliste:
- `https://<host>/` lädt, Anmeldung über Keycloak klappt, `/api/v1/me` liefert die Person.
- Die API-Logs zeigen echte Client-Adressen (sonst stimmt `api.trustedProxies` nicht).
- NetworkPolicies greifen: aus einem Test-Pod in einem fremden Namespace ist `basalt-grc-api:8080` nicht erreichbar.
- Gotenberg erreicht nichts im Netz (PDF-Export funktioniert trotzdem).

## 7. Betrieb auf Azure

- **Monitoring:** Container Insights für Logs; verwaltetes Prometheus liest die Metriken (`api.metrics.enabled`, Annotationen `prometheus.io/*`). In `networkPolicy.monitoringNamespaceSelector` den Namespace der Prometheus-Agenten (`kube-system`) eintragen.
- **Skalierung:** `api.autoscaling.enabled` nutzt den metrics-server von AKS. Die Datenbankverbindungen (`database.maxConns` × Replikas) müssen unter `max_connections` des Flexible Server bleiben.
- **Updates:** Knoten-Images und Kubernetes über Wartungsfenster; Basalt mit `helm upgrade` (Migrationen laufen im Init-Container).
- **Sicherung:** PITR des Flexible Server; Wiederherstellung regelmäßig testen und danach `audit/verify` ausführen.
