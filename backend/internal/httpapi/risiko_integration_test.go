package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

func TestRisikoanalyse(t *testing.T) {
	ts, tdb := newDBServer(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := catalog.ImportBundled(ctx, tdb.OwnerURL, log); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"KI-Plattform"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(typ, name string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp := mk("geschaeftsprozess", "Beratung")
	app := mk("anwendung", "Assistent")
	srv := mk("it_system", "GPU-Server")
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+gp+`","zielId":"`+app+`","typ":"nutzt"}`)
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+gp+"/schutzbedarf", `{"grundwert":"vertraulichkeit","methode":"manuell","wert":3,"begruendung":"Kundendaten"}`); c != 200 {
		t.Fatalf("schutzbedarf: %d %s", c, b)
	}

	load := func(token string) RisikoanalyseResponse {
		t.Helper()
		code, body := do(t, ts, token, "GET", "/api/v1/verbuende/"+vid+"/risikoanalyse", "")
		return mustJSON[RisikoanalyseResponse](t, code, 200, body)
	}
	obj := func(res RisikoanalyseResponse, id string) RisikoObjekt {
		for _, o := range res.Objekte {
			if o.ZielobjektID != nil && o.ZielobjektID.String() == id {
				return o
			}
		}
		t.Fatalf("objekt %s missing", id)
		return RisikoObjekt{}
	}
	res := load("bob")
	if !res.Matrix.Standard || res.Matrix.Zellen[3][3] != 4 {
		t.Errorf("default matrix: %+v", res.Matrix)
	}
	a := obj(res, app)
	if !a.Erforderlich || !strings.Contains(strings.Join(a.Gruende, "|"), "hoch (Vertraulichkeit)") {
		t.Errorf("app needs risk analysis (inherited hoch): %+v", a.Gruende)
	}
	if len(a.Gefaehrdungen) < 5 || a.Gefaehrdungen[0].Titel == "" || len(a.Gefaehrdungen[0].Massnahmen) == 0 {
		t.Fatalf("threat overview from GS++ requirements: %+v", a.Gefaehrdungen[:min(2, len(a.Gefaehrdungen))])
	}
	if s := obj(res, srv); s.Erforderlich {
		t.Errorf("server without high protection: %+v", s.Gruende)
	}

	// Manual inclusion (besondere Einsatzbedingungen).
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/risikoobjekte/"+srv, `{"erforderlich":true,"begruendung":"Betrieb in Drittstaat"}`); c != 204 {
		t.Fatalf("risikoobjekt: %d %s", c, b)
	}
	if s := obj(load("bob"), srv); !s.Erforderlich || s.Manuell == nil {
		t.Errorf("manual inclusion: %+v", s)
	}

	// Assess a GS threat and an own threat.
	gef := a.Gefaehrdungen[0].Kennung
	put := func(token, body string) (int, RisikoDTO, string) {
		code, raw := do(t, ts, token, "PUT", "/api/v1/verbuende/"+vid+"/risiken", body)
		var d RisikoDTO
		if code == 200 {
			d = mustJSON[RisikoDTO](t, code, 200, raw)
		}
		return code, d, string(raw)
	}
	c, r1, raw := put("alice", `{"zielobjektId":"`+app+`","gefaehrdung":"`+gef+`","grundwerte":["vertraulichkeit"],"haeufigkeit":3,"auswirkung":3,"behandlung":"offen"}`)
	if c != 200 || r1.Kategorie != 3 || r1.Version != 1 {
		t.Fatalf("risiko: %d %s", c, raw)
	}
	if c, _, _ := put("alice", `{"zielobjektId":"`+app+`","gefaehrdung":"`+gef+`","haeufigkeit":3,"auswirkung":3,"behandlung":"akzeptanz","version":1}`); c != 422 {
		t.Errorf("acceptance without justification: %d", c)
	}
	c, r2, raw := put("alice", `{"zielobjektId":"`+app+`","gefaehrdung":"`+gef+`","haeufigkeit":3,"auswirkung":3,"behandlung":"reduktion","massnahmen":"Prompt-Filter","haeufigkeitRest":1,"auswirkungRest":3,"version":1}`)
	if c != 200 || r2.KategorieRest != 1 || r2.Version != 2 {
		t.Fatalf("update: %d %s", c, raw)
	}
	if c, _, _ := put("alice", `{"zielobjektId":"`+app+`","gefaehrdung":"`+gef+`","behandlung":"offen","version":1}`); c != 409 {
		t.Errorf("stale version: %d", c)
	}
	if c, _, raw := put("alice", `{"zielobjektId":"`+app+`","gefaehrdung":"KI-R1 Prompt-Injection","titel":"Prompt-Injection","haeufigkeit":4,"auswirkung":3,"behandlung":"offen"}`); c != 200 {
		t.Fatalf("own threat: %d %s", c, raw)
	}
	if c, _, _ := put("bob", `{"zielobjektId":"`+app+`","gefaehrdung":"G 0.1","behandlung":"offen"}`); c != 403 {
		t.Errorf("reader writes risk: %d", c)
	}
	if c, _, _ := put("alice", `{"zielobjektId":"`+app+`","gefaehrdung":"G 0.1","haeufigkeit":5}`); c != 422 {
		t.Errorf("invalid level: %d", c)
	}
	// Other tenant.
	if c, _ := do(t, ts, "carol", "PUT", "/api/v1/verbuende/"+vid+"/risiken", `{"gefaehrdung":"G 0.1"}`); c != 404 {
		t.Errorf("cross-tenant risk: %d", c)
	}

	res = load("bob")
	a = obj(res, app)
	if a.Bewertet != 2 || a.OffeneRisiken != 1 || a.HoechsteKlasse != 4 {
		t.Errorf("summary: bewertet=%d offen=%d hoechste=%d", a.Bewertet, a.OffeneRisiken, a.HoechsteKlasse)
	}
	if a.Gefaehrdungen[len(a.Gefaehrdungen)-1].Kennung != "KI-R1 Prompt-Injection" {
		t.Errorf("own threat sorted last: %s", a.Gefaehrdungen[len(a.Gefaehrdungen)-1].Kennung)
	}

	// Trimmed to one object (large Verbünde): counts for all, threats and
	// requirements only for the selected object.
	auszug := func(query string) RisikoanalyseResponse {
		t.Helper()
		code, body := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/risikoanalyse?"+query, "")
		return mustJSON[RisikoanalyseResponse](t, code, 200, body)
	}
	x := auszug("ziel=" + app)
	if x.Ziel != app || len(obj(x, app).Gefaehrdungen) != len(a.Gefaehrdungen) || obj(x, app).AnzahlGefaehrdungen != len(a.Gefaehrdungen) {
		t.Errorf("ziel=app: ziel=%q %d threats", x.Ziel, len(obj(x, app).Gefaehrdungen))
	}
	if s := obj(x, srv); len(s.Gefaehrdungen) != 0 || s.AnzahlGefaehrdungen != obj(res, srv).AnzahlGefaehrdungen || s.AnzahlGefaehrdungen == 0 {
		t.Errorf("other object not trimmed or count lost: %d/%d", len(s.Gefaehrdungen), s.AnzahlGefaehrdungen)
	}
	if x.Statistik["risiken"] != res.Statistik["risiken"] || len(x.Anforderungen) == 0 || len(x.Anforderungen) > len(res.Anforderungen) {
		t.Errorf("statistics/requirements: %v, %d of %d", x.Statistik, len(x.Anforderungen), len(res.Anforderungen))
	}
	if x := auszug("risiko=" + r1.ID.String()); x.Ziel != app || len(obj(x, app).Gefaehrdungen) == 0 {
		t.Errorf("risiko deep link: ziel=%q", x.Ziel)
	}
	if x := auszug("ziel=keins"); x.Ziel != "" || len(obj(x, app).Gefaehrdungen) != 0 || len(x.Anforderungen) != 0 {
		t.Errorf("ziel=keins: %q", x.Ziel)
	}
	if c, _ := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/risikoanalyse?ziel=x", ""); c != 400 {
		t.Errorf("invalid ziel: %d", c)
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	voll := mustJSON[ModellierungResponse](t, code, 200, body)
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/modellierung?ziel="+app, "")
	mx := mustJSON[ModellierungResponse](t, code, 200, body)
	if len(mx.Ziele) != len(voll.Ziele) || mx.Statistik != voll.Statistik || len(mx.Anforderungen) != len(voll.Anforderungen) {
		t.Errorf("modellierung?ziel: %d ziele, statistik %+v", len(mx.Ziele), mx.Statistik)
	}
	for i, z := range mx.Ziele {
		if z.Statistik != voll.Ziele[i].Statistik {
			t.Errorf("statistik of %v changed", z.ZielobjektID)
		}
		if istApp := z.ZielobjektID != nil && z.ZielobjektID.String() == app; istApp != (len(z.Eintraege) > 0) {
			t.Errorf("entries of %v: %d", z.ZielobjektID, len(z.Eintraege))
		}
	}
	for k := range mx.Umsetzung {
		if !strings.HasPrefix(k, app+":") {
			t.Errorf("umsetzung of another object: %s", k)
		}
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/modellierung?ziel=keins", "")
	if mk := mustJSON[ModellierungResponse](t, code, 200, body); len(mk.Anforderungen) != 0 || len(mk.Umsetzung) != 0 || mk.Statistik != voll.Statistik {
		t.Errorf("modellierung?ziel=keins: %d anforderungen", len(mk.Anforderungen))
	}

	// Matrix: own configuration; acceptance limit 2 closes the open risk.
	m := res.Matrix
	m.AkzeptanzBis = 3
	m.Zellen[3][2] = 3
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/risikomatrix", jsonStr(t, m)); c != 200 {
		t.Fatalf("matrix: %d %s", c, b)
	}
	bad := m
	bad.Zellen[3][3] = 1
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/risikomatrix", jsonStr(t, bad)); c != 422 {
		t.Errorf("non-monotonic matrix: %d", c)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/risikomatrix", jsonStr(t, m)); c != 409 {
		t.Errorf("stale matrix version: %d", c)
	}
	if o := obj(load("bob"), app); o.OffeneRisiken != 0 {
		t.Errorf("acceptance limit not applied: %d", o.OffeneRisiken)
	}
	code, body = do(t, ts, "carol", "GET", "/api/v1/risikomatrix", "")
	if mx := mustJSON[RisikoMatrixDTO](t, code, 200, body); !mx.Standard {
		t.Error("matrix leaked to other tenant")
	}

	// Kompendium requirements: threats derived via the ITGS2023 → GS++ mapping.
	if err := catalog.ImportKompendium(ctx, tdb.OwnerURL, strings.NewReader(miniKompendium), log); err != nil {
		t.Fatal(err)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var itgs string
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if k.Kuerzel == "ITGS2023" {
			itgs = k.ID.String()
		}
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Kompendium-Verbund"}`)
	v2 := mustJSON[Verbund](t, code, 201, body).ID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+v2+"/kataloge", `{"katalogIds":["`+itgs+`"]}`); c != 204 {
		t.Fatalf("kataloge: %d %s", c, b)
	}
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+v2+"/zielobjekte", `{"typ":"anwendung","name":"Office","attribute":{"kategorien":["APP.1.1 Office-Produkte"]}}`)
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+v2+"/risikoanalyse", "")
	derived := false
	for _, o := range mustJSON[RisikoanalyseResponse](t, code, 200, body).Objekte {
		for _, g := range o.Gefaehrdungen {
			for _, m := range g.Massnahmen {
				derived = derived || m.Abgeleitet
			}
		}
	}
	if !derived {
		t.Error("no threats derived for Kompendium requirements")
	}

	// Official BSI Kreuzreferenztabellen replace the derived references.
	krt := excelize.NewFile()
	row := []any{"APP.1.1", "Name", "CIA", "G 0.18", "G 0.39"}
	_ = krt.SetSheetRow("Sheet1", "A1", &row)
	row = []any{"APP.1.1.A2", "Einschränken von Aktiven Inhalten", "", "", "X"}
	_ = krt.SetSheetRow("Sheet1", "A2", &row)
	var kb bytes.Buffer
	_ = krt.Write(&kb)
	if err := catalog.ImportKRT(ctx, tdb.OwnerURL, &kb, log); err != nil {
		t.Fatal(err)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+v2+"/risikoanalyse", "")
	offiziell := false
	for _, o := range mustJSON[RisikoanalyseResponse](t, code, 200, body).Objekte {
		for _, g := range o.Gefaehrdungen {
			for _, m := range g.Massnahmen {
				if g.Kennung == "G 0.39" && !m.Abgeleitet {
					offiziell = true
				}
			}
		}
	}
	if !offiziell {
		t.Error("Kreuzreferenz not used")
	}

	// Delete with reason.
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/risiken/"+r1.ID.String(), ""); c != 204 {
		t.Errorf("delete: %d", c)
	}
}

func jsonStr(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRisikoReports(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Report-Verbund"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"=HYPERLINK(1)"}`)
	app := mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/risiken", `{"zielobjektId":"`+app+`","gefaehrdung":"G 0.28","haeufigkeit":4,"auswirkung":4,"behandlung":"akzeptanz","begruendung":"Leitung trägt Risiko","termin":"2020-01-01"}`); c != 200 {
		t.Fatalf("risiko: %d %s", c, b)
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/risiken", `{"zielobjektId":"`+app+`","gefaehrdung":"G 0.39","haeufigkeit":2,"auswirkung":3,"behandlung":"reduktion","massnahmen":"EDR","termin":"2020-01-01"}`); c != 200 {
		t.Fatalf("risiko: %d %s", c, b)
	}
	for _, typ := range []string{"risikoanalyse", "kreuzreferenz", "realisierungsplan", "management"} {
		for _, f := range []string{"xlsx", "docx", "csv"} {
			code, body := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/"+typ+"?format="+f, "")
			if code != 200 || (len(body) < 100 && f != "csv") {
				t.Errorf("%s.%s: %d %d bytes", typ, f, code, len(body))
			}
		}
	}
	_, csv := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/risikoanalyse?format=csv", "")
	s := string(csv)
	if !strings.Contains(s, "Übernahme") || !strings.Contains(s, "Leitung trägt Risiko") || strings.Contains(s, ";=HYPERLINK") {
		t.Errorf("A.5 csv: %s", s)
	}
	_, csv = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/kreuzreferenz?format=csv", "")
	if !strings.Contains(string(csv), "G 0.") {
		t.Errorf("krt csv: %.300s", csv)
	}
	_, xl := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/realisierungsplan?format=xlsx", "")
	f, err := excelize.OpenReader(bytes.NewReader(xl))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.GetSheetList(), "Risikomaßnahmen") {
		t.Errorf("realisierungsplan without risk measures: %v", f.GetSheetList())
	}
}

func TestStrukturanalyseAbhaengigkeiten(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Graph"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(typ, name string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp := mk("geschaeftsprozess", "Vertrieb")
	app := mk("anwendung", "<script>alert(1)</script>")
	srv := mk("it_system", "Server")
	mk("raum", "Lager")
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+gp+`","zielId":"`+app+`","typ":"nutzt"}`)
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+app+`","zielId":"`+srv+`","typ":"laeuft_auf"}`)

	code, svg := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/abhaengigkeiten.svg", "")
	s := string(svg)
	if code != 200 || !strings.Contains(s, "<svg") || strings.Contains(s, "<script>") || !strings.Contains(s, "&lt;script&gt;") || strings.Count(s, "<path d=") != 3 {
		t.Fatalf("svg: %d %.400s", code, s)
	}
	_, csv := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/strukturanalyse?format=xlsx", "")
	f, err := excelize.OpenReader(bytes.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := f.GetRows("Abhängigkeiten")
	joined := ""
	for _, r := range rows {
		joined += strings.Join(r, "|") + "\n"
	}
	if !strings.Contains(joined, "Server (läuft auf)") && !strings.Contains(joined, "Server") {
		t.Errorf("per-object dependencies: %s", joined)
	}
	if !strings.Contains(joined, "Lager") {
		t.Errorf("object without relations missing: %s", joined)
	}
}

func TestGefaehrdungen(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	csv := "Baustein;Kennung;Titel;Gefährdungen\nKI.1;KI.1.A1;Filter;G 0.28, KI-R1 Prompt-Injection\n"
	if c, _, raw := uploadKatalog(t, ts, "alice", "ki.csv", []byte(csv), false, nil); c != 200 {
		t.Fatalf("katalog: %s", raw)
	}
	code, body := do(t, ts, "bob", "GET", "/api/v1/gefaehrdungen", "")
	gs := mustJSON[[]Gefaehrdung](t, code, 200, body)
	if len(gs) != 48 || gs[0].Kennung != "G 0.1" || gs[47].Kennung != "KI-R1 Prompt-Injection" {
		t.Fatalf("liste: %d %+v", len(gs), gs[len(gs)-1])
	}
	for _, g := range gs {
		if g.Kennung == "G 0.28" && g.Anforderungen < 2 {
			t.Errorf("G 0.28 usage: %d", g.Anforderungen)
		}
	}
	// Own threat list with title and description.
	liste := "Kennung;Titel;Text\nKI-R1 Prompt-Injection;Prompt-Injection;Manipulierte Eingaben steuern das Modell.\nKI-R2;Modelldiebstahl;Abgreifen der Modellgewichte.\n"
	if c, k, raw := uploadKatalog(t, ts, "alice", "gef.csv", []byte(liste), false, map[string]string{"typ": "gefaehrdungen", "titel": "KI-Gefährdungen"}); c != 200 {
		t.Fatalf("gefährdungsliste: %s", raw)
	} else if cc, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"V"}`); cc == 201 {
		_, b := do(t, ts, "alice", "GET", "/api/v1/verbuende", "")
		vid := mustJSON[[]Verbund](t, 200, 200, b)[0].ID.String()
		if c2, _ := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/kataloge", `{"katalogIds":["`+k.Katalog.ID.String()+`"]}`); c2 != 422 {
			t.Errorf("threat list assignable as requirement catalog: %d", c2)
		}
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/gefaehrdungen", "")
	gs = mustJSON[[]Gefaehrdung](t, code, 200, body)
	var r1, r2 *Gefaehrdung
	for i := range gs {
		switch gs[i].Kennung {
		case "KI-R1 Prompt-Injection":
			r1 = &gs[i]
		case "KI-R2":
			r2 = &gs[i]
		}
	}
	if len(gs) != 49 || r1 == nil || r1.Titel != "Prompt-Injection" || r1.Anforderungen != 1 || r2 == nil || r2.Text == "" {
		t.Errorf("eigene liste: %d %+v %+v", len(gs), r1, r2)
	}

	// Carol does not see Alice's own threat.
	code, body = do(t, ts, "carol", "GET", "/api/v1/gefaehrdungen", "")
	if n := len(mustJSON[[]Gefaehrdung](t, code, 200, body)); n != 47 {
		t.Errorf("tenant isolation: %d", n)
	}
}
