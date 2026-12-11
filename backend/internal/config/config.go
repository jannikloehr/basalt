// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	ListenAddr  string // GRC_LISTEN_ADDR, default ":8080"
	DatabaseURL string // GRC_DATABASE_URL (required)

	// OIDCIssuer is the expected "iss" claim (the URL browsers use for Keycloak).
	OIDCIssuer string // GRC_OIDC_ISSUER (required)
	// OIDCJWKSURL is where the API fetches signing keys. It may differ from the
	// issuer inside a cluster (internal service DNS vs. public hostname).
	OIDCJWKSURL string // GRC_OIDC_JWKS_URL, default <issuer>/protocol/openid-connect/certs
	// OIDCAudience is the required "aud" claim of access tokens.
	OIDCAudience string // GRC_OIDC_AUDIENCE, default "grc-api"
	// TenantGroupPrefix marks Keycloak groups that represent tenants.
	TenantGroupPrefix string // GRC_TENANT_GROUP_PREFIX, default "/tenants/"
}

func Load() (Config, error) {
	c := Config{
		ListenAddr:        env("GRC_LISTEN_ADDR", ":8080"),
		DatabaseURL:       os.Getenv("GRC_DATABASE_URL"),
		OIDCIssuer:        strings.TrimRight(os.Getenv("GRC_OIDC_ISSUER"), "/"),
		OIDCAudience:      env("GRC_OIDC_AUDIENCE", "grc-api"),
		TenantGroupPrefix: env("GRC_TENANT_GROUP_PREFIX", "/tenants/"),
	}
	c.OIDCJWKSURL = env("GRC_OIDC_JWKS_URL", c.OIDCIssuer+"/protocol/openid-connect/certs")

	var missing []string
	if c.DatabaseURL == "" {
		missing = append(missing, "GRC_DATABASE_URL")
	}
	if c.OIDCIssuer == "" {
		missing = append(missing, "GRC_OIDC_ISSUER")
	}
	if len(missing) > 0 {
		return c, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
