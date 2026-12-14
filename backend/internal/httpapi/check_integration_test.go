package httpapi

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

func TestModellierungUndCheck(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"RECPLAST"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(typ, name, attr string) string {
		t.Helper()
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte",
			`{"typ":"`+typ+`","name":"`+name+`","attribute":`+attr+`}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp := mk("geschaeftsprozess", "Auftrag", `{}`)
	srv := mk("it_system", "Webserver", `{"kategorien":["Webserver"]}`)
	app := mk("anwendung", "Shop", `{}`)
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+gp+`","zielId":"`+app+`","typ":"nutzt"}`)
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+app+`","zielId":"`+srv+`","typ":"laeuft_auf"}`)
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"x","attribute":{"kategorien":"Webserver"}}`); c != 422 {
		t.Errorf("invalid kategorien accepted: %d", c)
	}

	load := func() ModellierungResponse {
		t.Helper()
		code, body := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
		return mustJSON[ModellierungResponse](t, code, 200, body)
	}
	ziel := func(m ModellierungResponse, id string) CheckZiel {
		for _, z := range m.Ziele {
			if (id == "" && z.ZielobjektID == nil) || (z.ZielobjektID != nil && z.ZielobjektID.String() == id) {
				return z
			}
		}
		t.Fatalf("ziel %s missing", id)
		return CheckZiel{}
	}
	m := load()
	if len(m.Kataloge) != 1 || m.Kataloge[0].Kuerzel != "GSPP" {
		t.Fatalf("default catalog: %+v", m.Kataloge)
	}
	verbund, server := ziel(m, ""), ziel(m, srv)
	if verbund.Statistik.Gesamt < 300 || server.Statistik.Gesamt < 50 {
		t.Fatalf("assignments: verbund=%d server=%d", verbund.Statistik.Gesamt, server.Statistik.Gesamt)
	}
	webserverSpecific, erhoeht := false, false
	for _, e := range server.Eintraege {
		if e.Kategorie == "Webserver" {
			webserverSpecific = true
		}
		if m.Anforderungen[e.AnforderungID].Sicherheitsniveau == "erhöht" {
			erhoeht = true
		}
	}
	if !webserverSpecific {
		t.Error("extra category Webserver not used")
	}
	if erhoeht {
		t.Error("'erhöht' requirements assigned without high protection requirement")
	}
	before := server.Statistik.Gesamt

	// High confidentiality on the process → inherited to the server → "erhöht" requirements appear.
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+gp+"/schutzbedarf", `{"grundwert":"vertraulichkeit","methode":"manuell","wert":4,"begruendung":"Kundendaten"}`); c != 200 {
		t.Fatalf("schutzbedarf: %d %s", c, b)
	}
	m = load()
	server = ziel(m, srv)
	if server.Statistik.Gesamt <= before {
		t.Errorf("high protection did not add 'erhöht' requirements: %d -> %d", before, server.Statistik.Gesamt)
	}

	// IT-Grundschutz-Check: set status, optimistic locking, entbehrlich needs reason.
	a1 := server.Eintraege[0].AnforderungID.String()
	put := func(body string) (int, []byte) {
		return do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", body)
	}
	if c, b := put(`{"zielobjektId":"` + srv + `","anforderungId":"` + a1 + `","status":"teilweise","beschreibung":"TLS aktiv, HSTS fehlt","verantwortlich":"IT-Betrieb","termin":"2027-03-31"}`); c != 200 {
		t.Fatalf("umsetzung: %d %s", c, b)
	}
	if c, _ := put(`{"zielobjektId":"` + srv + `","anforderungId":"` + a1 + `","status":"ja"}`); c != 409 {
		t.Errorf("version 0 on existing: %d", c)
	}
	// PUT replaces the whole record (the UI always sends the full state).
	if c, _ := put(`{"zielobjektId":"` + srv + `","anforderungId":"` + a1 + `","status":"ja","beschreibung":"TLS und HSTS aktiv","verantwortlich":"IT-Betrieb","termin":"2027-03-31","version":1}`); c != 200 {
		t.Errorf("update with version: %d", c)
	}
	if c, _ := put(`{"anforderungId":"` + verbund.Eintraege[0].AnforderungID.String() + `","status":"entbehrlich"}`); c != 422 {
		t.Errorf("entbehrlich without reason: %d", c)
	}
	if c, _ := put(`{"anforderungId":"` + uuid.NewString() + `","status":"ja"}`); c != 422 {
		t.Errorf("foreign requirement: %d", c)
	}
	if c, _ := put(`{"zielobjektId":"` + srv + `","anforderungId":"` + a1 + `","status":"ja","version":2,"termin":"31.03.2027"}`); c != 422 {
		t.Errorf("invalid date: %d", c)
	}

	// Bulk: mark the first 10 Verbund requirements as implemented.
	var bulk []string
	for _, e := range verbund.Eintraege[:10] {
		bulk = append(bulk, `{"anforderungId":"`+e.AnforderungID.String()+`"}`)
	}
	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/umsetzung/bulk", `{"status":"ja","eintraege":[`+join(bulk)+`]}`); c != 200 {
		t.Fatalf("bulk: %d %s", c, b)
	}

	// Exclude one requirement on the application, add one manually.
	appZiel := ziel(m, app)
	excl := appZiel.Eintraege[0].AnforderungID.String()
	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/ausnahmen", `{"zielobjektId":"`+app+`","anforderungId":"`+excl+`","art":"ausgeschlossen","begruendung":"Shop hat keine Benutzerkonten"}`); c != 201 {
		t.Fatalf("ausnahme: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/ausnahmen", `{"zielobjektId":"`+app+`","anforderungId":"`+excl+`","art":"ausgeschlossen","begruendung":"doppelt"}`); c != 409 {
		t.Errorf("duplicate exception: %d", c)
	}
	m = load()
	appZiel, verbund, server = ziel(m, app), ziel(m, ""), ziel(m, srv)
	if len(appZiel.Ausgeschlossen) != 1 || appZiel.Ausgeschlossen[0].Begruendung == "" {
		t.Errorf("excluded: %+v", appZiel.Ausgeschlossen)
	}
	for _, e := range appZiel.Eintraege {
		if e.AnforderungID.String() == excl {
			t.Error("excluded requirement still listed")
		}
	}
	if verbund.Statistik.Ja != 10 || server.Statistik.Ja != 1 || m.Statistik.Ja != 11 {
		t.Errorf("statistik: verbund %+v server %+v total %+v", verbund.Statistik, server.Statistik, m.Statistik)
	}
	if u := m.Umsetzung[srv+":"+a1]; u.Status != "ja" || u.Termin == nil || *u.Termin != "2027-03-31" || u.Version != 2 {
		t.Errorf("umsetzung detail: %+v", u)
	}

	// Roles and tenant isolation.
	if c, _ := do(t, ts, "bob", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+a1+`","status":"ja"}`); c != 403 {
		t.Errorf("reader write: %d", c)
	}
	if c, _ := do(t, ts, "carol", "GET", "/api/v1/verbuende/"+vid+"/modellierung", ""); c != 404 {
		t.Errorf("cross-tenant read: %d", c)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?entityType=umsetzung", "")
	if ev := mustJSON[[]ChangeEvent](t, code, 200, body); len(ev) != 12 {
		t.Errorf("audit events umsetzung: %d, want 12", len(ev))
	}
}

func join(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ","
		}
		out += p
	}
	return out
}
