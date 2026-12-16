package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/keycloak"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/storetest"
)

// Person management against a real Keycloak (deploy/compose,
// GRC_TEST_KEYCLOAK_URL=http://localhost:8180): ISB and Administration of
// a tenant create people and give roles; the rules keep them inside their
// tenant and away from their own account.
func TestBenutzerverwaltung(t *testing.T) {
	base := os.Getenv("GRC_TEST_KEYCLOAK_URL")
	if base == "" {
		t.Skip("GRC_TEST_KEYCLOAK_URL not set")
	}
	ctx := context.Background()
	tdb := storetest.New(t)
	st, err := store.New(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	mandant, anderer := "bv"+id, "bw"+id
	isb := "isa" + id
	srv := New(st, st, fakeVerifier{
		"isa": {Subject: "sub-isa", Username: isb, TenantID: mandant, Roles: []string{auth.RoleISB}, AMR: []string{"pwd", "otp"}},
		"ada": {Subject: "sub-ada", Username: "ada" + id, TenantID: mandant, Roles: []string{auth.RoleAdmin}, AMR: []string{"pwd", "otp"}},
		"ed":  {Subject: "sub-ed", Username: "ed" + id, TenantID: mandant, Roles: []string{auth.RoleEditor}},
	}, testLogger())
	kc := &keycloak.Provisioner{BaseURL: base, Realm: "grc", ClientID: "grc-provisioning", ClientSecret: "dev-provisioning"}
	srv.Options.Keycloak, srv.Options.TenantGroupPrefix, srv.Options.MFAPflicht = kc, "/tenants/", true
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	var angelegt []string
	t.Cleanup(func() {
		for _, u := range angelegt {
			if x, err := kc.Finden(ctx, u); err == nil {
				_ = kc.Aktiv(ctx, x.ID, false) // disabled; the dev realm keeps no live test accounts
			}
		}
	})
	const api = "/api/v1/benutzerverwaltung"

	code, body := do(t, ts, "isa", "GET", api, "")
	s := mustJSON[BenutzerverwaltungStatus](t, code, 200, body)
	if !s.Verfuegbar || strings.Contains(strings.Join(s.Rollen, ","), auth.RoleAdmin) || len(s.Personen) != 0 {
		t.Fatalf("status: %+v", s)
	}
	if c, _ := do(t, ts, "ed", "GET", api, ""); c != 403 {
		t.Errorf("editor sees management: %d", c)
	}
	// Create, with a start password; the ISB cannot hand out Administration.
	neu := func(u, rolle string) string {
		return `{"username":"` + u + `","email":"` + u + `@example.org","vorname":"Test","nachname":"Person","rolle":"` + rolle + `","einladen":false}`
	}
	ben := "ben" + id
	angelegt = append(angelegt, ben)
	code, body = do(t, ts, "isa", "POST", api+"/personen", neu(ben, "editor"))
	e := mustJSON[NeuePersonErgebnis](t, code, 201, body)
	if !e.Neu || len(e.Startkennwort) != 20 || e.Person.Rollen[0] != "editor" || !e.Person.NurHier || e.Person.Aktiv != true {
		t.Fatalf("anlegen: %s", body)
	}
	if c, _ := do(t, ts, "isa", "POST", api+"/personen", neu(ben, "reader")); c != 409 {
		t.Errorf("twice: %d", c)
	}
	if c, _ := do(t, ts, "isa", "POST", api+"/personen", neu("cleo"+id, auth.RoleAdmin)); c != 403 {
		t.Errorf("isb gives Administration: %d", c)
	}
	if c, _ := do(t, ts, "isa", "POST", api+"/personen", `{"username":"#api","email":"x@example.org","vorname":"a","nachname":"b","rolle":"reader"}`); c != 422 {
		t.Errorf("reserved name: %d", c)
	}
	// User names with "@" (the e-mail as user name) are escaped in the path.
	mail := "mia." + id + "@example.org"
	angelegt = append(angelegt, mail)
	code, body = do(t, ts, "isa", "POST", api+"/personen", `{"username":"","email":"`+mail+`","vorname":"Mia","nachname":"Test","rolle":"reader","einladen":false}`)
	mustJSON[NeuePersonErgebnis](t, code, 201, body)
	if c, b := do(t, ts, "isa", "PUT", api+"/personen/"+url.PathEscape(mail)+"/rolle", `{"rolle":"auditor"}`); c != 200 {
		t.Errorf("rolle with @: %d %s", c, b)
	}
	if c, _ := do(t, ts, "isa", "DELETE", api+"/personen/"+strings.ReplaceAll(mail, "@", "%40"), ""); c != 204 {
		t.Errorf("remove with %%40: %d", c)
	}
	// Role change and new start password.
	code, body = do(t, ts, "isa", "PUT", api+"/personen/"+ben+"/rolle", `{"rolle":"auditor"}`)
	if p := mustJSON[VerwaltetePerson](t, code, 200, body); len(p.Rollen) != 1 || p.Rollen[0] != "auditor" {
		t.Errorf("rolle: %s", body)
	}
	code, body = do(t, ts, "isa", "POST", api+"/personen/"+ben+"/kennwort", "")
	if m := mustJSON[map[string]string](t, code, 200, body); len(m["startkennwort"]) != 20 {
		t.Errorf("kennwort: %s", body)
	}
	// Someone who also works for another tenant: role here yes, the
	// account as a whole no – not even for Administration (only the operator).
	x, _ := kc.Finden(ctx, ben)
	if _, err := kc.MandantGruppen(ctx, "/tenants/", anderer); err != nil {
		t.Fatal(err)
	}
	if err := kc.GruppeBeitreten(ctx, x.ID, "/tenants/"+anderer+"/reader"); err != nil {
		t.Fatal(err)
	}
	for _, wer := range []string{"isa", "ada"} {
		if c, b := do(t, ts, wer, "POST", api+"/personen/"+ben+"/kennwort", ""); c != 403 || !strings.Contains(string(b), "anderen Mandanten") {
			t.Errorf("%s resets someone of another tenant: %d %s", wer, c, b)
		}
		if c, _ := do(t, ts, wer, "PUT", api+"/personen/"+ben+"/aktiv", `{"aktiv":false}`); c != 403 {
			t.Errorf("%s blocks someone of another tenant: %d", wer, c)
		}
	}
	// One's own account stays untouched; Administration is given only by
	// Administration.
	angelegt = append(angelegt, isb)
	code, body = do(t, ts, "ada", "POST", api+"/personen", neu(isb, auth.RoleISB))
	mustJSON[NeuePersonErgebnis](t, code, 201, body)
	if c, b := do(t, ts, "isa", "PUT", api+"/personen/"+isb+"/rolle", `{"rolle":"reader"}`); c != 403 || !strings.Contains(string(b), "eigene Konto") {
		t.Errorf("own account: %d %s", c, b)
	}
	if c, _ := do(t, ts, "ada", "PUT", api+"/personen/"+ben+"/rolle", `{"rolle":"grc-admin"}`); c != 200 {
		t.Errorf("admin gives Administration: %d", c)
	}
	if c, _ := do(t, ts, "isa", "DELETE", api+"/personen/"+ben, ""); c != 403 {
		t.Errorf("isb removes Administration: %d", c)
	}
	// Removing from the tenant keeps the account and its other tenant.
	if c, _ := do(t, ts, "ada", "DELETE", api+"/personen/"+ben, ""); c != 204 {
		t.Errorf("remove: %d", c)
	}
	x, _ = kc.Finden(ctx, ben)
	if len(x.Gruppen) != 1 || x.Gruppen[0] != "/tenants/"+anderer+"/reader" || !x.Aktiv {
		t.Errorf("after removal: %+v", x)
	}
	if c, _ := do(t, ts, "isa", "PUT", api+"/personen/"+ben+"/rolle", `{"rolle":"reader"}`); c != 404 {
		t.Errorf("person of another tenant visible: %d", c)
	}
	// Existing account (e.g. a consultant): added, no new password.
	code, body = do(t, ts, "isa", "POST", api+"/personen", `{"username":"","email":"`+ben+`@example.org","vorname":"","nachname":"","rolle":"berater","einladen":false}`)
	if e := mustJSON[NeuePersonErgebnis](t, code, 201, body); e.Neu || e.Startkennwort != "" || e.Person.NurHier {
		t.Errorf("existing account: %s", body)
	}
	code, body = do(t, ts, "isa", "GET", api, "")
	if s := mustJSON[BenutzerverwaltungStatus](t, code, 200, body); len(s.Personen) != 2 {
		t.Errorf("list: %s", body)
	}
}
