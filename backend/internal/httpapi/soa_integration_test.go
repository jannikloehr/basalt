package httpapi

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/grc-tool/grc-tool/backend/internal/catalog"
)

func TestSoa(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"ISO"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"it_system","name":"Server"}`)
	load := func() SoaResponse {
		code, body := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/soa", "")
		return mustJSON[SoaResponse](t, code, 200, body)
	}
	find := func(r SoaResponse, c string) SoaEintrag {
		for _, e := range r.Eintraege {
			if e.Control == c {
				return e
			}
		}
		t.Fatalf("control %s missing", c)
		return SoaEintrag{}
	}
	res := load()
	if len(res.Eintraege) != 93 || res.Titel {
		t.Fatalf("controls: %d", len(res.Eintraege))
	}
	// Find a control with modelled requirements and set them all to "ja".
	var c SoaEintrag
	for _, e := range res.Eintraege {
		if len(e.Anforderungen) > 0 && len(e.Anforderungen) < 10 {
			c = e
			break
		}
	}
	if c.Control == "" || c.StatusAbgeleitet != "offen" {
		t.Fatalf("no derived control: %+v", c)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	for _, z := range m.Ziele {
		for _, e := range z.Eintraege {
			for _, a := range c.Anforderungen {
				if m.Anforderungen[e.AnforderungID].Kennung == a.Kennung {
					zid := "null"
					if z.ZielobjektID != nil {
						zid = `"` + z.ZielobjektID.String() + `"`
					}
					do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"zielobjektId":`+zid+`,"anforderungId":"`+e.AnforderungID.String()+`","status":"ja","beschreibung":"","verantwortlich":"","termin":null,"begruendung":"","geprueftAm":null,"version":0}`)
				}
			}
		}
	}
	if e := find(load(), c.Control); e.StatusAbgeleitet != "umgesetzt" || e.StatusEffektiv != "umgesetzt" {
		t.Errorf("derived status: %+v", e)
	}
	// Exclusion requires justification; manual status overrides.
	if code, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/soa/7.4", `{"anwendbar":false,"version":0}`); code != 422 {
		t.Errorf("exclusion without reason: %d", code)
	}
	if code, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/soa/7.4", `{"anwendbar":false,"begruendung":"Keine eigenen Räumlichkeiten (Cloud)","version":0}`); code != 200 {
		t.Fatalf("exclusion: %d %s", code, b)
	}
	if code, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/soa/5.1", `{"anwendbar":true,"gruende":["gesetzlich","risiko"],"status":"geplant","version":0}`); code != 200 {
		t.Errorf("manual: %d", code)
	}
	if code, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/soa/5.1", `{"anwendbar":true,"version":0}`); code != 409 {
		t.Errorf("version conflict: %d", code)
	}
	if code, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/soa/9.9", `{"anwendbar":true}`); code != 404 {
		t.Errorf("unknown control: %d", code)
	}
	if code, _ := do(t, ts, "carol", "PUT", "/api/v1/verbuende/"+vid+"/soa/5.2", `{"anwendbar":true}`); code != 404 {
		t.Errorf("cross-tenant: %d", code)
	}
	res = load()
	if e := find(res, "7.4"); e.StatusEffektiv != "nicht_anwendbar" {
		t.Errorf("7.4: %+v", e)
	}
	if e := find(res, "5.1"); e.StatusEffektiv != "geplant" || len(e.Gruende) != 2 {
		t.Errorf("5.1: %+v", e)
	}
	code, csv := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/soa?format=csv", "")
	if code != 200 || !strings.Contains(string(csv), "A.7.4") || !strings.Contains(string(csv), "Keine eigenen Räumlichkeiten") {
		t.Errorf("report: %d %.300s", code, csv)
	}
	// Titles from an imported ISO catalog.
	iso := "Kennung;Titel\nA.5.1;Richtlinie (Testtitel)\n"
	if c, _, raw := uploadKatalog(t, ts, "alice", "iso.csv", []byte(iso), false, map[string]string{"titel": "ISO 27001 Anhang A", "typ": "iso27001"}); c != 200 {
		t.Fatalf("iso catalog: %s", raw)
	}
	if e := find(load(), "5.1"); e.Titel != "Richtlinie (Testtitel)" {
		t.Errorf("title: %q", e.Titel)
	}
}
