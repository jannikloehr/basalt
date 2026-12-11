package auth

import (
	"errors"
	"testing"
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
		{"no tenant", base("/admins"), "", ErrNoTenant},
		{"two tenants is ambiguous", base("/tenants/acme", "/tenants/globex"), "", ErrNoTenant},
		{"subgroup is not a tenant", base("/tenants/acme/it"), "", ErrNoTenant},
		{"empty tenant name", base("/tenants/"), "", ErrNoTenant},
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

func TestHasAnyRole(t *testing.T) {
	p := Principal{Roles: []string{"reader"}}
	if !p.HasAnyRole(ReadRoles...) {
		t.Error("reader should have read access")
	}
	if p.HasAnyRole(WriteRoles...) {
		t.Error("reader must not have write access")
	}
}
