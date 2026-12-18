#!/bin/sh
# Legt den Service-Account an, mit dem Grisma die Gruppen neuer Mandanten in
# Keycloak anlegt (optional, siehe docs/betrieb.md "Keycloak-Gruppen").
# Vorher mit kcadm.sh als Realm-Administrator anmelden.
#
# Rechte (realm-management): query-groups, view-realm, manage-users – für
# Mandantengruppen und die Benutzerverwaltung in Grisma (Personen anlegen,
# Rollen geben, Kennwort und zweiten Faktor zurücksetzen). Mit IDP=1
# (Standard) zusätzlich manage-identity-providers und view-identity-providers:
# Grisma bindet dann Entra ID, OIDC- und SAML-Anbieter an (Seite "Betrieb").
# manage-users ist weitreichend; wer das nicht will, nutzt das Skript je
# Mandant auf der Seite "Betrieb" und lässt GRC_KEYCLOAK_ADMIN_URL leer.
set -eu
K="${KCADM:-kcadm.sh}"
R="${REALM:-grc}"
C="${CLIENT_ID:-grc-provisioning}"
# SECRET (optional): fixed client secret, e.g. for a development stack;
# without it Keycloak generates one.
SECRET="${SECRET:-}"
IDP="${IDP:-1}"
RECHTE="query-groups view-realm manage-users"
if [ "$IDP" = "1" ]; then
  RECHTE="$RECHTE manage-identity-providers view-identity-providers"
fi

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
ARGS=""
for ROLLE in $RECHTE; do ARGS="$ARGS --rolename $ROLLE"; done
# shellcheck disable=SC2086
"$K" add-roles -r "$R" --uusername "service-account-$C" --cclientid realm-management $ARGS
ID=$("$K" get clients -r "$R" -q clientId="$C" --fields id --format csv --noquotes)
# Least privilege in the token: no "Full scope allowed" (deprecated, and it
# would put every role of the account into the token), only the roles
# above as scope mappings.
"$K" update "clients/$ID" -r "$R" -s fullScopeAllowed=false
RM=$("$K" get clients -r "$R" -q clientId=realm-management --fields id --format csv --noquotes)
ROLLEN="["
for ROLLE in $RECHTE; do
  RID=$("$K" get "clients/$RM/roles/$ROLLE" -r "$R" --fields id --format csv --noquotes)
  ROLLEN="$ROLLEN{\"id\":\"$RID\",\"name\":\"$ROLLE\"},"
done
ROLLEN="${ROLLEN%,}]"
echo "$ROLLEN" | "$K" create "clients/$ID/scope-mappings/clients/$RM" -r "$R" -f - >/dev/null
# Since Keycloak 26.8.2 the Admin REST API accepts only tokens with the
# audience of the Admin API, issued through the built-in client scope
# kc-admin-api (otherwise 401). Older versions have no such scope.
SCOPE=$("$K" get client-scopes -r "$R" --fields id,name --format csv --noquotes | grep ',kc-admin-api$' | cut -d, -f1 || true)
if [ -n "$SCOPE" ]; then
  "$K" update "clients/$ID/default-client-scopes/$SCOPE" -r "$R"
fi
echo "Secret für GRC_KEYCLOAK_CLIENT_SECRET:"
"$K" get "clients/$ID/client-secret" -r "$R" --fields value --format csv --noquotes
