package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// Follow-up of audit findings: assignment, implementation with cause,
// effectiveness checked by the audit side and by someone else, tasks,
// protection against silent deletion.
func TestFeststellungVerfolgung(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben", `{"titel":"Internes Audit","art":"intern","auswahl":{"modus":"alle"}}`)
	audit := mustJSON[AuditDTO](t, code, 201, body)
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit-vorhaben/"+audit.ID.String(), "")
	p := mustJSON[AuditDetail](t, code, 200, body).Pruefpunkte[0]
	pp := "/api/v1/audit-pruefpunkte/" + p.ID.String()
	// People known to Basalt (directory entry at the first request).
	do(t, ts, "eve", "GET", "/api/v1/me", "")
	do(t, ts, "bob", "GET", "/api/v1/me", "")

	version := p.Version
	verfolgung := func(token, json string) (int, PruefpunktDTO, string) {
		t.Helper()
		c, b := do(t, ts, token, "PUT", pp+"/verfolgung", strings.Replace(json, "}", fmt.Sprintf(`,"version":%d}`, version), 1))
		var out PruefpunktDTO
		if c == 200 {
			out = mustJSON[PruefpunktDTO](t, c, 200, b)
			version = out.Version
		}
		return c, out, string(b)
	}
	// Not a finding yet: no follow-up.
	if c, _, _ := verfolgung("alice", `{"verfolgung":"offen"}`); c != 422 {
		t.Errorf("Prüfpunkt ohne Abweichung: %d", c)
	}
	c, b := do(t, ts, "uta", "PUT", pp, fmt.Sprintf(`{"ergebnis":"nebenabweichung","feststellung":"Schulung nicht nachgewiesen","massnahme":"Schulung nachholen","termin":"2026-01-31","version":%d}`, version))
	version = mustJSON[PruefpunktDTO](t, c, 200, b).Version

	// Assign: only people with editing rights.
	if c, _, _ := verfolgung("alice", `{"zugewiesenAn":"bob","verfolgung":"offen"}`); c != 422 {
		t.Errorf("Zuweisung an Leser: %d", c)
	}
	if c, _, b := verfolgung("alice", `{"zugewiesenAn":"eve","verfolgung":"offen"}`); c != 200 {
		t.Fatalf("Zuweisung: %d %s", c, b)
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/aufgaben", "")
	if s := string(body); code != 200 || !strings.Contains(s, `"typ":"feststellung"`) || !strings.Contains(s, `"ueberfaellig":true`) ||
		!strings.Contains(s, `"auditTitel":"Internes Audit"`) {
		t.Errorf("Meine Aufgaben: %d %s", code, s)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/audit-vorhaben", "")
	if l := mustJSON[[]AuditDTO](t, code, 200, body); l[0].OffeneFeststellungen != 1 {
		t.Errorf("offene Feststellungen: %+v", l[0])
	}
	// Open findings are not deleted silently.
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/audit-vorhaben/"+audit.ID.String(), ""); c != 409 {
		t.Errorf("Audit mit offener Feststellung gelöscht: %d", c)
	}
	if c, _ := do(t, ts, "alice", "DELETE", pp, ""); c != 409 {
		t.Errorf("Feststellung in Verfolgung gelöscht: %d", c)
	}

	// Implemented: described, with the cause.
	if c, _, _ := verfolgung("eve", `{"zugewiesenAn":"eve","verfolgung":"umgesetzt","umsetzungVermerk":"Schulung am 10.01."}`); c != 422 {
		t.Errorf("umgesetzt ohne Ursache: %d", c)
	}
	c, f, b2 := verfolgung("eve", `{"zugewiesenAn":"eve","verfolgung":"umgesetzt","ursache":"Kein Schulungsplan","umsetzungVermerk":"Schulung am 10.01., Teilnehmerliste"}`)
	if c != 200 || f.Verfolgung.UmgesetztVon != "eve" || f.Verfolgung.UmgesetztAm == nil {
		t.Fatalf("umgesetzt: %d %s", c, b2)
	}
	// Closing: audit side only, with the effectiveness check.
	if c, _, _ := verfolgung("eve", `{"zugewiesenAn":"eve","verfolgung":"geschlossen","ursache":"Kein Schulungsplan","umsetzungVermerk":"x","wirksamkeit":"ok"}`); c != 403 {
		t.Errorf("Bearbeitung schließt: %d", c)
	}
	if c, _, _ := verfolgung("uta", `{"zugewiesenAn":"eve","verfolgung":"geschlossen","ursache":"Kein Schulungsplan","umsetzungVermerk":"Schulung am 10.01., Teilnehmerliste"}`); c != 422 {
		t.Errorf("schließen ohne Wirksamkeit: %d", c)
	}
	c, f, b2 = verfolgung("uta", `{"zugewiesenAn":"eve","verfolgung":"geschlossen","ursache":"Kein Schulungsplan","umsetzungVermerk":"Schulung am 10.01., Teilnehmerliste","wirksamkeit":"Stichprobe von 5 Personen: Schulung belegt"}`)
	if c != 200 || f.Verfolgung.GeprueftVon != "uta" || f.Verfolgung.Verfolgung != "geschlossen" {
		t.Fatalf("schließen: %d %s", c, b2)
	}
	// A closed finding is frozen, also for the auditor's result.
	if c, _ := do(t, ts, "uta", "PUT", pp, fmt.Sprintf(`{"ergebnis":"konform","version":%d}`, version)); c != 409 {
		t.Errorf("geschlossene Feststellung geändert: %d", c)
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/aufgaben", "")
	if strings.Contains(string(body), `"typ":"feststellung"`) {
		t.Errorf("geschlossene Feststellung in Meine Aufgaben: %s", body)
	}

	// Reopen, then the auditor implements it herself: she may not confirm
	// the effectiveness of her own measure.
	if c, _, b := verfolgung("uta", `{"zugewiesenAn":"eve","verfolgung":"in_umsetzung","ursache":"Kein Schulungsplan","umsetzungVermerk":"Schulung am 10.01.","wirksamkeit":"Zwei Personen fehlen"}`); c != 200 {
		t.Fatalf("wieder öffnen: %d %s", c, b)
	}
	if c, _, b := verfolgung("alice", `{"zugewiesenAn":"eve","verfolgung":"umgesetzt","ursache":"Kein Schulungsplan","umsetzungVermerk":"Nachschulung"}`); c != 200 {
		t.Fatalf("erneut umgesetzt: %d %s", c, b)
	}
	if c, _, _ := verfolgung("alice", `{"zugewiesenAn":"eve","verfolgung":"geschlossen","ursache":"Kein Schulungsplan","umsetzungVermerk":"Nachschulung","wirksamkeit":"ok"}`); c != 403 {
		t.Errorf("eigene Umsetzung bestätigt: %d", c)
	}
	if c, _, b := verfolgung("uta", `{"zugewiesenAn":"eve","verfolgung":"geschlossen","ursache":"Kein Schulungsplan","umsetzungVermerk":"Nachschulung","wirksamkeit":"alle geschult"}`); c != 200 {
		t.Fatalf("schließen 2: %d %s", c, b)
	}

	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/feststellungen", "")
	l := mustJSON[[]FeststellungDTO](t, code, 200, body)
	if len(l) != 1 || l[0].AuditTitel != "Internes Audit" || l[0].Verfolgung.Verfolgung != "geschlossen" || l[0].Ueberfaellig {
		t.Errorf("Liste: %+v", l)
	}
	if c, _ := do(t, ts, "carol", "GET", "/api/v1/verbuende/"+vid+"/feststellungen", ""); c != 404 {
		t.Errorf("fremder Mandant: %d", c)
	}
	// Every step is in the change log with its reason.
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?limit=50", "")
	for _, grund := range []string{"Feststellung zugewiesen an eve", "Maßnahme umgesetzt", "Wirksamkeit geprüft, Feststellung geschlossen", "Feststellung wieder geöffnet"} {
		if !strings.Contains(string(body), grund) {
			t.Errorf("Änderungsprotokoll ohne %q", grund)
		}
	}
	// Closed: the audit can be deleted now.
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/audit-vorhaben/"+audit.ID.String(), ""); c != 204 {
		t.Errorf("Audit löschen nach Abschluss: %d", c)
	}
}
