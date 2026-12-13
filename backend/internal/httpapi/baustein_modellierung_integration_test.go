package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/grc-tool/grc-tool/backend/internal/catalog"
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
	code, body = do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"APP.1.1","begruendung":"Keine Office-Makros im Einsatz, nur Web-Anwendungen"}`)
	if code != 200 || !strings.Contains(string(body), `"anforderungen":`+itoa(vorher)) {
		t.Fatalf("exclude: %d %s", code, body)
	}
	z := ziel(app)
	if len(z.Eintraege) != 0 || len(z.Ausgeschlossen) != vorher || !strings.Contains(z.Ausgeschlossen[0].Begruendung, "nicht relevant: Keine Office-Makros") {
		t.Errorf("after exclusion: %+v", z)
	}
	// Process Baustein on the Verbund.
	if c, b := do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":null,"baustein":"ISMS.1","begruendung":"Test"}`); c != 200 {
		t.Errorf("verbund: %d %s", c, b)
	}
	// Take APP.1.1 back in.
	if c, b := do(t, ts, "alice", "POST", api+"/bausteine/ausschluss", `{"zielobjektId":"`+app+`","baustein":"APP.1.1","aufheben":true}`); c != 200 {
		t.Fatalf("aufheben: %d %s", c, b)
	}
	if z := ziel(app); len(z.Eintraege) != vorher || len(z.Ausgeschlossen) != 0 {
		t.Errorf("after taking back: %+v", z)
	}
	if z := ziel(""); len(z.Ausgeschlossen) == 0 {
		t.Errorf("verbund exclusion lost: %+v", z)
	}
}
