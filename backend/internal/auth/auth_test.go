package auth

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestPrincipalFromClaims(t *testing.T) {
	base := func(groups ...string) claims {
		c := claims{Subject: "s1", PreferredUsername: "alice", Groups: groups}
		c.RealmAccess.Roles = []string{"isb", "offline_access"}
		return c
	}
	tests := []struct {
		name       string
		claims     claims
		wantTenant string
		wantErr    error
	}{
		{"single tenant", base("/tenants/acme"), "acme", nil},
		{"ignores non-tenant groups", base("/admins", "/tenants/acme"), "acme", nil},
		{"no tenant group", base("/admins"), "", nil},
		{"two tenants: none selected", base("/tenants/acme", "/tenants/globex"), "", nil},
		{"team subgroup is not a tenant", base("/tenants/acme/it"), "", nil},
		{"role subgroup is a tenant", base("/tenants/acme/berater"), "acme", nil},
		{"deeper subgroup is not a tenant", base("/tenants/acme/isb/x"), "", nil},
		{"empty tenant name", base("/tenants/"), "", nil},
		{"reserved user name", func() claims { c := base("/tenants/acme"); c.PreferredUsername = "#api-token:x"; return c }(), "", errReservedName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := principalFromClaims(tt.claims, "/tenants/")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if p.TenantID != tt.wantTenant {
				t.Errorf("tenant = %q, want %q", p.TenantID, tt.wantTenant)
			}
		})
	}
}

func TestRolesPerTenant(t *testing.T) {
	c := claims{Subject: "s1", PreferredUsername: "ben",
		Groups: []string{"/tenants/globex/isb", "/tenants/acme/berater", "/tenants/acme", "/tenants/acme/teams"}}
	c.RealmAccess.Roles = []string{"reader", "offline_access"}
	p, err := principalFromClaims(c, "/tenants/")
	if err != nil {
		t.Fatal(err)
	}
	if p.TenantID != "" || len(p.Mandanten) != 2 || p.Mandanten[0].ID != "acme" {
		t.Fatalf("unexpected principal %+v", p)
	}
	acme, err := p.Select("acme")
	if err != nil || !slices.Equal(acme.Roles, []string{"reader", "berater"}) {
		t.Errorf("acme roles = %v (%v)", acme.Roles, err)
	}
	globex, _ := p.Select("globex")
	if !slices.Equal(globex.Roles, []string{"reader", "isb"}) {
		t.Errorf("globex roles = %v", globex.Roles)
	}
	if acme.HasAnyRole(ApproveRoles...) {
		t.Error("ISB in globex must not approve in acme")
	}
	if _, err := p.Select("initech"); !errors.Is(err, ErrUnknownTenant) {
		t.Errorf("foreign tenant: %v", err)
	}
}

func TestHasAnyRole(t *testing.T) {
	p := Principal{Roles: []string{"reader"}}
	if !p.HasAnyRole(ReadRoles...) {
		t.Error("reader should have read access")
	}
	if p.HasAnyRole(WriteRoles...) {
		t.Error("reader must not have write access")
	}
}

func TestPolicy(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	p := Policy{AllowedAZP: []string{"grc-web"}, MaxAge: time.Hour, Now: func() time.Time { return now }}
	ok := claims{Typ: "Bearer", AuthorizedParty: "grc-web", IssuedAt: now.Add(-time.Minute).Unix()}
	if err := p.check(ok); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	tests := []struct {
		name string
		mod  func(*claims)
		want error
	}{
		{"id token", func(c *claims) { c.Typ = "ID" }, errNotAccess},
		{"refresh token", func(c *claims) { c.Typ = "Refresh" }, errNotAccess},
		{"other client", func(c *claims) { c.AuthorizedParty = "evil-client" }, errAZP},
		{"too old", func(c *claims) { c.IssuedAt = now.Add(-2 * time.Hour).Unix() }, errTooOld},
		{"no iat", func(c *claims) { c.IssuedAt = 0 }, errTooOld},
	}
	for _, tt := range tests {
		c := ok
		tt.mod(&c)
		if err := p.check(c); !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, err, tt.want)
		}
	}
}
