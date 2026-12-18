package vna

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Plan is the database-independent result of mapping a verinice archive onto
// Grisma's model. It is shown as dry-run preview and then executed.
type Plan struct {
	Verbuende []PlanVerbund `json:"verbuende"`
	Warnungen []string      `json:"warnungen"`
}

type PlanVerbund struct {
	ExtID        string          `json:"extId"`
	Name         string          `json:"name"`
	Beschreibung string          `json:"beschreibung"`
	Objekte      []PlanObjekt    `json:"objekte"`
	Beziehungen  []PlanBeziehung `json:"beziehungen"`
	Bausteine    []PlanBaustein  `json:"bausteine"` // modelled for the Verbund as a whole
	Umsetzung    []PlanUmsetzung `json:"umsetzung"` // Verbund-level requirements
	Risiken      []PlanRisiko    `json:"risiken"`
	// Gefaehrdungen are threats beyond the elementary ones (e.g. KI-G 0.1
	// of an own catalog), defined once per Verbund.
	Gefaehrdungen []PlanGefaehrdung `json:"gefaehrdungen"`
	// Vorgehensweise from bp_itnetwork_qualifier (basis, standard, kern);
	// "" = not decided in verinice.
	Vorgehensweise string         `json:"vorgehensweise"`
	Statistik      map[string]int `json:"statistik"`
}

type PlanGefaehrdung struct {
	Kennung string `json:"kennung"`
	Titel   string `json:"titel"`
	Text    string `json:"text"`
}

type PlanObjekt struct {
	ExtID        string                `json:"extId"`
	Typ          string                `json:"typ"`
	Kuerzel      string                `json:"kuerzel"`
	Name         string                `json:"name"`
	Beschreibung string                `json:"beschreibung"`
	Anzahl       int                   `json:"anzahl"`
	Schutzbedarf map[string]PlanSchutz `json:"schutzbedarf"` // by Grundwert
	Bausteine    []PlanBaustein        `json:"bausteine"`    // Kompendium Baustein ids, e.g. APP.1.1
	Umsetzung    []PlanUmsetzung       `json:"umsetzung"`
}

type PlanSchutz struct {
	Methode     string `json:"methode"` // maximum, manuell, kumulation, verteilung
	Wert        *int   `json:"wert"`    // 1..4, nil = not assessed
	Begruendung string `json:"begruendung"`
}

type PlanBaustein struct {
	Kennung string `json:"kennung"`
	Titel   string `json:"titel"`
}

type PlanUmsetzung struct {
	Kennung      string  `json:"kennung"` // e.g. APP.1.1.A2
	Titel        string  `json:"titel"`
	Text         string  `json:"text"`
	Kategorie    string  `json:"kategorie"` // B, S, H or ""
	Baustein     string  `json:"baustein"`  // Kennung of the enclosing Baustein
	Status       string  `json:"status"`    // offen, ja, teilweise, nein, entbehrlich
	Beschreibung string  `json:"beschreibung"`
	Termin       *string `json:"termin"`
}

// PlanRisiko is an assessed threat (risk analysis, BSI 200-3).
type PlanRisiko struct {
	ObjektExtID string `json:"objektExtId"` // "" = Verbund
	Gefaehrdung string `json:"gefaehrdung"`
	Titel       string `json:"titel"`
	Haeufigkeit *int   `json:"haeufigkeit"`
	Auswirkung  *int   `json:"auswirkung"`
	Behandlung  string `json:"behandlung"`
	Begruendung string `json:"begruendung"`
	// Rest: frequency and impact with additional safeguards.
	HaeufigkeitRest *int `json:"haeufigkeitRest"`
	AuswirkungRest  *int `json:"auswirkungRest"`
}

type PlanBeziehung struct {
	QuelleExtID string `json:"quelleExtId"`
	ZielExtID   string `json:"zielExtId"`
	Typ         string `json:"typ"`
}

// verinice type → Grisma object type.
var typMapping = map[string]string{
	"bp_businessprocess": "geschaeftsprozess",
	"bp_application":     "anwendung",
	"bp_itsystem":        "it_system",
	"bp_icssystem":       "ics_system",
	"bp_device":          "geraet",
	"bp_network":         "netz",
	"bp_room":            "raum",
	"bp_person":          "person",
}

// beziehungFuer maps a verinice relation (by source and target type) to a
// Grisma relation type; "" = not imported.
func BeziehungFuer(relation, quelleTyp, zielTyp string) string {
	switch {
	case quelleTyp == "person":
		return "verantwortlich_fuer"
	case zielTyp == "raum":
		if quelleTyp == "geschaeftsprozess" || quelleTyp == "anwendung" || quelleTyp == "person" {
			return ""
		}
		return "befindet_sich_in"
	case quelleTyp == "geschaeftsprozess":
		return "nutzt"
	case quelleTyp == "anwendung" && (zielTyp == "it_system" || zielTyp == "ics_system" || zielTyp == "geraet"):
		return "laeuft_auf"
	case (quelleTyp == "it_system" || quelleTyp == "ics_system" || quelleTyp == "geraet") && zielTyp == "netz":
		return "angebunden_an"
	case strings.HasSuffix(relation, "_virtualized"):
		return "abhaengig_von"
	case quelleTyp == "anwendung" || quelleTyp == "it_system" || quelleTyp == "ics_system" || quelleTyp == "geraet" || quelleTyp == "netz":
		return "abhaengig_von"
	}
	return ""
}

var grundwertSuffix = map[string]string{"vertraulichkeit": "confidentiality", "integritaet": "integrity", "verfuegbarkeit": "availability"}
var commentSuffix = map[string]string{"vertraulichkeit": "c", "integritaet": "i", "verfuegbarkeit": "a"}

var statusMapping = map[ImplementationStatus]string{
	StatusNotAssessed: "offen", StatusYes: "ja", StatusPartially: "teilweise", StatusNo: "nein", StatusNA: "entbehrlich",
}

// BuildPlan maps an archive. Values that cannot be decoded are reported as
// warnings instead of aborting the import.
func BuildPlan(a *Archive) *Plan {
	p := &Plan{Warnungen: []string{}}
	warn := map[string]int{}
	for _, root := range a.Roots {
		if root.Type != "bp_itnetwork" {
			warn["Wurzelobjekt vom Typ "+root.Type+" ignoriert (nur modernisierter IT-Grundschutz wird unterstützt)"]++
			continue
		}
		v := PlanVerbund{
			ExtID: root.ExtID, Name: firstNonEmpty(root.Attr("bp_itnetwork_name"), "Importierter Informationsverbund"),
			Beschreibung: root.Attr("bp_itnetwork_description"), Objekte: []PlanObjekt{}, Beziehungen: []PlanBeziehung{},
			Bausteine: []PlanBaustein{}, Umsetzung: []PlanUmsetzung{}, Risiken: []PlanRisiko{}, Gefaehrdungen: []PlanGefaehrdung{},
			Statistik: map[string]int{},
		}
		v.Vorgehensweise = vorgehensweiseAus(root.Attr("bp_itnetwork_qualifier"))
		if v.Vorgehensweise == "" {
			warn[v.Name+": Vorgehensweise ist in verinice nicht festgelegt – als Standard-Absicherung übernommen, bitte in den Stammdaten bestätigen"]++
		}
		typeOf := map[string]string{}
		gefDef := map[string]int{} // Kennung → index in v.Gefaehrdungen
		// A requirement belongs to the deepest requirement group with an id
		// above it: a Kompendium Baustein may hold its requirements in
		// unnamed subgroups (APP.1.1 → … → APP.1.1.A2), user-defined catalogs
		// nest chapters (A5 → A5.bd.2 → A5.bd.2.1 → A5.bd.2.1.1). A group
		// with id is a Baustein if it holds requirements itself or contains no
		// further groups with id; otherwise it is a container of the catalog
		// structure.
		var walk func(o *Object, owner *PlanObjekt, baustein string)
		walk = func(o *Object, owner *PlanObjekt, baustein string) {
			if typ, ok := typMapping[o.Type]; ok {
				po := mapObjekt(o, typ, warn)
				typeOf[o.ExtID] = typ
				v.Objekte = append(v.Objekte, po)
				v.Statistik["objekte"]++
				idx := len(v.Objekte) - 1
				for _, c := range o.Children {
					walk(c, &v.Objekte[idx], "")
				}
				return
			}
			switch o.Type {
			case "bp_requirement_group":
				next := baustein
				if next == "" {
					next = "?" // requirements of groups without id have no Baustein
				}
				if id := strings.TrimSpace(o.Attr("bp_requirement_group_id")); id != "" {
					next = id
					direkt := slices.ContainsFunc(o.Children, func(c *Object) bool { return c.Type == "bp_requirement" })
					if direkt || !enthaeltGruppeMitID(o) {
						pb := PlanBaustein{Kennung: id, Titel: strings.TrimSpace(o.Attr("bp_requirement_group_name"))}
						if owner != nil {
							owner.Bausteine = appendBaustein(owner.Bausteine, pb)
						} else {
							v.Bausteine = appendBaustein(v.Bausteine, pb)
						}
						v.Statistik["bausteine"]++
					}
				}
				for _, c := range o.Children {
					walk(c, owner, next)
				}
				return
			case "bp_requirement":
				u, ok := mapUmsetzung(o, warn)
				if baustein != "?" {
					u.Baustein = baustein
				}
				if ok {
					if owner != nil {
						owner.Umsetzung = append(owner.Umsetzung, u)
					} else {
						v.Umsetzung = append(v.Umsetzung, u)
					}
					v.Statistik["anforderungen"]++
				}
				return
			case "bp_threat":
				mapGefaehrdung(o, owner, &v, gefDef, warn)
				return
			case "bp_threat_group":
				for _, c := range o.Children {
					walk(c, owner, baustein)
				}
				return
			case "bp_safeguard", "bp_safeguard_group":
				v.Statistik["uebersprungen_"+o.Type]++
				return
			default:
				if !strings.HasSuffix(o.Type, "_group") {
					warn["Typ "+o.Type+" wird (noch) nicht importiert"]++
					return
				}
			}
			for _, c := range o.Children {
				walk(c, owner, baustein)
			}
		}
		for _, c := range root.Children {
			walk(c, nil, "")
		}
		// Relations between imported objects.
		seen := map[[3]string]bool{}
		for _, l := range a.Links {
			qt, ok1 := typeOf[l.Dependant]
			zt, ok2 := typeOf[l.Dependency]
			if !ok1 || !ok2 {
				continue // e.g. requirement → object links (modelling, handled via the tree)
			}
			bt := BeziehungFuer(l.RelationID, qt, zt)
			if bt == "" {
				warn["Beziehung "+l.RelationID+" wird nicht übernommen"]++
				continue
			}
			key := [3]string{l.Dependant, l.Dependency, bt}
			if seen[key] || l.Dependant == l.Dependency {
				continue
			}
			seen[key] = true
			v.Beziehungen = append(v.Beziehungen, PlanBeziehung{QuelleExtID: l.Dependant, ZielExtID: l.Dependency, Typ: bt})
		}
		v.Statistik["beziehungen"] = len(v.Beziehungen)
		p.Verbuende = append(p.Verbuende, v)
	}
	if len(p.Verbuende) == 0 {
		warn["Keine Informationsverbünde (bp_itnetwork) im Archiv gefunden"]++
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

// enthaeltGruppeMitID reports whether a requirement group contains another
// requirement group with an id (at any depth).
func enthaeltGruppeMitID(o *Object) bool {
	for _, c := range o.Children {
		if c.Type != "bp_requirement_group" {
			continue
		}
		if strings.TrimSpace(c.Attr("bp_requirement_group_id")) != "" || enthaeltGruppeMitID(c) {
			return true
		}
	}
	return false
}

func mapObjekt(o *Object, typ string, warn map[string]int) PlanObjekt {
	prefix := o.Type
	po := PlanObjekt{
		ExtID: o.ExtID, Typ: typ, Kuerzel: strings.TrimSpace(o.Attr(prefix + "_abbr")),
		Name: firstNonEmpty(strings.TrimSpace(o.Attr(prefix+"_name")), o.ExtID), Beschreibung: o.Attr(prefix + "_description"),
		Anzahl: 1, Schutzbedarf: map[string]PlanSchutz{}, Bausteine: []PlanBaustein{}, Umsetzung: []PlanUmsetzung{},
	}
	if n := atoiPositive(o.Attr(prefix + "_count")); n > 0 {
		po.Anzahl = n
	}
	if typ == "person" {
		return po
	}
	for gw, suffix := range grundwertSuffix {
		valueMethod, method := o.Attr(prefix+"_value_method_"+suffix), o.Attr(prefix+"_method_"+suffix)
		d, err := ParseDerivation(o.Type, valueMethod, method)
		if err != nil {
			warn["Unbekannte Vererbungsmethode bei "+o.Type]++
			continue
		}
		ps := PlanSchutz{Begruendung: o.Attr(prefix + "_value_comment_" + commentSuffix[gw])}
		switch d {
		case DerivedMaximum:
			ps.Methode = "maximum"
		case ManualDistribution:
			ps.Methode = "verteilung"
		case ManualAccumulation:
			ps.Methode = "kumulation"
		default:
			ps.Methode = "manuell"
		}
		if ps.Methode != "maximum" {
			lvl, err := ParseProtectionLevel(o.Attr(prefix + "_value_" + suffix))
			if err != nil {
				warn["Ungültiger Schutzbedarfswert bei "+o.Type]++
			} else if lvl != ProtectionUnedited {
				n := int(lvl)
				ps.Wert = &n
			}
		}
		po.Schutzbedarf[gw] = ps
	}
	return po
}

func mapUmsetzung(o *Object, warn map[string]int) (PlanUmsetzung, bool) {
	kennung := strings.TrimSpace(o.Attr("bp_requirement_id"))
	if kennung == "" {
		warn["Anforderung ohne Kennung übersprungen"]++
		return PlanUmsetzung{}, false
	}
	st, err := ParseImplementationStatus(o.Attr("bp_requirement_implementation_status"))
	if err != nil {
		warn["Unbekannter Umsetzungsstatus"]++
		st = StatusNotAssessed
	}
	u := PlanUmsetzung{
		Kennung: kennung, Status: statusMapping[st], Beschreibung: strings.TrimSpace(o.Attr("bp_requirement_implementation_desc")),
		Titel: strings.TrimSpace(o.Attr("bp_requirement_name")),
		Text:  strings.TrimSpace(firstNonEmpty(o.Attr("bp_requirement_objectbrowser_content"), o.Attr("bp_requirement_desc"))),
	}
	if q, err := ParseQualifier(o.Attr("bp_requirement_qualifier")); err == nil {
		u.Kategorie = map[Qualifier]string{QualifierBasic: "B", QualifierStandard: "S", QualifierHigh: "H"}[q]
	}
	// verinice pre-fills "implementation by" with today's date; it is only
	// meaningful as a deadline for open measures.
	if u.Status == "nein" || u.Status == "teilweise" {
		if t, ok, err := ParseDate(o.Attr("bp_requirement_implementation_by_date")); err == nil && ok {
			s := t.In(time.Local).Format(time.DateOnly)
			u.Termin = &s
		}
	}
	return u, true
}

func appendBaustein(list []PlanBaustein, b PlanBaustein) []PlanBaustein {
	for _, x := range list {
		if x.Kennung == b.Kennung {
			return list
		}
	}
	return append(list, b)
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func atoiPositive(s string) int {
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
		if n > 1_000_000 {
			return 0
		}
	}
	return n
}

var (
	reElementar  = regexp.MustCompile(`^G 0\.\d+$`)
	reHTMLTag    = regexp.MustCompile(`<[^>]*>`)
	reLeerzeilen = regexp.MustCompile(`[ \t]*\n[\s]*\n\s*`)
)

// GefaehrdungsKennung normalises a threat id from verinice: exports carry
// trailing dashes ("G 0.18 –") and irregular spaces.
func GefaehrdungsKennung(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSpace(strings.TrimRight(s, "–—- "))
}

// htmlText turns the object browser HTML of verinice into plain text.
func htmlText(s string) string {
	s = strings.NewReplacer("</p>", "\n\n", "<br>", "\n", "<br/>", "\n", "</li>", "\n", "</h1>", "\n\n").Replace(s)
	s = html.UnescapeString(reHTMLTag.ReplaceAllString(s, ""))
	return strings.TrimSpace(reLeerzeilen.ReplaceAllString(s, "\n\n"))
}

// mapGefaehrdung takes a threat below an object (or the Verbund): own
// threats become definitions of the Verbund; every threat on an object goes
// into the risk analysis, with the assessment where verinice has one.
func mapGefaehrdung(o *Object, owner *PlanObjekt, v *PlanVerbund, def map[string]int, warn map[string]int) {
	kennung := GefaehrdungsKennung(o.Attr("bp_threat_id"))
	titel := strings.TrimSpace(o.Attr("bp_threat_name"))
	if kennung == "" {
		kennung = titel
	}
	if kennung == "" {
		warn["Gefährdung ohne Kennung und Titel übersprungen"]++
		return
	}
	elementar := reElementar.MatchString(kennung)
	if !elementar {
		text := strings.TrimSpace(o.Attr("bp_threat_desc"))
		if text == "" {
			text = htmlText(o.Attr("bp_threat_objectbrowser_content"))
		}
		if i, ok := def[kennung]; !ok {
			def[kennung] = len(v.Gefaehrdungen)
			v.Gefaehrdungen = append(v.Gefaehrdungen, PlanGefaehrdung{Kennung: kennung, Titel: titel, Text: text})
		} else if v.Gefaehrdungen[i].Text == "" {
			v.Gefaehrdungen[i].Text = text
		}
	}
	stufe := func(prefix, attr string) *int {
		n, err := ParseRiskLevel(prefix, o.Attr(attr))
		if err != nil {
			warn["Risikowert "+attr+" nicht lesbar"]++
			return nil
		}
		if n < 1 {
			return nil
		}
		if n > 4 {
			warn["Risikostufe über 4 (eigene Risikomatrix in verinice) nicht übernommen"]++
			return nil
		}
		return &n
	}
	r := PlanRisiko{Gefaehrdung: kennung, Titel: titel,
		Haeufigkeit:     stufe("frequency", "bp_threat_risk_without_additional_safeguards_frequency"),
		Auswirkung:      stufe("impact", "bp_threat_risk_without_additional_safeguards_impact"),
		HaeufigkeitRest: stufe("frequency", "bp_threat_risk_with_additional_safeguards_frequency"),
		AuswirkungRest:  stufe("impact", "bp_threat_risk_with_additional_safeguards_impact"),
		Begruendung:     strings.TrimSpace(o.Attr("bp_threat_risk_treatment_explanation")),
	}
	// The risk "without safeguards" is the gross risk before the Grundschutz
	// requirements, not the 200-3 assessment: it is not taken over.
	if r.Haeufigkeit == nil && r.Auswirkung == nil && o.Attr("bp_threat_risk_without_safeguards_frequency") != "" {
		warn["Nur Bruttorisiko (ohne Maßnahmen) bewertet – nicht als Einstufung übernommen"]++
	}
	bewertet := r.Haeufigkeit != nil || r.Auswirkung != nil
	if t, err := ParseRiskTreatment(o.Attr("bp_threat_risk_treatment_option")); err != nil {
		warn["Risikobehandlung nicht lesbar"]++
	} else {
		r.Behandlung = map[RiskTreatment]string{TreatmentAvoid: "vermeidung", TreatmentReduce: "reduktion",
			TreatmentTransfer: "transfer", TreatmentAccept: "akzeptanz"}[t]
		bewertet = bewertet || t != TreatmentNone
	}
	// Acceptance and transfer need a justification; none is invented: the
	// risk stays open with a note, so the decision is taken (and approved)
	// in Grisma.
	if (r.Behandlung == "akzeptanz" || r.Behandlung == "transfer") && r.Begruendung == "" {
		r.Begruendung = "In verinice als " + map[string]string{"akzeptanz": "Risikoübernahme", "transfer": "Risikotransfer"}[r.Behandlung] +
			" markiert, ohne Begründung – bitte begründen und entscheiden."
		r.Behandlung = "offen"
		warn["Risikoübernahme/-transfer ohne Begründung als offen übernommen"]++
	}
	// Elementary threats without assessment follow from the modelling in
	// Grisma anyway; own threats would be lost without an entry.
	if elementar && !bewertet {
		return
	}
	if r.Haeufigkeit != nil || r.Auswirkung != nil || r.HaeufigkeitRest != nil || r.AuswirkungRest != nil {
		// verinice keeps its risk matrix outside the export: levels are
		// taken 1:1 onto the four-level BSI matrix.
		warn["Risikostufen werden 1:1 auf die vierstufige Matrix (BSI 200-3) übertragen – bei abweichender Matrix in verinice (z. B. 3×3) die Einstufungen prüfen"]++
	}
	if owner != nil {
		r.ObjektExtID = owner.ExtID
	}
	v.Risiken = append(v.Risiken, r)
	v.Statistik["risiken"]++
}

// vorgehensweiseAus maps bp_itnetwork_qualifier (e.g.
// bp_itnetwork_qualifier_basic) to basis, standard or kern.
func vorgehensweiseAus(q string) string {
	q = strings.ToLower(q)
	switch {
	case strings.HasSuffix(q, "basic") || strings.HasSuffix(q, "basis"):
		return "basis"
	// verinice: bp_itnetwork_qualifier_high is labelled KERN (SNCA).
	case strings.HasSuffix(q, "core") || strings.HasSuffix(q, "kern") || strings.HasSuffix(q, "_high"):
		return "kern"
	case strings.HasSuffix(q, "standard"):
		return "standard"
	}
	return ""
}
