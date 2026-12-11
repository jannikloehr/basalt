package veo

import (
	"os"
	"path/filepath"
	"testing"
)

const beispiel = `{
 "unit": {"name": "Testunit"},
 "domains": [{"id": "D1", "name": "IT-Grundschutz"}],
 "elements": [
  {"id": "S1", "type": "scope", "name": "Verbund A", "domains": {"D1": {"subType": "SCP_InformationDomain"}},
   "members": [{"targetUri": "/veo/processes/P1"}, {"targetUri": "/veo/assets/A1"}, {"targetUri": "/veo/assets/X1"}],
   "controlImplementations": [{"control": {"abbreviation": "1 ISMS.1", "name": "Sicherheitsmanagement"}}],
   "requirementImplementations": [{"control": {"abbreviation": "1 ISMS.1.A1", "name": "Übernahme der Gesamtverantwortung"}, "status": "YES"}]},
  {"id": "P1", "type": "process", "name": "Vertrieb", "abbreviation": "GP1",
   "domains": {"D1": {"subType": "PRO_BusinessProcess", "riskValues": {"GSRA": {"potentialImpacts": {"C": 1}, "potentialImpactExplanations": {"C": "Kundendaten"}}},
     "links": {"process_application": [{"target": {"targetUri": "/veo/assets/A1"}}]}}}},
  {"id": "A1", "type": "asset", "name": "CRM", "domains": {"D1": {"subType": "AST_Application"}},
   "controlImplementations": [{"control": {"abbreviation": "4 APP.1.1", "name": "Office-Produkte"}}],
   "requirementImplementations": [{"control": {"id": "C2", "abbreviation": "4 APP.1.1.A2", "name": "Aktive Inhalte"}, "status": "PARTIAL", "implementationUntil": "2027-03-01"}]},
  {"id": "X1", "type": "asset", "name": "Unbekannt", "domains": {"D1": {"subType": "AST_Spaceship"}}},
  {"id": "C2", "type": "control", "name": "Aktive Inhalte", "domains": {"D1": {"subType": "CTL_Requirement",
   "customAspects": {"control_bpInformation": {"control_bpInformation_protectionApproach": "control_bpInformation_protectionApproach_basic"},
                     "control_bpCompendium": {"control_bpCompendium_content": "<p>Aktive Inhalte SOLLTEN &amp; MUSS.</p>"}}}}}
 ],
 "risks": [{"scenario": {"abbreviation": "G 0.39", "name": "Schadprogramme"}, "asset": {"targetUri": "/veo/assets/A1"},
   "domains": {"D1": {"riskDefinitions": {"GSRA": {"probability": {"effectiveProbability": 2}, "impactValues": [{"category": "C", "effectiveImpact": 1}],
     "riskValues": [{"category": "C", "riskTreatments": ["RISK_TREATMENT_REDUCTION"]}]}}}}}]
}`

func TestBuildPlan(t *testing.T) {
	d, err := Read([]byte(beispiel))
	if err != nil {
		t.Fatal(err)
	}
	p := BuildPlan(d)
	if len(p.Verbuende) != 1 {
		t.Fatalf("verbuende: %+v", p)
	}
	v := p.Verbuende[0]
	if v.Name != "Verbund A" || len(v.Objekte) != 2 || len(v.Beziehungen) != 1 || v.Beziehungen[0].Typ != "nutzt" {
		t.Fatalf("verbund: %+v", v)
	}
	if len(v.Bausteine) != 1 || v.Bausteine[0].Kennung != "ISMS.1" || len(v.Umsetzung) != 1 || v.Umsetzung[0].Status != "ja" {
		t.Errorf("verbund level: %+v %+v", v.Bausteine, v.Umsetzung)
	}
	gp, app := v.Objekte[0], v.Objekte[1]
	if s := gp.Schutzbedarf["vertraulichkeit"]; s.Wert == nil || *s.Wert != 3 || s.Begruendung != "Kundendaten" {
		t.Errorf("schutzbedarf: %+v", gp.Schutzbedarf)
	}
	u := app.Umsetzung[0]
	if app.Bausteine[0].Kennung != "APP.1.1" || u.Kennung != "APP.1.1.A2" || u.Status != "teilweise" || u.Kategorie != "B" ||
		u.Baustein != "APP.1.1" || u.Text != "Aktive Inhalte SOLLTEN & MUSS." || u.Termin == nil || *u.Termin != "2027-03-01" {
		t.Errorf("umsetzung: %+v", u)
	}
	if len(v.Risiken) != 1 || v.Risiken[0].Gefaehrdung != "G 0.39" || *v.Risiken[0].Haeufigkeit != 3 || *v.Risiken[0].Auswirkung != 2 || v.Risiken[0].Behandlung != "reduktion" {
		t.Errorf("risiken: %+v", v.Risiken)
	}
	if len(p.Warnungen) != 1 {
		t.Errorf("warnungen: %v", p.Warnungen)
	}
}

// Real export (not in the repository): GRC_SAMPLES_DIR/veo/x/*.json
func TestBuildPlanReal(t *testing.T) {
	dir := os.Getenv("GRC_SAMPLES_DIR")
	if dir == "" {
		t.Skip("GRC_SAMPLES_DIR not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "veo", "x", "*.json"))
	if len(files) == 0 {
		t.Skip("no veo sample")
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	d, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	p := BuildPlan(d)
	for _, v := range p.Verbuende {
		anf, bs := len(v.Umsetzung), len(v.Bausteine)
		for _, o := range v.Objekte {
			anf += len(o.Umsetzung)
			bs += len(o.Bausteine)
		}
		t.Logf("%q: %d Objekte, %d Beziehungen, %d Bausteine, %d Anforderungen, %d Risiken", v.Name, len(v.Objekte), len(v.Beziehungen), bs, anf, len(v.Risiken))
	}
	t.Logf("Warnungen: %v", p.Warnungen)
}
