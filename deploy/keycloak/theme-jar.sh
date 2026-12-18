#!/bin/sh
# Builds the Grisma login theme as a Keycloak theme JAR:
#   sh deploy/keycloak/theme-jar.sh [ziel.jar]
# Copy the JAR into /opt/keycloak/providers/ (then "kc.sh build" or a
# start-dev) and select "grisma" as login theme of the realm. Details:
# docs/betrieb.md, section "Keycloak".
set -eu
cd "$(dirname "$0")"
ziel=$(cd "$(dirname "${1:-grisma-keycloak-theme.jar}")" && pwd)/$(basename "${1:-grisma-keycloak-theme.jar}")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/META-INF" "$tmp/theme"
cp -R themes/grisma "$tmp/theme/"
printf '{"themes":[{"name":"grisma","types":["login"]}]}\n' > "$tmp/META-INF/keycloak-themes.json"
rm -f "$ziel"
(cd "$tmp" && zip -q -r -X "$ziel" META-INF theme)
echo "$ziel"
