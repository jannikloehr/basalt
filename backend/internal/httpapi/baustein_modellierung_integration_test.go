package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// A Baustein that does not apply is excluded as a whole with one
// justification (200-2 Kap. 8.3) and can be taken back in.
func TestBausteinAusschluss(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportKompendium(context.Background(), tdb.OwnerURL, strings.NewReader(miniKompendium), slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var kat struct {
		Kataloge []Katalog `json:"kataloge"`
	}
	_ = json.Unmarshal(body, &kat)
	komp := ""
	for _, k := range kat.Kataloge {
		if k.Typ == "kompendium" {
			komp = k.ID.String()
		}
	}
	if code != 200 || komp == "" {
		t.Fatalf("kompendium: %d %s", code, body)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Büro","katalogIds":["`+komp+`"]}`)
	api := "/api/v1/verbuende/" + mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", api+"/zielobjekte", `{"typ":"anwendung","name":"Office","attribute":{"kategorien":["APP.1.1 Office-Produkte"]}}`)
	app := mustJSON[Zielobjekt](t, code, 201, body).ID.String()

	ziel := func(id string) CheckZiel {
		t.Helper()
		code, body := do(t, ts, "bob", "GET", api+"/modellierung", "")
		m := mustJSON[ModellierungResponse](t, code, 200, body)
		for _, z := range m.Ziele {
			if (id == "" && z.ZielobjektID == nil) || (z.ZielobjektID != nil && z.ZielobjektID.String() == id) {
				return z
			}
		}
		t.Fatalf("ziel %q missing", id)
		return CheckZiel{}
	}
	vorher := len(ziel(app).Eintraege)
	if vorher == 0 {
		t.Fatal("APP.1.1 not modelled")
	}
	// Justification is mandatory; unknown Bausteine are refused.
	if c, _ := do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"APP.1.1"}`); c != 422 {
		t.Errorf("without justification: %d", c)
	}
	if c, _ := do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"SYS.1.1","begruendung":"x"}`); c != 422 {
		t.Errorf("unknown Baustein: %d", c)
	}
	if c, _ := do(t, ts, "bob", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"APP.1.1","begruendung":"x"}`); c != 403 {
		t.Errorf("reader excludes: %d", c)
	}
	lang := strings.Repeat("x", 3990) // the stored justification has no prefix: no DB error
	code, body = do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"APP.1.1","begruendung":"`+lang+`"}`)
	if code != 200 || !strings.Contains(string(body), `"anforderungen":`+itoa(vorher)) {
		t.Fatalf("exclude: %d %s", code, body)
	}
	if c, _ := do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"APP.1.1","begruendung":"nochmal"}`); c != 409 {
		t.Errorf("second decision: %d", c)
	}
	z := ziel(app)
	if len(z.Eintraege) != 0 || len(z.Ausgeschlossen) != vorher || z.Ausgeschlossen[0].Baustein != "APP.1.1" ||
		len(z.BausteinAusschluesse) != 1 || z.BausteinAusschluesse[0].Begruendung != lang || z.BausteinAusschluesse[0].Von != "alice" {
		t.Errorf("after exclusion: %+v", z.BausteinAusschluesse)
	}
	// A requirement that comes into scope later (here: catalog update adds
	// APP.1.1.A99) is covered by the decision as well.
	oc, err := pgx.Connect(context.Background(), tdb.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oc.Exec(context.Background(), `INSERT INTO anforderung (katalog_id, gruppe_id, kennung, titel, text, modalverb, sicherheitsniveau,
		relevanz, gefaehrdungen, zielobjekt_kategorien, tags, params, props, sort)
		SELECT katalog_id, gruppe_id, 'APP.1.1.A99', 'Neue Anforderung', '', modalverb, sicherheitsniveau,
		relevanz, gefaehrdungen, zielobjekt_kategorien, tags, params, props, sort + 1 FROM anforderung WHERE kennung = 'APP.1.1.A2'`); err != nil {
		t.Fatal(err)
	}
	oc.Close(context.Background())
	if z := ziel(app); len(z.Eintraege) != 0 || len(z.Ausgeschlossen) != vorher+1 {
		t.Errorf("later requirement not covered by the decision: %d in scope, %d excluded", len(z.Eintraege), len(z.Ausgeschlossen))
	}
	vorher++
	// ISMS.1 applies to every Verbund: no "not relevant".
	if c, _ := do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":null,"baustein":"ISMS.1","begruendung":"Test"}`); c != 422 {
		t.Errorf("mandatory Baustein excluded: %d", c)
	}
	// The decision survives the Basalt archive.
	code, body = do(t, ts, "alice", "GET", api+"/export", "")
	if code != 200 || !strings.Contains(string(body), `"bausteinAusschluesse"`) {
		t.Errorf("archive: %d %.300s", code, body)
	}
	// A deliberately added requirement of a Baustein blocks the decision.
	code, body = do(t, ts, "bob", "GET", api+"/modellierung", "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	for id, a := range m.Anforderungen {
		if a.Kennung == "APP.1.2.A1" {
			if c, b := do(t, ts, "alice", "POST", api+"/ausnahmen", `{"zielobjektId":"`+app+`","anforderungId":"`+id.String()+`","art":"hinzugefuegt","begruendung":"Browser im Einsatz"}`); c != 201 {
				t.Fatalf("add: %d %s", c, b)
			}
		}
	}
	if c, b := do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"APP.1.2","begruendung":"x"}`); c != 422 || !strings.Contains(string(b), "manuell") {
		t.Errorf("manual addition: %d %s", c, b)
	}
	// Take APP.1.1 back in.
	if c, b := do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"APP.1.1","aufheben":true}`); c != 200 {
		t.Fatalf("aufheben: %d %s", c, b)
	}
	if z := ziel(app); len(z.Eintraege) != vorher+1 || len(z.Ausgeschlossen) != 0 || len(z.BausteinAusschluesse) != 0 {
		t.Errorf("after taking back: %+v", z)
	}
	if c, _ := do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"APP.1.1","aufheben":true}`); c != 404 {
		t.Errorf("taking back twice: %d", c)
	}
}
