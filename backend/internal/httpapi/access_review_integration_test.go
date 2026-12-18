package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/keycloak"
	"github.com/jannikloehr/grisma/backend/internal/store"
)

// Personen & Rechte and the access review: every right with its origin,
// four-eyes decisions, revocation of Grisma-managed rights takes effect,
// Keycloak rights are requested with a command, tenant isolation.
func TestAccessReview(t *testing.T) {
	ts, _ := newDBServer(t)
	for _, u := range []string{"alice", "eve", "bob", "uta", "ben"} {
		do(t, ts, u, "GET", "/api/v1/me", "") // known people
	}
	// Restricted Verbund: eve edits, bob reads through a group.
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk 1","zugriffBeschraenkt":true}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", "/api/v1/gruppen", `{"name":"Leser Werk"}`)
	gr := mustJSON[Gruppe](t, code, 201, body)
	do(t, ts, "alice", "PUT", "/api/v1/gruppen/"+gr.ID.String()+"/mitglieder", `{"usernames":["bob"]}`)
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff",
		`{"beschraenkt":true,"personen":[{"username":"eve","zugriff":"bearbeiten"}],"gruppen":[{"gruppeId":"`+gr.ID.String()+`","zugriff":"lesen"}]}`); c != 200 {
		t.Fatalf("zugriff: %d %s", c, b)
	}
	if c, _ := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid, ""); c != 200 {
		t.Fatal("bob should see the Verbund through the group")
	}

	// Personen & Rechte (no Keycloak in tests: state of last sign-in).
	if c, _ := do(t, ts, "eve", "GET", "/api/v1/personen", ""); c != 403 {
		t.Errorf("editor reads personen: %d", c)
	}
	code, body = do(t, ts, "uta", "GET", "/api/v1/personen", "")
	pers := mustJSON[PersonenAntwort](t, code, 200, body)
	if pers.Quelle != "anmeldung" || len(pers.Hinweise) == 0 {
		t.Errorf("quelle: %+v", pers)
	}
	rechte := map[string][]string{}
	for _, p := range pers.Personen {
		for _, r := range p.Rechte {
			rechte[p.Username] = append(rechte[p.Username], r.Art+":"+r.Gegenstand+":"+r.Verwaltung)
		}
	}
	for u, want := range map[string]string{"eve": "verbund:Verbund Werk 1:basalt", "bob": "gruppe:Gruppe Leser Werk:basalt", "alice": "rolle:ISB:keycloak"} {
		if !strings.Contains(strings.Join(rechte[u], "|"), want) {
			t.Errorf("%s: %v, want %s", u, rechte[u], want)
		}
	}
	if strings.Contains(string(body), "carol") {
		t.Error("person of another tenant listed")
	}

	// Review: auditor reads, cannot conduct.
	if c, _ := do(t, ts, "uta", "POST", "/api/v1/access-reviews", `{"titel":"Q1"}`); c != 403 {
		t.Errorf("auditor creates review: %d", c)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/access-reviews", `{"titel":"Q1 2027","faelligAm":"2027-01-31","intervallMonate":3}`)
	rev := mustJSON[AccessReviewDetail](t, code, 201, body)
	if rev.Status != "offen" || len(rev.Eintraege) < 5 {
		t.Fatalf("review: %+v", rev.AccessReview)
	}
	eintrag := func(u, art string) AccessReviewEintrag {
		t.Helper()
		for _, e := range rev.Eintraege {
			if e.Username == u && e.Art == art {
				return e
			}
		}
		t.Fatalf("no entry %s/%s", u, art)
		return AccessReviewEintrag{}
	}
	api := "/api/v1/access-reviews/" + rev.ID.String()
	entscheide := func(token string, e AccessReviewEintrag, entscheidung, kommentar string) (int, AccessReviewEintrag) {
		t.Helper()
		code, body := do(t, ts, token, "PUT", api+"/eintraege/"+e.ID.String(), `{"entscheidung":"`+entscheidung+`","kommentar":"`+kommentar+`"}`)
		var x AccessReviewEintrag
		if code == 200 {
			x = mustJSON[AccessReviewEintrag](t, code, 200, body)
		}
		return code, x
	}
	// Four eyes: alice may not confirm her own role.
	if c, _ := entscheide("alice", eintrag("alice", "rolle"), "bestaetigt", ""); c != 403 {
		t.Errorf("self-review: %d", c)
	}
	if c, _ := entscheide("alice", eintrag("eve", "verbund"), "entziehen", ""); c != 422 {
		t.Errorf("revoke without reason: %d", c)
	}
	// Revoke eve's Verbund access: effective at once.
	if c, x := entscheide("alice", eintrag("eve", "verbund"), "entziehen", "Projekt beendet"); c != 200 || x.Entzug != "erledigt" {
		t.Fatalf("revoke verbund: %d %+v", c, x)
	}
	if c, _ := do(t, ts, "eve", "GET", "/api/v1/verbuende/"+vid, ""); c != 404 {
		t.Errorf("eve still sees the Verbund: %d", c)
	}
	if c, _ := entscheide("alice", eintrag("eve", "verbund"), "bestaetigt", ""); c != 409 {
		t.Errorf("confirm after executed revocation: %d", c)
	}
	// Revoke bob's manual group membership: he loses the Verbund too.
	if c, x := entscheide("alice", eintrag("bob", "gruppe"), "entziehen", "Wechsel der Abteilung"); c != 200 || x.Entzug != "erledigt" {
		t.Fatalf("revoke group: %d %+v", c, x)
	}
	if c, _ := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid, ""); c != 404 {
		t.Errorf("bob still sees the Verbund: %d", c)
	}
	// Access through a group is revoked at the group, not per Verbund.
	for _, e := range rev.Eintraege {
		if e.Username == "bob" && e.Art == "verbund" {
			if c, _ := entscheide("alice", e, "entziehen", "x"); c != 422 {
				t.Errorf("revoke group-derived access directly: %d", c)
			}
		}
	}
	// Another reviewer cannot silently replace alice's decision.
	if c, _ := entscheide("frank", eintrag("ben", "rolle"), "bestaetigt", ""); c != 200 {
		t.Fatalf("frank decides ben: %d", c)
	}
	if c, _ := entscheide("alice", eintrag("ben", "rolle"), "entziehen", "anders gesehen"); c != 409 {
		t.Errorf("overwrite other reviewer: %d", c)
	}
	// Keycloak role: requested, with a command (uta's role, still open).
	c, x := entscheide("alice", eintrag("uta", "rolle"), "entziehen", "Beratung beendet")
	if c != 200 || x.Entzug != "angefordert" || !strings.Contains(x.Befehl, "kcadm.sh") || !strings.Contains(x.Befehl, "'uta'") {
		t.Errorf("keycloak revoke: %d %+v", c, x)
	}

	// Closing needs every entry decided – by someone else for alice.
	if c, _ := do(t, ts, "alice", "POST", api+"/abschliessen", ""); c != 409 {
		t.Errorf("close with open entries: %d", c)
	}
	code, body = do(t, ts, "alice", "GET", api, "")
	rev = mustJSON[AccessReviewDetail](t, code, 200, body)
	for _, e := range rev.Eintraege {
		if e.Entscheidung != "" {
			continue
		}
		token := "alice"
		if e.Username == "alice" {
			token = "frank" // administration reviews the ISB
		}
		if c, _ := entscheide(token, e, "bestaetigt", ""); c != 200 && c != 422 {
			t.Fatalf("confirm %s/%s: %d", e.Username, e.Gegenstand, c)
		}
	}
	// Group-derived Verbund entries of bob cannot be revoked directly; confirm them.
	code, body = do(t, ts, "alice", "GET", api, "")
	rev = mustJSON[AccessReviewDetail](t, code, 200, body)
	for _, e := range rev.Eintraege {
		if e.Entscheidung == "" {
			entscheide("alice", e, "bestaetigt", "über Gruppe, Mitgliedschaft entzogen")
		}
	}
	code, body = do(t, ts, "alice", "POST", api+"/abschliessen", "")
	if done := mustJSON[AccessReviewDetail](t, code, 200, body); done.Status != "abgeschlossen" || done.Entzogen != 3 {
		t.Errorf("closed: %+v", done.AccessReview)
	}
	if c, _ := entscheide("alice", eintrag("eve", "rolle"), "entziehen", "zu spät"); c != 409 {
		t.Errorf("decide after close: %d", c)
	}
	code, body = do(t, ts, "uta", "GET", "/api/v1/access-reviews", "")
	liste := mustJSON[AccessReviewListe](t, code, 200, body)
	if len(liste.Reviews) != 1 || liste.NaechsteFaelligkeit == nil {
		t.Errorf("liste: %+v", liste)
	}
	// The due date appears in the portfolio (interval 3 months).
	code, body = do(t, ts, "alice", "GET", "/api/v1/portfolio", "")
	pf := mustJSON[PortfolioResponse](t, code, 200, body)
	want := time.Now().AddDate(0, 3, 0).Format(time.DateOnly)
	if len(pf.Mandanten) == 0 || pf.Mandanten[0].AccessReview == nil || pf.Mandanten[0].AccessReview.Datum != want {
		t.Errorf("portfolio access review: %+v, want %s", pf.Mandanten, want)
	}
	code, csvBody := do(t, ts, "uta", "GET", api+"/export.csv", "")
	if code != 200 || !strings.Contains(string(csvBody), "Projekt beendet") || !strings.Contains(string(csvBody), "angefordert") {
		t.Errorf("export: %d %.300s", code, csvBody)
	}
	// Tenant isolation: carol sees neither the review nor the people.
	if c, _ := do(t, ts, "carol", "GET", api, ""); c != 404 {
		t.Errorf("other tenant reads review: %d", c)
	}
}

// With the Keycloak service account the overview reads accounts live:
// also people who never signed in, and realm roles are flagged in the
// service-provider model.
func TestPersonenAusKeycloak(t *testing.T) {
	_, tdb := newDBServer(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/grc/protocol/openid-connect/token", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"access_token":"t","expires_in":300}`)
	})
	mux.HandleFunc("/admin/realms/grc/group-by-path/", func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/admin/realms/grc/group-by-path") {
		case "/tenants/acme/editor":
			fmt.Fprint(w, `{"id":"ged","name":"editor"}`)
		case "/tenants/acme":
			fmt.Fprint(w, `{"id":"gacme","name":"acme"}`)
		default:
			w.WriteHeader(404)
		}
	})
	mux.HandleFunc("/admin/realms/grc/groups/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/ged/members"):
			fmt.Fprint(w, `[{"username":"neu","firstName":"Nina","lastName":"Neu","enabled":true}]`)
		case strings.Contains(r.URL.Path, "/gacme/members"):
			fmt.Fprint(w, `[{"username":"alice","firstName":"Alice","enabled":true},{"username":"gina","firstName":"Gina","enabled":true},{"username":"hugo","firstName":"Hugo","enabled":true}]`)
		case strings.Contains(r.URL.Path, "/gteam/members"):
			fmt.Fprint(w, `[{"username":"gina","firstName":"Gina","enabled":true}]`)
		case strings.Contains(r.URL.Path, "/gteam/children"):
			fmt.Fprint(w, `[{"id":"gsub","path":"/teams/revision/extern"}]`)
		case strings.Contains(r.URL.Path, "/gsub/members"):
			fmt.Fprint(w, `[{"username":"hugo","firstName":"Hugo","enabled":true}]`)
		default:
			fmt.Fprint(w, `[]`)
		}
	})
	mux.HandleFunc("/admin/realms/grc/roles/", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/isb/users"):
			fmt.Fprint(w, `[{"username":"alice","enabled":true},{"username":"fremd","enabled":true}]`)
		case strings.HasSuffix(r.URL.Path, "/auditor/groups"):
			fmt.Fprint(w, `[{"id":"gteam","path":"/teams/revision"}]`)
		default:
			fmt.Fprint(w, `[]`)
		}
	})
	kc := httptest.NewServer(mux)
	defer kc.Close()

	st, err := store.New(context.Background(), tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	v := fakeVerifier{"alice": {Subject: "sub-alice", Username: "alice", Name: "Alice ISB", TenantID: "acme", Roles: []string{auth.RoleISB}, Betrieb: auth.Dienstleister,
		Mandanten: []auth.Mandant{{ID: "acme", Roles: []string{auth.RoleISB}}}}}
	srv := New(st, st, v, testLogger())
	srv.Options.Keycloak = &keycloak.Provisioner{BaseURL: kc.URL, Realm: "grc", ClientID: "c", ClientSecret: "s"}
	ts := httptest.NewServer(srv.Routes())
	defer ts.Close()

	code, body := do(t, ts, "alice", "GET", "/api/v1/personen", "")
	pers := mustJSON[PersonenAntwort](t, code, 200, body)
	if pers.Quelle != "keycloak" {
		t.Fatalf("quelle: %+v", pers)
	}
	var nina, alice *Person
	for i := range pers.Personen {
		switch pers.Personen[i].Username {
		case "neu":
			nina = &pers.Personen[i]
		case "alice":
			alice = &pers.Personen[i]
		case "fremd":
			t.Error("realm role holder outside the tenant listed")
		}
	}
	if nina == nil || !nina.NieAngemeldet || len(nina.Rechte) != 1 || nina.Rechte[0].Gegenstand != "Bearbeitung" || !strings.Contains(nina.Rechte[0].Herkunft, "/tenants/acme/editor") {
		t.Errorf("never signed in: %+v", nina)
	}
	if alice == nil || !slices.Contains(alice.Hinweise, "Realm-Rolle im Dienstleister-Betrieb") {
		t.Errorf("realm role warning: %+v", alice)
	}
	// Realm role through a group (outside /tenants/…).
	gefunden := false
	for _, p := range pers.Personen {
		for _, r := range p.Rechte {
			if p.Username == "gina" && r.Gegenstand == "Auditor" && strings.Contains(r.Herkunft, "über Gruppe /teams/revision") {
				gefunden = true
			}
		}
	}
	if !gefunden {
		t.Errorf("group-granted realm role missing: %+v", pers.Personen)
	}
	// Members of subgroups inherit the role.
	geerbt := false
	for _, p := range pers.Personen {
		for _, r := range p.Rechte {
			if p.Username == "hugo" && r.Gegenstand == "Auditor" && strings.Contains(r.Herkunft, "/teams/revision/extern") {
				geerbt = true
			}
		}
	}
	if !geerbt {
		t.Errorf("subgroup member missing: %+v", pers.Personen)
	}
}
