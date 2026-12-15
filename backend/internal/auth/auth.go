// Package auth validates Keycloak-issued JWT access tokens and exposes the
// authenticated principal (user, tenant, roles) via the request context.
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-chi/chi/v5/middleware"
)

// Roles, configured as Keycloak realm roles (see docs/rollen.md).
const (
	RoleAdmin   = "grc-admin" // technical administration of the tenant
	RoleISB     = "isb"       // information security officer: everything
	RoleEditor  = "editor"    // Bearbeiter: documents the implementation
	RoleBerater = "berater"   // consultant: sets up and documents, no approvals
	RoleAuditor = "auditor"   // reads everything, records audit results
	RoleReader  = "reader"
)

var (
	ReadRoles = []string{RoleAdmin, RoleISB, RoleEditor, RoleBerater, RoleAuditor, RoleReader}
	// WriteRoles document: structure, protection needs, implementation,
	// evidence, risks. Auditors are not among them (independence).
	WriteRoles = []string{RoleAdmin, RoleISB, RoleEditor, RoleBerater}
	// ManageRoles set up a tenant: catalogue and data imports, brandings.
	ManageRoles = []string{RoleAdmin, RoleISB, RoleBerater}
	// DeleteRoles delete information domains, catalogues and risks and set
	// tenant-wide rules (risk matrix, NIS2).
	DeleteRoles = []string{RoleAdmin, RoleISB}
	// ApproveRoles approve accepted risks (four-eyes principle). External
	// consultants may not accept risks on behalf of the organisation.
	ApproveRoles = []string{RoleAdmin, RoleISB}
	// AuditRoles may read the tenant-wide change log. It records what each
	// employee did, so access is restricted (works council / GDPR).
	AuditRoles = []string{RoleAdmin, RoleISB, RoleAuditor}
	// AuditPlanRoles plan audits and choose their checkpoints.
	AuditPlanRoles = []string{RoleAdmin, RoleISB, RoleAuditor, RoleBerater}
	// AlleVerbuendeRoles see every information domain of the tenant, also
	// restricted ones (and the tenant-wide change log).
	AlleVerbuendeRoles = []string{RoleAdmin, RoleISB, RoleAuditor}
	// AuditResultRoles record results and findings of audit checkpoints.
	AuditResultRoles = []string{RoleAdmin, RoleISB, RoleAuditor}
)

type Principal struct {
	Subject  string `json:"subject"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	// EmailVerified: the identity provider confirmed the address; only
	// then Basalt sends notifications to it.
	EmailVerified bool     `json:"emailVerified"`
	TenantID      string   `json:"tenantId"` // active tenant ("" = several, none selected)
	Roles         []string `json:"roles"`    // roles in the active tenant
	// Mandanten lists every tenant of the person (consultants: several).
	Mandanten []Mandant `json:"mandanten"`
	// Groups are the full group paths from the token (groups that follow
	// the identity provider).
	Groups []string `json:"-"`
	// RealmRoles are the known roles granted realm-wide (all tenants).
	RealmRoles []string `json:"-"`
	// Betrieb is the deployment model of the instance ("" = initial setup
	// pending), set by Betrieb.Resolve.
	Betrieb string `json:"betrieb"`
	// Betreiber operates the instance (realm role grc-admin): initial setup
	// and, for service providers, the tenant register.
	Betreiber bool `json:"betreiber"`
	// AMR lists the authentication methods of the session (RFC 8176),
	// e.g. "pwd", "otp".
	AMR []string `json:"amr"`
	// APIToken: an integration authenticated with a Basalt API token, not
	// a person (no personal settings, no directory entry).
	APIToken bool `json:"apiToken,omitempty"`
}

// MFARoles must have authenticated with a second factor when MFA is enforced.
var MFARoles = []string{RoleAdmin, RoleISB, RoleBerater}

// HasMFA reports whether the session used a second factor.
func (p Principal) HasMFA() bool {
	return slices.ContainsFunc(p.AMR, func(m string) bool {
		return slices.Contains([]string{"otp", "mfa", "hwk", "swk", "sms", "mca"}, m)
	})
}

func (p Principal) HasAnyRole(roles ...string) bool {
	return slices.ContainsFunc(p.Roles, func(r string) bool { return slices.Contains(roles, r) })
}

// claims mirrors the parts of a Keycloak access token we rely on.
type claims struct {
	Subject           string   `json:"sub"`
	Typ               string   `json:"typ"` // Keycloak: "Bearer" for access tokens, "ID" for ID tokens
	AuthorizedParty   string   `json:"azp"`
	IssuedAt          int64    `json:"iat"`
	PreferredUsername string   `json:"preferred_username"`
	Name              string   `json:"name"`
	Email             string   `json:"email"`
	EmailVerified     bool     `json:"email_verified"`
	Groups            []string `json:"groups"`
	AMR               []string `json:"amr"`
	RealmAccess       struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
}

var (
	ErrNoTenant = errors.New("user is not a member of any tenant group")
	// ErrBetrieb: the deployment model could not be loaded (database).
	ErrBetrieb       = errors.New("deployment model unavailable")
	errMissingBearer = errors.New("missing bearer token")
	errNotAccess     = errors.New("token is not an access token")
	errAZP           = errors.New("token was issued to a client that is not allowed")
	errTooOld        = errors.New("token is older than the allowed maximum age")
	errReservedName  = errors.New("user name starting with # is reserved")
)

// Policy holds token checks beyond signature, issuer, audience and expiry.
type Policy struct {
	TenantPrefix string
	AllowedAZP   []string
	MaxAge       time.Duration // reject tokens issued longer ago (0 = off)
	Now          func() time.Time
}

func (p Policy) check(c claims) error {
	if c.Typ != "Bearer" {
		return errNotAccess
	}
	if len(p.AllowedAZP) > 0 && !slices.Contains(p.AllowedAZP, c.AuthorizedParty) {
		return errAZP
	}
	if p.MaxAge > 0 {
		now := time.Now
		if p.Now != nil {
			now = p.Now
		}
		if c.IssuedAt == 0 || now().Sub(time.Unix(c.IssuedAt, 0)) > p.MaxAge {
			return errTooOld
		}
	}
	return nil
}

// Mandant is a tenant the person belongs to, with the roles granted there.
type Mandant struct {
	ID    string   `json:"id"`
	Roles []string `json:"roles"`
}

// tenantRoles are the roles that tenant subgroups may grant
// ("/tenants/acme/isb" makes the person ISB in acme only).
var tenantRoles = []string{RoleAdmin, RoleISB, RoleEditor, RoleBerater, RoleAuditor, RoleReader}

// principalFromClaims maps token claims to a Principal with all tenants of
// the person. Membership comes from tenant groups ("/tenants/acme") or their
// role subgroups ("/tenants/acme/berater"). Realm roles apply in every tenant,
// subgroup roles only in theirs. A person in one tenant has it selected; with
// several, the client selects one per request (Select). Which tenants count
// depends on the deployment model (Betrieb.Resolve).
func principalFromClaims(c claims, tenantPrefix string) (Principal, error) {
	// "#…" names integrations (API tokens, webhook delivery); a person
	// with such a name would inherit their entries.
	if strings.HasPrefix(c.PreferredUsername, "#") {
		return Principal{}, errReservedName
	}
	realm := slices.DeleteFunc(slices.Clone(c.RealmAccess.Roles), func(r string) bool { return !slices.Contains(tenantRoles, r) })
	byID := map[string]*Mandant{}
	var order []string
	for _, g := range c.Groups {
		rest, ok := strings.CutPrefix(g, tenantPrefix)
		if !ok || rest == "" {
			continue
		}
		id, sub, _ := strings.Cut(rest, "/")
		if id == "" || (sub != "" && (strings.Contains(sub, "/") || !slices.Contains(tenantRoles, sub))) {
			continue // other subgroups (e.g. teams) do not grant membership
		}
		m := byID[id]
		if m == nil {
			m = &Mandant{ID: id, Roles: slices.Clone(realm)}
			byID[id] = m
			order = append(order, id)
		}
		if sub != "" && !slices.Contains(m.Roles, sub) {
			m.Roles = append(m.Roles, sub)
		}
	}
	slices.Sort(order)
	p := Principal{
		Roles:         []string{}, // until a tenant is selected
		Subject:       c.Subject,
		Username:      c.PreferredUsername,
		Name:          c.Name,
		Email:         c.Email,
		EmailVerified: c.EmailVerified,
		AMR:           c.AMR,
		Groups:        c.Groups,
		RealmRoles:    realm,
		Betreiber:     slices.Contains(realm, RoleAdmin),
	}
	for _, id := range order {
		p.Mandanten = append(p.Mandanten, *byID[id])
	}
	if len(order) == 1 {
		p, _ = p.Select(order[0])
	}
	return p, nil
}

// ErrUnknownTenant: the requested tenant is not one of the person's.
var ErrUnknownTenant = errors.New("not a member of the requested tenant")

// Select makes tenant id the active one, with the roles granted there.
func (p Principal) Select(id string) (Principal, error) {
	for _, m := range p.Mandanten {
		if m.ID == id {
			p.TenantID = id
			p.Roles = slices.Clone(m.Roles)
			return p, nil
		}
	}
	return p, ErrUnknownTenant
}

// TenantHeader selects the tenant of a request for people in several tenants.
const TenantHeader = "X-Mandant"

type Verifier interface {
	Verify(ctx context.Context, rawToken string) (Principal, error)
}

// SigningAlgs are the accepted JWS algorithms (BSI TR-02102: RSA ≥ 3072 bit
// or ECDSA P-256; key sizes are enforced in the Keycloak realm).
var SigningAlgs = []string{oidc.RS256, oidc.PS256, oidc.ES256}

// OIDCVerifier validates signatures against the JWKS URL and checks issuer,
// audience and expiry, plus the Policy. go-oidc's IDTokenVerifier works for
// Keycloak access tokens too, since they are JWTs with the same standard claims.
type OIDCVerifier struct {
	issuer, jwksURL, audience string
	policy                    Policy

	mu       sync.RWMutex
	verifier *oidc.IDTokenVerifier
	built    time.Time
}

// keyRefresh rebuilds the key set periodically: go-oidc fetches new keys on
// an unknown key id but would keep trusting a key that was removed in Keycloak.
const keyRefresh = 10 * time.Minute

func NewOIDCVerifier(issuer, jwksURL, audience string, policy Policy) *OIDCVerifier {
	return &OIDCVerifier{issuer: issuer, jwksURL: jwksURL, audience: audience, policy: policy}
}

func (v *OIDCVerifier) current() *oidc.IDTokenVerifier {
	v.mu.RLock()
	ver, built := v.verifier, v.built
	v.mu.RUnlock()
	if ver != nil && time.Since(built) < keyRefresh {
		return ver
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.verifier == nil || time.Since(v.built) >= keyRefresh {
		// Background context: the key set outlives individual requests.
		keySet := oidc.NewRemoteKeySet(context.Background(), v.jwksURL)
		v.verifier = oidc.NewVerifier(v.issuer, keySet, &oidc.Config{
			ClientID:             v.audience,
			SupportedSigningAlgs: SigningAlgs,
		})
		v.built = time.Now()
	}
	return v.verifier
}

func (v *OIDCVerifier) Verify(ctx context.Context, raw string) (Principal, error) {
	tok, err := v.current().Verify(ctx, raw)
	if err != nil {
		return Principal{}, err
	}
	var c claims
	if err := tok.Claims(&c); err != nil {
		return Principal{}, err
	}
	if err := v.policy.check(c); err != nil {
		return Principal{}, err
	}
	return principalFromClaims(c, v.policy.TenantPrefix)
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

// Middleware authenticates every request. Failures are logged as security
// events (OWASP ASVS V7) without the token itself. onError writes the response,
// so this package stays independent of the API's error format.
//
// resolve applies the deployment model (which tenants exist); nil leaves the
// verified principal unchanged.
func Middleware(v Verifier, resolve func(context.Context, Principal) (Principal, error), log *slog.Logger, onError func(w http.ResponseWriter, status int, detail string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, err := bearerToken(r)
			if err == nil {
				var p Principal
				p, err = v.Verify(r.Context(), raw)
				if err == nil && resolve != nil {
					p, err = resolve(r.Context(), p)
				}
				if err == nil {
					if h := r.Header.Get(TenantHeader); h != "" {
						p, err = p.Select(h)
					}
				}
				if err == nil {
					next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
					return
				}
			}
			status, detail := http.StatusUnauthorized, "invalid or missing token"
			if errors.Is(err, ErrNoTenant) || errors.Is(err, ErrUnknownTenant) {
				status, detail = http.StatusForbidden, err.Error()
			}
			if errors.Is(err, ErrBetrieb) {
				status, detail = http.StatusServiceUnavailable, "service unavailable"
			}
			log.LogAttrs(r.Context(), slog.LevelWarn, "security",
				slog.String("event", "authn_failed"),
				slog.String("reason", fmt.Sprint(err)),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.String("remote", r.RemoteAddr),
				slog.String("request_id", middleware.GetReqID(r.Context())),
			)
			onError(w, status, detail)
		})
	}
}
