package httpapi

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// OSCAL System Security Plan (1.1.3) of a Verbund: target objects become
// components, the Schutzbedarf the security impact level, the check results
// implemented requirements with per-component status.

const oscalNS = "urn:basalt:ns"

var reToken = regexp.MustCompile(`[^\p{L}\p{N}._-]`)

func oscalToken(s string) string {
	t := reToken.ReplaceAllString(s, "_")
	if t == "" || !(t[0] == '_' || (t[0] >= 'A' && t[0] <= 'Z') || (t[0] >= 'a' && t[0] <= 'z')) {
		t = "_" + t
	}
	return t
}

type oProp struct {
	Name  string `json:"name"`
	NS    string `json:"ns,omitempty"`
	Value string `json:"value"`
}

// OSCAL component types for the target object types.
var oscalKomponente = map[string]string{
	"geschaeftsprozess": "process-procedure", "information": "system", "anwendung": "software", "it_system": "hardware",
	"ics_system": "hardware", "geraet": "hardware", "netz": "network", "raum": "physical", "gebaeude": "physical",
	"person": "policy", "dienstleister": "service",
}

var fips = map[int]string{1: "fips-199-low", 2: "fips-199-low", 3: "fips-199-moderate", 4: "fips-199-high"}
var oscalStatus = map[string]string{"ja": "implemented", "teilweise": "partial", "nein": "planned", "entbehrlich": "not-applicable"}

// uuidV5 derives stable UUIDs for generated elements.
func uuidV5(parts ...string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("basalt:"+strings.Join(parts, "|"))).String()
}

func oscalSSP(a *Archiv, d *VerbundDaten) ([]byte, error) {
	vid := d.Verbund.ID.String()
	maxGW := map[string]int{"vertraulichkeit": 1, "integritaet": 1, "verfuegbarkeit": 1}
	for _, sb := range d.Schutzbedarf {
		for gw, v := range sb.Werte {
			if v.Effektiv != nil && *v.Effektiv > maxGW[gw] {
				maxGW[gw] = *v.Effektiv
			}
		}
	}
	this := uuidV5(vid, "this-system")
	components := []map[string]any{{
		"uuid": this, "type": "this-system", "title": a.Verbund.Name,
		"description": cmpOr(a.Verbund.Beschreibung, "Informationsverbund "+a.Verbund.Name),
		"status":      map[string]string{"state": "operational"},
	}}
	for _, o := range a.Objekte {
		props := []oProp{{Name: "zielobjekt-typ", NS: oscalNS, Value: o.Typ}, {Name: "kuerzel", NS: oscalNS, Value: cmpOr(o.Kuerzel, "-")}}
		if o.Anzahl > 1 {
			props = append(props, oProp{Name: "anzahl", NS: oscalNS, Value: itoa(int(o.Anzahl))})
		}
		for _, sb := range d.Schutzbedarf {
			if sb.ZielobjektID.String() != o.ID {
				continue
			}
			for _, gw := range []string{"vertraulichkeit", "integritaet", "verfuegbarkeit"} {
				if v := sb.Werte[gw].Effektiv; v != nil {
					props = append(props, oProp{Name: "schutzbedarf-" + gw, NS: oscalNS, Value: map[int]string{1: "normal", 2: "normal", 3: "hoch", 4: "sehr-hoch"}[*v]})
				}
			}
		}
		typ := oscalKomponente[o.Typ]
		if typ == "" {
			typ = "system"
		}
		components = append(components, map[string]any{
			"uuid": o.ID, "type": typ, "title": cmpOr(strings.TrimSpace(o.Kuerzel+" "+o.Name), o.ID),
			"description": cmpOr(o.Beschreibung, o.Name), "props": props, "status": map[string]string{"state": "operational"},
		})
	}

	// Implemented requirements grouped by control (Kennung).
	type byComp struct {
		comp, status, beschreibung string
	}
	reqs := map[string][]byComp{}
	var order []string
	m := d.Modellierung
	for _, z := range m.Ziele {
		key, comp := "verbund", this
		if z.ZielobjektID != nil {
			key, comp = z.ZielobjektID.String(), z.ZielobjektID.String()
		}
		for _, e := range z.Eintraege {
			cid := oscalToken(m.Anforderungen[e.AnforderungID].Kennung)
			if _, ok := reqs[cid]; !ok {
				order = append(order, cid)
			}
			u := m.Umsetzung[key+":"+e.AnforderungID.String()]
			reqs[cid] = append(reqs[cid], byComp{comp: comp, status: e.Status, beschreibung: strings.TrimSpace(cmpOr(u.Beschreibung, u.Begruendung))})
		}
	}
	slices.SortFunc(order, compareKennung)
	impl := []map[string]any{}
	for _, cid := range order {
		var bcs []map[string]any
		for _, b := range reqs[cid] {
			bc := map[string]any{"component-uuid": b.comp, "uuid": uuidV5(vid, cid, b.comp),
				"description": cmpOr(b.beschreibung, "Umsetzungsstand: "+b.status)}
			if st, ok := oscalStatus[b.status]; ok {
				bc["implementation-status"] = map[string]string{"state": st}
			}
			bc["props"] = []oProp{{Name: "umsetzungsstatus", NS: oscalNS, Value: b.status}}
			bcs = append(bcs, bc)
		}
		impl = append(impl, map[string]any{"uuid": uuidV5(vid, "req", cid), "control-id": cid, "by-components": bcs})
	}

	var kataloge []string
	for _, k := range a.Kataloge {
		kataloge = append(kataloge, k.Titel+" ("+k.Kuerzel+" "+k.Version+")")
	}
	level := func(gw string) string { return fips[maxGW[gw]] }
	ssp := map[string]any{"system-security-plan": map[string]any{
		"uuid": uuidV5(vid, "ssp", a.Erstellt.Format(time.RFC3339)),
		"metadata": map[string]any{
			"title": "System Security Plan – " + a.Verbund.Name, "last-modified": a.Erstellt.Format(time.RFC3339),
			"version": a.Erstellt.Format("2006-01-02"), "oscal-version": "1.1.3",
			"props": []oProp{{Name: "erstellt-mit", NS: oscalNS, Value: "Basalt"}},
		},
		"import-profile": map[string]string{"href": "#" + uuidV5(vid, "profile")},
		"system-characteristics": map[string]any{
			"system-ids":                 []map[string]string{{"identifier-type": "urn:basalt:verbund", "id": vid}},
			"system-name":                a.Verbund.Name,
			"description":                cmpOr(a.Verbund.Beschreibung, a.Verbund.Name) + "\n\nKataloge: " + strings.Join(kataloge, "; "),
			"props":                      []oProp{{Name: "vorgehensweise", NS: oscalNS, Value: a.Verbund.Vorgehensweise}},
			"security-sensitivity-level": fips[max(maxGW["vertraulichkeit"], maxGW["integritaet"], maxGW["verfuegbarkeit"])],
			"system-information": map[string]any{"information-types": []map[string]any{{
				"uuid": uuidV5(vid, "info"), "title": "Informationen des Informationsverbunds",
				"description":            "Schutzbedarf nach BSI-Standard 200-2 (Maximum über alle Zielobjekte).",
				"confidentiality-impact": map[string]string{"base": level("vertraulichkeit")},
				"integrity-impact":       map[string]string{"base": level("integritaet")},
				"availability-impact":    map[string]string{"base": level("verfuegbarkeit")},
			}}},
			"security-impact-level": map[string]string{
				"security-objective-confidentiality": level("vertraulichkeit"),
				"security-objective-integrity":       level("integritaet"),
				"security-objective-availability":    level("verfuegbarkeit"),
			},
			"status":                 map[string]string{"state": "operational"},
			"authorization-boundary": map[string]string{"description": "Informationsverbund gemäß Strukturanalyse (BSI-Standard 200-2)."},
		},
		"system-implementation": map[string]any{
			"users":      []map[string]any{{"uuid": uuidV5(vid, "user"), "title": "Nutzende des Informationsverbunds"}},
			"components": components,
		},
		"control-implementation": map[string]any{
			"description":              "Umsetzungsstand der modellierten Anforderungen (IT-Grundschutz-Check).",
			"implemented-requirements": impl,
		},
	}}
	return json.MarshalIndent(ssp, "", "  ")
}
