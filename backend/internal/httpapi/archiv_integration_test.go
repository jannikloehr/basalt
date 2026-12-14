package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

func TestArchivRundreise(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	// Own catalog (as Bausteine).
	csv := "Baustein;Baustein-Titel;Kennung;Titel;Text;Modalverb;Niveau;Zielobjekte;Gefährdungen\n" +
		"KI.1;KI-Betrieb;KI.1.A1;Einsatzzwecke;Text;MUSS;basis;;G 0.18\n"
	code, kat, raw := uploadKatalog(t, ts, "alice", "ki.csv", []byte(csv), false, map[string]string{"titel": "KI-Bausteine", "version": "1"})
	if code != 200 {
		t.Fatalf("katalog: %s", raw)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Original","beschreibung":"Rundreise"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(typ, name, attr string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`","verantwortlich":"Alice","attribute":`+attr+`}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp := mk("geschaeftsprozess", "Vertrieb", `{}`)
	app := mk("anwendung", "Assistent", `{"kategorien":["KI.1 KI-Betrieb"]}`)
	srv := mk("it_system", "Server", `{}`)
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+gp+`","zielId":"`+app+`","typ":"nutzt"}`)
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+app+`","zielId":"`+srv+`","typ":"laeuft_auf"}`)
	do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+gp+"/schutzbedarf", `{"grundwert":"vertraulichkeit","methode":"manuell","wert":3,"begruendung":"Kundendaten"}`)
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var gspp string
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if k.Kuerzel == "GSPP" {
			gspp = k.ID.String()
		}
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/kataloge", `{"katalogIds":["`+gspp+`","`+kat.Katalog.ID.String()+`"]}`); c != 204 {
		t.Fatalf("kataloge: %d %s", c, b)
	}
	m := mustJSON[ModellierungResponse](t, 200, 200, func() []byte {
		_, b := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
		return b
	}())
	var ki string
	for id, a := range m.Anforderungen {
		if a.Kennung == "KI.1.A1" {
			ki = id.String()
		}
	}
	if ki == "" {
		t.Fatal("own requirement not modelled")
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"zielobjektId":"`+app+`","anforderungId":"`+ki+`","status":"teilweise","beschreibung":"Freigabe läuft","verantwortlich":"Bob","termin":"2027-03-01","begruendung":"","geprueftAm":null,"version":0}`); c != 200 {
		t.Fatalf("umsetzung: %d %s", c, b)
	}
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/risiken", `{"zielobjektId":"`+app+`","gefaehrdung":"KI-R1","titel":"Prompt-Injection","haeufigkeit":3,"auswirkung":3,"behandlung":"reduktion","massnahmen":"Filter","anforderungIds":["`+ki+`"],"haeufigkeitRest":1,"auswirkungRest":3}`)
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/risikoobjekte/"+srv, `{"erforderlich":true,"begruendung":"Drittstaat"}`)

	// Evidence travels with the full export (content and checksum).
	{
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("anforderungId", ki)
		_ = mw.WriteField("zielobjektId", app)
		fw, _ := mw.CreateFormFile("datei", "freigabe-protokoll.txt")
		_, _ = fw.Write([]byte("Freigabe durch die Leitung am 01.12.2026\n"))
		_ = mw.Close()
		req, _ := http.NewRequest("POST", ts.URL+"/api/v1/verbuende/"+vid+"/nachweise", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer alice")
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode != 201 {
			t.Fatalf("nachweis: %v %v", err, res.StatusCode)
		}
		res.Body.Close()
	}
	if _, csv := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/check?format=csv", ""); !strings.Contains(string(csv), "freigabe-protokoll.txt") {
		t.Error("evidence not listed in report A.4")
	}
	code, archiv := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/export?format=basalt", "")
	var a Archiv
	if code != 200 || json.Unmarshal(archiv, &a) != nil || len(a.Objekte) != 3 || len(a.Beziehungen) != 2 || len(a.Kataloge) != 2 || len(a.Risiken) != 1 {
		t.Fatalf("export: %d %.300s", code, archiv)
	}

	summary := func(token, id string) string {
		_, b := do(t, ts, token, "GET", "/api/v1/verbuende/"+id+"/modellierung", "")
		mm := mustJSON[ModellierungResponse](t, 200, 200, b)
		_, b = do(t, ts, token, "GET", "/api/v1/verbuende/"+id+"/risikoanalyse", "")
		ra := mustJSON[RisikoanalyseResponse](t, 200, 200, b)
		_, b = do(t, ts, token, "GET", "/api/v1/verbuende/"+id+"/schutzbedarf", "")
		sb := mustJSON[[]SchutzbedarfObjekt](t, 200, 200, b)
		hoch := 0
		for _, o := range sb {
			if o.Gesamt != nil && *o.Gesamt >= 3 {
				hoch++
			}
		}
		s, _ := json.Marshal(map[string]any{"stat": mm.Statistik, "kataloge": len(mm.Kataloge), "risiken": ra.Statistik, "hoch": hoch})
		return string(s)
	}
	want := summary("alice", vid)

	for _, who := range []string{"alice", "carol"} {
		code, res, raw := uploadArchiv(t, ts, who, archiv, true)
		if code != 200 || !res.Probelauf || res.Zaehler["objekte"] != 3 {
			t.Fatalf("%s dry run: %d %s", who, code, raw)
		}
		code, res, raw = uploadArchiv(t, ts, who, archiv, false)
		if code != 200 || res.VerbundID == nil || res.Uebersprungen != 0 {
			t.Fatalf("%s import: %d %s", who, code, raw)
		}
		if res.Zaehler["nachweise"] != 1 {
			t.Errorf("%s: evidence not imported: %v", who, res.Zaehler)
		}
		_, nb := do(t, ts, who, "GET", "/api/v1/verbuende/"+res.VerbundID.String()+"/nachweise", "")
		if !strings.Contains(string(nb), "freigabe-protokoll.txt") {
			t.Errorf("%s: evidence list after import: %s", who, nb)
		}
		if got := summary(who, res.VerbundID.String()); got != want {
			t.Errorf("%s round trip differs:\n got %s\nwant %s", who, got, want)
		}
		t.Logf("%s: kataloge %v", who, res.Kataloge)
		if who == "alice" && !strings.Contains(strings.Join(res.Kataloge, "|"), "KI-Bausteine (vorhanden)") {
			t.Errorf("own catalog not reused: %v", res.Kataloge)
		}
		if who == "carol" && !strings.Contains(strings.Join(res.Kataloge, "|"), "KI-Bausteine (neu angelegt)") {
			t.Errorf("own catalog not created for other tenant: %v", res.Kataloge)
		}
	}
	if c, _, _ := uploadArchiv(t, ts, "bob", archiv, true); c != 403 {
		t.Errorf("reader import: %d", c)
	}
	if c, _, _ := uploadArchiv(t, ts, "alice", []byte(`{"format":"x"}`), true); c != 422 {
		t.Errorf("invalid archive: %d", c)
	}
	bad := strings.Replace(string(archiv), `"behandlung": "reduktion"`, `"behandlung": "akzeptanz"`, 1)
	if c, _, raw := uploadArchiv(t, ts, "alice", []byte(bad), false); c != 422 {
		t.Errorf("acceptance without justification accepted: %d %s", c, raw)
	}

	// OSCAL SSP.
	code, ssp := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/export?format=oscal-ssp", "")
	var doc struct {
		SSP struct {
			UUID     string `json:"uuid"`
			Metadata struct {
				OSCALVersion string `json:"oscal-version"`
			} `json:"metadata"`
			SystemCharacteristics struct {
				SecurityImpactLevel map[string]string `json:"security-impact-level"`
			} `json:"system-characteristics"`
			SystemImplementation struct {
				Components []struct {
					UUID, Type string
				} `json:"components"`
			} `json:"system-implementation"`
			ControlImplementation struct {
				ImplementedRequirements []struct {
					ControlID    string `json:"control-id"`
					ByComponents []struct {
						ComponentUUID        string            `json:"component-uuid"`
						ImplementationStatus map[string]string `json:"implementation-status"`
					} `json:"by-components"`
				} `json:"implemented-requirements"`
			} `json:"control-implementation"`
		} `json:"system-security-plan"`
	}
	if code != 200 || json.Unmarshal(ssp, &doc) != nil {
		t.Fatalf("ssp: %d", code)
	}
	if out := os.Getenv("GRC_TEST_SSP_OUT"); out != "" { // schema validation outside the test
		_ = os.WriteFile(out, ssp, 0o600)
		_, poam := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/export?format=oscal-poam", "")
		_ = os.WriteFile(strings.TrimSuffix(out, ".json")+"-poam.json", poam, 0o600)
	}
	code, poam := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/export?format=oscal-poam", "")
	if code != 200 || !strings.Contains(string(poam), `"status": "remediating"`) || !strings.Contains(string(poam), "KI.1.A1") {
		t.Errorf("poam: %d %.400s", code, poam)
	}
	if doc.SSP.Metadata.OSCALVersion != "1.1.3" || doc.SSP.SystemCharacteristics.SecurityImpactLevel["security-objective-confidentiality"] != "fips-199-moderate" ||
		len(doc.SSP.SystemImplementation.Components) != 4 {
		t.Errorf("ssp content: %+v", doc.SSP.SystemCharacteristics)
	}
	reUUID := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[45][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	found := false
	for _, ir := range doc.SSP.ControlImplementation.ImplementedRequirements {
		if ir.ControlID == "KI.1.A1" && ir.ByComponents[0].ComponentUUID == app && ir.ByComponents[0].ImplementationStatus["state"] == "partial" {
			found = true
		}
	}
	for _, c := range doc.SSP.SystemImplementation.Components {
		if !reUUID.MatchString(c.UUID) {
			t.Errorf("invalid uuid %s", c.UUID)
		}
	}
	if !found || !reUUID.MatchString(doc.SSP.UUID) {
		t.Errorf("implemented requirement missing")
	}

	// OSCAL SSP round trip: the exported plan is imported as a new Verbund.
	c, raw := uploadDatei(t, ts, "alice", "/api/v1/import/oscal-ssp?probelauf=false", "ssp.json", ssp)
	var ie ImportErgebnis
	_ = json.Unmarshal([]byte(raw), &ie)
	if c != 200 || len(ie.Verbuende) != 1 || ie.Verbuende[0].AnforderungenZugeordnet == 0 || ie.Verbuende[0].Schutzbedarfe == 0 {
		t.Fatalf("ssp import: %d %s", c, raw)
	}
	nv := ie.Verbuende[0]
	t.Logf("ssp import: %+v", nv)
	if nv.EigeneAnforderungen != 0 {
		t.Errorf("requirements of system catalogs duplicated: %+v", nv)
	}
	if c, raw := uploadDatei(t, ts, "alice", "/api/v1/import/oscal-ssp", "x.json", []byte(`{"catalog":{}}`)); c != 422 {
		t.Errorf("non-SSP accepted: %d %s", c, raw)
	}
}

func uploadArchiv(t *testing.T, ts *httptest.Server, token string, data []byte, probelauf bool) (int, ArchivImportErgebnis, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("datei", "archiv.json")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/import/basalt?probelauf="+map[bool]string{true: "true", false: "false"}[probelauf], &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out ArchivImportErgebnis
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out, string(raw)
}

func uploadDatei(t *testing.T, ts *httptest.Server, token, pfad, name string, data []byte) (int, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("datei", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", ts.URL+pfad, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}
