package httpapi

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// Access per Verbund: restricted Verbünde are visible only to listed people
// (read or edit) and to ISB, administration and auditors. The database
// enforces it for every table of the Verbund.
func TestVerbundZugriff(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"alice", "eve", "ben", "bob", "uta"} {
		do(t, ts, u, "GET", "/api/v1/me", "")
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Kunde A","zugriffBeschraenkt":true}`)
	v := mustJSON[Verbund](t, code, 201, body)
	vid := v.ID.String()
	if !v.ZugriffBeschraenkt {
		t.Fatalf("not restricted: %+v", v)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Offen"}`)
	mustJSON[Verbund](t, code, 201, body)
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	aid := mustJSON[ModellierungResponse](t, code, 200, body).Ziele[0].Eintraege[0].AnforderungID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+aid+`","status":"ja"}`); c != 200 {
		t.Fatalf("umsetzung: %d %s", c, b)
	}
	sichtbar := func(user string) bool {
		t.Helper()
		_, b := do(t, ts, user, "GET", "/api/v1/verbuende", "")
		return strings.Contains(string(b), "Kunde A")
	}
	// Nobody else but the roles that see all.
	for user, want := range map[string]bool{"alice": true, "uta": true, "frank": true, "eve": false, "ben": false, "bob": false, "carol": false} {
		if got := sichtbar(user); got != want {
			t.Errorf("%s sees restricted Verbund: %v", user, got)
		}
	}
	for _, path := range []string{"", "/modellierung", "/reports/strukturanalyse?format=csv", "/kommentare?objekt=verbund"} {
		if c, _ := do(t, ts, "eve", "GET", "/api/v1/verbuende/"+vid+path, ""); c != 404 {
			t.Errorf("eve GET %s: %d", path, c)
		}
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/cockpit", "")
	if strings.Contains(string(body), "Kunde A") {
		t.Error("cockpit leaks restricted Verbund")
	}
	// Access list: only ISB/administration maintain it; known people only.
	if c, _ := do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+vid+"/zugriff", `{"beschraenkt":true,"personen":[]}`); c != 403 {
		t.Errorf("editor sets access: %d", c)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff", `{"beschraenkt":true,"personen":[{"username":"niemand","zugriff":"lesen"}]}`); c != 422 {
		t.Errorf("unknown person: %d", c)
	}
	code, body = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff",
		`{"beschraenkt":true,"personen":[{"username":"eve","zugriff":"bearbeiten"},{"username":"ben","zugriff":"lesen"}]}`)
	if z := mustJSON[VerbundZugriff](t, code, 200, body); len(z.Personen) != 2 || z.MeinZugriff != "alle" {
		t.Fatalf("zugriff: %+v", z)
	}
	if !sichtbar("eve") || !sichtbar("ben") || sichtbar("bob") {
		t.Error("access list not applied")
	}
	code, body = do(t, ts, "ben", "GET", "/api/v1/verbuende/"+vid, "")
	if x := mustJSON[Verbund](t, code, 200, body); x.MeinZugriff != "lesen" {
		t.Errorf("ben: %q", x.MeinZugriff)
	}
	// Read access: the database rejects writes of the consultant.
	umsetzung := `{"anforderungId":"` + aid + `","status":"nein"}`
	if c, b := do(t, ts, "ben", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", umsetzung+``); c != 403 && c != 409 {
		t.Errorf("read-only write: %d %s", c, b)
	}
	if c, _ := do(t, ts, "ben", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"X"}`); c != 403 {
		t.Errorf("read-only create: %d", c)
	}
	if c, _ := do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+aid+`","status":"ja","beschreibung":"eve","version":1}`); c != 200 {
		t.Errorf("edit access write: %d", c)
	}
	// Assignments only to people who can edit this Verbund.
	zuweisen := func(wem string) int {
		c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/umsetzung/zuweisen", `{"benutzer":"`+wem+`","eintraege":[{"anforderungId":"`+aid+`"}]}`)
		return c
	}
	if c := zuweisen("ben"); c != 422 {
		t.Errorf("assign to read-only: %d", c)
	}
	if c := zuweisen("eve"); c != 200 {
		t.Errorf("assign to editor: %d", c)
	}
	// Removing eve hides the Verbund and her tasks in it.
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff", `{"beschraenkt":true,"personen":[{"username":"ben","zugriff":"lesen"}]}`)
	_, b := do(t, ts, "eve", "GET", "/api/v1/aufgaben", "")
	if strings.Contains(string(b), "Kunde A") || sichtbar("eve") {
		t.Error("removed person still sees the Verbund")
	}
	// Time-limited access: expired entries stay listed but grant nothing.
	gestern := time.Now().AddDate(0, 0, -1).Format(time.DateOnly)
	morgen := time.Now().AddDate(0, 0, 1).Format(time.DateOnly)
	code, body = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff",
		`{"beschraenkt":true,"personen":[{"username":"ben","zugriff":"lesen","gueltigBis":"`+gestern+`"},{"username":"eve","zugriff":"bearbeiten","gueltigBis":"`+morgen+`"}]}`)
	z := mustJSON[VerbundZugriff](t, code, 200, body)
	for _, p := range z.Personen {
		if p.Abgelaufen != (p.Username == "ben") || p.GueltigBis == nil {
			t.Errorf("expiry flags: %+v", p)
		}
	}
	if sichtbar("ben") || !sichtbar("eve") {
		t.Error("expired access still grants visibility, or future date blocks it")
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/verbuende/"+vid, "")
	if x := mustJSON[Verbund](t, code, 200, body); x.MeinZugriff != "bearbeiten" {
		t.Errorf("eve until tomorrow: %q", x.MeinZugriff)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff", `{"beschraenkt":true,"personen":[{"username":"ben","zugriff":"lesen","gueltigBis":"31.12.2027"}]}`); c != 422 {
		t.Errorf("bad date: %d", c)
	}
	// Lifting the restriction opens it for the tenant again.
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff", `{"beschraenkt":false,"personen":[]}`)
	if !sichtbar("bob") || sichtbar("carol") {
		t.Error("open Verbund visibility wrong")
	}
	// A consultant creating a restricted Verbund keeps edit access.
	code, body = do(t, ts, "ben", "POST", "/api/v1/verbuende", `{"name":"Kunde B","zugriffBeschraenkt":true}`)
	b2 := mustJSON[Verbund](t, code, 201, body)
	code, body = do(t, ts, "ben", "GET", "/api/v1/verbuende/"+b2.ID.String(), "")
	if x := mustJSON[Verbund](t, code, 200, body); x.MeinZugriff != "bearbeiten" {
		t.Errorf("creator access: %q", x.MeinZugriff)
	}
	if _, b := do(t, ts, "eve", "GET", "/api/v1/verbuende", ""); strings.Contains(string(b), "Kunde B") {
		t.Error("eve sees the consultant's restricted Verbund")
	}
}
