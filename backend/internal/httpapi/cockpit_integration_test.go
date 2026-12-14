package httpapi

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

func TestCockpit(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var gspp string
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if k.Kuerzel == "GSPP" {
			gspp = k.ID.String()
		}
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk","katalogIds":["`+gspp+`"]}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	if len(m.Ziele) == 0 || len(m.Ziele[0].Eintraege) < 2 {
		t.Fatalf("no modelled requirements: %+v", m.Statistik)
	}
	e := m.Ziele[0].Eintraege
	put := func(aid, rest string) {
		if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+aid+`",`+rest+`}`); c != 200 {
			t.Fatalf("umsetzung: %d %s", c, b)
		}
	}
	put(e[0].AnforderungID.String(), `"status":"nein","verantwortlich":"IT","termin":"2020-01-31"`)
	put(e[1].AnforderungID.String(), `"status":"ja"`)
	do(t, ts, "carol", "POST", "/api/v1/verbuende", `{"name":"Fremd"}`)

	code, body = do(t, ts, "bob", "GET", "/api/v1/cockpit", "")
	c := mustJSON[CockpitResponse](t, code, 200, body)
	if len(c.Verbuende) != 1 || c.Verbuende[0].Name != "Werk" {
		t.Fatalf("verbuende: %+v", c.Verbuende)
	}
	if c.Gesamt.Ja != 1 || c.Gesamt.Nein != 1 || c.Gesamt.Gesamt != m.Statistik.Gesamt {
		t.Errorf("gesamt: %+v vs %+v", c.Gesamt, m.Statistik)
	}
	if c.Ueberfaellig != 1 || len(c.Faellig) != 1 || !c.Faellig[0].Ueberfaellig || c.Faellig[0].Verantwortlich != "IT" {
		t.Errorf("faellig: %d %+v", c.Ueberfaellig, c.Faellig)
	}
	if len(c.Kataloge) != 1 || c.Kataloge[0].Check.Gesamt != c.Gesamt.Gesamt || len(c.Bereiche) == 0 {
		t.Errorf("anteile: %+v / %d Bereiche", c.Kataloge, len(c.Bereiche))
	}
	// Other tenant sees only its own Verbund.
	code, body = do(t, ts, "carol", "GET", "/api/v1/cockpit", "")
	if cc := mustJSON[CockpitResponse](t, code, 200, body); len(cc.Verbuende) != 1 || cc.Verbuende[0].Name != "Fremd" || cc.Gesamt.Ja != 0 {
		t.Errorf("tenant isolation: %+v", cc.Verbuende)
	}
}
