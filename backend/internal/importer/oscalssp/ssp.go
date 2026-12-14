// Package oscalssp maps an OSCAL System Security Plan (JSON, 1.x) onto the
// import plan shared with the VNA and veo importers: components become target
// objects, the "this-system" component the Verbund level, implemented
// requirements the implementation status per component.
package oscalssp

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jannikloehr/basalt/backend/internal/importer/vna"
)

type prop struct {
	Name  string `json:"name"`
	NS    string `json:"ns"`
	Value string `json:"value"`
}

type doc struct {
	SSP struct {
		Metadata struct {
			Title string `json:"title"`
		} `json:"metadata"`
		SystemCharacteristics struct {
			SystemName  string `json:"system-name"`
			Description string `json:"description"`
		} `json:"system-characteristics"`
		SystemImplementation struct {
			Components []struct {
				UUID        string `json:"uuid"`
				Type        string `json:"type"`
				Title       string `json:"title"`
				Description string `json:"description"`
				Props       []prop `json:"props"`
			} `json:"components"`
		} `json:"system-implementation"`
		ControlImplementation struct {
			ImplementedRequirements []struct {
				ControlID    string `json:"control-id"`
				ByComponents []struct {
					ComponentUUID        string `json:"component-uuid"`
					Description          string `json:"description"`
					Props                []prop `json:"props"`
					ImplementationStatus *struct {
						State string `json:"state"`
					} `json:"implementation-status"`
				} `json:"by-components"`
			} `json:"implemented-requirements"`
		} `json:"control-implementation"`
	} `json:"system-security-plan"`
}

// Component types → Basalt object types (a Basalt prop takes precedence).
var typen = map[string]string{
	"software": "anwendung", "hardware": "it_system", "network": "netz", "service": "dienstleister",
	"physical": "raum", "process-procedure": "geschaeftsprozess", "system": "information", "interconnection": "netz",
}

var status = map[string]string{"implemented": "ja", "partial": "teilweise", "planned": "nein", "not-applicable": "entbehrlich", "alternative": "teilweise"}

func propVal(ps []prop, name string) string {
	for _, p := range ps {
		if p.Name == name {
			return p.Value
		}
	}
	return ""
}

// Parse reads the SSP and builds the plan.
func Parse(data []byte) (*vna.Plan, error) {
	var d doc
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("kein gültiges OSCAL-JSON: %w", err)
	}
	s := d.SSP
	if len(s.SystemImplementation.Components) == 0 && len(s.ControlImplementation.ImplementedRequirements) == 0 {
		return nil, errors.New("kein OSCAL System Security Plan (system-security-plan fehlt oder ist leer)")
	}
	name := strings.TrimSpace(s.SystemCharacteristics.SystemName)
	if name == "" {
		name = strings.TrimSpace(strings.TrimPrefix(s.Metadata.Title, "System Security Plan – "))
	}
	v := vna.PlanVerbund{ExtID: "ssp", Name: name, Beschreibung: s.SystemCharacteristics.Description, Objekte: []vna.PlanObjekt{},
		Beziehungen: []vna.PlanBeziehung{}, Bausteine: []vna.PlanBaustein{}, Umsetzung: []vna.PlanUmsetzung{}, Statistik: map[string]int{}}
	warn := map[string]int{}
	verbundKomp := map[string]bool{}
	idx := map[string]int{}
	for _, c := range s.SystemImplementation.Components {
		if c.Type == "this-system" {
			verbundKomp[c.UUID] = true
			continue
		}
		typ := propVal(c.Props, "zielobjekt-typ")
		if typ == "" {
			typ = typen[c.Type]
		}
		if typ == "" {
			warn["Komponententyp "+c.Type+" wird nicht übernommen"]++
			continue
		}
		titel := strings.TrimSpace(c.Title)
		kuerzel := propVal(c.Props, "kuerzel")
		if kuerzel == "-" {
			kuerzel = ""
		}
		if kuerzel != "" {
			titel = strings.TrimSpace(strings.TrimPrefix(titel, kuerzel))
		}
		anzahl := 1
		fmt.Sscanf(propVal(c.Props, "anzahl"), "%d", &anzahl)
		sb := map[string]vna.PlanSchutz{}
		for _, gw := range []string{"vertraulichkeit", "integritaet", "verfuegbarkeit"} {
			if w, ok := map[string]int{"normal": 2, "hoch": 3, "sehr-hoch": 4}[propVal(c.Props, "schutzbedarf-"+gw)]; ok {
				sb[gw] = vna.PlanSchutz{Methode: "manuell", Wert: &w, Begruendung: "Übernommen aus OSCAL SSP"}
			}
		}
		idx[c.UUID] = len(v.Objekte)
		v.Objekte = append(v.Objekte, vna.PlanObjekt{ExtID: c.UUID, Typ: typ, Kuerzel: kuerzel, Name: titel, Beschreibung: c.Description,
			Anzahl: max(anzahl, 1), Schutzbedarf: sb, Bausteine: []vna.PlanBaustein{}, Umsetzung: []vna.PlanUmsetzung{}})
		v.Statistik["objekte"]++
	}
	for _, ir := range s.ControlImplementation.ImplementedRequirements {
		k := strings.TrimSpace(ir.ControlID)
		if k == "" {
			continue
		}
		for _, bc := range ir.ByComponents {
			st := propVal(bc.Props, "umsetzungsstatus") // Basalt's own export
			if st == "" && bc.ImplementationStatus != nil {
				st = status[bc.ImplementationStatus.State]
			}
			if st == "" {
				st = "offen"
			}
			u := vna.PlanUmsetzung{Kennung: k, Status: st}
			if d := strings.TrimSpace(bc.Description); d != "" && !strings.HasPrefix(d, "Umsetzungsstand: ") {
				u.Beschreibung = d
			}
			if st == "offen" && u.Beschreibung == "" {
				continue // nothing recorded yet
			}
			if i, ok := idx[bc.ComponentUUID]; ok {
				v.Objekte[i].Umsetzung = append(v.Objekte[i].Umsetzung, u)
			} else if verbundKomp[bc.ComponentUUID] {
				v.Umsetzung = append(v.Umsetzung, u)
			} else {
				warn["Umsetzung für unbekannte Komponente übersprungen"]++
				continue
			}
			v.Statistik["anforderungen"]++
		}
	}
	p := &vna.Plan{Verbuende: []vna.PlanVerbund{v}, Warnungen: []string{}}
	for w, n := range warn {
		if n > 1 {
			w = fmt.Sprintf("%s (%d×)", w, n)
		}
		p.Warnungen = append(p.Warnungen, w)
	}
	sort.Strings(p.Warnungen)
	return p, nil
}
