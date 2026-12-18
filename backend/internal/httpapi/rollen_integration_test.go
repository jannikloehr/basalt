package httpapi

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// Role concept (docs/rollen.md): ISB everything; editors document;
// consultants also set up (imports, brandings, audit planning) but neither
// approve risks nor delete; auditors read, plan audits and record results
// but do not change the implementation.
func TestRollenkonzept(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	pruefe := func(user, method, path, body string, want int) []byte {
		t.Helper()
		c, b := do(t, ts, user, method, path, body)
		if c != want {
			t.Errorf("%s %s %s: %d, want %d (%s)", user, method, path, c, want, b)
		}
		return b
	}
	// Consultant sets up an information domain for a client.
	code, body := do(t, ts, "ben", "POST", "/api/v1/verbuende", `{"name":"Kunde A"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	pruefe("ben", "POST", "/api/v1/brandings", `{"name":"Kunde A","primaerfarbe":"#123456"}`, 201)
	pruefe("eve", "POST", "/api/v1/brandings", `{"name":"Eve","primaerfarbe":"#123456"}`, 403)
	pruefe("uta", "POST", "/api/v1/brandings", `{"name":"Uta","primaerfarbe":"#123456"}`, 403)

	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	aid := mustJSON[ModellierungResponse](t, code, 200, body).Ziele[0].Eintraege[0].AnforderungID.String()
	umsetzung := `{"anforderungId":"` + aid + `","status":"ja"}`
	pruefe("ben", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", umsetzung, 200)
	pruefe("uta", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", umsetzung, 403) // independence
	pruefe("bob", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", umsetzung, 403)

	// Risk acceptance: only ISB/administration approve, not the consultant.
	code, body = do(t, ts, "ben", "PUT", "/api/v1/verbuende/"+vid+"/risiken", `{"gefaehrdung":"G 0.1","haeufigkeit":2,"auswirkung":2,"behandlung":"akzeptanz","begruendung":"tragbar"}`)
	risk := mustJSON[RisikoDTO](t, code, 200, body)
	frei := `{"entscheidung":"erteilt","kommentar":"ok","version":` + itoa(int(risk.Version)) + `}`
	pruefe("ben", "POST", "/api/v1/risiken/"+risk.ID.String()+"/freigabe", frei, 403)
	pruefe("uta", "POST", "/api/v1/risiken/"+risk.ID.String()+"/freigabe", frei, 403)
	pruefe("alice", "POST", "/api/v1/risiken/"+risk.ID.String()+"/freigabe", frei, 200)

	// Audits: consultant and auditor plan; editor does not.
	pruefe("eve", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben", `{"titel":"X"}`, 403)
	pruefe("ben", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben", `{"titel":"Vorbereitung"}`, 201)
	code, body = do(t, ts, "uta", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben", `{"titel":"Internes Audit","auswahl":{"modus":"alle"}}`)
	a := mustJSON[AuditDTO](t, code, 201, body)
	code, body = do(t, ts, "uta", "GET", "/api/v1/audit-vorhaben/"+a.ID.String(), "")
	p := mustJSON[AuditDetail](t, code, 200, body).Pruefpunkte[0]
	pp := "/api/v1/audit-pruefpunkte/" + p.ID.String()
	// Result and finding only by the audit side.
	pruefe("ben", "PUT", pp, `{"ergebnis":"konform","version":1}`, 403)
	pruefe("eve", "PUT", pp, `{"ergebnis":"konform","version":1}`, 403)
	pruefe("uta", "PUT", pp, `{"ergebnis":"nebenabweichung","feststellung":"Nachweis fehlt","version":1}`, 200)
	// The editor maintains the corrective action without changing the result.
	pruefe("eve", "PUT", pp, `{"ergebnis":"nebenabweichung","feststellung":"Nachweis fehlt","massnahme":"Nachweis ablegen","verantwortlich":"IT","version":2}`, 200)
	pruefe("eve", "PUT", pp, `{"ergebnis":"konform","feststellung":"Nachweis fehlt","version":3}`, 403)

	// Deleting stays with ISB/administration; the change log with the audit side.
	pruefe("ben", "DELETE", "/api/v1/verbuende/"+vid, "", 403)
	pruefe("uta", "GET", "/api/v1/audit", "", 200)
	pruefe("ben", "GET", "/api/v1/audit", "", 403)
	pruefe("eve", "GET", "/api/v1/audit", "", 403)
}
