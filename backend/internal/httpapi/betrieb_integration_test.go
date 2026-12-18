package httpapi

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/store"
	"github.com/jannikloehr/grisma/backend/internal/store/storetest"
)

// newBetriebServer runs the API with deployment model on a fresh database
// (initial setup pending). Principals look like freshly verified tokens:
// realm roles and tenant groups, no tenant resolved yet.
func newBetriebServer(t *testing.T) *httptest.Server {
	t.Helper()
	tdb := storetest.New(t)
	st, err := store.New(context.Background(), tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	v := fakeVerifier{
		// Operator of the instance (realm role grc-admin), no tenant group.
		"op": {Subject: "sub-op", Username: "op", RealmRoles: []string{auth.RoleAdmin}, Betreiber: true},
		// ISB with a realm role, no tenant group (typical for own operation).
		"ida": {Subject: "sub-ida", Username: "ida", RealmRoles: []string{auth.RoleISB}},
		// Consultant with tenant groups only.
		"kai": {Subject: "sub-kai", Username: "kai", Groups: []string{"/tenants/acme/berater", "/tenants/globex/isb"},
			Mandanten: []auth.Mandant{{ID: "acme", Roles: []string{auth.RoleBerater}}, {ID: "globex", Roles: []string{auth.RoleISB}}}},
	}
	srv := New(st, st, v, testLogger()).MitBetrieb(st)
	srv.Options.EinrichtungsCode = "GEHEIM"
	srv.Options.TenantGroupPrefix = "/tenants/"
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts
}

func TestErsteinrichtungEigenbetrieb(t *testing.T) {
	ts := newBetriebServer(t)

	// Before the setup only /me and the setup itself work.
	if c, b := do(t, ts, "op", "GET", "/api/v1/verbuende", ""); c != 409 {
		t.Errorf("before setup: %d %s", c, b)
	}
	me := jsonVon[auth.Principal](t, 200)(do(t, ts, "op", "GET", "/api/v1/me", ""))
	if me.Betrieb != "" || !me.Betreiber {
		t.Errorf("me before setup: %+v", me)
	}
	e := jsonVon[Einrichtung](t, 200)(do(t, ts, "ida", "GET", "/api/v1/einrichtung", ""))
	// Non-operators only learn that the setup is pending.
	if e != (Einrichtung{}) {
		t.Errorf("einrichtung for non-operator: %+v", e)
	}
	if e := jsonVon[Einrichtung](t, 200)(do(t, ts, "op", "GET", "/api/v1/einrichtung", "")); !e.Betreiber || !e.CodeErforderlich {
		t.Errorf("einrichtung for operator: %+v", e)
	}

	setup := `{"code":"GEHEIM","betrieb":"eigenbetrieb","organisation":"Muster GmbH","mandant":{"id":"muster","name":"Muster GmbH"}}`
	if c, _ := do(t, ts, "ida", "POST", "/api/v1/einrichtung", setup); c != 403 {
		t.Errorf("setup by non-operator: %d", c)
	}
	if c, _ := do(t, ts, "op", "POST", "/api/v1/einrichtung", strings.Replace(setup, "GEHEIM", "falsch", 1)); c != 403 {
		t.Errorf("wrong code: %d", c)
	}
	if c, b := do(t, ts, "op", "POST", "/api/v1/einrichtung", strings.Replace(setup, `"muster"`, `"Muster!"`, 1)); c != 422 {
		t.Errorf("invalid tenant id: %d %s", c, b)
	}
	e = jsonVon[Einrichtung](t, 200)(do(t, ts, "op", "POST", "/api/v1/einrichtung", setup))
	if e.Betrieb != auth.Eigenbetrieb || e.Mandant != "muster" {
		t.Errorf("after setup: %+v", e)
	}
	if c, _ := do(t, ts, "op", "POST", "/api/v1/einrichtung", setup); c != 409 {
		t.Errorf("second setup: %d", c)
	}

	// Everyone of the identity provider works in the one tenant with their
	// realm roles; tenant groups of other ids grant nothing.
	me = jsonVon[auth.Principal](t, 200)(do(t, ts, "ida", "GET", "/api/v1/me", ""))
	if me.TenantID != "muster" || len(me.Mandanten) != 1 || !me.HasAnyRole(auth.RoleISB) {
		t.Errorf("ida: %+v", me)
	}
	if c, b := do(t, ts, "ida", "POST", "/api/v1/verbuende", `{"name":"Zentrale"}`); c != 201 {
		t.Fatalf("create verbund: %d %s", c, b)
	}
	if c, _ := do(t, ts, "kai", "GET", "/api/v1/verbuende", ""); c != 403 {
		t.Errorf("foreign tenant group in own operation: %d", c)
	}
	br := jsonVon[BrandingDTO](t, 200)(do(t, ts, "ida", "GET", "/api/v1/branding", ""))
	if br.Organisation != "Muster GmbH" {
		t.Errorf("default branding: %+v", br)
	}
	if c, _ := do(t, ts, "op", "POST", "/api/v1/plattform/mandanten", `{"id":"acme","name":"ACME"}`); c != 409 {
		t.Errorf("second tenant in own operation: %d", c)
	}
	if c, _ := do(t, ts, "ida", "GET", "/api/v1/plattform/mandanten", ""); c != 403 {
		t.Errorf("register for non-operator: %d", c)
	}
	if c, _ := do(t, ts, "op", "PUT", "/api/v1/plattform/mandanten/muster", `{"name":"Muster GmbH","aktiv":false,"version":1}`); c != 409 {
		t.Errorf("deactivate the only tenant: %d", c)
	}

	// A service provider takes over: the tenant stays, membership now needs
	// tenant groups.
	e = jsonVon[Einrichtung](t, 200)(do(t, ts, "op", "PUT", "/api/v1/plattform/betrieb",
		`{"betrieb":"dienstleister","organisation":"Berater AG","version":1}`))
	if e.Betrieb != auth.Dienstleister || e.Mandant != "" {
		t.Errorf("switch: %+v", e)
	}
	if c, _ := do(t, ts, "ida", "GET", "/api/v1/verbuende", ""); c != 403 {
		t.Errorf("ida without tenant group after switch: %d", c)
	}
	jsonVon[RegisterMandant](t, 201)(do(t, ts, "op", "POST", "/api/v1/plattform/mandanten", `{"id":"acme","name":"ACME AG"}`))
	if c, b := do(t, ts, "kai", "GET", "/api/v1/verbuende", ""); c != 200 {
		t.Errorf("kai in registered acme: %d %s", c, b)
	}
	// Back to own operation needs exactly one active tenant.
	if c, _ := do(t, ts, "op", "PUT", "/api/v1/plattform/betrieb", `{"betrieb":"eigenbetrieb","organisation":"Muster GmbH","version":2}`); c != 409 {
		t.Errorf("own operation with two tenants: %d", c)
	}
}

func TestErsteinrichtungDienstleister(t *testing.T) {
	ts := newBetriebServer(t)
	jsonVon[Einrichtung](t, 200)(do(t, ts, "op", "POST", "/api/v1/einrichtung",
		`{"code":"GEHEIM","betrieb":"dienstleister","organisation":"Berater AG"}`))

	// Tenant groups count only for registered tenants.
	if c, _ := do(t, ts, "kai", "GET", "/api/v1/me", ""); c != 403 {
		t.Errorf("unregistered tenants: %d", c)
	}
	if c, _ := do(t, ts, "op", "GET", "/api/v1/verbuende", ""); c != 403 {
		t.Errorf("operator without tenant: %d", c)
	}
	acme := jsonVon[RegisterMandant](t, 201)(do(t, ts, "op", "POST", "/api/v1/plattform/mandanten", `{"id":"acme","name":"ACME AG"}`))
	if acme.Gruppe != "/tenants/acme" {
		t.Errorf("group: %+v", acme)
	}
	if c, _ := do(t, ts, "op", "POST", "/api/v1/plattform/mandanten", `{"id":"acme","name":"doppelt"}`); c != 409 {
		t.Errorf("duplicate tenant: %d", c)
	}
	me := jsonVon[auth.Principal](t, 200)(do(t, ts, "kai", "GET", "/api/v1/me", ""))
	if me.TenantID != "acme" || len(me.Mandanten) != 1 {
		t.Errorf("kai with one registered tenant: %+v", me)
	}
	jsonVon[RegisterMandant](t, 201)(do(t, ts, "op", "POST", "/api/v1/plattform/mandanten", `{"id":"globex","name":"Globex"}`))
	if c, _ := do(t, ts, "kai", "GET", "/api/v1/verbuende", ""); c != 400 {
		t.Errorf("two tenants without header: %d", c)
	}
	if c, _ := doMandant(t, ts, "kai", "globex", "GET", "/api/v1/verbuende", ""); c != 200 {
		t.Errorf("globex via header: %d", c)
	}
	tok := jsonVon[ApiToken](t, 201)(doMandant(t, ts, "kai", "globex", "POST", "/api/v1/api-token", `{"name":"CMDB","rolle":"reader"}`))
	if c, _ := do(t, ts, tok.Token, "GET", "/api/v1/verbuende", ""); c != 200 {
		t.Errorf("API token of an active tenant: %d", c)
	}
	// Deactivated tenants grant nothing, also to their API tokens.
	jsonVon[RegisterMandant](t, 200)(do(t, ts, "op", "PUT", "/api/v1/plattform/mandanten/globex", `{"name":"Globex","aktiv":false,"version":1}`))
	if c, _ := doMandant(t, ts, "kai", "globex", "GET", "/api/v1/verbuende", ""); c != 403 {
		t.Errorf("deactivated tenant: %d", c)
	}
	if c, _ := do(t, ts, tok.Token, "GET", "/api/v1/verbuende", ""); c != 403 {
		t.Errorf("API token of a deactivated tenant: %d", c)
	}
	if c, _ := do(t, ts, "op", "PUT", "/api/v1/plattform/mandanten/globex", `{"name":"Globex","aktiv":true,"version":1}`); c != 409 {
		t.Errorf("stale version: %d", c)
	}
	// Keycloak groups: script for the operator, automatic creation only
	// when configured.
	c, b := do(t, ts, "op", "GET", "/api/v1/plattform/mandanten/acme/keycloak.sh", "")
	if c != 200 || !strings.Contains(string(b), "'/tenants/acme/isb'") {
		t.Errorf("script: %d %s", c, b)
	}
	if c, _ := do(t, ts, "op", "GET", "/api/v1/plattform/mandanten/initech/keycloak.sh", ""); c != 404 {
		t.Errorf("script for unknown tenant: %d", c)
	}
	if c, _ := do(t, ts, "kai", "GET", "/api/v1/plattform/mandanten/acme/keycloak.sh", ""); c != 403 {
		t.Errorf("script for non-operator: %d", c)
	}
	if c, _ := do(t, ts, "op", "POST", "/api/v1/plattform/mandanten/acme/keycloak", ""); c != 409 {
		t.Errorf("automatic creation without configuration: %d", c)
	}
	reg := jsonVon[[]RegisterMandant](t, 200)(do(t, ts, "op", "GET", "/api/v1/plattform/mandanten", ""))
	if len(reg) != 2 {
		t.Errorf("register: %+v", reg)
	}
}

// jsonVon decodes a response of do with the expected status.
func jsonVon[T any](t *testing.T, want int) func(int, []byte) T {
	return func(code int, body []byte) T {
		t.Helper()
		return mustJSON[T](t, code, want, body)
	}
}
