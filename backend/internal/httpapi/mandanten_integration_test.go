package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// doMandant sends a request in the given tenant (header X-Mandant).
func doMandant(t *testing.T, ts *httptest.Server, token, mandant, method, path, body string) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	if mandant != "" {
		req.Header.Set(auth.TenantHeader, mandant)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

// A consultant works for several clients: one person, several tenants, a
// role per tenant. Data never crosses tenants.
func TestMandantenwechsel(t *testing.T) {
	ts, _ := newDBServer(t)
	// Without a selected tenant only /me and /mandanten answer.
	code, body := do(t, ts, "kai", "GET", "/api/v1/me", "")
	if me := mustJSON[auth.Principal](t, code, 200, body); me.TenantID != "" || len(me.Mandanten) != 2 {
		t.Fatalf("me: %+v", me)
	}
	if c, _ := do(t, ts, "kai", "GET", "/api/v1/verbuende", ""); c != 400 {
		t.Errorf("no tenant selected: %d", c)
	}
	if c, _ := doMandant(t, ts, "kai", "initech", "GET", "/api/v1/verbuende", ""); c != 403 {
		t.Errorf("foreign tenant: %d", c)
	}
	// Single-tenant people cannot switch into another tenant either.
	if c, _ := doMandant(t, ts, "alice", "globex", "GET", "/api/v1/verbuende", ""); c != 403 {
		t.Errorf("alice into globex: %d", c)
	}
	// ISB at globex: may delete there.
	code, body = doMandant(t, ts, "kai", "globex", "POST", "/api/v1/verbuende", `{"name":"Globex ISMS"}`)
	g := mustJSON[Verbund](t, code, 201, body)
	code, body = doMandant(t, ts, "kai", "acme", "POST", "/api/v1/verbuende", `{"name":"Acme Beratung"}`)
	a := mustJSON[Verbund](t, code, 201, body)
	// Consultant at acme: no deleting, and globex data is not reachable.
	if c, _ := doMandant(t, ts, "kai", "acme", "DELETE", "/api/v1/verbuende/"+a.ID.String(), ""); c != 403 {
		t.Errorf("consultant deletes in acme: %d", c)
	}
	if c, _ := doMandant(t, ts, "kai", "acme", "GET", "/api/v1/verbuende/"+g.ID.String(), ""); c != 404 {
		t.Errorf("globex Verbund via acme: %d", c)
	}
	_, b := doMandant(t, ts, "kai", "acme", "GET", "/api/v1/verbuende", "")
	if strings.Contains(string(b), "Globex") || !strings.Contains(string(b), "Acme Beratung") {
		t.Errorf("acme list: %s", b)
	}
	if _, b := do(t, ts, "carol", "GET", "/api/v1/verbuende", ""); strings.Contains(string(b), "Acme") || !strings.Contains(string(b), "Globex") {
		t.Errorf("carol list: %s", b)
	}
	// Portfolio over both tenants, with the roles of each.
	code, body = do(t, ts, "kai", "GET", "/api/v1/mandanten", "")
	ms := mustJSON[[]MandantInfo](t, code, 200, body)
	if len(ms) != 2 || ms[0].ID != "acme" || ms[0].Verbuende != 1 || !slices.Equal(ms[1].Rollen, []string{auth.RoleISB}) {
		t.Errorf("mandanten: %+v", ms)
	}
	if c, _ := doMandant(t, ts, "kai", "globex", "DELETE", "/api/v1/verbuende/"+g.ID.String(), ""); c != 204 {
		t.Errorf("ISB deletes in globex: %d", c)
	}
}

// Groups get access to restricted Verbünde, optionally limited to
// frameworks (here: NIS2 only). Several entries add up per framework.
func TestGruppenUndRegelwerke(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"alice", "eve", "ben", "bob"} {
		do(t, ts, u, "GET", "/api/v1/me", "")
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	ids := map[string]string{}
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		ids[k.Kuerzel] = k.ID.String()
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende",
		`{"name":"Kunde","zugriffBeschraenkt":true,"katalogIds":["`+ids["GSPP"]+`","`+ids["NIS2"]+`"]}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()

	// Groups: only ISB/administration maintain them.
	if c, _ := do(t, ts, "ben", "POST", "/api/v1/gruppen", `{"name":"X"}`); c != 403 {
		t.Errorf("consultant creates group: %d", c)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/gruppen", `{"name":"NIS2-Team"}`)
	gr := mustJSON[Gruppe](t, code, 201, body)
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/gruppen", `{"name":"NIS2-Team"}`); c != 409 {
		t.Errorf("duplicate group: %d", c)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/gruppen/"+gr.ID.String()+"/mitglieder", `{"usernames":["niemand"]}`); c != 422 {
		t.Errorf("unknown member: %d", c)
	}
	code, body = do(t, ts, "alice", "PUT", "/api/v1/gruppen/"+gr.ID.String()+"/mitglieder", `{"usernames":["eve"]}`)
	if ms := mustJSON[[]GruppenMitglied](t, code, 200, body); len(ms) != 1 || ms[0].Quelle != "manuell" {
		t.Errorf("members: %+v", ms)
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff",
		`{"beschraenkt":true,"gruppen":[{"gruppeId":"`+gr.ID.String()+`","zugriff":"bearbeiten","regelwerke":["nis2","quatsch"]}]}`); c != 422 {
		t.Errorf("unknown framework: %d %s", c, b)
	}
	code, body = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff",
		`{"beschraenkt":true,"gruppen":[{"gruppeId":"`+gr.ID.String()+`","zugriff":"bearbeiten","regelwerke":["nis2"]}]}`)
	if z := mustJSON[VerbundZugriff](t, code, 200, body); len(z.Gruppen) != 1 {
		t.Fatalf("zugriff: %+v", z)
	}

	// eve (through the group) sees the Verbund, but only NIS2.
	code, body = do(t, ts, "eve", "GET", "/api/v1/verbuende/"+vid+"/module", "")
	if m := mustJSON[Module](t, code, 200, body); !m.NIS2 || m.Grundschutz || !m.Eingeschraenkt || m.BCM {
		t.Errorf("module: %+v", m)
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	mod := mustJSON[ModellierungResponse](t, code, 200, body)
	nis2Anf := ""
	sichtbar := map[string]bool{}
	for _, z := range mod.Ziele {
		for _, e := range z.Eintraege {
			nis2Anf = e.AnforderungID.String()
			sichtbar[nis2Anf] = true
		}
	}
	if nis2Anf == "" {
		t.Fatal("no NIS2 requirement visible")
	}
	for _, path := range []string{"/risikoanalyse", "/methodik", "/soa", "/bcm", "/export?format=basalt", "/reports/risikoanalyse?format=csv"} {
		if c, _ := do(t, ts, "eve", "GET", "/api/v1/verbuende/"+vid+path, ""); c != 403 && c != 409 {
			t.Errorf("eve GET %s: %d", path, c)
		}
	}
	if c, b := do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+nis2Anf+`","status":"ja"}`); c != 200 {
		t.Errorf("NIS2 write: %d %s", c, b)
	}
	// A Grundschutz requirement is out of scope for writes.
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	gsAnf := ""
	for _, z := range mustJSON[ModellierungResponse](t, code, 200, body).Ziele {
		for _, e := range z.Eintraege {
			if gsAnf == "" && !sichtbar[e.AnforderungID.String()] {
				gsAnf = e.AnforderungID.String()
			}
		}
	}
	if gsAnf == "" {
		t.Fatal("scoped check shows every requirement")
	}
	if c, _ := do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+gsAnf+`","status":"ja"}`); c < 400 {
		t.Errorf("Grundschutz write out of scope: %d", c)
	}
	// Stände hold the whole Verbund: not for a person scoped to NIS2, and
	// nothing for someone without access to the restricted Verbund.
	if c, _ := do(t, ts, "eve", "GET", "/api/v1/verbuende/"+vid+"/staende", ""); c != 403 {
		t.Errorf("NIS2-only person lists Stände: %d", c)
	}
	if c, _ := do(t, ts, "eve", "POST", "/api/v1/verbuende/"+vid+"/staende", `{"titel":"x"}`); c != 403 {
		t.Errorf("NIS2-only person takes a Stand: %d", c)
	}
	if c, _ := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/staende", ""); c == 200 {
		t.Errorf("person without access lists Stände: %d", c)
	}
	// Nor does the trend of the management summary show a Stand to her.
	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/staende", `{"titel":"Stand Geheim"}`); c != 201 {
		t.Fatalf("Stand: %d %s", c, b)
	}
	if c, b := do(t, ts, "eve", "GET", "/api/v1/verbuende/"+vid+"/reports/management?format=docx", ""); c == 200 && strings.Contains(docxText(t, b), "Stand Geheim") {
		t.Errorf("NIS2-only person sees the Stand in the management summary")
	}
	if c, b := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/reports/management?format=docx", ""); c != 200 || !strings.Contains(docxText(t, b), "Stand Geheim") {
		t.Errorf("full access: trend missing (%d)", c)
	}
	// Read access to everything plus the group: reads all, writes NIS2 only.
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff",
		`{"beschraenkt":true,"personen":[{"username":"eve","zugriff":"lesen"}],"gruppen":[{"gruppeId":"`+gr.ID.String()+`","zugriff":"bearbeiten","regelwerke":["nis2"]}]}`)
	if c, _ := do(t, ts, "eve", "GET", "/api/v1/verbuende/"+vid+"/risikoanalyse", ""); c != 200 {
		t.Errorf("read all: %d", c)
	}
	if c, _ := do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+gsAnf+`","status":"ja"}`); c < 400 {
		t.Errorf("read-all must not write Grundschutz: %d", c)
	}
	// bob is in no group: nothing.
	if c, _ := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid, ""); c != 404 {
		t.Errorf("bob: %d", c)
	}
	// Removing eve from the group removes the access.
	do(t, ts, "alice", "PUT", "/api/v1/gruppen/"+gr.ID.String()+"/mitglieder", `{"usernames":[]}`)
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff", `{"beschraenkt":true,"gruppen":[{"gruppeId":"`+gr.ID.String()+`","zugriff":"bearbeiten"}]}`)
	if c, _ := do(t, ts, "eve", "GET", "/api/v1/verbuende/"+vid, ""); c != 404 {
		t.Errorf("eve after removal: %d", c)
	}
	// Deleting the group deletes its access entries.
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/gruppen/"+gr.ID.String(), ""); c != 204 {
		t.Errorf("delete group: %d", c)
	}
}

// Groups that follow the identity provider take their members from the token.
func TestIdpGruppen(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := doMandant(t, ts, "kai", "acme", "GET", "/api/v1/me", "")
	mustJSON[auth.Principal](t, code, 200, body)
	code, body = do(t, ts, "alice", "POST", "/api/v1/gruppen", `{"name":"NIS2 (AD)","idpGruppe":"/teams/nis2"}`)
	gr := mustJSON[Gruppe](t, code, 201, body)
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/gruppen", `{"name":"kaputt","idpGruppe":"teams"}`); c != 422 {
		t.Errorf("relative idp path: %d", c)
	}
	// No peeking into another tenant's groups.
	for _, idp := range []string{"/tenants/globex/isb", "/tenants/globex", "/tenants"} {
		if c, _ := do(t, ts, "alice", "POST", "/api/v1/gruppen", `{"name":"x`+idp+`","idpGruppe":"`+idp+`"}`); c != 422 {
			t.Errorf("foreign tenant path %s: %d", idp, c)
		}
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/gruppen", `{"name":"eigen","idpGruppe":"/tenants/acme/teams/x"}`); c != 201 {
		t.Errorf("own tenant path: %d", c)
	}
	doMandant(t, ts, "kai", "acme", "GET", "/api/v1/me", "")
	code, body = do(t, ts, "alice", "GET", "/api/v1/gruppen/"+gr.ID.String()+"/mitglieder", "")
	if ms := mustJSON[[]GruppenMitglied](t, code, 200, body); len(ms) != 1 || ms[0].Username != "kai" || ms[0].Quelle != "idp" {
		t.Errorf("idp members: %+v", ms)
	}
	// Manual maintenance leaves IdP members alone.
	do(t, ts, "alice", "PUT", "/api/v1/gruppen/"+gr.ID.String()+"/mitglieder", `{"usernames":[]}`)
	code, body = do(t, ts, "alice", "GET", "/api/v1/gruppen/"+gr.ID.String()+"/mitglieder", "")
	if ms := mustJSON[[]GruppenMitglied](t, code, 200, body); len(ms) != 1 {
		t.Errorf("idp member removed manually: %+v", ms)
	}
}
