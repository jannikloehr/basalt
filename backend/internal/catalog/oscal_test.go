package catalog

import (
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/catalogs"
)

const sampleCatalog = `{"catalog":{"uuid":"11111111-1111-1111-1111-111111111111",
 "metadata":{"title":"Testkatalog","version":"2026-1","last-modified":"2026-12-01T00:00:00Z"},
 "groups":[{"id":"GC","title":"Governance","groups":[{"id":"GC.1","title":"ISMS","controls":[
   {"id":"GC.1.1","class":"x","title":"ISMS errichten",
    "params":[{"id":"gc.1.1-prm1","label":"einem Standard","values":["BSI Grundschutz++"]},{"id":"gc.1.1-prm2","label":"Rollen"}],
    "props":[{"name":"sec_level","value":"normal-SdT"},{"name":"effort_level","value":"3"},
             {"name":"confidentiality","value":"2"},{"name":"availability","value":"0"},
             {"name":"threats","value":"G 0.18, G 0.36"},{"name":"tags","value":"Lieferketten, Cryptography"}],
    "parts":[{"name":"statement","prose":"Es MUSS nach {{ insert: param, gc.1.1-prm1 }} für {{ insert: param, gc.1.1-prm2 }} gearbeitet werden.",
              "props":[{"name":"modal_verb","value":"MUSS"},{"name":"target_object_categories","value":"IT-Systeme, Anwendungen"},
                       {"name":"documentation","value":"ISMS-Regelwerk"},{"name":"action_word","value":"verankern"}]},
             {"name":"guidance","prose":"Hinweis."}],
    "controls":[{"id":"GC.1.1.1","title":"Unteranforderung","parts":[{"name":"statement","prose":"Kind"}]}]}
 ]}]}]}}`

func TestParseCatalog(t *testing.T) {
	c, err := ParseCatalog(strings.NewReader(sampleCatalog))
	if err != nil {
		t.Fatal(err)
	}
	if c.Title != "Testkatalog" || c.Version != "2026-1" || c.Requirements != 2 {
		t.Fatalf("catalog: %+v", c)
	}
	r := c.Groups[0].Groups[0].Controls[0]
	if r.Text != "Es MUSS nach BSI Grundschutz++ für Rollen gearbeitet werden." {
		t.Errorf("param substitution: %q", r.Text)
	}
	if r.Modalverb != "MUSS" || r.Sicherheitsniveau != "normal-SdT" || r.Aufwand == nil || *r.Aufwand != 3 {
		t.Errorf("props: %+v", r)
	}
	if r.Relevanz["vertraulichkeit"] != 2 || r.Relevanz["verfuegbarkeit"] != 0 {
		t.Errorf("relevanz: %v", r.Relevanz)
	}
	if len(r.Gefaehrdungen) != 2 || r.Gefaehrdungen[1] != "G 0.36" || len(r.ZielobjektKategorien) != 2 || len(r.Tags) != 2 {
		t.Errorf("lists: %v %v %v", r.Gefaehrdungen, r.ZielobjektKategorien, r.Tags)
	}
	if r.Dokumentation != "ISMS-Regelwerk" || r.Props["statement.action_word"] != "verankern" || r.Erlaeuterung != "Hinweis." {
		t.Errorf("statement props: %+v", r)
	}
	if len(r.Children) != 1 || r.Children[0].Kennung != "GC.1.1.1" {
		t.Errorf("children: %+v", r.Children)
	}
	if _, err := ParseCatalog(strings.NewReader(`{"foo":1}`)); err == nil {
		t.Error("non-OSCAL input accepted")
	}
}

// The bundled BSI data must stay parseable (guards against format changes on update).
func TestBundledData(t *testing.T) {
	f, err := catalogs.FS.Open("bsi/grundschutz-plus-plus.catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := ParseCatalog(f)
	if err != nil {
		t.Fatal(err)
	}
	if c.Requirements < 900 {
		t.Errorf("Grundschutz++ has only %d requirements", c.Requirements)
	}
	unresolved := 0
	var walk func(rs []*Requirement)
	walk = func(rs []*Requirement) {
		for _, r := range rs {
			if strings.Contains(r.Text, "{{") {
				unresolved++
			}
			walk(r.Children)
		}
	}
	var wg func(gs []*Group)
	wg = func(gs []*Group) {
		for _, g := range gs {
			walk(g.Controls)
			wg(g.Groups)
		}
	}
	wg(c.Groups)
	if unresolved > 0 {
		t.Errorf("%d requirements with unresolved parameters", unresolved)
	}
	for _, m := range bundledMappings {
		mf, err := catalogs.FS.Open(m.file)
		if err != nil {
			t.Fatal(err)
		}
		_, maps, err := ParseMappings(mf)
		mf.Close()
		if err != nil || len(maps) < 50 {
			t.Errorf("%s: %d mappings, err %v", m.file, len(maps), err)
		}
	}
}
