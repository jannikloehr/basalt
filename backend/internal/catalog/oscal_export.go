package catalog

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// OSCAL export of own catalogs (OSCAL 1.1.3 catalog model). The props are
// the ones ParseCatalog reads, so a catalog survives export and import.

// BasaltNS marks props only Basalt interprets.
const BasaltNS = "urn:basalt:oscal"

// oscalToken is the OSCAL token type used for ids and prop names.
var oscalToken = regexp.MustCompile(`^(\p{L}|_)(\p{L}|\p{N}|[.\-_])*$`)

type ExportGruppe struct {
	Kennung string
	Titel   string
	Parent  string
}

type ExportAnforderung struct {
	Kennung              string
	Gruppe               string
	Parent               string
	Titel                string
	Text                 string
	Erlaeuterung         string
	Modalverb            string
	Sicherheitsniveau    string
	Aufwand              *int
	Relevanz             map[string]int
	Gefaehrdungen        []string
	ZielobjektKategorien []string
	Dokumentation        string
	Tags                 []string
	Params               json.RawMessage
	Props                map[string]string
}

type ExportKatalog struct {
	// Namespace makes the catalog uuid stable for the same catalog version.
	Namespace     string
	Titel         string
	Version       string
	Gruppen       []ExportGruppe
	Anforderungen []ExportAnforderung
}

type exProp struct {
	Name  string `json:"name"`
	NS    string `json:"ns,omitempty"`
	Value string `json:"value"`
}

type exPart struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Prose string   `json:"prose,omitempty"`
	Props []exProp `json:"props,omitempty"`
}

type exCtrl struct {
	ID       string            `json:"id"`
	Title    string            `json:"title"`
	Params   []json.RawMessage `json:"params,omitempty"`
	Props    []exProp          `json:"props,omitempty"`
	Parts    []exPart          `json:"parts,omitempty"`
	Controls []*exCtrl         `json:"controls,omitempty"`
}

type exGroup struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Props    []exProp   `json:"props,omitempty"`
	Groups   []*exGroup `json:"groups,omitempty"`
	Controls []*exCtrl  `json:"controls,omitempty"`
}

var relevanzEN = map[string]string{"vertraulichkeit": "confidentiality", "integritaet": "integrity", "verfuegbarkeit": "availability", "authentizitaet": "authenticity"}

// WriteOSCAL writes an own catalog as OSCAL catalog (JSON).
func WriteOSCAL(w io.Writer, k ExportKatalog, jetzt time.Time) error {
	ids := map[string]bool{}
	// id gives an OSCAL token for a Kennung; where the Kennung is not one
	// (e.g. "1.2.3"), it travels in a Basalt prop.
	id := func(kennung string) (string, []exProp) {
		t := kennung
		if !oscalToken.MatchString(t) {
			var b strings.Builder
			for _, r := range t {
				if oscalToken.MatchString("a" + string(r)) {
					b.WriteRune(r)
				} else {
					b.WriteRune('_')
				}
			}
			t = "_" + b.String()
		}
		basis := t
		for i := 2; ids[t]; i++ {
			t = basis + "-" + strconv.Itoa(i)
		}
		ids[t] = true
		if t == kennung {
			return t, nil
		}
		return t, []exProp{{Name: "kennung", NS: BasaltNS, Value: kennung}}
	}

	gruppen := map[string]*exGroup{}
	var wurzeln []*exGroup
	for _, g := range k.Gruppen {
		gid, props := id(g.Kennung)
		gruppen[g.Kennung] = &exGroup{ID: gid, Title: cmpOr(g.Titel, g.Kennung), Props: props}
	}
	for _, g := range k.Gruppen {
		if p, ok := gruppen[g.Parent]; ok && g.Parent != "" && g.Parent != g.Kennung {
			p.Groups = append(p.Groups, gruppen[g.Kennung])
		} else {
			wurzeln = append(wurzeln, gruppen[g.Kennung])
		}
	}

	ctrls := map[string]*exCtrl{}
	for _, a := range k.Anforderungen {
		cid, props := id(a.Kennung)
		c := &exCtrl{ID: cid, Title: cmpOr(a.Titel, a.Kennung), Props: props}
		prop := func(name, v string) {
			if v = strings.TrimSpace(v); v != "" {
				c.Props = append(c.Props, exProp{Name: name, Value: v})
			}
		}
		prop("sec_level", a.Sicherheitsniveau)
		if a.Aufwand != nil {
			prop("effort_level", strconv.Itoa(*a.Aufwand))
		}
		prop("threats", strings.Join(a.Gefaehrdungen, ", "))
		prop("tags", strings.Join(a.Tags, ", "))
		prop("documentation", a.Dokumentation)
		for _, de := range []string{"vertraulichkeit", "integritaet", "verfuegbarkeit", "authentizitaet"} {
			if n, ok := a.Relevanz[de]; ok {
				prop(relevanzEN[de], strconv.Itoa(n))
			}
		}
		stmt := exPart{ID: cid + "_stm", Name: "statement", Prose: cmpOr(a.Text, a.Titel)}
		if a.Modalverb != "" {
			stmt.Props = append(stmt.Props, exProp{Name: "modal_verb", Value: a.Modalverb})
		}
		if len(a.ZielobjektKategorien) > 0 {
			stmt.Props = append(stmt.Props, exProp{Name: "target_object_categories", Value: strings.Join(a.ZielobjektKategorien, ", ")})
		}
		namen := make([]string, 0, len(a.Props))
		for n := range a.Props {
			namen = append(namen, n)
		}
		sort.Strings(namen)
		for _, n := range namen {
			v := strings.TrimSpace(a.Props[n])
			if v == "" {
				continue
			}
			if rest, ok := strings.CutPrefix(n, "statement."); ok {
				if oscalToken.MatchString(rest) {
					stmt.Props = append(stmt.Props, exProp{Name: rest, Value: v})
				}
				continue
			}
			if oscalToken.MatchString(n) {
				c.Props = append(c.Props, exProp{Name: n, Value: v})
			}
		}
		c.Parts = append(c.Parts, stmt)
		if strings.TrimSpace(a.Erlaeuterung) != "" {
			c.Parts = append(c.Parts, exPart{ID: cid + "_gdn", Name: "guidance", Prose: a.Erlaeuterung})
		}
		var params []json.RawMessage
		if len(a.Params) > 0 && json.Unmarshal(a.Params, &params) == nil {
			c.Params = params
		}
		ctrls[a.Kennung] = c
	}
	ohne := &exGroup{}
	for _, a := range k.Anforderungen {
		c := ctrls[a.Kennung]
		switch p, ok := ctrls[a.Parent]; {
		case ok && a.Parent != "" && a.Parent != a.Kennung:
			p.Controls = append(p.Controls, c)
		case gruppen[a.Gruppe] != nil && a.Gruppe != "":
			gruppen[a.Gruppe].Controls = append(gruppen[a.Gruppe].Controls, c)
		default:
			ohne.Controls = append(ohne.Controls, c)
		}
	}

	ns := uuid.NewSHA1(uuid.NameSpaceURL, []byte(BasaltNS+":"+k.Namespace+":"+k.Titel+":"+k.Version))
	doc := map[string]any{"catalog": map[string]any{
		"uuid": ns.String(),
		"metadata": map[string]any{
			"title":         cmpOr(k.Titel, "Katalog"),
			"last-modified": jetzt.UTC().Format(time.RFC3339),
			"version":       cmpOr(k.Version, "1"),
			"oscal-version": "1.1.3",
		},
	}}
	cat := doc["catalog"].(map[string]any)
	if len(wurzeln) > 0 {
		cat["groups"] = wurzeln
	}
	if len(ohne.Controls) > 0 {
		cat["controls"] = ohne.Controls
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("catalog: write OSCAL: %w", err)
	}
	return nil
}

func cmpOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
