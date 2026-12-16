package vna

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"
)

// Minimal archive mirroring the structure of a real modernized-Grundschutz
// export: Informationsverbund → group → application → modeled Baustein → requirement.
const sampleXML = `<?xml version="1.0" encoding="UTF-8"?>
<syncRequest xmlns="http://www.sernet.de/sync/sync" xmlns:data="http://www.sernet.de/sync/data"
             xmlns:map="http://www.sernet.de/sync/mapping" sourceId="4711">
  <syncData xmlns="http://www.sernet.de/sync/data">
    <syncObject>
      <syncAttribute><name>bp_itnetwork_name</name><value>Testverbund</value></syncAttribute>
      <extId>IV-1</extId><extObjectType>bp_itnetwork</extObjectType>
      <children>
        <extId>AG-1</extId><extObjectType>bp_application_group</extObjectType>
        <children>
          <syncAttribute><name>bp_application_name</name><value>KI-Assistent</value></syncAttribute>
          <syncAttribute><name>bp_application_value_confidentiality</name><value>1</value></syncAttribute>
          <syncAttribute><name>bp_application_tag</name><value>KI</value><value>Pilot</value></syncAttribute>
          <extId>A-1</extId><extObjectType>bp_application</extObjectType>
          <children>
            <syncAttribute><name>bp_requirement_group_id</name><value>APP.1.1</value></syncAttribute>
            <extId>RG-1</extId><extObjectType>bp_requirement_group</extObjectType>
            <children>
              <syncAttribute><name>bp_requirement_id</name><value>APP.1.1.A2</value></syncAttribute>
              <syncAttribute><name>bp_requirement_implementation_status</name><value>bp_requirement_implementation_status_partially</value></syncAttribute>
              <extId>R-1</extId><extObjectType>bp_requirement</extObjectType>
            </children>
          </children>
          <children>
            <extId>TG-1</extId><extObjectType>bp_threat_group</extObjectType>
            <children>
              <syncAttribute><name>bp_threat_id</name><value>KI-G 0.3</value></syncAttribute>
              <syncAttribute><name>bp_threat_name</name><value>Mangelnde Erklärbarkeit</value></syncAttribute>
              <syncAttribute><name>bp_threat_desc</name><value>KI-Ausgaben werden falsch interpretiert.</value></syncAttribute>
              <extId>T-1</extId><extObjectType>bp_threat</extObjectType>
            </children>
            <children>
              <syncAttribute><name>bp_threat_id</name><value>KI-G.03 –</value></syncAttribute>
              <syncAttribute><name>bp_threat_name</name><value>Direkte Prompt Injection</value></syncAttribute>
              <syncAttribute><name>bp_threat_objectbrowser_content</name><value>&lt;h1&gt;KI-G.03&lt;/h1&gt;&lt;p&gt;Angreifer &amp;amp; Co.&lt;/p&gt;</value></syncAttribute>
              <syncAttribute><name>bp_threat_risk_without_additional_safeguards_frequency</name><value>frequency3</value></syncAttribute>
              <syncAttribute><name>bp_threat_risk_without_additional_safeguards_impact</name><value>impact4</value></syncAttribute>
              <syncAttribute><name>bp_threat_risk_with_additional_safeguards_frequency</name><value>frequency1</value></syncAttribute>
              <syncAttribute><name>bp_threat_risk_treatment_option</name><value>bp_threat_risk_treatment_option_risk_acceptance</value></syncAttribute>
              <extId>T-2</extId><extObjectType>bp_threat</extObjectType>
            </children>
            <children>
              <syncAttribute><name>bp_threat_id</name><value>G 0.18 –</value></syncAttribute>
              <syncAttribute><name>bp_threat_name</name><value>Fehlplanung</value></syncAttribute>
              <extId>T-3</extId><extObjectType>bp_threat</extObjectType>
            </children>
          </children>
          <file><syncAttribute><name>attachment_name</name><value>Konzept.pdf</value></syncAttribute>
            <extId>F-1</extId><file>files/F-1_Konzept.pdf</file></file>
        </children>
      </children>
    </syncObject>
    <syncLink><dependant>R-1</dependant><dependency>A-1</dependency><relationId>rel_bp_requirement_bp_application</relationId></syncLink>
    <syncLink><dependant>R-1</dependant><dependency>MISSING</dependency><relationId>rel_x</relationId></syncLink>
  </syncData>
  <syncMapping xmlns="http://www.sernet.de/sync/mapping">
    <mapObjectType extId="bp_application" intId="bp_application"/>
  </syncMapping>
  <syncVnaSchemaVersion vnaSchemaVersion="vna-1.2"><compatibleVersions>vna-1.2</compatibleVersions></syncVnaSchemaVersion>
</syncRequest>`

func buildZip(t *testing.T, entries map[string]string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(content))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

func TestRead(t *testing.T) {
	zr := buildZip(t, map[string]string{
		"verinice.xml":          sampleXML,
		"files/F-1_Konzept.pdf": "%PDF-1.4",
		"readme.txt":            "x",
	})
	a, err := Read(zr, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	if a.SchemaVersion != "vna-1.2" || a.SourceID != "4711" {
		t.Errorf("header: %q %q", a.SchemaVersion, a.SourceID)
	}
	if len(a.Roots) != 1 || a.Roots[0].Attr("bp_itnetwork_name") != "Testverbund" {
		t.Fatalf("roots: %+v", a.Roots)
	}
	app := a.Roots[0].Children[0].Children[0]
	if app.Type != "bp_application" || app.Attr("bp_application_value_confidentiality") != "1" {
		t.Errorf("application: %+v", app)
	}
	if got := app.Attrs["bp_application_tag"]; len(got) != 2 {
		t.Errorf("multi-valued attr: %v", got)
	}
	if len(app.Files) != 1 || app.Files[0].Path != "files/F-1_Konzept.pdf" {
		t.Errorf("file refs: %+v", app.Files)
	}
	if _, ok := a.Files["F-1_Konzept.pdf"]; !ok {
		t.Errorf("attachment not indexed: %v", a.Files)
	}
	if a.TypeMapping["bp_application"] != "bp_application" {
		t.Errorf("mapping: %v", a.TypeMapping)
	}

	s := a.Stats()
	if s.Objects != 9 || s.MaxDepth != 4 || s.DanglingLinks != 1 {
		t.Errorf("stats: objects=%d depth=%d dangling=%d", s.Objects, s.MaxDepth, s.DanglingLinks)
	}
	if s.LinkTypes[[3]string{"bp_requirement", "rel_bp_requirement_bp_application", "bp_application"}] != 1 {
		t.Errorf("link types: %v", s.LinkTypes)
	}
}

func TestReadRejects(t *testing.T) {
	tests := []struct {
		name    string
		entries map[string]string
		lim     Limits
		wantErr string
	}{
		{"missing xml", map[string]string{"readme.txt": "x"}, DefaultLimits, "verinice.xml not found"},
		{"zip slip", map[string]string{"verinice.xml": sampleXML, "../evil": "x"}, DefaultLimits, "unsafe path"},
		{"xml too large", map[string]string{"verinice.xml": sampleXML}, func() Limits { l := DefaultLimits; l.MaxXMLBytes = 100; return l }(), "size limit"},
		{"too deep", map[string]string{"verinice.xml": sampleXML}, func() Limits { l := DefaultLimits; l.MaxObjectDepth = 2; return l }(), "deeper than"},
		{"broken xml", map[string]string{"verinice.xml": "<syncRequest><syncData>"}, DefaultLimits, "parse"},
		{"object without type", map[string]string{"verinice.xml": `<syncRequest><syncData><syncObject><extId>x</extId></syncObject></syncData></syncRequest>`}, DefaultLimits, "without extId"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Read(buildZip(t, tt.entries), tt.lim)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestBuildPlan(t *testing.T) {
	a, err := Read(buildZip(t, map[string]string{"verinice.xml": sampleXML}), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	p := BuildPlan(a)
	if len(p.Verbuende) != 1 {
		t.Fatalf("verbuende: %+v", p)
	}
	v := p.Verbuende[0]
	if v.Name != "Testverbund" || len(v.Objekte) != 1 {
		t.Fatalf("verbund: %+v", v)
	}
	o := v.Objekte[0]
	if o.Typ != "anwendung" || o.Name != "KI-Assistent" {
		t.Errorf("objekt: %+v", o)
	}
	// value_method absent → default for applications is inheritance (maximum).
	if o.Schutzbedarf["vertraulichkeit"].Methode != "maximum" {
		t.Errorf("schutzbedarf: %+v", o.Schutzbedarf)
	}
	if len(o.Bausteine) != 1 || o.Bausteine[0].Kennung != "APP.1.1" {
		t.Errorf("bausteine: %v", o.Bausteine)
	}
	// Own threats become definitions; every own threat and every assessed
	// one goes into the risk analysis, unassessed elementary ones do not.
	if len(v.Gefaehrdungen) != 2 || v.Gefaehrdungen[0].Kennung != "KI-G 0.3" || v.Gefaehrdungen[1].Kennung != "KI-G.03" ||
		v.Gefaehrdungen[1].Text != "KI-G.03\n\nAngreifer & Co." {
		t.Errorf("gefaehrdungen: %+v", v.Gefaehrdungen)
	}
	if len(v.Risiken) != 2 || v.Risiken[0].ObjektExtID != "A-1" || v.Risiken[0].Haeufigkeit != nil {
		t.Fatalf("risiken: %+v", v.Risiken)
	}
	r := v.Risiken[1]
	// Acceptance without justification: no justification is invented, the
	// risk stays open with a note.
	if r.Gefaehrdung != "KI-G.03" || *r.Haeufigkeit != 3 || *r.Auswirkung != 4 || *r.HaeufigkeitRest != 1 || r.AuswirkungRest != nil ||
		r.Behandlung != "offen" || !strings.Contains(r.Begruendung, "ohne Begründung") {
		t.Errorf("risiko: %+v", r)
	}
	if len(o.Umsetzung) != 1 || o.Umsetzung[0].Kennung != "APP.1.1.A2" || o.Umsetzung[0].Status != "teilweise" || o.Umsetzung[0].Baustein != "APP.1.1" {
		t.Errorf("umsetzung: %+v", o.Umsetzung)
	}
}

// The real export of the user (not part of the repository).
func TestBuildPlanRealFile(t *testing.T) {
	path := os.Getenv("GRC_VNA_SAMPLE")
	if path == "" {
		t.Skip("GRC_VNA_SAMPLE not set")
	}
	a, closer, err := Open(path, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	p := BuildPlan(a)
	for _, v := range p.Verbuende {
		bs := len(v.Bausteine)
		for _, o := range v.Objekte {
			bs += len(o.Bausteine)
		}
		ohne := 0
		for _, u := range v.Umsetzung {
			if u.Baustein == "" {
				ohne++
			}
		}
		for _, o := range v.Objekte {
			for _, u := range o.Umsetzung {
				if u.Baustein == "" {
					ohne++
				}
			}
		}
		t.Logf("Verbund %q: %d Objekte, %d Beziehungen, %d Anforderungen (%d ohne Baustein), %d Bausteine, Statistik %v", v.Name, len(v.Objekte), len(v.Beziehungen), v.Statistik["anforderungen"], ohne, bs, v.Statistik)
	}
	for _, w := range p.Warnungen {
		t.Log("Warnung:", w)
	}
	if len(p.Verbuende) != 1 || p.Verbuende[0].Statistik["anforderungen"] < 600 {
		t.Errorf("unexpected plan")
	}
}

func TestVorgehensweiseAus(t *testing.T) {
	for q, want := range map[string]string{"bp_itnetwork_qualifier_basic": "basis", "bp_itnetwork_qualifier_standard": "standard",
		"bp_itnetwork_qualifier_core": "kern", "": ""} {
		if got := vorgehensweiseAus(q); got != want {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
}

// User-defined catalogs nest requirement groups (catalog → chapter →
// Baustein); the Baustein is the group that holds the requirements.
func TestBuildPlanVerschachtelteGruppen(t *testing.T) {
	gruppe := func(id, name, inhalt string) string {
		a := ""
		if id != "" {
			a = `<syncAttribute><name>bp_requirement_group_id</name><value>` + id + `</value></syncAttribute>`
		}
		return `<children>` + a + `<syncAttribute><name>bp_requirement_group_name</name><value>` + name + `</value></syncAttribute>
			<extId>G-` + id + name + `</extId><extObjectType>bp_requirement_group</extObjectType>` + inhalt + `</children>`
	}
	anf := func(id string) string {
		return `<children><syncAttribute><name>bp_requirement_id</name><value>` + id + `</value></syncAttribute>
			<extId>R-` + id + `</extId><extObjectType>bp_requirement</extObjectType></children>`
	}
	xml := `<?xml version="1.0" encoding="UTF-8"?>
<syncRequest xmlns="http://www.sernet.de/sync/sync" sourceId="1">
  <syncData xmlns="http://www.sernet.de/sync/data">
    <syncObject>
      <syncAttribute><name>bp_itnetwork_name</name><value>V</value></syncAttribute>
      <extId>IV</extId><extObjectType>bp_itnetwork</extObjectType>
      <children><extId>AG</extId><extObjectType>bp_application_group</extObjectType>
        <children>
          <syncAttribute><name>bp_application_name</name><value>KI</value></syncAttribute>
          <extId>A</extId><extObjectType>bp_application</extObjectType>` +
		gruppe("", "AI Audit (A5)",
			gruppe("A5.bd.2", "GCS",
				gruppe("A5.bd.2.1", "GCS.1 Scoping", anf("A5.bd.2.1.1")+anf("A5.bd.2.1.2"))+
					gruppe("A5.bd.2.2", "GCS.2 Rollen", anf("A5.bd.2.2.1")))) +
		gruppe("KIKK.2.4", "Anpassung", anf("KIKK.2.4.1-1")+gruppe("KIKK.2.4.1", "Prompts", anf("KIKK.2.4.1.1"))) +
		gruppe("", "ohne Kennung", anf("X.1")) + `
        </children>
      </children>` + gruppe("ZTNA.bd.1.2", "Gerät", anf("GS-ZTNA-1")) + `
    </syncObject>
  </syncData>
  <syncMapping xmlns="http://www.sernet.de/sync/mapping"/>
  <syncVnaSchemaVersion vnaSchemaVersion="vna-1.2"><compatibleVersions>vna-1.2</compatibleVersions></syncVnaSchemaVersion>
</syncRequest>`
	a, err := Read(buildZip(t, map[string]string{"verinice.xml": xml}), DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	v := BuildPlan(a).Verbuende[0]
	o := v.Objekte[0]
	var bs []string
	for _, b := range o.Bausteine {
		bs = append(bs, b.Kennung+" "+b.Titel)
	}
	if strings.Join(bs, "|") != "A5.bd.2.1 GCS.1 Scoping|A5.bd.2.2 GCS.2 Rollen|KIKK.2.4 Anpassung|KIKK.2.4.1 Prompts" {
		t.Errorf("bausteine: %q", bs)
	}
	zu := map[string]string{}
	for _, u := range o.Umsetzung {
		zu[u.Kennung] = u.Baustein
	}
	want := map[string]string{"A5.bd.2.1.1": "A5.bd.2.1", "A5.bd.2.1.2": "A5.bd.2.1", "A5.bd.2.2.1": "A5.bd.2.2",
		"KIKK.2.4.1-1": "KIKK.2.4", "KIKK.2.4.1.1": "KIKK.2.4.1", "X.1": ""}
	for k, w := range want {
		if zu[k] != w {
			t.Errorf("%s: Baustein %q, want %q", k, zu[k], w)
		}
	}
	if len(v.Bausteine) != 1 || v.Bausteine[0].Kennung != "ZTNA.bd.1.2" || len(v.Umsetzung) != 1 || v.Umsetzung[0].Baustein != "ZTNA.bd.1.2" {
		t.Errorf("verbund: %+v %+v", v.Bausteine, v.Umsetzung)
	}
}
