package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// TestVorgehenNachBSI200_2 walks one Informationsverbund through the whole
// IT-Grundschutz approach (BSI 200-2, risk analysis after 200-3) the way an
// ISB would, and checks after every step that the tool reacts according to
// the methodology: structure analysis, protection needs with inheritance
// (maximum principle), modelling (requirements for increased protection
// only where the protection need calls for them), Grundschutz-Check, risk
// analysis for high protection needs, Methodik-Check and the reports.
func TestVorgehenNachBSI200_2(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Vertrieb GmbH","vorgehensweise":"standard"}`)
	v := mustJSON[Verbund](t, code, 201, body)
	vid := v.ID.String()
	if v.Vorgehensweise != "standard" {
		t.Fatalf("vorgehensweise: %q", v.Vorgehensweise)
	}
	api := "/api/v1/verbuende/" + vid
	methodik := func() MethodikResponse {
		t.Helper()
		code, body := do(t, ts, "bob", "GET", api+"/methodik", "")
		return mustJSON[MethodikResponse](t, code, 200, body)
	}
	pruefung := func(m MethodikResponse, schritt, key string) Pruefung {
		t.Helper()
		for _, s := range m.Schritte {
			for _, p := range s.Pruefungen {
				if s.Key == schritt && p.Key == key {
					return p
				}
			}
		}
		t.Fatalf("%s/%s missing", schritt, key)
		return Pruefung{}
	}
	schrittAmpel := func(m MethodikResponse, key string) Ampel {
		for _, s := range m.Schritte {
			if s.Key == key {
				return s.Ampel
			}
		}
		return ""
	}

	// --- 1 Strukturanalyse (200-2 Kap. 8.1) ---
	mk := func(typ, name string) string {
		t.Helper()
		code, body := do(t, ts, "alice", "POST", api+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`","attribute":{}}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp, app, srv := mk("geschaeftsprozess", "Angebotserstellung"), mk("anwendung", "CRM"), mk("it_system", "CRM-Server")
	netz, raum := mk("netz", "Büronetz"), mk("raum", "Serverraum")
	bez := func(q, z, typ string) {
		t.Helper()
		if c, b := do(t, ts, "alice", "POST", api+"/beziehungen", `{"quelleId":"`+q+`","zielId":"`+z+`","typ":"`+typ+`"}`); c != 201 {
			t.Fatalf("beziehung %s: %d %s", typ, c, b)
		}
	}
	bez(gp, app, "nutzt")
	bez(app, srv, "laeuft_auf")
	bez(srv, netz, "angebunden_an")
	bez(srv, raum, "befindet_sich_in")
	m := methodik()
	if a := schrittAmpel(m, "struktur"); a == AmpelRot || a == AmpelGelb {
		t.Errorf("structure analysis complete, but %s: %+v", a, m.Schritte[0])
	}
	// Protection needs are still open: the process has to be assessed.
	if p := pruefung(m, "schutzbedarf", "prozesse_bewertet"); p.Ampel != AmpelRot || p.Anzahl != 3 {
		t.Errorf("prozesse_bewertet before: %+v", p)
	}

	// --- 2 Schutzbedarf (200-2 Kap. 8.2): assessed at the process, inherited ---
	for gw, wert := range map[string]int{"vertraulichkeit": 3, "integritaet": 2, "verfuegbarkeit": 2} {
		if c, b := do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+gp+"/schutzbedarf",
			`{"grundwert":"`+gw+`","methode":"manuell","wert":`+itoa(wert)+`,"begruendung":"Angebote enthalten Kundendaten und Preise"}`); c != 200 {
			t.Fatalf("schutzbedarf %s: %d %s", gw, c, b)
		}
	}
	code, body = do(t, ts, "bob", "GET", api+"/schutzbedarf", "")
	sb := map[string]SchutzbedarfObjekt{}
	for _, o := range mustJSON[[]SchutzbedarfObjekt](t, code, 200, body) {
		sb[o.ZielobjektID.String()] = o
	}
	// Maximum principle along nutzt → läuft auf → angebunden an / befindet sich in.
	for name, id := range map[string]string{"Anwendung": app, "IT-System": srv, "Netz": netz, "Raum": raum} {
		w := sb[id].Werte["vertraulichkeit"]
		if w.Effektiv == nil || *w.Effektiv != 3 {
			t.Errorf("%s: confidentiality not inherited (maximum principle): %+v", name, w)
		}
	}
	m = methodik()
	if a := schrittAmpel(m, "schutzbedarf"); a == AmpelRot || a == AmpelGelb {
		t.Errorf("protection needs complete, but %s: %+v", a, m.Schritte[1])
	}
	// High protection need → risk analysis required (200-3), not done yet.
	if p := pruefung(m, "risikoanalyse", "durchgefuehrt"); p.Ampel != AmpelRot || p.Anzahl == 0 {
		t.Errorf("risk analysis must be required: %+v", p)
	}

	// --- 3 Modellierung (200-2 Kap. 8.3) ---
	code, body = do(t, ts, "bob", "GET", api+"/modellierung", "")
	mod := mustJSON[ModellierungResponse](t, code, 200, body)
	erhoehtAufServer := false
	for _, z := range mod.Ziele {
		if z.ZielobjektID != nil && z.ZielobjektID.String() == srv {
			for _, e := range z.Eintraege {
				erhoehtAufServer = erhoehtAufServer || mod.Anforderungen[e.AnforderungID].Sicherheitsniveau == "erhöht"
			}
		}
	}
	if !erhoehtAufServer {
		t.Error("high confidentiality inherited to the server, but no requirements for increased protection modelled")
	}
	if p := pruefung(m, "modellierung", "ohne_anforderung"); p.Anzahl != 0 {
		t.Errorf("objects without requirements: %+v", p)
	}

	// --- 4 IT-Grundschutz-Check (200-2 Kap. 8.4): everything implemented ---
	type eintrag struct {
		ZielobjektID  *uuid.UUID `json:"zielobjektId"`
		AnforderungID uuid.UUID  `json:"anforderungId"`
	}
	var alle []eintrag
	for _, z := range mod.Ziele {
		for _, e := range z.Eintraege {
			alle = append(alle, eintrag{z.ZielobjektID, e.AnforderungID})
		}
	}
	for len(alle) > 0 {
		n := min(len(alle), maxBulk)
		b, _ := json.Marshal(map[string]any{"status": "ja", "eintraege": alle[:n]})
		if c, rb := do(t, ts, "alice", "POST", api+"/umsetzung/bulk", string(b)); c != 200 {
			t.Fatalf("bulk: %d %s", c, rb)
		}
		alle = alle[n:]
	}
	m = methodik()
	if a := schrittAmpel(m, "check"); a == AmpelRot || a == AmpelGelb {
		t.Errorf("check complete, but %s: %+v", a, pruefung(m, "check", "unbearbeitet"))
	}

	// --- 5 Risikoanalyse (200-3) for every object that needs one ---
	code, body = do(t, ts, "bob", "GET", api+"/risikoanalyse", "")
	ra := mustJSON[RisikoanalyseResponse](t, code, 200, body)
	erforderlich := 0
	for _, o := range ra.Objekte {
		// Processes are modelled via the Verbund: "no Baustein" is no reason.
		if o.ZielobjektID != nil && o.ZielobjektID.String() == gp && slices.Contains(o.Gruende, "Kein Baustein bzw. keine Anforderung modelliert") {
			t.Errorf("business process flagged for missing Baustein: %+v", o.Gruende)
		}
		if !o.Erforderlich {
			continue
		}
		erforderlich++
		ziel := "null"
		if o.ZielobjektID != nil {
			ziel = `"` + o.ZielobjektID.String() + `"`
		}
		if c, b := do(t, ts, "alice", "PUT", api+"/risiken", `{"zielobjektId":`+ziel+`,"gefaehrdung":"G 0.14","titel":"Ausspähen von Informationen",`+
			`"haeufigkeit":2,"auswirkung":3,"behandlung":"reduktion","massnahmen":"Verschlüsselung der Angebotsdaten","haeufigkeitRest":1,"auswirkungRest":3,`+
			`"verantwortlich":"IT-Leitung","termin":"2027-06-30"}`); c != 200 {
			t.Fatalf("risiko: %d %s", c, b)
		}
	}
	if erforderlich == 0 {
		t.Fatal("no object requires a risk analysis despite high protection needs")
	}
	m = methodik()
	if p := pruefung(m, "risikoanalyse", "durchgefuehrt"); p.Anzahl != 0 {
		t.Errorf("risk analysis done, but: %+v", p)
	}
	// Realisierungsplan: every measure with responsible person and deadline.
	if a := schrittAmpel(m, "realisierung"); a == AmpelRot || a == AmpelGelb {
		t.Errorf("realisation plan complete, but %s: %+v %+v", a, pruefung(m, "realisierung", "verantwortlich"), pruefung(m, "realisierung", "termin"))
	}

	// --- 6 Gesamtbild: no deficiency left; remaining notes are logged ---
	if m.Ampel == AmpelRot {
		for _, s := range m.Schritte {
			for _, p := range s.Pruefungen {
				if p.Ampel == AmpelRot && p.Anzahl > 0 {
					t.Errorf("deficiency after the complete approach: %s/%s %+v", s.Key, p.Key, p.Fundstellen)
				}
			}
		}
	}
	for _, s := range m.Schritte {
		for _, p := range s.Pruefungen {
			if p.Anzahl > 0 {
				t.Logf("Hinweis %s/%s (%s): %d", s.Key, p.Key, p.Ampel, p.Anzahl)
			}
		}
	}

	// --- 7 Reports: every offered report renders ---
	code, body = do(t, ts, "bob", "GET", api+"/reports", "")
	var reports []struct {
		Key     string   `json:"key"`
		Formate []string `json:"formate"`
	}
	if err := json.Unmarshal(body, &reports); err != nil || code != 200 || len(reports) < 6 {
		t.Fatalf("reports %d: %s", code, body)
	}
	for _, rp := range reports {
		code, body := do(t, ts, "bob", "GET", api+"/reports/"+rp.Key+"?format=xlsx", "")
		if code != 200 || len(body) < 500 {
			t.Errorf("report %s: %d (%d bytes) %.200s", rp.Key, code, len(body), body)
		}
	}

	// --- 8 Änderungsprotokoll: relations get a readable label ---
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?entityType=beziehung", "")
	evs := mustJSON[[]ChangeEvent](t, code, 200, body)
	if len(evs) != 4 || !strings.Contains(evs[0].Bezeichnung, " → ") {
		t.Errorf("audit labels: %+v", evs)
	}
}

// TestMethodikNurMitGrundschutz: the Methodik-Check judges the BSI 200-2
// approach and therefore only applies with an IT-Grundschutz catalog; the
// approach (Basis/Standard/Kern) follows the catalogs, and requirements of
// other frameworks in the same Verbund are not judged by it.
func TestMethodikNurMitGrundschutz(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var kat struct {
		Kataloge []Katalog `json:"kataloge"`
	}
	if err := json.Unmarshal(body, &kat); err != nil || code != 200 {
		t.Fatalf("kataloge: %d %s", code, body)
	}
	var nis2, gspp string
	for _, k := range kat.Kataloge {
		switch k.Typ {
		case "nis2":
			nis2 = k.ID.String()
		case "grundschutz++":
			gspp = k.ID.String()
		}
	}
	if nis2 == "" || gspp == "" {
		t.Fatalf("bundled catalogs missing: %+v", kat.Kataloge)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Nur NIS2","katalogIds":["`+nis2+`"]}`)
	v := mustJSON[Verbund](t, code, 201, body)
	api := "/api/v1/verbuende/" + v.ID.String()
	if v.Vorgehensweise != "keine" {
		t.Errorf("NIS2 only: vorgehensweise %q", v.Vorgehensweise)
	}
	if c, b := do(t, ts, "bob", "GET", api+"/methodik", ""); c != 409 || !strings.Contains(string(b), "IT-Grundschutz") {
		t.Errorf("methodik without Grundschutz: %d %s", c, b)
	}
	// A BSI approach cannot be set without a Grundschutz catalog.
	code, body = do(t, ts, "alice", "PUT", api, `{"name":"Nur NIS2","beschreibung":"","vorgehensweise":"standard","version":1}`)
	if u := mustJSON[Verbund](t, code, 200, body); u.Vorgehensweise != "keine" {
		t.Errorf("update without Grundschutz: %q", u.Vorgehensweise)
	}
	// Adding Grundschutz++ switches to the standard approach.
	if c, b := do(t, ts, "alice", "PUT", api+"/kataloge", `{"katalogIds":["`+nis2+`","`+gspp+`"]}`); c != 200 && c != 204 {
		t.Fatalf("kataloge: %d %s", c, b)
	}
	code, body = do(t, ts, "bob", "GET", api, "")
	if g := mustJSON[Verbund](t, code, 200, body); g.Vorgehensweise != "standard" {
		t.Errorf("with Grundschutz++: %q", g.Vorgehensweise)
	}
	code, body = do(t, ts, "alice", "PUT", api, `{"name":"Nur NIS2","beschreibung":"","vorgehensweise":"keine","version":3}`)
	if code != 422 {
		t.Errorf("'keine' with Grundschutz catalog: %d %s", code, body)
	}
	// NIS2 requirements are not findings of the 200-2 Grundschutz-Check.
	code, body = do(t, ts, "bob", "GET", api+"/modellierung", "")
	mod := mustJSON[ModellierungResponse](t, code, 200, body)
	code, body = do(t, ts, "bob", "GET", api+"/methodik", "")
	m := mustJSON[MethodikResponse](t, code, 200, body)
	for _, s := range m.Schritte {
		if s.Key != "check" {
			continue
		}
		for _, p := range s.Pruefungen {
			for _, f := range p.Fundstellen {
				if f.AnforderungID != nil && mod.Anforderungen[*f.AnforderungID].KatalogID.String() == nis2 {
					t.Errorf("NIS2 requirement judged by the Grundschutz-Check: %s", f.Text)
				}
			}
		}
	}
	// Removing Grundschutz again: back to "keine", Methodik-Check refused.
	if c, b := do(t, ts, "alice", "PUT", api+"/kataloge", `{"katalogIds":["`+nis2+`"]}`); c != 200 && c != 204 {
		t.Fatalf("kataloge: %d %s", c, b)
	}
	code, body = do(t, ts, "bob", "GET", api, "")
	if g := mustJSON[Verbund](t, code, 200, body); g.Vorgehensweise != "keine" {
		t.Errorf("without Grundschutz again: %q", g.Vorgehensweise)
	}
}

// Basis-Absicherung (200-2 Kap. 7) has neither a protection requirements
// assessment nor a risk analysis: the Methodik-Check must not report them.
// Kern-Absicherung starts at the crown jewels.
func TestMethodikBasisUndKern(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	for _, vg := range []string{"basis", "kern"} {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"`+vg+`","vorgehensweise":"`+vg+`"}`)
		v := mustJSON[Verbund](t, code, 201, body)
		api := "/api/v1/verbuende/" + v.ID.String()
		code, body = do(t, ts, "alice", "POST", api+"/zielobjekte", `{"typ":"geschaeftsprozess","name":"Einkauf","attribute":{}}`)
		gp := mustJSON[Zielobjekt](t, code, 201, body).ID.String()
		if vg == "kern" {
			do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+gp+"/schutzbedarf", `{"grundwert":"integritaet","methode":"manuell","wert":2,"begruendung":"normal"}`)
		}
		code, body = do(t, ts, "bob", "GET", api+"/methodik", "")
		m := mustJSON[MethodikResponse](t, code, 200, body)
		for _, s := range m.Schritte {
			switch {
			case vg == "basis" && (s.Key == "schutzbedarf" || s.Key == "risikoanalyse"):
				if s.Ampel != AmpelGruen || s.Pruefungen[0].Key != "entfaellt" {
					t.Errorf("basis %s: %+v", s.Key, s)
				}
			case vg == "kern" && s.Key == "schutzbedarf":
				if s.Pruefungen[0].Key != "kronjuwelen" || s.Pruefungen[0].Anzahl != 1 {
					t.Errorf("kern without crown jewels not reported: %+v", s.Pruefungen[0])
				}
			}
		}
	}
}
