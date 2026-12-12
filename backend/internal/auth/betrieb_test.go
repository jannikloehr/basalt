package auth

import (
	"errors"
	"slices"
	"testing"
)

func TestBetriebResolve(t *testing.T) {
	c := claims{Subject: "s1", PreferredUsername: "kai",
		Groups: []string{"/tenants/acme/berater", "/tenants/globex/isb", "/tenants/tippfehler"}}
	c.RealmAccess.Roles = []string{"reader"}
	p, _ := principalFromClaims(c, "/tenants/")

	// Setup pending: no tenant, no roles.
	q, err := Betrieb{}.Resolve(p)
	if err != nil || q.TenantID != "" || len(q.Roles) != 0 || q.Mandanten != nil {
		t.Errorf("pending: %+v %v", q, err)
	}

	// Service provider: only registered, active tenants count.
	q, err = Betrieb{Modus: Dienstleister, Aktiv: []string{"acme", "globex"}}.Resolve(p)
	if err != nil || len(q.Mandanten) != 2 || q.TenantID != "" {
		t.Fatalf("dienstleister: %+v %v", q, err)
	}
	q, err = Betrieb{Modus: Dienstleister, Aktiv: []string{"acme"}}.Resolve(p)
	if err != nil || q.TenantID != "acme" || !slices.Equal(q.Roles, []string{"reader", "berater"}) {
		t.Errorf("one active tenant: %+v %v", q, err)
	}
	if _, err := (Betrieb{Modus: Dienstleister, Aktiv: []string{"initech"}}).Resolve(p); !errors.Is(err, ErrNoTenant) {
		t.Errorf("no registered tenant: %v", err)
	}

	// Own operation: one tenant, realm roles plus roles of its subgroups;
	// subgroups of other tenant ids grant nothing.
	q, err = Betrieb{Modus: Eigenbetrieb, Mandant: "acme"}.Resolve(p)
	if err != nil || q.TenantID != "acme" || len(q.Mandanten) != 1 || !slices.Equal(q.Roles, []string{"reader", "berater"}) {
		t.Errorf("eigenbetrieb: %+v %v", q, err)
	}
	if _, err := q.Select("globex"); !errors.Is(err, ErrUnknownTenant) {
		t.Errorf("eigenbetrieb must not select other tenants: %v", err)
	}
	// Without any tenant group: realm roles in the one tenant.
	c2 := claims{Subject: "s2", PreferredUsername: "ida"}
	c2.RealmAccess.Roles = []string{"isb", "grc-admin"}
	p2, _ := principalFromClaims(c2, "/tenants/")
	q, err = Betrieb{Modus: Eigenbetrieb, Mandant: "intern"}.Resolve(p2)
	if err != nil || q.TenantID != "intern" || !q.HasAnyRole(RoleISB) || !q.Betreiber {
		t.Errorf("eigenbetrieb without groups: %+v %v", q, err)
	}
	// Operator of a service provider without own tenant membership.
	q, err = Betrieb{Modus: Dienstleister, Aktiv: []string{"acme"}}.Resolve(p2)
	if err != nil || q.TenantID != "" || !q.Betreiber {
		t.Errorf("operator: %+v %v", q, err)
	}
}
