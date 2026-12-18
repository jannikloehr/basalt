// Package veo maps a verinice.veo unit export (IT-Grundschutz domain) onto
// the import plan shared with the VNA importer. Supported: unit dumps v1
// (links/customAspects at the element) and v2 (per domain).
package veo

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jannikloehr/grisma/backend/internal/importer/vna"
)

// maxGroesse bounds the unpacked JSON (zip bomb); real unit exports are far
// smaller.
const maxGroesse = 128 << 20

type ref struct {
	ID           string `json:"id"`
	TargetURI    string `json:"targetUri"`
	Abbreviation string `json:"abbreviation"`
	Name         string `json:"name"`
	Type         string `json:"type"`
}

// id returns the UUID of a reference (explicit or last segment of targetUri).
func (r ref) id() string {
	if r.ID != "" {
		return r.ID
	}
	if i := strings.LastIndex(r.TargetURI, "/"); i >= 0 {
		return r.TargetURI[i+1:]
	}
	return ""
}

type link struct {
	Target     ref            `json:"target"`
	Attributes map[string]any `json:"attributes"`
}

type domainAssoc struct {
	SubType       string                     `json:"subType"`
	Status        string                     `json:"status"`
	Links         map[string][]link          `json:"links"`
	CustomAspects map[string]json.RawMessage `json:"customAspects"`
	RiskValues    map[string]riskValues      `json:"riskValues"`
}

type riskValues struct {
	PotentialImpacts          map[string]int    `json:"potentialImpacts"`
	PotentialImpactsEffective map[string]int    `json:"potentialImpactsEffective"`
	PotentialImpactReasons    map[string]string `json:"potentialImpactReasons"`
	PotentialImpactExpl       map[string]string `json:"potentialImpactExplanations"`
}

type controlImpl struct {
	Control     ref    `json:"control"`
	Description string `json:"description"`
}

type requirementImpl struct {
	Control                 ref    `json:"control"`
	Status                  string `json:"status"`
	ImplementationStatement string `json:"implementationStatement"`
	ImplementationUntil     string `json:"implementationUntil"`
}

type element struct {
	ID                         string                 `json:"id"`
	Type                       string                 `json:"type"`
	Name                       string                 `json:"name"`
	Abbreviation               string                 `json:"abbreviation"`
	Designator                 string                 `json:"designator"`
	Description                string                 `json:"description"`
	Domains                    map[string]domainAssoc `json:"domains"`
	Links                      map[string][]link      `json:"links"` // v1
	Members                    []ref                  `json:"members"`
	Parts                      []ref                  `json:"parts"`
	ControlImplementations     []controlImpl          `json:"controlImplementations"`
	RequirementImplementations []requirementImpl      `json:"requirementImplementations"`
}

type riskDomain struct {
	RiskDefinitions map[string]struct {
		Probability struct {
			EffectiveProbability *int `json:"effectiveProbability"`
		} `json:"probability"`
		ImpactValues []struct {
			Category        string `json:"category"`
			EffectiveImpact *int   `json:"effectiveImpact"`
		} `json:"impactValues"`
		RiskValues []struct {
			Category                 string   `json:"category"`
			ResidualRisk             *int     `json:"residualRisk"`
			RiskTreatments           []string `json:"riskTreatments"`
			RiskTreatmentExplanation string   `json:"riskTreatmentExplanation"`
		} `json:"riskValues"`
	} `json:"riskDefinitions"`
}

type risk struct {
	Scenario ref                   `json:"scenario"`
	Asset    *ref                  `json:"asset"`
	Process  *ref                  `json:"process"`
	Scope    *ref                  `json:"scope"`
	Domains  map[string]riskDomain `json:"domains"`
}

type dump struct {
	Unit struct {
		Name string `json:"name"`
	} `json:"unit"`
	Domains []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"domains"`
	Elements []element `json:"elements"`
	Risks    []risk    `json:"risks"`
}

// Typen maps the subTypes of the IT-Grundschutz domain to Grisma object types.
var Typen = map[string]string{
	"PRO_BusinessProcess": "geschaeftsprozess", "PRO_SpecializedProcedure": "geschaeftsprozess",
	"AST_Information": "information", "AST_Application": "anwendung", "AST_IT-System": "it_system",
	"AST_ICS-System": "ics_system", "AST_IoT-System": "geraet", "AST_Device": "geraet",
	"AST_Network": "netz", "AST_CommunicationLink": "netz", "AST_Room": "raum", "AST_Building": "gebaeude",
	"PER_Person": "person", "SCP_ExternalServiceProvider": "dienstleister",
}

var statusMap = map[string]string{"YES": "ja", "NO": "nein", "PARTIAL": "teilweise", "N_A": "entbehrlich", "UNKNOWN": "offen"}

// "10 INF.12" → "INF.12" (veo prefixes the layer order).
var reKennung = regexp.MustCompile(`^\s*\d+\s+`)

func kennung(abbr string) string { return strings.TrimSpace(reKennung.ReplaceAllString(abbr, "")) }

var reTags = regexp.MustCompile(`<[^>]+>`)

func text(htmlText string) string {
	s := reTags.ReplaceAllString(strings.ReplaceAll(strings.ReplaceAll(htmlText, "</p>", "\n"), "<br>", "\n"), "")
	return strings.TrimSpace(html.UnescapeString(s))
}

// Read accepts the JSON dump or a ZIP containing exactly one JSON file.
func Read(data []byte) (*dump, error) {
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		var found *zip.File
		for _, f := range zr.File {
			if strings.HasSuffix(strings.ToLower(f.Name), ".json") {
				if found != nil {
					return nil, errors.New("veo: das ZIP enthält mehrere JSON-Dateien")
				}
				found = f
			}
		}
		if found == nil {
			return nil, errors.New("veo: keine JSON-Datei im ZIP")
		}
		rc, err := found.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		if data, err = io.ReadAll(io.LimitReader(rc, maxGroesse+1)); err != nil {
			return nil, err
		}
		if len(data) > maxGroesse {
			return nil, errors.New("veo: Export zu groß")
		}
	}
	var d dump
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("veo: kein gültiger Unit-Export: %w", err)
	}
	if len(d.Elements) == 0 {
		return nil, errors.New("veo: der Export enthält keine Elemente")
	}
	return &d, nil
}

// BuildPlan maps the dump of the IT-Grundschutz domain onto an import plan.
func BuildPlan(d *dump) *vna.Plan {
	p := &vna.Plan{Warnungen: []string{}}
	warn := map[string]int{}
	domain := ""
	for _, dm := range d.Domains {
		if strings.Contains(strings.ToLower(dm.Name), "grundschutz") {
			domain = dm.ID
		}
	}
	if domain == "" && len(d.Domains) > 0 {
		domain = d.Domains[0].ID
		warn["Keine IT-Grundschutz-Domäne gefunden – verwendet wird „"+d.Domains[0].Name+"“"]++
	}
	byID := map[string]element{}
	controls := map[string]element{}
	for _, e := range d.Elements {
		byID[e.ID] = e
		if e.Type == "control" {
			controls[e.ID] = e
		}
	}
	assoc := func(e element) domainAssoc { return e.Domains[domain] }
	links := func(e element) map[string][]link {
		if l := assoc(e).Links; len(l) > 0 {
			return l
		}
		return e.Links
	}
	// Information domains: scopes of subtype SCP_InformationDomain.
	var scopes []element
	for _, e := range d.Elements {
		if e.Type == "scope" && assoc(e).SubType == "SCP_InformationDomain" {
			scopes = append(scopes, e)
		}
	}
	if len(scopes) == 0 { // whole unit as one Verbund
		s := element{ID: "unit", Name: firstNonEmpty(d.Unit.Name, "Import aus verinice.veo")}
		for _, e := range d.Elements {
			if _, ok := Typen[assoc(e).SubType]; ok {
				s.Members = append(s.Members, ref{ID: e.ID})
			}
		}
		scopes = []element{s}
	}
	sort.SliceStable(scopes, func(i, j int) bool { return scopes[i].Name < scopes[j].Name })

	umsetzung := func(e element) []vna.PlanUmsetzung {
		var out []vna.PlanUmsetzung
		for _, ri := range e.RequirementImplementations {
			k := kennung(ri.Control.Abbreviation)
			if k == "" {
				warn["Anforderungsumsetzung ohne Kennung übersprungen"]++
				continue
			}
			u := vna.PlanUmsetzung{Kennung: k, Status: statusMap[ri.Status], Beschreibung: strings.TrimSpace(ri.ImplementationStatement),
				Titel: strings.TrimSpace(ri.Control.Name)}
			if u.Status == "" {
				u.Status = "offen"
			}
			if i := strings.LastIndex(k, ".A"); i > 0 {
				u.Baustein = k[:i]
			}
			if c, ok := controls[ri.Control.id()]; ok {
				var info struct {
					Approach string `json:"control_bpInformation_protectionApproach"`
				}
				_ = json.Unmarshal(assoc(c).CustomAspects["control_bpInformation"], &info)
				u.Kategorie = map[string]string{"control_bpInformation_protectionApproach_basic": "B",
					"control_bpInformation_protectionApproach_standard": "S", "control_bpInformation_protectionApproach_high": "H"}[info.Approach]
				var comp struct {
					Content string `json:"control_bpCompendium_content"`
				}
				_ = json.Unmarshal(assoc(c).CustomAspects["control_bpCompendium"], &comp)
				u.Text = text(comp.Content)
			}
			if (u.Status == "nein" || u.Status == "teilweise") && len(ri.ImplementationUntil) >= 10 {
				if t, err := time.Parse(time.DateOnly, ri.ImplementationUntil[:10]); err == nil {
					s := t.Format(time.DateOnly)
					u.Termin = &s
				}
			}
			out = append(out, u)
		}
		return out
	}
	bausteine := func(e element) []vna.PlanBaustein {
		var out []vna.PlanBaustein
		for _, ci := range e.ControlImplementations {
			if k := kennung(ci.Control.Abbreviation); k != "" {
				out = append(out, vna.PlanBaustein{Kennung: k, Titel: strings.TrimSpace(ci.Control.Name)})
			}
		}
		return out
	}
	grundwert := map[string]string{"C": "vertraulichkeit", "I": "integritaet", "A": "verfuegbarkeit"}

	for _, s := range scopes {
		v := vna.PlanVerbund{ExtID: s.ID, Name: s.Name, Beschreibung: s.Description, Objekte: []vna.PlanObjekt{}, Beziehungen: []vna.PlanBeziehung{},
			Bausteine: bausteine(s), Umsetzung: umsetzung(s), Statistik: map[string]int{}}
		typeOf := map[string]string{}
		for _, m := range s.Members {
			e, ok := byID[m.id()]
			if !ok {
				continue
			}
			typ, ok := Typen[assoc(e).SubType]
			if !ok {
				warn["Untertyp "+cmp(assoc(e).SubType, e.Type)+" wird nicht importiert"]++
				continue
			}
			po := vna.PlanObjekt{ExtID: e.ID, Typ: typ, Kuerzel: strings.TrimSpace(e.Abbreviation), Name: e.Name, Beschreibung: text(e.Description),
				Anzahl: 1, Schutzbedarf: map[string]vna.PlanSchutz{}, Bausteine: bausteine(e), Umsetzung: umsetzung(e)}
			if rv, ok := assoc(e).RiskValues["GSRA"]; ok {
				for cat, val := range rv.PotentialImpacts {
					gw, ok := grundwert[cat]
					if !ok {
						continue
					}
					// veo ordinals 0..2 = normal, hoch, sehr hoch (BSI 200-2) → 2..4
					w := min(max(val+2, 1), 4)
					ps := vna.PlanSchutz{Methode: "manuell", Wert: &w, Begruendung: rv.PotentialImpactExpl[cat]}
					switch rv.PotentialImpactReasons[cat] {
					case "impact_reason_cumulative":
						ps.Methode = "kumulation"
					case "impact_reason_distributive":
						ps.Methode = "verteilung"
					}
					po.Schutzbedarf[gw] = ps
					v.Statistik["schutzbedarf"]++
				}
			}
			v.Objekte = append(v.Objekte, po)
			typeOf[e.ID] = typ
			v.Statistik["objekte"]++
		}
		for _, m := range s.Members {
			e, ok := byID[m.id()]
			if !ok || typeOf[e.ID] == "" {
				continue
			}
			for name, ls := range links(e) {
				for _, l := range ls {
					zt, ok := typeOf[l.Target.id()]
					if !ok {
						continue
					}
					bt := vna.BeziehungFuer(name, typeOf[e.ID], zt)
					if bt == "" {
						warn["Link "+name+" wird nicht übernommen"]++
						continue
					}
					v.Beziehungen = append(v.Beziehungen, vna.PlanBeziehung{QuelleExtID: e.ID, ZielExtID: l.Target.id(), Typ: bt})
				}
			}
		}
		for _, r := range d.Risks {
			owner := r.Asset
			if owner == nil {
				owner = r.Process
			}
			if owner == nil {
				owner = r.Scope
			}
			if owner == nil {
				continue
			}
			oid := owner.id()
			if typeOf[oid] == "" && oid != s.ID {
				continue
			}
			pr := vna.PlanRisiko{ObjektExtID: oid, Gefaehrdung: cmp(strings.TrimSpace(r.Scenario.Abbreviation), strings.TrimSpace(r.Scenario.Name)),
				Titel: strings.TrimSpace(r.Scenario.Name), Behandlung: "offen"}
			if oid == s.ID {
				pr.ObjektExtID = ""
			}
			if rd, ok := r.Domains[domain].RiskDefinitions["GSRA"]; ok {
				if p := rd.Probability.EffectiveProbability; p != nil {
					h := min(max(*p+1, 1), 4)
					pr.Haeufigkeit = &h
				}
				for _, iv := range rd.ImpactValues {
					if iv.EffectiveImpact != nil {
						a := min(max(*iv.EffectiveImpact+1, 1), 4)
						if pr.Auswirkung == nil || a > *pr.Auswirkung {
							pr.Auswirkung = &a
						}
					}
				}
				for _, rv := range rd.RiskValues {
					for _, t := range rv.RiskTreatments {
						pr.Behandlung = map[string]string{"RISK_TREATMENT_REDUCTION": "reduktion", "RISK_TREATMENT_AVOIDANCE": "vermeidung",
							"RISK_TREATMENT_TRANSFER": "transfer", "RISK_TREATMENT_ACCEPTANCE": "akzeptanz"}[t]
					}
					if rv.RiskTreatmentExplanation != "" {
						pr.Begruendung = rv.RiskTreatmentExplanation
					}
				}
				if pr.Behandlung == "" {
					pr.Behandlung = "offen"
				}
				if (pr.Behandlung == "akzeptanz" || pr.Behandlung == "transfer") && pr.Begruendung == "" {
					pr.Begruendung = "Aus verinice.veo übernommen."
				}
			}
			v.Risiken = append(v.Risiken, pr)
			v.Statistik["risiken"]++
		}
		p.Verbuende = append(p.Verbuende, v)
	}
	for w, n := range warn {
		if n > 1 {
			w = fmt.Sprintf("%s (%d×)", w, n)
		}
		p.Warnungen = append(p.Warnungen, w)
	}
	sort.Strings(p.Warnungen)
	return p
}

func cmp(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func firstNonEmpty(a, b string) string { return cmp(a, b) }
