#!/usr/bin/env bash
# Installs Grisma into a local kind cluster the way an operator would
# (CloudNativePG with TLS, Keycloak, ingress-nginx, Calico for
# NetworkPolicies) and checks that it works. Needs docker, kind, kubectl,
# helm, curl, openssl, jq. Usage: deploy/kind/test.sh [--keep]
set -euo pipefail
cd "$(dirname "$0")/../.."
KEEP=${1:-}
CALICO=v3.29.3
INGRESS=controller-v1.12.1
CNPG=1.25.1
NS=grisma

schritt() { printf '\n== %s\n' "$*"; }
warten() { kubectl wait "$@" --timeout=300s; }
# Waits until pods with the selector exist, then until they are ready.
pods_bereit() {
  for _ in $(seq 1 60); do
    [ -n "$(kubectl -n "$1" get pods -l "$2" -o name 2>/dev/null)" ] && break
    sleep 5
  done
  warten -n "$1" --for=condition=Ready pod -l "$2"
}
fehler() { echo "FEHLER: $*" >&2; exit 1; }

schritt "Cluster"
kind get clusters | grep -qx grisma || kind create cluster --config deploy/kind/kind-config.yaml
kubectl config use-context kind-grisma >/dev/null

schritt "Calico (NetworkPolicies)"
kubectl apply -f "https://raw.githubusercontent.com/projectcalico/calico/${CALICO}/manifests/calico.yaml" >/dev/null
pods_bereit kube-system k8s-app=calico-node
pods_bereit kube-system k8s-app=kube-dns

schritt "ingress-nginx"
kubectl apply -f "https://raw.githubusercontent.com/kubernetes/ingress-nginx/${INGRESS}/deploy/static/provider/kind/deploy.yaml" >/dev/null
pods_bereit ingress-nginx app.kubernetes.io/component=controller

schritt "CloudNativePG"
kubectl apply --server-side -f "https://github.com/cloudnative-pg/cloudnative-pg/releases/download/v${CNPG}/cnpg-${CNPG}.yaml" >/dev/null
warten -n cnpg-system --for=condition=Available deploy/cnpg-controller-manager
kubectl create namespace "$NS" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl apply -f deploy/kind/datenbank.yaml >/dev/null
for _ in $(seq 1 60); do kubectl -n "$NS" get secret grc-db-ca >/dev/null 2>&1 && break; sleep 5; done
warten -n "$NS" --for=condition=Ready cluster/grc-db

schritt "Keycloak"
kubectl create namespace keycloak --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n keycloak create configmap grc-realm --from-file=grc-realm.json=deploy/keycloak/grc-realm.json --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl apply -f deploy/kind/keycloak.yaml >/dev/null
warten -n keycloak --for=condition=Available deploy/keycloak
KC="kubectl -n keycloak exec deploy/keycloak -- /opt/keycloak/bin/kcadm.sh"
$KC config credentials --server http://localhost:8080 --realm master --user admin --password admin >/dev/null
# Test only: plain http and a password grant to get a token without a browser.
$KC update realms/grc -s sslRequired=NONE
CID=$($KC get clients -r grc -q clientId=grc-web --fields id --format csv --noquotes)
$KC update "clients/$CID" -r grc -s directAccessGrantsEnabled=true
$KC create users -r grc -s username=betrieb -s enabled=true -s email=betrieb@example.org -s emailVerified=true \
  -s firstName=Test -s lastName=Betrieb 2>/dev/null || true
$KC set-password -r grc --username betrieb --new-password Kind-Test-Pw-2026!x 2>/dev/null || true  # rerun: password history
$KC add-roles -r grc --uusername betrieb --rolename grc-admin

schritt "Images (lokal gebaut)"
docker build -q --build-context docs=docs -t grisma.local/api:kind backend >/dev/null
docker build -q --build-context docs=docs -t grisma.local/web:kind web >/dev/null
kind load docker-image grisma.local/api:kind grisma.local/web:kind --name grisma

schritt "Grisma per Helm"
openssl req -x509 -newkey rsa:2048 -nodes -days 7 -subj "/CN=grisma.localtest.me" \
  -keyout /tmp/grisma-kind.key -out /tmp/grisma-kind.crt 2>/dev/null
kubectl -n "$NS" create secret tls grisma-tls --cert=/tmp/grisma-kind.crt --key=/tmp/grisma-kind.key --dry-run=client -o yaml | kubectl apply -f - >/dev/null
ERSTINSTALLATION=true
helm status grisma -n "$NS" >/dev/null 2>&1 && ERSTINSTALLATION=false
helm upgrade --install grisma deploy/helm/grc-tool -n "$NS" -f deploy/kind/values-kind.yaml --set ingress.tlsSecretName=grisma-tls --wait --timeout 10m
if [ "$ERSTINSTALLATION" = false ]; then
  # Same image tag: restart so the freshly loaded images run.
  kubectl -n "$NS" rollout restart deploy/grisma-grc-api deploy/grisma-grc-web >/dev/null
  kubectl -n "$NS" rollout status deploy/grisma-grc-api --timeout=300s
fi

schritt "Prüfungen"
API=https://grisma.localtest.me:8443/api/v1
# 1. Both API pods ready; the migration ran once successfully, the second
#    replica found nothing to do (advisory lock).
kubectl -n "$NS" get pods
[ "$(kubectl -n "$NS" get deploy grisma-grc-api -o jsonpath='{.status.readyReplicas}')" = 2 ] || fehler "API nicht bereit"
NEUSTARTS=$(kubectl -n "$NS" get pods -l app.kubernetes.io/component=api -o jsonpath='{range .items[*]}{.status.initContainerStatuses[0].restartCount}{" "}{end}')
# Pods still terminating after a rerun's restart are listed too.
[ -z "$(tr -d ' 0' <<<"$NEUSTARTS")" ] || fehler "Init-Container (Migration) neu gestartet: $NEUSTARTS"
if [ "$ERSTINSTALLATION" = true ]; then
  # Read the logs first: grep -q would end the pipe early and pipefail
  # would count kubectl's SIGPIPE as a failure.
  MIGRATION=$(kubectl -n "$NS" logs -l app.kubernetes.io/component=api -c migrate --tail=-1)
  grep -q "catalog up to date" <<<"$MIGRATION" || fehler "zweite Replik hat Kataloge erneut importiert"
fi
# 2. Web over TLS, API without token: 401.
curl -s --cacert /tmp/grisma-kind.crt -o /dev/null -w '%{http_code}' https://grisma.localtest.me:8443/ | grep -q 200 || fehler "Web nicht erreichbar"
curl -s --cacert /tmp/grisma-kind.crt -o /dev/null -w '%{http_code}' "$API/me" | grep -q 401 || fehler "API ohne Token nicht 401"
# 3. With a token from Keycloak: signed in, setup pending (409).
TOKEN=$(curl -s -d grant_type=password -d client_id=grc-web -d username=betrieb -d password=Kind-Test-Pw-2026!x \
  http://sso.localtest.me:8088/realms/grc/protocol/openid-connect/token | jq -r .access_token)
[ -n "$TOKEN" ] && [ "$TOKEN" != null ] || fehler "kein Token von Keycloak"
curl -s --cacert /tmp/grisma-kind.crt -H "Authorization: Bearer $TOKEN" "$API/me" | jq -e '.username == "betrieb"' >/dev/null || fehler "/me mit Token"
curl -s --cacert /tmp/grisma-kind.crt -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $TOKEN" "$API/verbuende" | grep -q 409 || fehler "Ersteinrichtung nicht ausstehend"
# 4. NetworkPolicies are enforced: Gotenberg must not reach anything.
if kubectl -n "$NS" exec deploy/grisma-grc-gotenberg -- timeout 5 bash -c 'echo > /dev/tcp/keycloak.keycloak.svc/8080' 2>/dev/null; then
  fehler "Gotenberg erreicht Keycloak – NetworkPolicy greift nicht"
fi
echo
echo "OK: Installation, Migration, TLS zur Datenbank, OIDC und NetworkPolicies funktionieren."
echo "Browser: https://grisma.localtest.me:8443 (selbst signiert), Anmeldung betrieb / Kind-Test-Pw-2026!x"
[ "$KEEP" = --keep ] || { schritt "Aufräumen"; kind delete cluster --name grisma; }
