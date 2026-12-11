// Package auth validates Keycloak-issued JWT access tokens and exposes the
// authenticated principal (user, tenant, roles) via the request context.
package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
)

// Roles, configured as Keycloak realm roles.
const (
	RoleAdmin   = "grc-admin"
	RoleISB     = "isb"
	RoleEditor  = "editor"
	RoleAuditor = "auditor"
	RoleReader  = "reader"
)

var (
	ReadRoles   = []string{RoleAdmin, RoleISB, RoleEditor, RoleAuditor, RoleReader}
	WriteRoles  = []string{RoleAdmin, RoleISB, RoleEditor}
	DeleteRoles = []string{RoleAdmin, RoleISB}
	// AuditRoles may read the tenant-wide change log. It records what each
	// employee did, so access is restricted (works council / GDPR).
	AuditRoles = []string{RoleAdmin, RoleISB, RoleAuditor}
)

type Principal struct {
	Subject  string   `json:"subject"`
	Username string   `json:"username"`
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	TenantID string   `json:"tenantId"`
	Roles    []string `json:"roles"`
}

func (p Principal) HasAnyRole(roles ...string) bool {
	return slices.ContainsFunc(p.Roles, func(r string) bool { return slices.Contains(roles, r) })
}

// claims mirrors the parts of a Keycloak access token we rely on.
type claims struct {
	Subject           string   `json:"sub"`
	PreferredUsername string   `json:"preferred_username"`
	Name              string   `json:"name"`
	Email             string   `json:"email"`
	Groups            []string `json:"groups"`
	RealmAccess       struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
}

var (
	ErrNoTenant      = errors.New("user is not a member of exactly one tenant group")
	errMissingBearer = errors.New("missing bearer token")
)

// principalFromClaims maps token claims to a Principal. A user must belong to
// exactly one tenant group (e.g. "/tenants/acme"); multi-tenant users get a
// tenant switcher in a later milestone.
func principalFromClaims(c claims, tenantPrefix string) (Principal, error) {
	var tenants []string
	for _, g := range c.Groups {
		if t, ok := strings.CutPrefix(g, tenantPrefix); ok && t != "" && !strings.Contains(t, "/") {
			tenants = append(tenants, t)
		}
	}
	if len(tenants) != 1 {
		return Principal{}, ErrNoTenant
	}
	return Principal{
		Subject:  c.Subject,
		Username: c.PreferredUsername,
		Name:     c.Name,
		Email:    c.Email,
		TenantID: tenants[0],
		Roles:    c.RealmAccess.Roles,
	}, nil
}

type Verifier interface {
	Verify(ctx context.Context, rawToken string) (Principal, error)
}

type OIDCVerifier struct {
	verifier     *oidc.IDTokenVerifier
	tenantPrefix string
}

// NewOIDCVerifier verifies signatures against the JWKS URL and checks issuer,
// audience and expiry. go-oidc's IDTokenVerifier works for access tokens too,
// since Keycloak access tokens are JWTs with the same standard claims.
func NewOIDCVerifier(ctx context.Context, issuer, jwksURL, audience, tenantPrefix string) *OIDCVerifier {
	keySet := oidc.NewRemoteKeySet(ctx, jwksURL)
	return &OIDCVerifier{
		verifier:     oidc.NewVerifier(issuer, keySet, &oidc.Config{ClientID: audience}),
		tenantPrefix: tenantPrefix,
	}
}

func (v *OIDCVerifier) Verify(ctx context.Context, raw string) (Principal, error) {
	tok, err := v.verifier.Verify(ctx, raw)
	if err != nil {
		return Principal{}, err
	}
	var c claims
	if err := tok.Claims(&c); err != nil {
		return Principal{}, err
	}
	return principalFromClaims(c, v.tenantPrefix)
}

type ctxKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

func bearerToken(r *http.Request) (string, error) {
	h := r.Header.Get("Authorization")
	tok, ok := strings.CutPrefix(h, "Bearer ")
	if !ok || tok == "" {
		return "", errMissingBearer
	}
	return tok, nil
}

// Middleware authenticates every request. onError writes the error response,
// so this package stays independent of the API's error format.
func Middleware(v Verifier, onError func(w http.ResponseWriter, status int, detail string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, err := bearerToken(r)
			if err != nil {
				onError(w, http.StatusUnauthorized, err.Error())
				return
			}
			p, err := v.Verify(r.Context(), raw)
			if errors.Is(err, ErrNoTenant) {
				onError(w, http.StatusForbidden, err.Error())
				return
			}
			if err != nil {
				onError(w, http.StatusUnauthorized, "invalid token")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}
