package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

const testVNA = `<?xml version="1.0" encoding="UTF-8"?>
<syncRequest xmlns="http://www.sernet.de/sync/sync" sourceId="1"><syncData xmlns="http://www.sernet.de/sync/data">
 <syncObject><syncAttribute><name>bp_itnetwork_name</name><value>Importverbund</value></syncAttribute>
  <extId>IV</extId><extObjectType>bp_itnetwork</extObjectType>
  <children><syncAttribute><name>bp_requirement_group_id</name><value>ISMS.1</value></syncAttribute><extId>RG0</extId><extObjectType>bp_requirement_group</extObjectType>
   <children><syncAttribute><name>bp_requirement_id</name><value>ISMS.1.A1</value></syncAttribute>
    <syncAttribute><name>bp_requirement_implementation_status</name><value>bp_requirement_implementation_status_yes</value></syncAttribute>
    <syncAttribute><name>bp_requirement_implementation_desc</name><value>Leitlinie unterschrieben</value></syncAttribute>
    <extId>R0</extId><extObjectType>bp_requirement</extObjectType></children></children>
  <children><extId>GPG</extId><extObjectType>bp_businessprocess_group</extObjectType>
   <children><syncAttribute><name>bp_businessprocess_name</name><value>Vertrieb</value></syncAttribute>
    <syncAttribute><name>bp_businessprocess_abbr</name><value>GP1</value></syncAttribute>
    <syncAttribute><name>bp_businessprocess_value_method_confidentiality</name><value>0</value></syncAttribute>
    <syncAttribute><name>bp_businessprocess_value_confidentiality</name><value>3</value></syncAttribute>
    <syncAttribute><name>bp_businessprocess_value_comment_c</name><value>Kundendaten</value></syncAttribute>
    <extId>GP</extId><extObjectType>bp_businessprocess</extObjectType>
    <children><extId>RGX</extId><extObjectType>bp_requirement_group</extObjectType>
     <children><syncAttribute><name>bp_requirement_id</name><value>APP.1.1.A2</value></syncAttribute>
      <syncAttribute><name>bp_requirement_implementation_status</name><value>bp_requirement_implementation_status_partially</value></syncAttribute>
      <extId>RX</extId><extObjectType>bp_requirement</extObjectType></children></children></children></children>
  <children><extId>AG</extId><extObjectType>bp_application_group</extObjectType>
   <children><syncAttribute><name>bp_application_name</name><value>Office</value></syncAttribute>
    <extId>APP</extId><extObjectType>bp_application</extObjectType>
    <children><syncAttribute><name>bp_requirement_group_id</name><value>APP.1.1</value></syncAttribute><extId>RG1</extId><extObjectType>bp_requirement_group</extObjectType>
     <children><extId>RG1b</extId><extObjectType>bp_requirement_group</extObjectType>
      <children><syncAttribute><name>bp_requirement_id</name><value>APP.1.1.A2</value></syncAttribute>
       <syncAttribute><name>bp_requirement_implementation_status</name><value>bp_requirement_implementation_status_no</value></syncAttribute>
       <syncAttribute><name>bp_requirement_implementation_by_date</name><value>1792065600000</value></syncAttribute>
       <extId>R1</extId><extObjectType>bp_requirement</extObjectType></children>
      <children><syncAttribute><name>bp_requirement_id</name><value>APP.1.1.A99</value></syncAttribute><extId>R2</extId><extObjectType>bp_requirement</extObjectType></children>
     </children></children>
    <children><extId>TG</extId><extObjectType>bp_threat_group</extObjectType>
     <children><syncAttribute><name>bp_threat_id</name><value>KI-G 0.3 –</value></syncAttribute>
      <syncAttribute><name>bp_threat_name</name><value>Mangelnde Erklärbarkeit</value></syncAttribute>
      <syncAttribute><name>bp_threat_desc</name><value>KI-Ausgaben werden falsch interpretiert.</value></syncAttribute>
      <syncAttribute><name>bp_threat_risk_without_additional_safeguards_frequency</name><value>frequency2</value></syncAttribute>
      <syncAttribute><name>bp_threat_risk_without_additional_safeguards_impact</name><value>impact3</value></syncAttribute>
      <extId>T1</extId><extObjectType>bp_threat</extObjectType></children></children>
   </children></children>
 </syncObject>
 <syncLink><dependant>GP</dependant><dependency>APP</dependency><relationId>rel_bp_businessprocess_bp_application</relationId></syncLink>
</syncData><syncVnaSchemaVersion vnaSchemaVersion="vna-1.2"/></syncRequest>`

func vnaZip(t *testing.T, xml string) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create("verinice.xml")
	_, _ = w.Write([]byte(xml))
	_ = zw.Close()
	return b.Bytes()
}

func upload(t *testing.T, ts *httptest.Server, token string, data []byte, probelauf bool) (int, ImportErgebnis, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("datei", "export.vna")
	_, _ = fw.Write(data)
	_ = mw.Close()
	q := "true"
	if !probelauf {
		q = "false"
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/import/vna?probelauf="+q, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out ImportErgebnis
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out, string(raw)
}

func TestImportVNA(t *testing.T) {
	ts, tdb := newDBServer(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := catalog.ImportBundled(ctx, tdb.OwnerURL, log); err != nil {
		t.Fatal(err)
	}
	if err := catalog.ImportKompendium(ctx, tdb.OwnerURL, strings.NewReader(miniKompendium), log); err != nil {
		t.Fatal(err)
	}
	data := vnaZip(t, testVNA)

	code, pre, raw := upload(t, ts, "alice", data, true)
	if code != 200 || !pre.Probelauf || len(pre.Verbuende) != 1 {
		t.Fatalf("dry run: %d %s", code, raw)
	}
	v := pre.Verbuende[0]
	if v.Objekte["anwendung"] != 1 || v.Objekte["geschaeftsprozess"] != 1 || v.Beziehungen != 1 || v.Anforderungen != 4 || v.AnforderungenZugeordnet != 4 || v.EigeneAnforderungen != 1 || v.EigeneBausteine != 0 || v.Bausteine != 2 {
		t.Errorf("preview: %+v", v)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/verbuende", "")
	if list := mustJSON[[]Verbund](t, code, 200, body); len(list) != 0 {
		t.Fatalf("dry run wrote data: %d verbuende", len(list))
	}

	code, res, raw := upload(t, ts, "alice", data, false)
	if code != 200 || res.Probelauf || res.Verbuende[0].ID == nil {
		t.Fatalf("import: %d %s", code, raw)
	}
	vid := res.Verbuende[0].ID.String()
	// Own threats (e.g. KI from A5) land in a threat list and the risk analysis.
	if res.Verbuende[0].Gefaehrdungen != 1 || res.Verbuende[0].Risiken != 1 {
		t.Errorf("threats: %+v", res.Verbuende[0])
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/gefaehrdungen", "")
	gefunden := false
	for _, g := range mustJSON[[]Gefaehrdung](t, code, 200, body) {
		if g.Kennung == "KI-G 0.3" {
			gefunden = g.Titel == "Mangelnde Erklärbarkeit" && !g.Elementar && g.Risiken == 1 && strings.Contains(g.Quelle, "verinice")
			if !gefunden {
				t.Errorf("KI threat: %+v", g)
			}
		}
	}
	if !gefunden {
		t.Errorf("KI-G 0.3 missing: %s", body)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/risikoanalyse", "")
	if code != 200 || !strings.Contains(string(body), `"KI-G 0.3"`) {
		t.Errorf("risikoanalyse %d: %.600s", code, body)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/schutzbedarf", "")
	var gpHoch, appHoch bool
	for _, o := range mustJSON[[]SchutzbedarfObjekt](t, code, 200, body) {
		if w := o.Werte["vertraulichkeit"]; w.Effektiv != nil && *w.Effektiv == 3 {
			if w.Begruendung == "Kundendaten" {
				gpHoch = true
			} else if w.Methode == "maximum" {
				appHoch = true
			}
		}
	}
	if !gpHoch || !appHoch {
		t.Errorf("schutzbedarf not imported/inherited: gp=%v app=%v", gpHoch, appHoch)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	status := map[string]string{}
	for _, z := range m.Ziele {
		for _, e := range z.Eintraege {
			if e.AusnahmeID == nil {
				status[m.Anforderungen[e.AnforderungID].Kennung] = e.Status
			}
		}
	}
	if status["ISMS.1.A1"] != "ja" || status["APP.1.1.A2"] != "nein" || status["APP.1.1.A99"] != "offen" {
		t.Errorf("umsetzung: %v", status)
	}
	if u, ok := m.Umsetzung["verbund:"+findAnf(m, "ISMS.1.A1")]; !ok || u.Beschreibung != "Leitlinie unterschrieben" {
		t.Errorf("umsetzung detail: %+v", u)
	}
	// Modelled in verinice on the business process, not by Grisma's rules:
	// kept as manual addition.
	if res.Verbuende[0].Hinzugefuegt != 1 {
		t.Errorf("hinzugefuegt: %d", res.Verbuende[0].Hinzugefuegt)
	}
	found := false
	for _, z := range m.Ziele {
		for _, e := range z.Eintraege {
			if z.ZielobjektID != nil && e.AusnahmeID != nil && m.Anforderungen[e.AnforderungID].Kennung == "APP.1.1.A2" && e.Status == "teilweise" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("verinice modelling not kept")
	}
	if len(m.NichtModelliert) != 1 || m.NichtModelliert[0] != "APP.1.2 Webbrowser" {
		t.Errorf("modelling via imported Bausteine: %v", m.NichtModelliert)
	}
	// Audit trail records the import with reason.
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?entityType=zielobjekt", "")
	ev := mustJSON[[]ChangeEvent](t, code, 200, body)
	if len(ev) != 2 || !strings.HasPrefix(ev[0].Reason, "Import aus verinice") {
		t.Errorf("audit: %+v", ev)
	}

	// A second import reuses the own catalog of the first one.
	code, res2, raw := upload(t, ts, "alice", data, false)
	if code != 200 {
		t.Fatalf("second import: %d %s", code, raw)
	}
	v2 := res2.Verbuende[0]
	if v2.EigeneAnforderungen != 0 || len(v2.GenutzteKataloge) != 1 || v2.AnforderungenZugeordnet != 4 {
		t.Errorf("reuse: eigene=%d genutzt=%v zugeordnet=%d", v2.EigeneAnforderungen, v2.GenutzteKataloge, v2.AnforderungenZugeordnet)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+v2.ID.String()+"/modellierung", "")
	m2 := mustJSON[ModellierungResponse](t, code, 200, body)
	found99 := false
	for _, z := range m2.Ziele {
		for _, e := range z.Eintraege {
			found99 = found99 || m2.Anforderungen[e.AnforderungID].Kennung == "APP.1.1.A99"
		}
	}
	if !found99 || len(m2.Kataloge) != 2 {
		t.Errorf("reused catalog not modelled: kataloge=%d a99=%v", len(m2.Kataloge), found99)
	}

	if c, _, _ := upload(t, ts, "bob", data, true); c != 403 {
		t.Errorf("reader import: %d", c)
	}
	if c, _, _ := upload(t, ts, "alice", []byte("kein zip"), true); c != 422 {
		t.Errorf("invalid file: %d", c)
	}

	// Full import of a real export if available (not part of the repository).
	if vnaPath, kompPath := os.Getenv("GRC_VNA_SAMPLE"), os.Getenv("GRC_KOMPENDIUM_XML"); vnaPath != "" && kompPath != "" {
		kf, err := os.Open(kompPath)
		if err != nil {
			t.Fatal(err)
		}
		defer kf.Close()
		if err := catalog.ImportKompendium(ctx, tdb.OwnerURL, kf, log); err != nil {
			t.Fatal(err)
		}
		real, _ := os.ReadFile(vnaPath)
		code, res, raw := upload(t, ts, "alice", real, false)
		if code != 200 {
			t.Fatalf("real import: %d %s", code, raw)
		}
		for _, v := range res.Verbuende {
			t.Logf("real: %q objekte=%v beziehungen=%d (verworfen %d) schutzbedarfe=%d bausteine=%d eigene=%d/%d anforderungen=%d zugeordnet=%d status=%v",
				v.Name, v.Objekte, v.Beziehungen, v.BeziehungenVerworfen, v.Schutzbedarfe, v.Bausteine, v.EigeneBausteine, v.EigeneAnforderungen, v.Anforderungen, v.AnforderungenZugeordnet, v.Status)
		}
		for _, w := range res.Warnungen {
			t.Log("warnung:", w)
		}
	}
}

func findAnf(m ModellierungResponse, kennung string) string {
	for id, a := range m.Anforderungen {
		if a.Kennung == kennung {
			return id.String()
		}
	}
	return ""
}

const testVeo = `{"unit":{"name":"U"},"domains":[{"id":"D","name":"IT-Grundschutz"}],"elements":[
 {"id":"S1","type":"scope","name":"Verbund 1","domains":{"D":{"subType":"SCP_InformationDomain"}},"members":[{"id":"A1"}]},
 {"id":"S2","type":"scope","name":"Verbund 2","domains":{"D":{"subType":"SCP_InformationDomain"}},"members":[{"id":"A1"}]},
 {"id":"A1","type":"asset","name":"Office","domains":{"D":{"subType":"AST_Application"}},
  "controlImplementations":[{"control":{"abbreviation":"4 APP.1.1","name":"Office-Produkte"}}],
  "requirementImplementations":[
   {"control":{"abbreviation":"4 APP.1.1.A2","name":"Aktive Inhalte"},"status":"YES"},
   {"control":{"abbreviation":"4 APP.1.1.A77","name":"Neu"},"status":"NO","implementationUntil":"2027-01-31"}]}],
 "risks":[{"scenario":{"abbreviation":"G 0.39","name":"Schadprogramme"},"asset":{"id":"A1"},
  "domains":{"D":{"riskDefinitions":{"GSRA":{"probability":{"effectiveProbability":1},"impactValues":[{"category":"C","effectiveImpact":2}],
   "riskValues":[{"category":"C","riskTreatments":["RISK_TREATMENT_ACCEPTANCE"],"riskTreatmentExplanation":"Leitung trägt"}]}}}}}]}`

func TestImportVeo(t *testing.T) {
	ts, tdb := newDBServer(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := catalog.ImportKompendium(context.Background(), tdb.OwnerURL, strings.NewReader(miniKompendium), log); err != nil {
		t.Fatal(err)
	}
	upl := func(probelauf bool) (int, ImportErgebnis, string) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("datei", "unit.json")
		_, _ = fw.Write([]byte(testVeo))
		_ = mw.Close()
		req, _ := http.NewRequest("POST", ts.URL+"/api/v1/import/veo?probelauf="+map[bool]string{true: "true", false: "false"}[probelauf], &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer alice")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		var out ImportErgebnis
		_ = json.Unmarshal(raw, &out)
		return res.StatusCode, out, string(raw)
	}
	code, res, raw := upl(false)
	if code != 200 || len(res.Verbuende) != 2 {
		t.Fatalf("veo import: %d %s", code, raw)
	}
	v1, v2 := res.Verbuende[0], res.Verbuende[1]
	if v1.EigeneAnforderungen != 1 || v2.EigeneAnforderungen != 0 || len(v2.GenutzteKataloge) != 1 || v1.Risiken != 1 || v1.Status["ja"] != 1 {
		t.Errorf("verbuende: %+v | %+v", v1, v2)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+v1.ID.String()+"/risikoanalyse", "")
	ra := mustJSON[RisikoanalyseResponse](t, code, 200, body)
	found := false
	for _, o := range ra.Objekte {
		for _, g := range o.Gefaehrdungen {
			if g.Kennung == "G 0.39" && g.Risiko != nil && g.Risiko.Behandlung == "akzeptanz" && g.Risiko.Begruendung == "Leitung trägt" {
				found = true
			}
		}
	}
	if !found {
		t.Error("risk not imported")
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?entityType=zielobjekt", "")
	if ev := mustJSON[[]ChangeEvent](t, code, 200, body); len(ev) == 0 || !strings.HasPrefix(ev[0].Reason, "Import aus verinice.veo") {
		t.Errorf("audit reason: %+v", ev)
	}
}
