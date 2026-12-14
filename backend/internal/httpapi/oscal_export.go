package httpapi

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jannikloehr/basalt/backend/internal/risiko"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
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

var risikoStatus = map[string]string{"offen": "open", "reduktion": "remediating", "vermeidung": "remediating", "transfer": "deviation-approved", "akzeptanz": "deviation-approved"}

func rfc3339Datum(d *string) string {
	if d == nil {
		return ""
	}
	return *d + "T23:59:59Z"
}

// oscalPOAM builds the Plan of Action and Milestones (OSCAL 1.1.3): risks of
// the risk analysis (200-3) and the open measures of the Realisierungsplan.
func oscalPOAM(a *Archiv, d *VerbundDaten, ra *RisikoanalyseResponse) ([]byte, error) {
	vid := d.Verbund.ID.String()
	b := reportBuilder{d: d, objekte: map[uuid.UUID]db.Zielobjekt{}, ra: ra}
	for _, o := range d.Objekte {
		b.objekte[o.ID] = o
	}
	m := ra.Matrix
	risks := []map[string]any{}
	items := []map[string]any{}
	for _, o := range ra.Objekte {
		for _, g := range o.Gefaehrdungen {
			x := g.Risiko
			if x == nil {
				continue
			}
			ziel := b.zielName(o.ZielobjektID)
			rid := uuidV5(vid, "risk", x.ID.String())
			titel := strings.TrimSpace(g.Kennung + " " + cmpOr(g.Titel, x.Titel))
			props := []oProp{{Name: "behandlung", NS: oscalNS, Value: x.Behandlung}}
			if x.Kategorie > 0 {
				props = append(props, oProp{Name: "risikokategorie", NS: oscalNS, Value: m.Kategorien[x.Kategorie-1]},
					oProp{Name: "haeufigkeit", NS: oscalNS, Value: stufeText(m.Haeufigkeiten, x.Haeufigkeit)},
					oProp{Name: "auswirkung", NS: oscalNS, Value: stufeText(m.Auswirkungen, x.Auswirkung)})
			}
			if x.KategorieRest > 0 {
				props = append(props, oProp{Name: "restrisiko", NS: oscalNS, Value: m.Kategorien[x.KategorieRest-1]})
			}
			risk := map[string]any{
				"uuid": rid, "title": titel + " – " + ziel,
				"description": cmpOr(x.Beschreibung, "Gefährdung "+titel+" für "+ziel+" (Risikoanalyse nach BSI-Standard 200-3)."),
				"statement":   cmpOr(strings.TrimSpace(x.Massnahmen+"\n"+x.Begruendung), "Bewertung nach BSI-Standard 200-3."),
				"status":      risikoStatus[x.Behandlung], "props": props,
			}
			if risiko.IstElementar(g.Kennung) {
				risk["threat-ids"] = []map[string]string{{"system": "urn:bsi:it-grundschutz:elementare-gefaehrdungen", "id": g.Kennung}}
			}
			if dl := rfc3339Datum(x.Termin); dl != "" {
				risk["deadline"] = dl
			}
			if x.Massnahmen != "" {
				risk["remediations"] = []map[string]any{{"uuid": uuidV5(vid, "remediation", x.ID.String()), "lifecycle": "planned",
					"title": "Maßnahmen zu " + titel, "description": x.Massnahmen}}
			}
			risks = append(risks, risk)
			if x.Behandlung == "reduktion" || x.Behandlung == "vermeidung" || x.Behandlung == "offen" && x.Kategorie > m.AkzeptanzBis {
				items = append(items, map[string]any{"uuid": uuidV5(vid, "poam-risk", x.ID.String()), "title": "Risiko behandeln: " + titel + " – " + ziel,
					"description": cmpOr(x.Massnahmen, "Behandlung des Risikos festlegen."), "related-risks": []map[string]string{{"risk-uuid": rid}},
					"props": []oProp{{Name: "verantwortlich", NS: oscalNS, Value: cmpOr(x.Verantwortlich, "-")}, {Name: "termin", NS: oscalNS, Value: cmpOr(derefStr(x.Termin), "-")}}})
			}
		}
	}
	for _, c := range b.zeilen(func(c checkZeile) bool { return c.e.Status == "nein" || c.e.Status == "teilweise" }) {
		key := "verbund"
		if c.ziel != nil {
			key = c.ziel.String()
		}
		items = append(items, map[string]any{
			"uuid":        uuidV5(vid, "poam", key, c.e.AnforderungID.String()),
			"title":       c.a.Kennung + " " + c.a.Titel + " – " + b.zielName(c.ziel),
			"description": cmpOr(c.u.Beschreibung, "Anforderung "+statusLabel[c.e.Status].label+" umgesetzt."),
			"props": []oProp{{Name: "umsetzungsstatus", NS: oscalNS, Value: c.e.Status}, {Name: "modalverb", NS: oscalNS, Value: cmpOr(c.a.Modalverb, "-")},
				{Name: "verantwortlich", NS: oscalNS, Value: cmpOr(c.u.Verantwortlich, "-")}, {Name: "termin", NS: oscalNS, Value: cmpOr(derefStr(c.u.Termin), "-")}},
		})
	}
	if len(items) == 0 {
		items = append(items, map[string]any{"uuid": uuidV5(vid, "poam", "leer"), "title": "Keine offenen Maßnahmen",
			"description": "Zum Zeitpunkt des Exports sind keine Maßnahmen offen."})
	}
	poam := map[string]any{
		"uuid": uuidV5(vid, "poam", a.Erstellt.Format(time.RFC3339)),
		"metadata": map[string]any{"title": "Realisierungsplan (POA&M) – " + a.Verbund.Name, "last-modified": a.Erstellt.Format(time.RFC3339),
			"version": a.Erstellt.Format("2006-01-02"), "oscal-version": "1.1.3"},
		"system-id":  map[string]string{"identifier-type": "urn:basalt:verbund", "id": vid},
		"poam-items": items,
	}
	if len(risks) > 0 {
		poam["risks"] = risks
	}
	return json.MarshalIndent(map[string]any{"plan-of-action-and-milestones": poam}, "", "  ")
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
