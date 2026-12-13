#!/bin/sh
# Legt den Service-Account an, mit dem Basalt die Gruppen neuer Mandanten in
# Keycloak anlegt (optional, siehe docs/betrieb.md "Keycloak-Gruppen").
# Vorher mit kcadm.sh als Realm-Administrator anmelden.
#
# Rechte (realm-management): query-groups, view-realm, manage-users.
# manage-users ist weitreichend (auch Benutzer und Rollenzuordnungen); wer
# das nicht will, nutzt stattdessen das Skript je Mandant auf der Seite
# "Betrieb" und lässt GRC_KEYCLOAK_ADMIN_URL leer.
set -eu
K="${KCADM:-kcadm.sh}"
R="${REALM:-grc}"
C="${CLIENT_ID:-grc-provisioning}"
# SECRET (optional): fixed client secret, e.g. for a development stack;
# without it Keycloak generates one.
SECRET="${SECRET:-}"

if [ -z "$("$K" get clients -r "$R" -q clientId="$C" --fields id --format csv --noquotes)" ]; then
  "$K" create clients -r "$R" -s clientId="$C" -s enabled=true -s publicClient=false \
    -s serviceAccountsEnabled=true -s standardFlowEnabled=false -s directAccessGrantsEnabled=false \
    -s implicitFlowEnabled=false -s 'attributes."access.token.lifespan"=300' >/dev/null
  echo "Client $C angelegt"
fi
if [ -n "$SECRET" ]; then
  CID=$("$K" get clients -r "$R" -q clientId="$C" --fields id --format csv --noquotes)
  "$K" update "clients/$CID" -r "$R" -s secret="$SECRET"
fi
"$K" add-roles -r "$R" --uusername "service-account-$C" --cclientid realm-management \
  --rolename query-groups --rolename view-realm --rolename manage-users
ID=$("$K" get clients -r "$R" -q clientId="$C" --fields id --format csv --noquotes)
echo "Secret für GRC_KEYCLOAK_CLIENT_SECRET:"
"$K" get "clients/$ID/client-secret" -r "$R" --fields value --format csv --noquotes
