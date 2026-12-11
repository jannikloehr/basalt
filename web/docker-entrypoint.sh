#!/bin/sh
# Writes runtime config from environment so one image works in every environment.
set -eu
mkdir -p /tmp/grc
cat > /tmp/grc/config.js <<CFG
window.__GRC_CONFIG__ = {
  oidcAuthority: "${GRC_OIDC_AUTHORITY:?GRC_OIDC_AUTHORITY is required}",
  oidcClientId: "${GRC_OIDC_CLIENT_ID:-grc-web}",
  idleTimeoutMinutes: ${GRC_IDLE_TIMEOUT_MINUTES:-30},
};
CFG
