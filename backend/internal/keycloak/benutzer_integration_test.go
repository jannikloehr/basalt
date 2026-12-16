package keycloak

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
)

// Against a real Keycloak with the realm template and the provisioning
// account (deploy/compose: GRC_TEST_KEYCLOAK_URL=http://localhost:8180).
func testProvisioner(t *testing.T) *Provisioner {
	t.Helper()
	base := os.Getenv("GRC_TEST_KEYCLOAK_URL")
	if base == "" {
		t.Skip("GRC_TEST_KEYCLOAK_URL not set; skipping Keycloak integration test")
	}
	return &Provisioner{BaseURL: base, Realm: "grc", ClientID: "grc-provisioning",
		ClientSecret: cmpOr(os.Getenv("GRC_TEST_KEYCLOAK_SECRET"), "dev-provisioning")}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func zufall(t *testing.T) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func TestPersonenVerwalten(t *testing.T) {
	p := testProvisioner(t)
	ctx := context.Background()
	id := zufall(t)
	mandant := "test" + id
	if _, err := p.MandantGruppen(ctx, "/tenants/", mandant); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if gid, err := p.gruppenID(ctx, "/tenants/"+mandant); err == nil {
			_, _ = p.aufruf(ctx, http.MethodDelete, "/groups/"+url.PathEscape(gid), nil, nil)
		}
	})
	name := "anna." + id
	uid, err := p.Anlegen(ctx, NeuePerson{Username: name, Email: name + "@example.org", Vorname: "Anna", Nachname: "Test", Aktionen: []string{"CONFIGURE_TOTP"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = p.aufruf(ctx, http.MethodDelete, "/users/"+url.PathEscape(uid), nil, nil) })
	if _, err := p.Anlegen(ctx, NeuePerson{Username: name, Email: name + "@example.org"}); err != ErrVorhanden {
		t.Errorf("duplicate: %v", err)
	}
	pw, err := Startkennwort()
	if err != nil || len(pw) != 20 {
		t.Fatalf("start password: %q %v", pw, err)
	}
	if err := p.Kennwort(ctx, uid, pw, true); err != nil {
		t.Fatal(err)
	}
	if err := p.GruppeBeitreten(ctx, uid, "/tenants/"+mandant+"/isb"); err != nil {
		t.Fatal(err)
	}
	if err := p.RealmRolle(ctx, uid, "reader", true); err != nil {
		t.Fatal(err)
	}
	// Found by user name and by e-mail, with groups, roles, credentials.
	for _, wer := range []string{name, name + "@example.org"} {
		x, err := p.Finden(ctx, wer)
		if err != nil || x.ID != uid || !slices.Contains(x.Gruppen, "/tenants/"+mandant+"/isb") ||
			!slices.Contains(x.Rollen, "reader") || !slices.Contains(x.Faktoren, "password") || !slices.Contains(x.Aktionen, "CONFIGURE_TOTP") {
			t.Fatalf("finden %s: %+v %v", wer, x, err)
		}
	}
	if _, err := p.Finden(ctx, "gibt-es-nicht-"+id); err != ErrNichtGefunden {
		t.Errorf("unknown: %v", err)
	}
	// Role change, second factor, blocking.
	if err := p.GruppeVerlassen(ctx, uid, "/tenants/"+mandant+"/isb"); err != nil {
		t.Fatal(err)
	}
	if err := p.RealmRolle(ctx, uid, "reader", false); err != nil {
		t.Fatal(err)
	}
	if err := p.ZweiterFaktorZuruecksetzen(ctx, uid); err != nil {
		t.Fatal(err)
	}
	if err := p.Aktiv(ctx, uid, false); err != nil {
		t.Fatal(err)
	}
	x, err := p.PersonMitID(ctx, uid)
	if err != nil || x.Aktiv || len(x.Gruppen) != 0 || slices.Contains(x.Rollen, "reader") {
		t.Errorf("after changes: %+v %v", x, err)
	}
	if err := p.Aktiv(ctx, uid, true); err != nil {
		t.Fatal(err)
	}
	if x.Privilegiert || x.Dienstkonto {
		t.Errorf("ordinary account privileged: %+v", x)
	}

	// Operator rights through a group, realm administration through a
	// client role, the service account itself: all recognised.
	if _, err := p.aufruf(ctx, http.MethodPost, "/groups", map[string]string{"name": "betrieb" + id}, nil); err != nil {
		t.Fatal(err)
	}
	gid, err := p.gruppenID(ctx, "/betrieb"+id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = p.aufruf(ctx, http.MethodDelete, "/groups/"+url.PathEscape(gid), nil, nil) })
	var admin struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, "/roles/grc-admin", nil, &admin); err != nil {
		t.Fatal(err)
	}
	if _, err := p.aufruf(ctx, http.MethodPost, "/groups/"+url.PathEscape(gid)+"/role-mappings/realm", []any{admin}, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.GruppeBeitreten(ctx, uid, "/betrieb"+id); err != nil {
		t.Fatal(err)
	}
	x, err = p.PersonMitID(ctx, uid)
	if err != nil || !slices.Contains(x.Effektiv, "grc-admin") || slices.Contains(x.Rollen, "grc-admin") {
		t.Errorf("operator through group: %+v %v", x, err)
	}
	rm, err := p.realmManagement(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// A realm-management role the service account holds itself (it may
	// only hand out roles it has).
	sa, err := p.Finden(ctx, "service-account-grc-provisioning")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Clients map[string]struct {
			Mappings []map[string]any `json:"mappings"`
		} `json:"clientMappings"`
	}
	if _, err := p.aufruf(ctx, http.MethodGet, "/users/"+url.PathEscape(sa.ID)+"/role-mappings", nil, &m); err != nil {
		t.Fatal(err)
	}
	var qg map[string]any
	for _, r := range m.Clients["realm-management"].Mappings {
		if r["name"] == "query-groups" {
			qg = r
		}
	}
	if _, err := p.aufruf(ctx, http.MethodPost, "/users/"+url.PathEscape(uid)+"/role-mappings/clients/"+url.PathEscape(rm), []any{qg}, nil); err != nil {
		t.Fatal(err)
	}
	if x, err = p.PersonMitID(ctx, uid); err != nil || !x.Privilegiert {
		t.Errorf("realm-management role not recognised: %+v %v", x, err)
	}
	if sa, err := p.Finden(ctx, "service-account-grc-provisioning"); err != nil || !sa.Dienstkonto || !sa.Privilegiert {
		t.Errorf("service account: %+v %v", sa, err)
	}
}

// Identity providers with every kind of role assignment; discovery from
// public providers (Keycloak fetches it, so the container needs internet).
func TestIdentityProvider(t *testing.T) {
	p := testProvisioner(t)
	ctx := context.Background()
	id := zufall(t)
	alias := "t" + id
	if err := p.IdPAnlegen(ctx, NeuerIdP{Typ: "entra", Alias: alias, Anzeige: "Entra Test",
		EntraTenant: "72f988bf-86f1-41af-91ab-2d7cd011db47", ClientID: "app", Secret: "geheim"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.IdPEntfernen(ctx, alias) })
	if err := p.IdPAnlegen(ctx, NeuerIdP{Typ: "oidc", Alias: alias, Discovery: "https://accounts.google.com", ClientID: "a", Secret: "b"}); err != ErrVorhanden {
		t.Errorf("duplicate alias: %v", err)
	}
	for _, n := range []NeuerIdP{
		{Typ: "oidc", Alias: "Gross", Discovery: "https://accounts.google.com", ClientID: "a", Secret: "b"},
		{Typ: "oidc", Alias: "x" + id, Discovery: "http://accounts.google.com", ClientID: "a", Secret: "b"},
		{Typ: "entra", Alias: "y" + id, EntraTenant: "kein-tenant", ClientID: "a", Secret: "b"},
		// Server-side fetch: no internal targets, OIDC only from /.well-known/.
		{Typ: "oidc", Alias: "z1" + id, Discovery: "https://localhost/.well-known/openid-configuration", ClientID: "a", Secret: "b"},
		{Typ: "oidc", Alias: "z2" + id, Discovery: "https://kubernetes.default.svc/.well-known/openid-configuration", ClientID: "a", Secret: "b"},
		{Typ: "oidc", Alias: "z3" + id, Discovery: "https://169.254.169.254/.well-known/openid-configuration", ClientID: "a", Secret: "b"},
		{Typ: "oidc", Alias: "z4" + id, Discovery: "https://127.0.0.1:8443/x/.well-known/y", ClientID: "a", Secret: "b"},
		{Typ: "saml", Alias: "z5" + id, Metadaten: "https://keycloak.internal/metadata"},
	} {
		if err := p.IdPAnlegen(ctx, n); err == nil {
			_ = p.IdPEntfernen(ctx, n.Alias)
			t.Errorf("accepted: %+v", n)
		}
	}
	if _, err := p.MandantGruppen(ctx, "/tenants/", "idp"+id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if gid, err := p.gruppenID(ctx, "/tenants/idp"+id); err == nil {
			_, _ = p.aufruf(ctx, http.MethodDelete, "/groups/"+url.PathEscape(gid), nil, nil)
		}
	})
	gruppe := "/tenants/idp" + id + "/isb"
	for _, z := range []Zuordnung{
		{Name: "alle", Gruppe: "/tenants/idp" + id + "/reader"},
		{Name: "isb-gruppe", Merkmal: "groups", Wert: "0000-isb", Gruppe: gruppe},
		{Name: "auditor-rolle", Merkmal: "groups", Wert: "0000-aud", Rolle: "auditor"},
		{Name: "alle-rolle", Rolle: "reader"},
	} {
		if err := p.ZuordnungAnlegen(ctx, alias, z); err != nil {
			t.Fatalf("%s: %v", z.Name, err)
		}
	}
	ls, err := p.IdPs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(ls, func(x IdP) bool { return x.Alias == alias })
	if i < 0 || ls[i].Typ != "oidc" || !ls[i].Aktiv || !ls[i].MFAFlow || len(ls[i].Zuordnungen) != 4 || ls[i].Aussteller == "" {
		t.Fatalf("idp: %+v", ls)
	}
	var isb Zuordnung
	for _, z := range ls[i].Zuordnungen {
		if z.Gruppe == gruppe {
			isb = z
		}
	}
	if isb.Merkmal != "groups" || isb.Wert != "0000-isb" {
		t.Errorf("mapper read back: %+v", ls[i].Zuordnungen)
	}
	if err := p.ZuordnungEntfernen(ctx, alias, isb.ID); err != nil {
		t.Fatal(err)
	}
	if err := p.IdPAktiv(ctx, alias, false); err != nil {
		t.Fatal(err)
	}
	ls, _ = p.IdPs(ctx)
	i = slices.IndexFunc(ls, func(x IdP) bool { return x.Alias == alias })
	if ls[i].Aktiv || len(ls[i].Zuordnungen) != 3 {
		t.Errorf("after off and removal: %+v", ls[i])
	}
}
