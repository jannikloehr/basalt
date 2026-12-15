// Package catalog parses OSCAL catalogs and mapping collections and imports
// them into the database. Grundschutz++ specific properties (modal verb,
// security level, effort, relevance for C/I/A, threats, target object
// categories) are extracted into columns; everything else is kept as JSON.
package catalog

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// --- OSCAL JSON model (subset) -------------------------------------------

type oscalCatalogDoc struct {
	Catalog oscalCatalog `json:"catalog"`
}

type oscalCatalog struct {
	UUID     string        `json:"uuid"`
	Metadata oscalMetadata `json:"metadata"`
	Groups   []oscalGroup  `json:"groups"`
	Controls []oscalCtrl   `json:"controls"`
}

type oscalMetadata struct {
	Title        string `json:"title"`
	Version      string `json:"version"`
	OSCALVersion string `json:"oscal-version"`
	LastModified string `json:"last-modified"`
}

type oscalGroup struct {
	ID       string       `json:"id"`
	Class    string       `json:"class"`
	Title    string       `json:"title"`
	Props    []oscalProp  `json:"props"`
	Groups   []oscalGroup `json:"groups"`
	Controls []oscalCtrl  `json:"controls"`
}

type oscalCtrl struct {
	ID       string       `json:"id"`
	Class    string       `json:"class"`
	Title    string       `json:"title"`
	Params   []oscalParam `json:"params"`
	Props    []oscalProp  `json:"props"`
	Parts    []oscalPart  `json:"parts"`
	Controls []oscalCtrl  `json:"controls"`
}

type oscalParam struct {
	ID     string   `json:"id"`
	Label  string   `json:"label"`
	Values []string `json:"values"`
}

type oscalProp struct {
	Name  string `json:"name"`
	NS    string `json:"ns"`
	Value string `json:"value"`
}

// basaltKennung is the identifier a Basalt export carries where it is no
// OSCAL token (e.g. "1.2.3"); "" otherwise.
func basaltKennung(props []oscalProp) string {
	for _, p := range props {
		if p.Name == "kennung" && p.NS == BasaltNS && strings.TrimSpace(p.Value) != "" {
			return strings.TrimSpace(p.Value)
		}
	}
	return ""
}

type oscalPart struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Prose string      `json:"prose"`
	Props []oscalProp `json:"props"`
	Parts []oscalPart `json:"parts"`
}

// --- Normalized model ------------------------------------------------------

type Catalog struct {
	UUID         string
	Title        string
	Version      string
	LastModified string
	Groups       []*Group // roots
	Requirements int
	// ZielobjekteExplizit: the source states target objects per requirement
	// (requirements without one apply to the organisation as a whole).
	ZielobjekteExplizit bool
	// Gefaehrdungen: threats defined by the catalog itself (e.g. A5); they
	// become a threat list that belongs to the catalog.
	Gefaehrdungen []Gefaehrdung
}

// Gefaehrdung is a threat defined in a catalog.
type Gefaehrdung struct {
	Kennung string
	Titel   string
	Text    string
}

// istGefaehrdung recognises threat groups and controls by their OSCAL class.
func istGefaehrdung(class string) bool {
	switch strings.ToLower(strings.TrimSpace(class)) {
	case "threat", "threats", "gefaehrdung", "gefährdung", "gefaehrdungen", "gefährdungen", "risk":
		return true
	}
	return false
}

func gefaehrdungAus(ct oscalCtrl) Gefaehrdung {
	g := Gefaehrdung{Kennung: ct.ID, Titel: strings.TrimSpace(ct.Title)}
	for _, p := range ct.Parts {
		if t := strings.TrimSpace(collectProse(p)); t != "" {
			g.Text = strings.TrimSpace(g.Text + "\n\n" + t)
		}
	}
	for _, p := range ct.Props {
		if p.Name == "label" && p.Value != "" {
			g.Kennung = p.Value
		}
	}
	return g
}

type Group struct {
	Kennung  string
	Titel    string
	Groups   []*Group
	Controls []*Requirement
}

type Requirement struct {
	Kennung              string
	Klasse               string
	Titel                string
	Text                 string
	Erlaeuterung         string
	Modalverb            string
	Sicherheitsniveau    string
	Aufwand              *int
	Relevanz             map[string]int // vertraulichkeit/integritaet/verfuegbarkeit/authentizitaet
	Gefaehrdungen        []string
	ZielobjektKategorien []string
	Dokumentation        string
	Tags                 []string
	Params               []oscalParam
	Props                map[string]string // remaining props (control + statement)
	Children             []*Requirement
}

var paramRef = regexp.MustCompile(`\{\{\s*insert:\s*param,\s*([\w.\-]+)\s*\}\}`)

var relevanzProps = map[string]string{
	"confidentiality": "vertraulichkeit",
	"integrity":       "integritaet",
	"availability":    "verfuegbarkeit",
	"authenticity":    "authentizitaet",
}

// ParseCatalog reads an OSCAL catalog (JSON).
func ParseCatalog(r io.Reader) (*Catalog, error) {
	var doc oscalCatalogDoc
	dec := json.NewDecoder(r)
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("catalog: parse OSCAL: %w", err)
	}
	c := doc.Catalog
	if c.UUID == "" || c.Metadata.Title == "" {
		return nil, fmt.Errorf("catalog: not an OSCAL catalog (missing uuid/metadata.title)")
	}
	out := &Catalog{UUID: c.UUID, Title: c.Metadata.Title, Version: c.Metadata.Version, LastModified: c.Metadata.LastModified}
	if out.Version == "" {
		out.Version = c.Metadata.LastModified
	}
	for _, g := range c.Groups {
		if cg := convertGroup(g, out, false); cg != nil {
			out.Groups = append(out.Groups, cg)
		}
	}
	root := &Group{Kennung: "_", Titel: "Ohne Gruppe"}
	for _, ct := range c.Controls { // controls without group
		if istGefaehrdung(ct.Class) {
			out.Gefaehrdungen = append(out.Gefaehrdungen, gefaehrdungAus(ct))
			continue
		}
		root.Controls = append(root.Controls, convertCtrl(ct, out))
	}
	if len(root.Controls) > 0 {
		out.Groups = append(out.Groups, root)
	}
	return out, nil
}

// convertGroup converts a group; threat groups and controls go to
// cat.Gefaehrdungen. Groups left without content are dropped (nil).
func convertGroup(g oscalGroup, cat *Catalog, gefaehrdungen bool) *Group {
	gefaehrdungen = gefaehrdungen || istGefaehrdung(g.Class)
	out := &Group{Kennung: cmpOr(basaltKennung(g.Props), g.ID), Titel: g.Title}
	for _, sg := range g.Groups {
		if cg := convertGroup(sg, cat, gefaehrdungen); cg != nil {
			out.Groups = append(out.Groups, cg)
		}
	}
	for _, ct := range g.Controls {
		if gefaehrdungen || istGefaehrdung(ct.Class) {
			cat.Gefaehrdungen = append(cat.Gefaehrdungen, gefaehrdungAus(ct))
			continue
		}
		out.Controls = append(out.Controls, convertCtrl(ct, cat))
	}
	if len(out.Groups) == 0 && len(out.Controls) == 0 && (gefaehrdungen || len(g.Controls) > 0) {
		return nil
	}
	return out
}

func convertCtrl(ct oscalCtrl, cat *Catalog) *Requirement {
	cat.Requirements++
	r := &Requirement{
		Kennung: cmpOr(basaltKennung(ct.Props), ct.ID), Klasse: ct.Class, Titel: ct.Title, Params: ct.Params,
		Relevanz: map[string]int{}, Props: map[string]string{},
	}
	params := map[string]string{}
	for _, p := range ct.Params {
		v := p.Label
		if len(p.Values) > 0 {
			v = strings.Join(p.Values, ", ")
		}
		params[p.ID] = v
	}
	resolve := func(s string) string {
		return paramRef.ReplaceAllStringFunc(s, func(m string) string {
			id := paramRef.FindStringSubmatch(m)[1]
			if v, ok := params[id]; ok {
				return v
			}
			return m
		})
	}
	for _, p := range ct.Props {
		if p.NS == BasaltNS {
			continue
		}
		switch p.Name {
		case "sec_level":
			r.Sicherheitsniveau = p.Value
		case "effort_level":
			if n, err := strconv.Atoi(p.Value); err == nil {
				r.Aufwand = &n
			}
		case "threats":
			r.Gefaehrdungen = splitList(p.Value)
		case "tags":
			r.Tags = splitList(p.Value)
		case "alt-identifier":
			r.Props["alt-identifier"] = p.Value
		case "modalverb", "modal_verb":
			r.Modalverb = NormModalverb(p.Value)
		case "target_objects", "target_object_categories":
			cat.ZielobjekteExplizit = true
			r.ZielobjektKategorien = append(r.ZielobjektKategorien, zielobjektKategorien(splitList(p.Value))...)
		case "documentation":
			r.Dokumentation = p.Value
		default:
			if k, ok := relevanzProps[p.Name]; ok {
				if n, err := strconv.Atoi(p.Value); err == nil {
					r.Relevanz[k] = n
				}
				continue
			}
			r.Props[p.Name] = p.Value
		}
	}
	for _, part := range ct.Parts {
		switch part.Name {
		case "statement":
			r.Text = resolve(collectProse(part))
			for _, p := range part.Props {
				switch p.Name {
				case "modal_verb", "modalverb":
					r.Modalverb = NormModalverb(p.Value)
				case "target_object_categories", "target_objects":
					cat.ZielobjekteExplizit = true
					r.ZielobjektKategorien = zielobjektKategorien(splitList(p.Value))
				case "documentation":
					r.Dokumentation = p.Value
				default:
					r.Props["statement."+p.Name] = resolve(p.Value)
				}
			}
		case "guidance":
			r.Erlaeuterung = resolve(collectProse(part))
		}
	}
	for _, sub := range ct.Controls {
		r.Children = append(r.Children, convertCtrl(sub, cat))
	}
	return r
}

// NormModalverb maps English and German modal verbs to MUSS/SOLLTE/KANN.
func NormModalverb(s string) string {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "MUSS", "MUST", "SHALL", "MUSS NICHT", "DARF NICHT", "MUST NOT", "SHALL NOT":
		return "MUSS"
	case "SOLLTE", "SHOULD", "SOLLTE NICHT", "SHOULD NOT":
		return "SOLLTE"
	case "KANN", "MAY", "CAN", "OPTIONAL":
		return "KANN"
	}
	return strings.TrimSpace(s)
}

// English target object keys of the Stand-der-Technik-Bibliothek namespace
// mapped to the German categories used by Grundschutz++. "guidelines" and
// similar organisational targets apply to the Verbund as a whole.
var zielobjektEN = map[string]string{
	"guidelines": "", "organisation": "", "organization": "", "processes": "",
	"applications": "Anwendungen", "data": "Daten", "information": "Informationen",
	"users": "Nutzende", "employees": "Mitarbeitende", "administrators": "Administrierende",
	"management": "Institutionsleitung", "executives": "Führungskräfte",
	"services": "Dienstleistungen", "service providers": "Dienstleistungen", "outsourcing": "Outsourcing",
	"it systems": "IT-Systeme", "it-systems": "IT-Systeme", "systems": "IT-Systeme", "hosts": "Hostsysteme",
	"networks": "Netze", "rooms": "Räume", "buildings": "Gebäude", "sites": "Standorte",
	"cloud services": "Cloud-Dienste", "web applications": "Webanwendungen", "web servers": "Webserver",
	"mobile devices": "Mobile Endgeräte", "it products": "IT-Produkte", "ai models": "KI-Modelle",
}

func zielobjektKategorien(in []string) []string {
	var out []string
	for _, v := range in {
		if de, ok := zielobjektEN[strings.ToLower(strings.TrimSpace(v))]; ok {
			if de != "" {
				out = appendOnce(out, de)
			}
			continue
		}
		out = appendOnce(out, v)
	}
	return out
}

func collectProse(p oscalPart) string {
	parts := []string{}
	if s := strings.TrimSpace(p.Prose); s != "" {
		parts = append(parts, s)
	}
	for _, sp := range p.Parts {
		if s := collectProse(sp); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n")
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// --- Mapping collections ---------------------------------------------------

type oscalMappingDoc struct {
	MappingCollection struct {
		Metadata oscalMetadata `json:"metadata"`
		Mappings []struct {
			Maps []struct {
				Relationship string `json:"relationship"`
				Sources      []struct {
					IDRef string `json:"id-ref"`
				} `json:"sources"`
				Targets []struct {
					IDRef string `json:"id-ref"`
				} `json:"targets"`
			} `json:"maps"`
		} `json:"mappings"`
	} `json:"mapping-collection"`
}

// Mapping is one source → target pair (n:m maps are expanded).
type Mapping struct {
	QuelleKennung string
	ZielKennung   string
	Beziehung     string
}

func ParseMappings(r io.Reader) (title string, out []Mapping, err error) {
	var doc oscalMappingDoc
	if err := json.NewDecoder(r).Decode(&doc); err != nil {
		return "", nil, fmt.Errorf("catalog: parse mapping collection: %w", err)
	}
	seen := map[Mapping]bool{}
	for _, m := range doc.MappingCollection.Mappings {
		for _, mp := range m.Maps {
			for _, s := range mp.Sources {
				for _, t := range mp.Targets {
					x := Mapping{QuelleKennung: s.IDRef, ZielKennung: t.IDRef, Beziehung: mp.Relationship}
					if x.QuelleKennung == "" || x.ZielKennung == "" || seen[x] {
						continue
					}
					seen[x] = true
					out = append(out, x)
				}
			}
		}
	}
	return doc.MappingCollection.Metadata.Title, out, nil
}
