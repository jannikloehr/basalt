#!/bin/sh
# Baut die Images aus dem Arbeitsstand in einer Azure Container Registry
# (az acr build, ohne lokales Docker): deploy/aks/acr-build.sh <acr> <tag>
# Beispiel: deploy/aks/acr-build.sh grismadevjl01 dev-$(git rev-parse --short HEAD)
#
# ACR-Tasks bauen ohne BuildKit: kein zweiter Build-Kontext und kein
# COPY --chmod. Für das Web-Image legt das Skript deshalb das Handbuch in
# eine temporäre Kopie und passt dort das Dockerfile an; das Repository
# bleibt unverändert.
set -eu
ACR="${1:?ACR-Name fehlt}"
TAG="${2:?Tag fehlt}"
REPO="${REPO:-jannikloehr}"
cd "$(dirname "$0")/../.."

az acr build -r "$ACR" -t "$REPO/api:$TAG" --build-arg "VERSION=$TAG" -f backend/Dockerfile backend --no-logs -o none
echo "api:$TAG gebaut"

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
rsync -a --exclude node_modules --exclude dist web/ "$TMP/"
mkdir -p "$TMP/_docs"
cp -R docs/handbuch "$TMP/_docs/handbuch"
chmod 0755 "$TMP"/*.sh "$TMP"/*.envsh 2>/dev/null || true
sed -i.bak -e 's#^COPY --from=docs handbuch /docs/handbuch#COPY _docs/handbuch /docs/handbuch#' \
  -e 's#^COPY --chmod=0755 #COPY #' "$TMP/Dockerfile"
az acr build -r "$ACR" -t "$REPO/web:$TAG" -f "$TMP/Dockerfile" "$TMP" --no-logs -o none
echo "web:$TAG gebaut"
