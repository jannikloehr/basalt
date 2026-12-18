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

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/keycloak"
	"github.com/jannikloehr/grisma/backend/internal/store"
	"github.com/jannikloehr/grisma/backend/internal/store/storetest"
)

// The rules of person management in one table.
func TestDarfAendern(t *testing.T) {
	isb := auth.Principal{Username: "isa", Roles: []string{auth.RoleISB}}
	admin := auth.Principal{Username: "ada", Roles: []string{auth.RoleAdmin}}
	betrieb := auth.Principal{Username: "op", Roles: []string{auth.RoleAdmin}, Betreiber: true}
	eigen := VerwaltetePerson{Username: "ben", Rollen: []string{"editor"}, NurHier: true, Eigen: true}
	for _, c := range []struct {
		name      string
		p         auth.Principal
		v         VerwaltetePerson
		kontoweit bool
		want      error
	}{
		{"own account, role", isb, eigen, false, nil},
		{"own account, password", isb, eigen, true, nil},
		{"not created here", isb, VerwaltetePerson{NurHier: true}, true, errNichtEigen},
		{"created here, also elsewhere", admin, VerwaltetePerson{NurHier: false, Eigen: true}, true, errNichtEigen},
		{"operator may", betrieb, VerwaltetePerson{NurHier: false}, true, nil},
		{"self", isb, VerwaltetePerson{Ich: true, Eigen: true, NurHier: true}, false, errSelbst},
		{"operator account", admin, VerwaltetePerson{Betreiber: true}, false, errBetreiberKonto},
		{"realm administrator", admin, VerwaltetePerson{Privilegiert: true}, false, errBetreiberKonto},
		{"service account, even for the operator", betrieb, VerwaltetePerson{Dienstkonto: true}, false, errDienstkonto},
		{"Administration by ISB", isb, VerwaltetePerson{Rollen: []string{auth.RoleAdmin}}, false, errRolleVerboten},
	} {
		if got := darfAendern(c.p, c.v, c.kontoweit); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// Person management against a real Keycloak (deploy/compose,
// GRC_TEST_KEYCLOAK_URL=http://localhost:8180).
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
	otp := []string{"pwd", "otp"}
	srv := New(st, st, fakeVerifier{
		"isa":   {Subject: "sub-isa", Username: isb, TenantID: mandant, Roles: []string{auth.RoleISB}, AMR: otp},
		"ada":   {Subject: "sub-ada", Username: "ada" + id, TenantID: mandant, Roles: []string{auth.RoleAdmin}, AMR: otp},
		"op":    {Subject: "sub-op", Username: "op" + id, TenantID: mandant, Roles: []string{auth.RoleAdmin}, Betreiber: true, AMR: otp},
		"nomfa": {Subject: "sub-nomfa", Username: "nomfa" + id, TenantID: mandant, Roles: []string{auth.RoleISB}, AMR: []string{"pwd"}},
		"ed":    {Subject: "sub-ed", Username: "ed" + id, TenantID: mandant, Roles: []string{auth.RoleEditor}},
	}, testLogger())
	kc := &keycloak.Provisioner{BaseURL: base, Realm: "grc", ClientID: "grc-provisioning", ClientSecret: "dev-provisioning"}
	// MFA enforcement off: person management needs the second factor anyway.
	srv.Options.Keycloak, srv.Options.TenantGroupPrefix, srv.Options.MFAPflicht = kc, "/tenants/", false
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
	neu := func(u, rolle string) string {
		return `{"username":"` + u + `","email":"` + u + `@example.org","vorname":"Test","nachname":"Person","rolle":"` + rolle + `","einladen":false}`
	}

	code, body := do(t, ts, "isa", "GET", api, "")
	s := mustJSON[BenutzerverwaltungStatus](t, code, 200, body)
	if !s.Verfuegbar || strings.Contains(strings.Join(s.Rollen, ","), auth.RoleAdmin) || len(s.Personen) != 0 {
		t.Fatalf("status: %+v", s)
	}
	if c, _ := do(t, ts, "ed", "GET", api, ""); c != 403 {
		t.Errorf("editor sees management: %d", c)
	}
	if c, b := do(t, ts, "nomfa", "POST", api+"/personen", neu("x"+id, "reader")); c != 403 || !strings.Contains(string(b), problemMFA) {
		t.Errorf("without second factor: %d %s", c, b)
	}

	// Create, with a start password; the account is this tenant's own.
	ben := "ben" + id
	angelegt = append(angelegt, ben)
	code, body = do(t, ts, "isa", "POST", api+"/personen", neu(ben, "editor"))
	e := mustJSON[NeuePersonErgebnis](t, code, 201, body)
	if !e.Neu || len(e.Startkennwort) != 20 || e.Person.Rollen[0] != "editor" || !e.Person.NurHier || !e.Person.Eigen {
		t.Fatalf("anlegen: %s", body)
	}
	// An existing account: the same answer for everyone but the operator,
	// without details of the account.
	for _, u := range []string{ben, "service-account-grc-provisioning"} {
		c, b := do(t, ts, "isa", "POST", api+"/personen", neu(u, "reader"))
		if c != 409 || strings.Contains(string(b), "@example.org") || !strings.Contains(string(b), "bestehende Konten ordnet der Betrieb") {
			t.Errorf("existing %s: %d %s", u, c, b)
		}
	}
	if c, _ := do(t, ts, "isa", "POST", api+"/personen", neu("cleo"+id, auth.RoleAdmin)); c != 403 {
		t.Errorf("isb gives Administration: %d", c)
	}
	// Role change and new start password on the own account.
	code, body = do(t, ts, "isa", "PUT", api+"/personen/"+ben+"/rolle", `{"rolle":"auditor"}`)
	if p := mustJSON[VerwaltetePerson](t, code, 200, body); len(p.Rollen) != 1 || p.Rollen[0] != "auditor" {
		t.Errorf("rolle: %s", body)
	}
	code, body = do(t, ts, "isa", "POST", api+"/personen/"+ben+"/kennwort", "")
	if m := mustJSON[map[string]string](t, code, 200, body); len(m["startkennwort"]) != 20 {
		t.Errorf("kennwort: %s", body)
	}
	// User names with "@" are escaped in the path.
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

	// Ben also works for another tenant: account-wide actions only by the
	// operator, the role here stays changeable.
	x, _ := kc.Finden(ctx, ben)
	if _, err := kc.MandantGruppen(ctx, "/tenants/", anderer); err != nil {
		t.Fatal(err)
	}
	if err := kc.GruppeBeitreten(ctx, x.ID, "/tenants/"+anderer+"/reader"); err != nil {
		t.Fatal(err)
	}
	for _, wer := range []string{"isa", "ada"} {
		if c, b := do(t, ts, wer, "POST", api+"/personen/"+ben+"/kennwort", ""); c != 403 || !strings.Contains(string(b), "angelegt habt") {
			t.Errorf("%s resets someone of another tenant: %d %s", wer, c, b)
		}
		if c, _ := do(t, ts, wer, "PUT", api+"/personen/"+ben+"/aktiv", `{"aktiv":false}`); c != 403 {
			t.Errorf("%s blocks someone of another tenant: %d", wer, c)
		}
	}
	if c, b := do(t, ts, "op", "POST", api+"/personen/"+ben+"/zweiter-faktor", ""); c != 200 {
		t.Errorf("operator resets factor: %d %s", c, b)
	}

	// The operator attaches an existing account; it is not this tenant's
	// own, so the ISB gives it a role but does not reset it. The service
	// account is off limits even for the operator.
	ext := "ext" + id
	angelegt = append(angelegt, ext)
	extID, err := kc.Anlegen(ctx, keycloak.NeuePerson{Username: ext, Email: ext + "@example.org", Vorname: "Ex", Nachname: "Tern"})
	if err != nil {
		t.Fatal(err)
	}
	_ = extID
	code, body = do(t, ts, "op", "POST", api+"/personen", `{"username":"`+ext+`","email":"","vorname":"","nachname":"","rolle":"reader","einladen":false}`)
	if e := mustJSON[NeuePersonErgebnis](t, code, 201, body); e.Neu || e.Startkennwort != "" || e.Person.Eigen {
		t.Errorf("operator adds existing: %s", body)
	}
	if c, _ := do(t, ts, "isa", "PUT", api+"/personen/"+ext+"/rolle", `{"rolle":"auditor"}`); c != 200 {
		t.Errorf("role of attached account: %d", c)
	}
	if c, _ := do(t, ts, "isa", "POST", api+"/personen/"+ext+"/kennwort", ""); c != 403 {
		t.Errorf("isb resets an account not created here: %d", c)
	}
	if c, b := do(t, ts, "op", "POST", api+"/personen", `{"username":"service-account-grc-provisioning","email":"","vorname":"","nachname":"","rolle":"reader","einladen":false}`); c != 403 || !strings.Contains(string(b), "Dienstkonten") {
		t.Errorf("service account: %d %s", c, b)
	}

	// One's own account stays untouched; Administration only by Administration.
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
	code, body = do(t, ts, "isa", "GET", api, "")
	if s := mustJSON[BenutzerverwaltungStatus](t, code, 200, body); len(s.Personen) != 2 {
		t.Errorf("list: %s", body)
	}
}
