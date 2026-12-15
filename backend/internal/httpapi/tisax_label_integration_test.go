package httpapi

import (
	"strings"
	"testing"
	"time"
)

// TISAX label: validity three years from the assessment unless given,
// status by expiry, portfolio and calendar entry, archive round trip.
func TestTisaxLabel(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	pfad := "/api/v1/verbuende/" + vid + "/tisax/label"
	for _, x := range []string{
		`{"assessmentLevel":"AL1"}`,
		`{"assessmentLevel":"AL2","ziele":["geheim"]}`,
		`{"assessmentLevel":"AL2","assessmentAm":"2026-05-01","gueltigBis":"2026-04-01"}`,
		`{"assessmentLevel":"AL2","assessmentAm":"01.05.2026"}`,
	} {
		if c, _ := do(t, ts, "alice", "PUT", pfad, x); c != 422 {
			t.Errorf("%s: %d", x, c)
		}
	}
	if c, _ := do(t, ts, "bob", "PUT", pfad, `{"assessmentLevel":"AL2"}`); c != 403 {
		t.Errorf("reader: %d", c)
	}
	code, body = do(t, ts, "alice", "PUT", pfad, `{"assessmentLevel":"AL3","scopeId":"S9","ziele":["prototyp_fahrzeuge","info_sehr_hoch","info_sehr_hoch"],"assessmentAm":"2025-03-10"}`)
	l := mustJSON[TisaxLabelDTO](t, code, 200, body)
	if *l.GueltigBis != "2028-03-10" || len(l.Ziele) != 2 || l.Status != "gueltig" && time.Now().Before(time.Date(2027, 12, 1, 0, 0, 0, 0, time.Local)) {
		t.Errorf("default validity: %+v", l)
	}
	if c, _ := do(t, ts, "alice", "PUT", pfad, `{"assessmentLevel":"AL3","version":0}`); c != 409 {
		t.Errorf("second label: %d", c)
	}
	bald := time.Now().AddDate(0, 0, 30).Format(time.DateOnly)
	code, body = do(t, ts, "alice", "PUT", pfad, `{"assessmentLevel":"AL3","scopeId":"S9","ziele":["info_sehr_hoch"],"assessmentAm":"2025-03-10","gueltigBis":"`+bald+`","version":`+itoa(int(l.Version))+`}`)
	if l = mustJSON[TisaxLabelDTO](t, code, 200, body); l.Status != "laeuft_ab" {
		t.Errorf("status: %+v", l)
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/tisax", "")
	if r := mustJSON[TisaxResponse](t, code, 200, body); r.Label == nil || r.Label.ScopeID != "S9" || r.ZielNamen["info_sehr_hoch"] == "" {
		t.Errorf("tisax: %+v", r.Label)
	}
	// Portfolio and calendar.
	code, body = do(t, ts, "alice", "GET", "/api/v1/portfolio", "")
	gefunden := false
	for _, x := range mustJSON[PortfolioResponse](t, code, 200, body).Termine {
		if x.Typ == "tisax" && x.Datum == bald && x.Verbund == "Werk" {
			gefunden = true
		}
	}
	if !gefunden {
		t.Errorf("portfolio without the label expiry: %s", body)
	}
	if ics := ICalendar([]PortfolioTermin{{Typ: "tisax", ID: "t-x", Titel: "TISAX-Label AL3 S9", Datum: bald, MandantName: "Acme"}}, time.Now()); !strings.Contains(ics, "Läuft ab: TISAX-Label AL3 S9") {
		t.Errorf("ics: %s", ics)
	}
	// Archive round trip; a template copy does not take it.
	code, raw := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/export", "")
	if a := mustJSON[Archiv](t, code, 200, raw); a.TisaxLabel == nil || *a.TisaxLabel.GueltigBis != bald {
		t.Fatalf("export: %+v", a.TisaxLabel)
	}
	c, res, s := uploadArchiv(t, ts, "alice", raw, false)
	if c != 200 || res.Zaehler["tisaxLabel"] != 1 {
		t.Fatalf("import: %d %s", c, s)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+res.VerbundID.String()+"/tisax", "")
	if r := mustJSON[TisaxResponse](t, code, 200, body); r.Label == nil || *r.Label.GueltigBis != bald || r.Label.AssessmentLevel != "AL3" {
		t.Errorf("after import: %+v", r.Label)
	}
	// Deleting the Verbund takes the label along.
	if c, b := do(t, ts, "alice", "DELETE", "/api/v1/verbuende/"+res.VerbundID.String(), ""); c != 204 {
		t.Errorf("delete verbund: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "DELETE", pfad, ""); c != 204 {
		t.Errorf("delete label: %d", c)
	}
	if c, _ := do(t, ts, "alice", "DELETE", pfad, ""); c != 404 {
		t.Errorf("delete again: %d", c)
	}
}
