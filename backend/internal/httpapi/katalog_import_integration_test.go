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
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// Real A5 modules and the locally converted AIC4 list (not in the repository).
func TestImportA5AIC4(t *testing.T) {
	base := os.Getenv("GRC_SAMPLES_DIR") // e.g. .local/samples
	if base == "" {
		t.Skip("GRC_SAMPLES_DIR not set")
	}
	files := map[string]string{"a5/hor/A5-Basemodule (engl).json": "zielobjekte", "a5/cloud/A5-Cloud (engl).json": "baustein", "aic4/aic4.csv": "", "tisax/ISA2027_1_DE.xlsx": "zielobjekte"}
	ts, _ := newDBServer(t)
	for f, mod := range files {
		data, err := os.ReadFile(filepath.Join(base, f))
		if err != nil {
			t.Skip("samples not available")
		}
		felder := map[string]string{"typ": "a5"}
		if strings.HasPrefix(f, "tisax/") {
			felder["typ"] = "tisax"
		}
		if mod != "" {
			felder["modellierung"] = mod
		} else {
			felder = map[string]string{"typ": "aic4", "titel": "AIC4"}
		}
		code, res, raw := uploadKatalog(t, ts, "alice", filepath.Base(f), data, false, felder)
		if code != 200 {
			t.Fatalf("%s: %d %s", f, code, raw)
		}
		t.Logf("%s: %s %s, %d Bausteine, %d Anforderungen, modellierung=%s, warnungen=%v", f, res.Katalog.Kuerzel, res.Katalog.Version, res.Bausteine, res.Anforderungen, res.Modellierung, res.Warnungen)
	}
}

func uploadKatalog(t *testing.T, ts *httptest.Server, token, name string, data []byte, probelauf bool, felder map[string]string) (int, KatalogImportErgebnis, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("datei", name)
	_, _ = fw.Write(data)
	for k, v := range felder {
		_ = mw.WriteField(k, v)
	}
	_ = mw.Close()
	q := "true"
	if !probelauf {
		q = "false"
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/kataloge/import?probelauf="+q, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out KatalogImportErgebnis
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out, string(raw)
}

func TestImportEigenerKatalog(t *testing.T) {
	ts, tdb := newDBServer(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := catalog.ImportKompendium(ctx, tdb.OwnerURL, strings.NewReader(miniKompendium), log); err != nil {
		t.Fatal(err)
	}

	// Template download.
	code, tpl := do(t, ts, "bob", "GET", "/api/v1/kataloge/vorlage", "")
	if code != 200 || !bytes.HasPrefix(tpl, []byte("PK")) {
		t.Fatalf("vorlage: %d", code)
	}

	csv := "Baustein;Baustein-Titel;Kennung;Titel;Text;Modalverb;Niveau;Zielobjekte;Gefährdungen\n" +
		"AIC4-SR;Security & Robustness;SR-01;Robustheit;Text;MUSS;basis;Anwendung;G 0.1, G 0.99\n" +
		"AIC4-SR;;SR-02;Tests;Text;SOLLTE;standard;;KI-Risiko 7\n" +
		";;GEN-1;Allgemein;Text;MUSS;basis;;\n"

	code, pre, raw := uploadKatalog(t, ts, "alice", "aic4.csv", []byte(csv), true, map[string]string{"titel": "AIC4 Auszug", "typ": "aic4"})
	if code != 200 || pre.Format != "csv" || pre.Anforderungen != 3 || pre.Bausteine != 2 || pre.MitGefaehrdung != 2 ||
		len(pre.Gefaehrdungen) != 3 || pre.Katalog.Kuerzel != "AIC4-AUSZUG" {
		t.Fatalf("preview: %d %s", code, raw)
	}
	if !strings.Contains(strings.Join(pre.Warnungen, "|"), "G 0.99") {
		t.Errorf("unknown threat not reported: %v", pre.Warnungen)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if !k.System {
			t.Fatalf("dry run created catalog %+v", k)
		}
	}

	code, res, raw := uploadKatalog(t, ts, "alice", "aic4.csv", []byte(csv), false, map[string]string{"titel": "AIC4 Auszug", "typ": "aic4", "version": "2021"})
	if code != 200 || res.Probelauf {
		t.Fatalf("import: %d %s", code, raw)
	}
	if c, _, _ := uploadKatalog(t, ts, "alice", "aic4.csv", []byte(csv), false, map[string]string{"titel": "AIC4 Auszug", "version": "2021"}); c != 409 {
		t.Errorf("duplicate version: %d", c)
	}
	if c, _, _ := uploadKatalog(t, ts, "bob", "aic4.csv", []byte(csv), true, nil); c != 403 {
		t.Errorf("reader import: %d", c)
	}
	if c, _, _ := uploadKatalog(t, ts, "alice", "x.csv", []byte(csv), true, map[string]string{"typ": "kompendium"}); c != 422 {
		t.Errorf("reserved type: %d", c)
	}
	if c, _, _ := uploadKatalog(t, ts, "alice", "x.csv", []byte("Titel\nfoo\n"), true, nil); c != 422 {
		t.Errorf("missing column: %d", c)
	}
	// Other tenant does not see it.
	code, body = do(t, ts, "carol", "GET", "/api/v1/kataloge", "")
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if !k.System {
			t.Errorf("tenant isolation: carol sees %+v", k)
		}
	}

	// Requirement carries the threats.
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge/"+res.Katalog.ID.String()+"/anforderungen?q=SR-01", "")
	if code != 200 || !strings.Contains(string(body), "Robustheit") {
		t.Fatalf("anforderungen: %d %s", code, body)
	}

	// Modelling: SR-01 via "Anwendung" on the application, SR-02 only once the
	// Baustein is assigned, GEN-1 on the Verbund.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"KI-Verbund"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"Chatbot"}`)
	app := mustJSON[Zielobjekt](t, code, 201, body)
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/kataloge", `{"katalogIds":["`+res.Katalog.ID.String()+`"]}`); c != 200 && c != 204 {
		t.Fatalf("kataloge: %d %s", c, b)
	}
	kennungen := func() map[string]string {
		code, body := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
		m := mustJSON[ModellierungResponse](t, code, 200, body)
		out := map[string]string{}
		for _, z := range m.Ziele {
			ziel := "verbund"
			if z.ZielobjektID != nil {
				ziel = "app"
			}
			for _, e := range z.Eintraege {
				out[m.Anforderungen[e.AnforderungID].Kennung] = ziel
			}
		}
		return out
	}
	k := kennungen()
	if k["SR-01"] != "app" || k["GEN-1"] != "verbund" || k["SR-02"] != "" {
		t.Errorf("modelling before assignment: %v", k)
	}
	attr := `{"kategorien":["AIC4-SR Security & Robustness"]}`
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+app.ID.String(), `{"name":"Chatbot","anzahl":1,"attribute":`+attr+`,"version":`+strconv.Itoa(int(app.Version))+`}`); c != 200 {
		t.Fatalf("assign baustein: %d %s", c, b)
	}
	if k := kennungen(); k["SR-02"] != "app" {
		t.Errorf("modelling after assignment: %v", k)
	}

	// Deleting: refused while in use, then possible; system catalogs never.
	kid := res.Katalog.ID.String()
	if c, b := do(t, ts, "alice", "DELETE", "/api/v1/kataloge/"+kid, ""); c != 409 || !strings.Contains(string(b), "KI-Verbund") {
		t.Errorf("delete in use: %d %s", c, b)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var komp string
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if k.Typ == "kompendium" {
			komp = k.ID.String()
		}
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/kataloge", `{"katalogIds":["`+komp+`"]}`); c != 204 {
		t.Fatalf("deselect: %d %s", c, b)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge/"+kid+"/verwendung", "")
	if v := mustJSON[KatalogVerwendung](t, code, 200, body); !v.Loeschbar {
		t.Errorf("verwendung: %+v", v)
	}
	if c, _ := do(t, ts, "bob", "DELETE", "/api/v1/kataloge/"+kid, ""); c != 403 {
		t.Errorf("reader delete: %d", c)
	}
	if c, _ := do(t, ts, "carol", "DELETE", "/api/v1/kataloge/"+kid, ""); c != 404 {
		t.Errorf("cross-tenant delete: %d", c)
	}
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/kataloge/"+kid, ""); c != 204 {
		t.Errorf("delete: %d", c)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if k.ID.String() == kid {
			t.Error("catalog still listed")
		}
		if k.System {
			if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/kataloge/"+k.ID.String(), ""); c != 403 {
				t.Errorf("system catalog delete: %d", c)
			}
			break
		}
	}
}

// A catalog that defines its own threats (as A5 does) brings a threat list
// that belongs to it and is deleted with it.
func TestKatalogMitEigenenGefaehrdungen(t *testing.T) {
	ts, _ := newDBServer(t)
	oscal := `{"catalog":{"uuid":"6f1c1e7e-0000-4000-8000-000000000001","metadata":{"title":"A5 Test","version":"1.0","last-modified":"2026-01-01T00:00:00Z","oscal-version":"1.1.3"},
	 "groups":[
	  {"id":"T","class":"threat","title":"Bedrohungen","controls":[
	    {"id":"T-01","title":"Datenvergiftung","parts":[{"name":"statement","prose":"Manipulierte Trainingsdaten."}]},
	    {"id":"T-02","title":"Modellinversion"}]},
	  {"id":"DEI","title":"Daten","controls":[
	    {"id":"DEI-01","class":"requirement","title":"Datenherkunft","props":[{"name":"threats","value":"T-01, G 0.28"}],"parts":[{"name":"statement","prose":"Die Herkunft SOLLTE dokumentiert sein."}]}]}]}}`
	c, res, raw := uploadKatalog(t, ts, "alice", "a5.json", []byte(oscal), false, map[string]string{"typ": "a5"})
	if c != 200 || res.EigeneGefaehrdungen != 2 || res.Anforderungen != 1 {
		t.Fatalf("import: %d %s", c, raw)
	}
	for _, w := range res.Warnungen {
		if strings.Contains(w, "T-01") {
			t.Errorf("own threat reported unknown: %s", w)
		}
	}
	code, body := do(t, ts, "bob", "GET", "/api/v1/gefaehrdungen", "")
	gs := mustJSON[[]Gefaehrdung](t, code, 200, body)
	var t1 *Gefaehrdung
	for i := range gs {
		if gs[i].Kennung == "T-01" {
			t1 = &gs[i]
		}
	}
	if t1 == nil || t1.Titel != "Datenvergiftung" || t1.Quelle != "A5 Test" || t1.Anforderungen != 1 || t1.Text == "" {
		t.Fatalf("threat from catalog: %+v", t1)
	}
	// Threat lists are not offered as requirement catalogs.
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	n := 0
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if strings.HasPrefix(k.Titel, "Gefährdungen – A5 Test") {
			n++
		}
	}
	t.Logf("threat list visible in catalog listing: %d", n)
	if c, b := do(t, ts, "alice", "DELETE", "/api/v1/kataloge/"+res.Katalog.ID.String(), ""); c != 204 {
		t.Fatalf("delete: %d %s", c, b)
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/gefaehrdungen", "")
	for _, g := range mustJSON[[]Gefaehrdung](t, code, 200, body) {
		if g.Kennung == "T-01" || g.Kennung == "T-02" {
			t.Errorf("threat survived deletion of its catalog: %+v", g)
		}
	}
}
