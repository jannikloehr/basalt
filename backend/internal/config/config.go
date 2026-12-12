// Package config loads runtime configuration from environment variables.
// All security-relevant settings default to the strict variant; relaxations
// must be enabled explicitly and are logged as warnings.
package config

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr string // GRC_LISTEN_ADDR, default ":8080"

	// DatabaseURL is the least-privilege runtime role (member of grc_runtime).
	DatabaseURL string // GRC_DATABASE_URL (required)
	// MigrateDatabaseURL is the schema owner. If set, "serve" migrates on
	// startup (development); in Kubernetes "grc migrate" runs as init container.
	MigrateDatabaseURL string // GRC_MIGRATE_DATABASE_URL
	DBMaxConns         int32  // GRC_DB_MAX_CONNS, default 20
	DBStatementTimeout time.Duration
	// Relaxations for local development only.
	DBAllowInsecure       bool // GRC_DB_ALLOW_INSECURE: no TLS to the database
	DBAllowPrivilegedRole bool // GRC_DB_ALLOW_PRIVILEGED_ROLE: skip least-privilege check

	OIDCIssuer     string   // GRC_OIDC_ISSUER (required): expected "iss"
	OIDCJWKSURL    string   // GRC_OIDC_JWKS_URL, default <issuer>/protocol/openid-connect/certs
	OIDCAudience   string   // GRC_OIDC_AUDIENCE, default "grc-api"
	OIDCAllowedAZP []string // GRC_OIDC_ALLOWED_AZP, comma-separated, default "grc-web"
	// OIDCAllowInsecureJWKS permits an http:// JWKS URL (in-cluster/dev only).
	OIDCAllowInsecureJWKS bool   // GRC_OIDC_ALLOW_INSECURE_JWKS
	TenantGroupPrefix     string // GRC_TENANT_GROUP_PREFIX, default "/tenants/"

	// Keycloak Admin API for creating the groups of new tenants (optional;
	// without it the operator runs a generated kcadm.sh script).
	KeycloakAdminURL     string // GRC_KEYCLOAK_ADMIN_URL, e.g. http://keycloak:8080
	KeycloakRealm        string // GRC_KEYCLOAK_REALM, default from the issuer (/realms/<name>)
	KeycloakClientID     string // GRC_KEYCLOAK_CLIENT_ID (service account)
	KeycloakClientSecret string // GRC_KEYCLOAK_CLIENT_SECRET

	// TrustedProxies: only requests from these networks may set X-Forwarded-For.
	TrustedProxies []netip.Prefix // GRC_TRUSTED_PROXIES, comma-separated CIDRs
	// RateLimit: requests per minute per client IP for the API (0 = off).
	RateLimit int // GRC_RATE_LIMIT_PER_MINUTE, default 600
}

// LoadDB loads only what "grc migrate" needs.
func LoadDB() (Config, error) {
	c := Config{
		DatabaseURL:        os.Getenv("GRC_DATABASE_URL"),
		MigrateDatabaseURL: os.Getenv("GRC_MIGRATE_DATABASE_URL"),
		DBAllowInsecure:    boolEnv("GRC_DB_ALLOW_INSECURE"),
	}
	if c.MigrateDatabaseURL == "" && c.DatabaseURL == "" {
		return c, fmt.Errorf("missing GRC_MIGRATE_DATABASE_URL")
	}
	return c, nil
}

func Load() (Config, error) {
	c := Config{
		ListenAddr:            env("GRC_LISTEN_ADDR", ":8080"),
		DatabaseURL:           os.Getenv("GRC_DATABASE_URL"),
		MigrateDatabaseURL:    os.Getenv("GRC_MIGRATE_DATABASE_URL"),
		DBAllowInsecure:       boolEnv("GRC_DB_ALLOW_INSECURE"),
		DBAllowPrivilegedRole: boolEnv("GRC_DB_ALLOW_PRIVILEGED_ROLE"),
		OIDCIssuer:            strings.TrimRight(os.Getenv("GRC_OIDC_ISSUER"), "/"),
		OIDCAudience:          env("GRC_OIDC_AUDIENCE", "grc-api"),
		OIDCAllowInsecureJWKS: boolEnv("GRC_OIDC_ALLOW_INSECURE_JWKS"),
		TenantGroupPrefix:     env("GRC_TENANT_GROUP_PREFIX", "/tenants/"),
	}
	c.OIDCJWKSURL = env("GRC_OIDC_JWKS_URL", c.OIDCIssuer+"/protocol/openid-connect/certs")
	c.KeycloakAdminURL = strings.TrimRight(os.Getenv("GRC_KEYCLOAK_ADMIN_URL"), "/")
	c.KeycloakClientID = os.Getenv("GRC_KEYCLOAK_CLIENT_ID")
	c.KeycloakClientSecret = os.Getenv("GRC_KEYCLOAK_CLIENT_SECRET")
	realm := ""
	if _, r, ok := strings.Cut(c.OIDCIssuer, "/realms/"); ok {
		realm = r
	}
	c.KeycloakRealm = env("GRC_KEYCLOAK_REALM", realm)
	c.OIDCAllowedAZP = splitList(env("GRC_OIDC_ALLOWED_AZP", "grc-web"))

	var errs []string
	var err error
	if c.DBMaxConns, err = intEnv("GRC_DB_MAX_CONNS", 20); err != nil {
		errs = append(errs, err.Error())
	}
	timeoutSec, err := intEnv("GRC_DB_STATEMENT_TIMEOUT_SECONDS", 15)
	if err != nil {
		errs = append(errs, err.Error())
	}
	c.DBStatementTimeout = time.Duration(timeoutSec) * time.Second
	rl, err := intEnv("GRC_RATE_LIMIT_PER_MINUTE", 600)
	if err != nil {
		errs = append(errs, err.Error())
	}
	c.RateLimit = int(rl)
	for _, p := range splitList(os.Getenv("GRC_TRUSTED_PROXIES")) {
		pfx, err := netip.ParsePrefix(p)
		if err != nil {
			errs = append(errs, "GRC_TRUSTED_PROXIES: "+err.Error())
			continue
		}
		c.TrustedProxies = append(c.TrustedProxies, pfx)
	}

	if c.DatabaseURL == "" {
		errs = append(errs, "missing GRC_DATABASE_URL")
	}
	if c.OIDCIssuer == "" {
		errs = append(errs, "missing GRC_OIDC_ISSUER")
	}
	if !strings.HasPrefix(c.OIDCJWKSURL, "https://") && !c.OIDCAllowInsecureJWKS {
		errs = append(errs, "GRC_OIDC_JWKS_URL must use https (or set GRC_OIDC_ALLOW_INSECURE_JWKS=true for in-cluster/dev)")
	}
	if len(errs) > 0 {
		return c, fmt.Errorf("configuration: %s", strings.Join(errs, "; "))
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func boolEnv(key string) bool {
	b, _ := strconv.ParseBool(os.Getenv(key))
	return b
}

func intEnv(key string, def int32) (int32, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil || n < 0 {
		return def, fmt.Errorf("%s must be a non-negative integer", key)
	}
	return int32(n), nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
