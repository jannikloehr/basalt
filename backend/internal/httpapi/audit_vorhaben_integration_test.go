package httpapi

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// Audit preparation: checkpoints from the modelling, readiness from the
// Check and the evidence, results with findings, checklist export.
func TestAuditVorhaben(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	e := m.Ziele[0].Eintraege
	a1, a2 := e[0].AnforderungID.String(), e[1].AnforderungID.String()
	// a1: implemented with evidence (ready); a2: implemented without evidence.
	for _, a := range []string{a1, a2} {
		if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+a+`","status":"ja"}`); c != 200 {
			t.Fatalf("umsetzung: %d %s", c, b)
		}
	}
	if c, b := uploadNachweisTest(t, ts, "alice", vid, a1, "richtlinie.pdf", []byte("%PDF-1.4\n%%EOF\n")); c != 201 {
		t.Fatalf("nachweis: %d %s", c, b)
	}

	if c, _ := do(t, ts, "bob", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben", `{"titel":"X"}`); c != 403 {
		t.Errorf("reader creates audit: %d", c)
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben", `{"titel":"X","beginn":"2027-02-01","ende":"2027-01-01"}`); c != 422 {
		t.Errorf("end before begin: %d", c)
	}
	// Sample of 5 implemented requirements.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben",
		`{"titel":"Internes Audit 2027","art":"intern","beginn":"2027-03-01","auswahl":{"modus":"stichprobe","anzahl":5,"nurUmgesetzt":true}}`)
	stich := mustJSON[AuditDTO](t, code, 201, body)
	code, body = do(t, ts, "bob", "GET", "/api/v1/audit-vorhaben/"+stich.ID.String(), "")
	sd := mustJSON[AuditDetail](t, code, 200, body)
	if len(sd.Pruefpunkte) != 2 || !sd.Pruefpunkte[0].Stichprobe { // only two are implemented
		t.Fatalf("sample: %+v", sd.Pruefpunkte)
	}
	if sd.Bereitschaft.Bereit != 1 || sd.Bereitschaft.NachweisFehlt != 1 {
		t.Errorf("readiness: %+v", sd.Bereitschaft)
	}
	// All checkpoints.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben", `{"titel":"Zertifizierung","art":"zertifizierung","auswahl":{"modus":"alle"}}`)
	alle := mustJSON[AuditDTO](t, code, 201, body)
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit-vorhaben/"+alle.ID.String(), "")
	ad := mustJSON[AuditDetail](t, code, 200, body)
	if len(ad.Pruefpunkte) != len(e) || ad.Bereitschaft.Luecke != len(e)-2 {
		t.Fatalf("alle: %d of %d, %+v", len(ad.Pruefpunkte), len(e), ad.Bereitschaft)
	}
	var p PruefpunktDTO
	for _, x := range ad.Pruefpunkte {
		if x.AnforderungID.String() == a2 {
			p = x
		}
	}
	put := func(token, json string) (int, string) {
		c, b := do(t, ts, token, "PUT", "/api/v1/audit-pruefpunkte/"+p.ID.String(), json)
		return c, string(b)
	}
	if c, _ := put("alice", `{"ergebnis":"hauptabweichung","version":1}`); c != 422 {
		t.Errorf("deviation without finding: %d", c)
	}
	if c, b := put("alice", `{"ergebnis":"nebenabweichung","feststellung":"Kein Nachweis der Schulung","massnahme":"Schulung nachholen","verantwortlich":"IT","termin":"2027-04-30","version":1}`); c != 200 {
		t.Fatalf("result: %d %s", c, b)
	}
	if c, _ := put("alice", `{"ergebnis":"konform","version":1}`); c != 409 {
		t.Errorf("stale version: %d", c)
	}
	// Other tenant sees nothing.
	if c, _ := do(t, ts, "carol", "GET", "/api/v1/audit-vorhaben/"+alle.ID.String(), ""); c != 404 {
		t.Errorf("cross tenant read: %d", c)
	}
	if c, _ := put("carol", `{"ergebnis":"konform","version":2}`); c != 404 {
		t.Errorf("cross tenant write: %d", c)
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/audit-vorhaben", "")
	l := mustJSON[[]AuditDTO](t, code, 200, body)
	if len(l) != 2 {
		t.Fatalf("list: %+v", l)
	}
	for _, x := range l {
		if x.ID == alle.ID && (x.Abweichungen != 1 || x.Pruefpunkte != int32(len(e))) {
			t.Errorf("list counts: %+v", x)
		}
	}
	// Checklist export.
	englischPruefen(t, ts, "bob", "/api/v1/audit-vorhaben/"+alle.ID.String()+"/checkliste?format=docx", "Zertifizierung")
	code, body = do(t, ts, "bob", "GET", "/api/v1/audit-vorhaben/"+alle.ID.String()+"/checkliste?format=csv", "")
	if code != 200 || !strings.Contains(string(body), "Kein Nachweis der Schulung") || !strings.Contains(string(body), "Nebenabweichung") {
		t.Errorf("csv: %d %.300s", code, body)
	}
	if c, b := do(t, ts, "bob", "GET", "/api/v1/audit-vorhaben/"+alle.ID.String()+"/checkliste?format=xlsx", ""); c != 200 || len(b) < 1000 {
		t.Errorf("xlsx: %d", c)
	}
	// Explicit checkpoint outside the Check is rejected.
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/audit-vorhaben/"+stich.ID.String()+"/pruefpunkte",
		`{"eintraege":[{"zielobjektId":"00000000-0000-0000-0000-000000000001","anforderungId":"`+a1+`"}]}`); c != 422 {
		t.Errorf("foreign checkpoint: %d", c)
	}
	// Deleting the Verbund removes its audits.
	if c, b := do(t, ts, "alice", "DELETE", "/api/v1/verbuende/"+vid, ""); c != 204 {
		t.Fatalf("delete verbund: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "GET", "/api/v1/audit-vorhaben/"+alle.ID.String(), ""); c != 404 {
		t.Errorf("audit survives verbund: %d", c)
	}
}
