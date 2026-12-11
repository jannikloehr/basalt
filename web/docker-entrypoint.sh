#!/bin/sh
# Writes runtime config from environment so one image works in every environment.
set -eu
mkdir -p /tmp/grc
# Only plain http(s) URLs without quotes/backslashes are written into JS.
url() {
  case "$1" in
    *[\"\'\\\<\>\`\$]*) echo "" ;;
    https://*|http://*) echo "$1" ;;
    *) echo "" ;;
  esac
}
PRIVACY_URL=$(url "${GRC_PRIVACY_URL:-}")
IMPRINT_URL=$(url "${GRC_IMPRINT_URL:-}")
cat > /tmp/grc/config.js <<CFG
window.__GRC_CONFIG__ = {
  oidcAuthority: "${GRC_OIDC_AUTHORITY:?GRC_OIDC_AUTHORITY is required}",
  oidcClientId: "${GRC_OIDC_CLIENT_ID:-grc-web}",
  idleTimeoutMinutes: ${GRC_IDLE_TIMEOUT_MINUTES:-30},
  privacyUrl: "${PRIVACY_URL}",
  imprintUrl: "${IMPRINT_URL}",
};
CFG
