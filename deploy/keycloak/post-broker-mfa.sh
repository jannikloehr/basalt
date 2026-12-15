#!/bin/sh
# Ergänzt einen bestehenden Realm um den Ablauf "post-broker-mfa": Wer sich
# über einen Identity Provider (Entra ID, OIDC, SAML) anmeldet und eine Rolle
# mit mfa-pflicht hat (grc-admin, isb, berater), bestätigt danach einen
# zweiten Faktor (TOTP) in Keycloak. Ohne ihn weist Basalt Änderungen dieser
# Rollen ab. Neue Realms aus deploy/keycloak/grc-realm.json haben den Ablauf
# schon. Basalt setzt ihn an jedem Identity Provider, den es anlegt.
# Vorher mit kcadm.sh als Realm-Administrator anmelden. Idempotent.
set -eu
K="${KCADM:-kcadm.sh}"
R="${REALM:-grc}"
F=post-broker-mfa
U=post-broker-mfa-bedingt

if "$K" get authentication/flows -r "$R" --fields alias --format csv --noquotes | grep -qx "$F"; then
  echo "Ablauf $F gibt es schon"
  exit 0
fi
"$K" create authentication/flows -r "$R" -s alias="$F" -s providerId=basic-flow -s topLevel=true -s builtIn=false \
  -s 'description=Nach Anmeldung über einen Identity Provider: TOTP Pflicht für Rolle mfa-pflicht' >/dev/null
"$K" create "authentication/flows/$F/executions/flow" -r "$R" -s alias="$U" -s type=basic-flow -s provider=registration-page-form \
  -s 'description=TOTP, wenn der Benutzer die Rolle mfa-pflicht hat' >/dev/null
"$K" create "authentication/flows/$U/executions/execution" -r "$R" -s provider=conditional-user-role >/dev/null
"$K" create "authentication/flows/$U/executions/execution" -r "$R" -s provider=auth-otp-form >/dev/null

# Anforderungen und Konfigurationen setzen.
"$K" get "authentication/flows/$F/executions" -r "$R" --format csv --noquotes --fields id,displayName,level | while IFS=, read -r ID NAME LEVEL; do
  case "$LEVEL:$NAME" in
    0:*)
      "$K" update "authentication/flows/$F/executions" -r "$R" -b "{\"id\":\"$ID\",\"requirement\":\"CONDITIONAL\"}" ;;
    1:*user\ role*|1:*User\ Role*|1:*Condition*)
      "$K" update "authentication/flows/$F/executions" -r "$R" -b "{\"id\":\"$ID\",\"requirement\":\"REQUIRED\"}"
      "$K" create "authentication/executions/$ID/config" -r "$R" -s alias=mfa-pflicht-rolle-broker \
        -s 'config.condUserRole=mfa-pflicht' -s 'config.negate=false' >/dev/null ;;
    1:*OTP*)
      "$K" update "authentication/flows/$F/executions" -r "$R" -b "{\"id\":\"$ID\",\"requirement\":\"REQUIRED\"}"
      "$K" create "authentication/executions/$ID/config" -r "$R" -s alias=amr-otp-broker \
        -s 'config."default.reference.value"=otp' -s 'config."default.reference.maxAge"=36000' >/dev/null ;;
  esac
done
echo "Ablauf $F angelegt. An bestehenden Identity Providern setzen: Post Login Flow = $F"
