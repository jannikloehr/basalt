package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// Szenarien as a consultant meets them, each from the structure analysis
// to a finished realisation plan, and the transitions between them:
//   - BSI 200-2 with normal protection needs (no risk analysis)
//   - the finished Verbund gets a high protection need → BSI 200-3
//   - a KI catalogue (OWASP AISVS) is added to the finished Verbund
//   - IT-Grundschutz-Kompendium → Grundschutz++
//   - Verbünde without IT-Grundschutz (NIS2, DORA, TISAX)
//
// Every step logs what the person would see, so the run doubles as a
// protocol (go test -v -run TestSzenarien).
type szenario struct {
	t   *testing.T
	ts  *httptest.Server
	api string
	ids map[string]string
}

func (s *szenario) methodik() MethodikResponse {
	s.t.Helper()
	code, body := do(s.t, s.ts, "alice", "GET", s.api+"/methodik", "")
	return mustJSON[MethodikResponse](s.t, code, 200, body)
}

func (s *szenario) ampel(m MethodikResponse, schritt string) Ampel {
	for _, x := range m.Schritte {
		if x.Key == schritt {
			return x.Ampel
		}
	}
	return ""
}

func (s *szenario) pruefung(m MethodikResponse, schritt, key string) Pruefung {
	for _, x := range m.Schritte {
		for _, p := range x.Pruefungen {
			if x.Key == schritt && p.Key == key {
				return p
			}
		}
	}
	s.t.Fatalf("%s/%s missing", schritt, key)
	return Pruefung{}
}

func (s *szenario) protokoll(titel string, m MethodikResponse) {
	s.t.Helper()
	var b strings.Builder
	for _, x := range m.Schritte {
		b.WriteString(" " + x.Key + "=" + string(x.Ampel))
	}
	s.t.Logf("%s → Gesamt %s:%s", titel, m.Ampel, b.String())
	for _, x := range m.Schritte {
		for _, p := range x.Pruefungen {
			if p.Anzahl > 0 && (p.Ampel == AmpelRot || p.Ampel == AmpelGelb) {
				s.t.Logf("    %s/%s (%s): %d", x.Key, p.Key, p.Ampel, p.Anzahl)
			}
		}
	}
}

func (s *szenario) mk(typ, name, attr string) string {
	s.t.Helper()
	code, body := do(s.t, s.ts, "alice", "POST", s.api+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`","attribute":`+attr+`}`)
	return mustJSON[Zielobjekt](s.t, code, 201, body).ID.String()
}

func (s *szenario) bez(q, z, typ string) {
	s.t.Helper()
	if c, b := do(s.t, s.ts, "alice", "POST", s.api+"/beziehungen", `{"quelleId":"`+q+`","zielId":"`+z+`","typ":"`+typ+`"}`); c != 201 {
		s.t.Fatalf("beziehung %s: %d %s", typ, c, b)
	}
}

func (s *szenario) schutzbedarf(obj string, c, i, a int) {
	s.t.Helper()
	code, body := do(s.t, s.ts, "alice", "GET", s.api+"/schutzbedarf", "")
	version := map[string]int32{}
	for _, o := range mustJSON[[]SchutzbedarfObjekt](s.t, code, 200, body) {
		if o.ZielobjektID.String() == obj {
			for gw, w := range o.Werte {
				version[gw] = w.Version
			}
		}
	}
	for gw, w := range map[string]int{"vertraulichkeit": c, "integritaet": i, "verfuegbarkeit": a} {
		if code, b := do(s.t, s.ts, "alice", "PUT", "/api/v1/zielobjekte/"+obj+"/schutzbedarf",
			`{"grundwert":"`+gw+`","methode":"manuell","wert":`+itoa(w)+`,"begruendung":"Bewertung im Workshop","version":`+itoa(int(version[gw]))+`}`); code != 200 {
			s.t.Fatalf("schutzbedarf: %d %s", code, b)
		}
	}
}

// offeneUmsetzen sets every requirement that has no status yet to "ja"
// and returns how many there were, per catalogue (Kürzel).
func (s *szenario) offeneUmsetzen() map[string]int {
	s.t.Helper()
	code, body := do(s.t, s.ts, "alice", "GET", s.api+"/modellierung", "")
	mod := mustJSON[ModellierungResponse](s.t, code, 200, body)
	kuerzel := map[uuid.UUID]string{}
	for _, k := range mod.Kataloge {
		kuerzel[k.ID] = k.Kuerzel
	}
	type eintrag struct {
		ZielobjektID  *uuid.UUID `json:"zielobjektId"`
		AnforderungID uuid.UUID  `json:"anforderungId"`
	}
	var offen []eintrag
	je := map[string]int{}
	for _, z := range mod.Ziele {
		for _, e := range z.Eintraege {
			if e.Status == "" || e.Status == "offen" {
				offen = append(offen, eintrag{z.ZielobjektID, e.AnforderungID})
				je[kuerzel[mod.Anforderungen[e.AnforderungID].KatalogID]]++
			}
		}
	}
	for len(offen) > 0 {
		n := min(len(offen), maxBulk)
		b, _ := json.Marshal(map[string]any{"status": "ja", "eintraege": offen[:n]})
		if c, rb := do(s.t, s.ts, "alice", "POST", s.api+"/umsetzung/bulk", string(b)); c != 200 {
			s.t.Fatalf("bulk: %d %s", c, rb)
		}
		offen = offen[n:]
	}
	return je
}

// risikenBehandeln does the risk analysis for every object that needs one.
func (s *szenario) risikenBehandeln() int {
	s.t.Helper()
	code, body := do(s.t, s.ts, "alice", "GET", s.api+"/risikoanalyse", "")
	ra := mustJSON[RisikoanalyseResponse](s.t, code, 200, body)
	n := 0
	for _, o := range ra.Objekte {
		if !o.Erforderlich {
			continue
		}
		n++
		ziel := "null"
		if o.ZielobjektID != nil {
			ziel = `"` + o.ZielobjektID.String() + `"`
		}
		if c, b := do(s.t, s.ts, "alice", "PUT", s.api+"/risiken", `{"zielobjektId":`+ziel+`,"gefaehrdung":"G 0.14","titel":"Ausspähen von Informationen",`+
			`"haeufigkeit":2,"auswirkung":3,"behandlung":"reduktion","massnahmen":"Verschlüsselung","haeufigkeitRest":1,"auswirkungRest":3,`+
			`"verantwortlich":"IT-Leitung","termin":"2027-06-30"}`); c != 200 {
			s.t.Fatalf("risiko: %d %s", c, b)
		}
	}
	return n
}

func (s *szenario) reports() {
	s.t.Helper()
	code, body := do(s.t, s.ts, "alice", "GET", s.api+"/reports", "")
	var reports []struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(body, &reports); err != nil || code != 200 {
		s.t.Fatalf("reports %d: %s", code, body)
	}
	keys := []string{}
	for _, rp := range reports {
		keys = append(keys, rp.Key)
		code, body := do(s.t, s.ts, "alice", "GET", s.api+"/reports/"+rp.Key+"?format=xlsx", "")
		if code != 200 || len(body) < 500 {
			s.t.Errorf("report %s: %d %.200s", rp.Key, code, body)
		}
	}
	s.t.Logf("Reports (%d, alle erzeugt): %s", len(keys), strings.Join(keys, ", "))
}

func (s *szenario) kataloge(kuerzel ...string) {
	s.t.Helper()
	var ids []string
	for _, k := range kuerzel {
		if s.ids[k] == "" {
			s.t.Fatalf("katalog %s missing", k)
		}
		ids = append(ids, `"`+s.ids[k]+`"`)
	}
	if c, b := do(s.t, s.ts, "alice", "PUT", s.api+"/kataloge", `{"katalogIds":[`+strings.Join(ids, ",")+`]}`); c != 204 {
		s.t.Fatalf("kataloge %v: %d %s", kuerzel, c, b)
	}
}

func (s *szenario) verbund() Verbund {
	code, body := do(s.t, s.ts, "alice", "GET", s.api, "")
	return mustJSON[Verbund](s.t, code, 200, body)
}

func neuesSzenario(t *testing.T, ts *httptest.Server, ids map[string]string, input string) *szenario {
	t.Helper()
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", input)
	v := mustJSON[Verbund](t, code, 201, body)
	return &szenario{t: t, ts: ts, api: "/api/v1/verbuende/" + v.ID.String(), ids: ids}
}

func TestSzenarien(t *testing.T) {
	ts, tdb := newDBServer(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := catalog.ImportBundled(ctx, tdb.OwnerURL, log); err != nil {
		t.Fatal(err)
	}
	if err := catalog.ImportKompendium(ctx, tdb.OwnerURL, strings.NewReader(miniKompendium), log); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	ids := map[string]string{}
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		ids[k.Kuerzel] = k.ID.String()
	}
	code, k, raw := uploadKatalog(t, ts, "alice", "isa.xlsx", isaTestdatei(t), false, map[string]string{"typ": "tisax", "titel": "ISA Test"})
	if code != 200 {
		t.Fatalf("isa: %s", raw)
	}
	ids["ISA"] = k.Katalog.ID.String()
	isa := k.Katalog.Kuerzel

	t.Run("200-2 normal, dann 200-3, dann KI-Katalog", func(t *testing.T) {
		s := neuesSzenario(t, ts, ids, `{"name":"Spedition – Standard","katalogIds":["`+ids["GSPP"]+`"],"vorgehensweise":"standard"}`)
		// 1 Strukturanalyse
		gp := s.mk("geschaeftsprozess", "Disposition", `{}`)
		app := s.mk("anwendung", "TMS", `{}`)
		srv := s.mk("it_system", "TMS-Server", `{}`)
		netz := s.mk("netz", "LAN", `{}`)
		raum := s.mk("raum", "Serverraum", `{}`)
		s.bez(gp, app, "nutzt")
		s.bez(app, srv, "laeuft_auf")
		s.bez(srv, netz, "angebunden_an")
		s.bez(srv, raum, "befindet_sich_in")
		s.protokoll("1 Strukturanalyse fertig", s.methodik())
		// 2 Schutzbedarf normal → no risk analysis (200-2 Kap. 8.2.x)
		s.schutzbedarf(gp, 2, 2, 2)
		m := s.methodik()
		s.protokoll("2 Schutzbedarf normal", m)
		if p := s.pruefung(m, "risikoanalyse", "durchgefuehrt"); p.Anzahl != 0 {
			t.Errorf("normal protection need requires no risk analysis: %+v", p)
		}
		// 3+4 Modellierung und Check
		je := s.offeneUmsetzen()
		t.Logf("3/4 Grundschutz-Check: %v Anforderungen umgesetzt", je)
		m = s.methodik()
		s.protokoll("4 Check vollständig", m)
		for _, schritt := range []string{"struktur", "schutzbedarf", "modellierung", "check", "risikoanalyse", "realisierung"} {
			if a := s.ampel(m, schritt); a == AmpelRot {
				t.Errorf("finished 200-2 Verbund: %s is red", schritt)
			}
		}
		s.reports()

		// --- Übergang 200-2 → 200-3: the process becomes high (confidentiality) ---
		s.schutzbedarf(gp, 3, 2, 2)
		m = s.methodik()
		s.protokoll("200-3: Vertraulichkeit hoch", m)
		if p := s.pruefung(m, "risikoanalyse", "durchgefuehrt"); p.Ampel != AmpelRot || p.Anzahl == 0 {
			t.Errorf("high protection need must require a risk analysis: %+v", p)
		}
		// The requirements for increased protection that came in are not
		// assessed yet: the check is no longer complete (200-2 Kap. 8.4).
		if p := s.pruefung(m, "check", "unbearbeitet"); p.Anzahl == 0 || s.ampel(m, "check") != AmpelGelb {
			t.Errorf("new requirements not assessed, but check %s: %+v", s.ampel(m, "check"), p)
		}
		neu := s.offeneUmsetzen()
		t.Logf("200-3: durch den höheren Schutzbedarf neu modelliert und umgesetzt: %v", neu)
		if len(neu) == 0 {
			t.Error("high protection need added no requirements (Standard-Absicherung: erhöhter Schutzbedarf)")
		}
		n := s.risikenBehandeln()
		m = s.methodik()
		s.protokoll("200-3: Risikoanalyse für "+itoa(n)+" Objekte", m)
		if p := s.pruefung(m, "risikoanalyse", "durchgefuehrt"); p.Anzahl != 0 {
			t.Errorf("risk analysis done, still open: %+v", p)
		}
		if a := s.ampel(m, "realisierung"); a == AmpelRot || a == AmpelGelb {
			t.Errorf("realisation plan: %s", a)
		}
		s.reports()

		// --- KI-Katalog nachträglich (OWASP AISVS) ---
		vorher := s.verbund().Vorgehensweise
		s.kataloge("GSPP", "AISVS")
		if v := s.verbund(); v.Vorgehensweise != vorher {
			t.Errorf("adding a KI catalogue changed the approach: %q → %q", vorher, v.Vorgehensweise)
		}
		m = s.methodik()
		s.protokoll("KI-Katalog zugeordnet, noch kein KI-System", m)
		if c, b := do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+app, `{"typ":"anwendung","name":"TMS","attribute":{"kategorien":["KI-System (AISVS)"]},"version":1}`); c != 200 {
			// Version may differ; fetch and retry.
			code, body := do(t, ts, "alice", "GET", "/api/v1/zielobjekte/"+app, "")
			z := mustJSON[Zielobjekt](t, code, 200, body)
			if c, b = do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+app, `{"typ":"anwendung","name":"TMS","attribute":{"kategorien":["KI-System (AISVS)"]},"version":`+itoa(int(z.Version))+`}`); c != 200 {
				t.Fatalf("ki-system: %d %s", c, b)
			}
		}
		m = s.methodik()
		s.protokoll("TMS als KI-System gekennzeichnet", m)
		if a := s.ampel(m, "check"); a == AmpelRot {
			t.Errorf("open AISVS requirements must not count as Grundschutz-Check deficiencies: %+v", s.pruefung(m, "check", "unbearbeitet"))
		}
		ki := s.offeneUmsetzen()
		t.Logf("KI: neu modelliert %v", ki)
		if ki["AISVS"] == 0 {
			t.Error("KI system got no AISVS requirements")
		}
		for k := range ki {
			if k != "AISVS" {
				t.Errorf("adding the KI catalogue reopened %s requirements", k)
			}
		}
		code, body := do(t, ts, "alice", "GET", s.api+"/risikoanalyse", "")
		if !strings.Contains(string(body), "KI-") {
			t.Logf("Hinweis: Risikoanalyse nennt keine KI-Gefährdungen (AISVS bringt keine Gefährdungsliste mit)")
		}
		_ = code
		s.protokoll("KI umgesetzt", s.methodik())
		s.reports()
	})

	t.Run("200-2 plus eigener KI-Katalog mit KI-Gefährdungen (wie A5)", func(t *testing.T) {
		liste := "Kennung;Titel;Text\nKI-G 1;Prompt-Injection;Manipulierte Eingaben steuern das Modell.\nKI-G 2;Datenvergiftung;Manipulierte Trainingsdaten.\n"
		if c, _, raw := uploadKatalog(t, ts, "alice", "ki-g.csv", []byte(liste), false, map[string]string{"typ": "gefaehrdungen", "titel": "KI-Gefährdungen"}); c != 200 {
			t.Fatalf("gefährdungen: %s", raw)
		}
		csv := "Baustein;Baustein-Titel;Kennung;Titel;Text;Modalverb;Niveau;Zielobjekte;Gefährdungen\n" +
			"KI.1;KI-Betrieb;KI.1.A1;Eingabefilter;Text;MUSS;basis;;KI-G 1, G 0.28\n" +
			"KI.1;KI-Betrieb;KI.1.A2;Trainingsdaten prüfen;Text;SOLLTE;standard;;KI-G 2\n"
		c, kat, raw := uploadKatalog(t, ts, "alice", "ki.csv", []byte(csv), false, map[string]string{"titel": "KI-Bausteine", "version": "1"})
		if c != 200 {
			t.Fatalf("ki-katalog: %s", raw)
		}
		ids["KI"] = kat.Katalog.ID.String()
		s := neuesSzenario(t, ts, ids, `{"name":"Kundenservice mit KI","katalogIds":["`+ids["GSPP"]+`"],"vorgehensweise":"standard"}`)
		gp := s.mk("geschaeftsprozess", "Kundenanfragen", `{}`)
		bot := s.mk("anwendung", "Chatbot", `{"kategorien":["KI.1 KI-Betrieb"]}`)
		s.bez(gp, bot, "nutzt")
		s.schutzbedarf(gp, 2, 2, 2)
		s.offeneUmsetzen()
		s.protokoll("200-2 fertig ohne KI-Katalog", s.methodik())
		s.kataloge("GSPP", "KI")
		ki := s.offeneUmsetzen()
		t.Logf("KI-Katalog zugeordnet: neu %v", ki)
		if ki[kat.Katalog.Kuerzel] != 2 {
			t.Errorf("KI requirements on the chatbot: %v", ki)
		}
		// High protection need on the process → risk analysis for the chatbot,
		// offering the KI threats next to the elementary ones.
		s.schutzbedarf(gp, 3, 3, 2)
		s.offeneUmsetzen()
		code, body := do(t, ts, "alice", "GET", s.api+"/risikoanalyse", "")
		ra := mustJSON[RisikoanalyseResponse](t, code, 200, body)
		var kennungen []string
		for _, o := range ra.Objekte {
			if o.ZielobjektID != nil && o.ZielobjektID.String() == bot {
				if !o.Erforderlich {
					t.Error("chatbot with high protection need does not require a risk analysis")
				}
				for _, g := range o.Gefaehrdungen {
					kennungen = append(kennungen, g.Kennung)
				}
			}
		}
		t.Logf("Gefährdungen des Chatbots: %v", kennungen)
		for _, want := range []string{"KI-G 1", "KI-G 2", "G 0.28"} {
			if !slices.Contains(kennungen, want) {
				t.Errorf("risk analysis of the chatbot misses %s", want)
			}
		}
		s.risikenBehandeln()
		// Own KI threat in the risk register too (not only offered).
		if c, b := do(t, ts, "alice", "PUT", s.api+"/risiken", `{"zielobjektId":"`+bot+`","gefaehrdung":"KI-G 1","haeufigkeit":3,"auswirkung":3,`+
			`"behandlung":"reduktion","massnahmen":"Eingabefilter","haeufigkeitRest":1,"auswirkungRest":2,"verantwortlich":"KI-Team","termin":"2027-03-31"}`); c != 200 {
			t.Fatalf("ki-risiko: %d %s", c, b)
		}
		s.protokoll("KI-Risikoanalyse erledigt", s.methodik())
		// Own catalogue and own threats appear in the reports.
		for rep, want := range map[string][]string{
			"modellierung":      {"KI.1 KI-Betrieb"},
			"check":             {"KI.1.A1", "Eingabefilter"},
			"risikoanalyse":     {"KI-G 1", "Prompt-Injection"},
			"realisierungsplan": {"KI-G 1"},
			"kreuzreferenz":     {"KI-G 1"},
		} {
			code, body := do(t, ts, "alice", "GET", s.api+"/reports/"+rep+"?format=xlsx", "")
			if code != 200 {
				t.Errorf("report %s: %d", rep, code)
				continue
			}
			text := xlsxText(t, body)
			for _, w := range want {
				if !strings.Contains(text, w) {
					t.Errorf("report %s does not contain %q", rep, w)
				}
			}
		}
	})

	t.Run("Kompendium zu Grundschutz++", func(t *testing.T) {
		s := neuesSzenario(t, ts, ids, `{"name":"Büro – Kompendium","katalogIds":["`+ids["ITGS2023"]+`"],"vorgehensweise":"standard"}`)
		gp := s.mk("geschaeftsprozess", "Buchhaltung", `{}`)
		office := s.mk("anwendung", "Office", `{"kategorien":["APP.1.1 Office-Produkte"]}`)
		s.bez(gp, office, "nutzt")
		s.schutzbedarf(gp, 2, 2, 2)
		alt := s.offeneUmsetzen()
		m := s.methodik()
		s.protokoll("Kompendium fertig", m)
		t.Logf("Kompendium: %v umgesetzt", alt)
		// Switch: Grundschutz++ instead of the Kompendium.
		s.kataloge("GSPP")
		if v := s.verbund(); v.Vorgehensweise != "standard" {
			t.Errorf("approach after switch: %q", v.Vorgehensweise)
		}
		m = s.methodik()
		s.protokoll("nach Wechsel auf Grundschutz++ (vor Check)", m)
		code, body := do(t, ts, "alice", "GET", s.api+"/stand-uebernehmen", "")
		t.Logf("Stand übernehmen – Quellen: %s", body)
		code, body = do(t, ts, "alice", "POST", s.api+"/stand-uebernehmen", `{"quelle":"ITGS2023","probelauf":true}`)
		probe := mustJSON[StandUebernahme](t, code, 200, body)
		t.Logf("Stand übernehmen (Probelauf): %v, ohne Grundlage %d, z. B. %v", probe.Je, probe.OhneGrundlage, probe.Beispiele)
		code, body = do(t, ts, "alice", "POST", s.api+"/stand-uebernehmen", `{"quelle":"ITGS2023"}`)
		echt := mustJSON[StandUebernahme](t, code, 200, body)
		if echt.Je["ja"]+echt.Je["teilweise"]+echt.Je["nein"] == 0 {
			t.Error("no proposal from the Kompendium assessment")
		}
		if fmt.Sprint(echt.Je) != fmt.Sprint(probe.Je) {
			t.Errorf("dry run %v differs from run %v", probe.Je, echt.Je)
		}
		// Taken over, not yet reviewed: the check says "prüfen".
		if p := s.pruefung(s.methodik(), "check", "ungeprueft"); p.Anzahl != echt.Je["ja"]+echt.Je["teilweise"]+echt.Je["nein"] || p.Ampel != AmpelGelb {
			t.Errorf("unreviewed proposals: %+v", p)
		}
		// A second run proposes nothing: assessments are never overwritten.
		code, body = do(t, ts, "alice", "POST", s.api+"/stand-uebernehmen", `{"quelle":"ITGS2023","probelauf":true}`)
		if again := mustJSON[StandUebernahme](t, code, 200, body); len(again.Je) != 0 {
			t.Errorf("second run overwrites: %v", again.Je)
		}
		if c, _ := do(t, ts, "bob", "POST", s.api+"/stand-uebernehmen", `{"quelle":"ITGS2023"}`); c != 403 {
			t.Errorf("reader takes over: %d", c)
		}
		if c, _ := do(t, ts, "alice", "POST", s.api+"/stand-uebernehmen", `{"quelle":"NIS2"}`); c != 422 {
			t.Errorf("unknown source: %d", c)
		}
		neu := s.offeneUmsetzen()
		t.Logf("Grundschutz++: %v Anforderungen ohne übernommenen Stand", neu)
		if neu["ITGS2023"] > 0 {
			t.Error("Kompendium requirements still modelled after removing the catalogue")
		}
	})

	t.Run("Stand übernehmen: entbehrlich wird nicht zu ja", func(t *testing.T) {
		s := neuesSzenario(t, ts, ids, `{"name":"Büro – entbehrlich","katalogIds":["`+ids["ITGS2023"]+`"],"vorgehensweise":"standard"}`)
		gp := s.mk("geschaeftsprozess", "Buchhaltung", `{}`)
		office := s.mk("anwendung", "Office", `{"kategorien":["APP.1.1 Office-Produkte"]}`)
		s.bez(gp, office, "nutzt")
		s.schutzbedarf(gp, 2, 2, 2)
		code, body := do(t, ts, "alice", "GET", s.api+"/modellierung", "")
		mod := mustJSON[ModellierungResponse](t, code, 200, body)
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
		b, _ := json.Marshal(map[string]any{"status": "entbehrlich", "begruendung": "nicht im Einsatz", "eintraege": alle})
		if c, rb := do(t, ts, "alice", "POST", s.api+"/umsetzung/bulk", string(b)); c != 200 {
			t.Fatalf("bulk: %d %s", c, rb)
		}
		s.kataloge("GSPP")
		code, body = do(t, ts, "alice", "POST", s.api+"/stand-uebernehmen", `{"quelle":"ITGS2023","probelauf":true}`)
		if c := code; c != 200 && c != 422 {
			t.Fatalf("stand: %d %s", c, body)
		}
		if code == 200 {
			if p := mustJSON[StandUebernahme](t, code, 200, body); p.Je["ja"]+p.Je["teilweise"]+p.Je["nein"] != 0 {
				t.Errorf("entbehrlich became a proposal: %v", p.Je)
			}
		}
	})

	for _, rw := range []struct{ name, kuerzel string }{{"NIS2", "NIS2"}, {"DORA", "DORA"}, {"TISAX", "ISA"}} {
		t.Run("ohne IT-Grundschutz: "+rw.name, func(t *testing.T) {
			s := neuesSzenario(t, ts, ids, `{"name":"Nur `+rw.name+`","katalogIds":["`+ids[rw.kuerzel]+`"]}`)
			if v := s.verbund(); v.Vorgehensweise != "keine" {
				t.Errorf("approach: %q", v.Vorgehensweise)
			}
			gp := s.mk("geschaeftsprozess", "Kernprozess", `{}`)
			app := s.mk("anwendung", "Fachanwendung", `{}`)
			s.bez(gp, app, "nutzt")
			if c, _ := do(t, ts, "alice", "GET", s.api+"/methodik", ""); c != 409 {
				t.Errorf("Methodik-Check without Grundschutz: %d", c)
			}
			je := s.offeneUmsetzen()
			t.Logf("%s: %v Anforderungen umgesetzt", rw.name, je)
			gezaehlt := rw.kuerzel
			if rw.kuerzel == "ISA" {
				gezaehlt = isa
			}
			if je[gezaehlt] == 0 {
				t.Errorf("%s: no requirements modelled", rw.name)
			}
			s.reports()
		})
	}
}

// xlsxText returns all strings of an XLSX file (shared and inline).
func xlsxText(t *testing.T, data []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "xl/worksheets/") || f.Name == "xl/sharedStrings.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			x, _ := io.ReadAll(rc)
			rc.Close()
			b.Write(x)
		}
	}
	return b.String()
}
