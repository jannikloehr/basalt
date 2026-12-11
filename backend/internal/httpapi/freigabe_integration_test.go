package httpapi

import (
	"strings"
	"testing"
)

// Accepted risks need an approval by a second authorised person; any later
// change to the risk withdraws it.
func TestRisikoFreigabe(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Freigaben"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	put := func(token, rest string) RisikoDTO {
		t.Helper()
		code, raw := do(t, ts, token, "PUT", "/api/v1/verbuende/"+vid+"/risiken", `{"gefaehrdung":"G 0.1","haeufigkeit":2,"auswirkung":2,`+rest+`}`)
		return mustJSON[RisikoDTO](t, code, 200, raw)
	}
	frei := func(token, id string, version int32, entscheidung, kommentar string) (int, string) {
		c, b := do(t, ts, token, "POST", "/api/v1/risiken/"+id+"/freigabe",
			`{"entscheidung":"`+entscheidung+`","kommentar":"`+kommentar+`","version":`+itoa(int(version))+`}`)
		return c, string(b)
	}
	r := put("eve", `"behandlung":"akzeptanz","begruendung":"Restrisiko tragbar"`)
	if r.Freigabe != "" || r.UpdatedBy != "eve" {
		t.Fatalf("new: %+v", r)
	}
	// Cockpit lists the pending approval; eve (editor) may not approve.
	code, body = do(t, ts, "alice", "GET", "/api/v1/cockpit", "")
	if c := mustJSON[CockpitResponse](t, code, 200, body); len(c.Freigaben) != 1 || !c.Freigaben[0].DarfFreigeben {
		t.Errorf("cockpit: %+v", c.Freigaben)
	}
	if c, _ := frei("eve", r.ID.String(), r.Version, "erteilt", ""); c != 403 {
		t.Errorf("editor approves: %d", c)
	}
	if c, _ := frei("carol", r.ID.String(), r.Version, "erteilt", ""); c != 404 {
		t.Errorf("other tenant approves: %d", c)
	}
	if c, b := frei("alice", r.ID.String(), r.Version, "abgelehnt", ""); c != 422 {
		t.Errorf("rejection without comment: %d %s", c, b)
	}
	c, b := frei("alice", r.ID.String(), r.Version, "erteilt", "einverstanden")
	ok := mustJSON[RisikoDTO](t, c, 200, []byte(b))
	if ok.Freigabe != "erteilt" || ok.FreigabeVon != "alice" || ok.FreigabeAm == nil {
		t.Fatalf("approval: %+v", ok)
	}
	// Methodik-Check: no finding for an approved acceptance.
	methodik := func() string {
		_, b := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/methodik", "")
		return string(b)
	}
	if strings.Contains(methodik(), "(abgelehnt)") {
		t.Error("unexpected rejection finding")
	}
	// Changing the content withdraws the approval; the last editor (alice) may
	// not approve her own change, frank may.
	r2 := put("alice", `"behandlung":"akzeptanz","begruendung":"Restrisiko tragbar, neu bewertet","version":`+itoa(int(ok.Version)))
	if r2.Freigabe != "" || r2.FreigabeVon != "" {
		t.Fatalf("approval not withdrawn: %+v", r2)
	}
	if c, b := frei("alice", r2.ID.String(), r2.Version, "erteilt", ""); c != 422 || !strings.Contains(b, "Vier-Augen") {
		t.Errorf("four eyes: %d %s", c, b)
	}
	if c, b := frei("frank", r2.ID.String(), r2.Version, "abgelehnt", "Maßnahme statt Übernahme"); c != 200 {
		t.Fatalf("frank: %d %s", c, b)
	}
	if !strings.Contains(methodik(), "(abgelehnt)") {
		t.Error("rejected acceptance not reported by the methodology check")
	}
	// Only accepted risks can be approved.
	r3 := put("eve", `"behandlung":"offen","version":`+itoa(int(r2.Version+1)))
	if c, _ := frei("alice", r3.ID.String(), r3.Version, "erteilt", ""); c != 422 {
		t.Errorf("approval of open risk: %d", c)
	}
}
