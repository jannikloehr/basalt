package catalog

import (
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// The IT-Grundschutz-Kompendium is published by the BSI as DocBook 5 XML
// (XML_Kompendium_<Edition>.xml). It is not shipped with the application;
// users download it from the BSI and import it with "grc import-kompendium".

// dbNode is a minimal ordered DOM: element nodes keep text and child
// elements in document order (encoding/xml's chardata would lose the order
// of inline elements such as <emphasis>MUSS</emphasis>).
type dbNode struct {
	Local    string
	Text     string // only for text nodes
	isText   bool
	Children []*dbNode
}

func parseDOM(r io.Reader) (*dbNode, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = true
	root := &dbNode{Local: "#document"}
	stack := []*dbNode{root}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		cur := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			n := &dbNode{Local: t.Name.Local}
			cur.Children = append(cur.Children, n)
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			cur.Children = append(cur.Children, &dbNode{Text: string(t), isText: true})
		}
	}
	for _, c := range root.Children {
		if !c.isText {
			return c, nil
		}
	}
	return nil, fmt.Errorf("empty document")
}

func (n *dbNode) title() string {
	for _, c := range n.Children {
		if c.Local == "title" {
			return clean(c.text())
		}
	}
	return ""
}

// text returns all character data below n in document order.
func (n *dbNode) text() string {
	if n.isText {
		return n.Text
	}
	var b strings.Builder
	for _, c := range n.Children {
		b.WriteString(c.text())
	}
	return b.String()
}

// prose renders paragraphs, lists and tables below n as plain text,
// skipping the title and nested sections.
func (n *dbNode) prose() string {
	var parts []string
	for _, c := range n.Children {
		switch c.Local {
		case "para", "simpara":
			if t := clean(c.text()); t != "" {
				parts = append(parts, t)
			}
		case "itemizedlist", "orderedlist":
			for _, li := range c.Children {
				if t := clean(li.text()); t != "" {
					parts = append(parts, "• "+t)
				}
			}
		case "informaltable", "table":
			if t := clean(c.text()); t != "" {
				parts = append(parts, t)
			}
		}
	}
	return strings.Join(parts, "\n\n")
}

func (n *dbNode) children(local string) []*dbNode {
	var out []*dbNode
	for _, c := range n.Children {
		if c.Local == local {
			out = append(out, c)
		}
	}
	return out
}

func (n *dbNode) sections() []*dbNode { return n.children("section") }

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

var (
	reSchicht     = regexp.MustCompile(`^(ISMS|ORP|CON|OPS|DER|APP|SYS|IND|NET|INF)\s+(.+)$`)
	reBaustein    = regexp.MustCompile(`^((?:ISMS|ORP|CON|OPS|DER|APP|SYS|IND|NET|INF)(?:\.\d+)+)\s+(.+)$`)
	reAnforderung = regexp.MustCompile(`^((?:ISMS|ORP|CON|OPS|DER|APP|SYS|IND|NET|INF)(?:\.\d+)+\.A\d+)\s+(.*?)\s*\((B|S|H)\)\s*(?:\[(.*)\])?\s*$`)
	reGefaehrdung = regexp.MustCompile(`^(G 0\.\d+)\s+(.+)$`)
	reEdition     = regexp.MustCompile(`Edition\s+(\d{4})`)
)

// ProzessSchichten are applied to the Informationsverbund as a whole.
var ProzessSchichten = []string{"ISMS", "ORP", "CON", "OPS", "DER"}

// KompendiumKategorie is the target object category used for a Baustein
// ("APP.1.1 Office-Produkte"); objects select the Bausteine that apply.
func KompendiumKategorie(kennung, titel string) string { return kennung + " " + titel }

// ParseKompendium returns the Kompendium as catalog plus the elementary
// threats (G 0.x) as separate catalog. Requirements marked as ENTFALLEN are skipped.
func ParseKompendium(r io.Reader) (komp *Catalog, gef *Catalog, err error) {
	book, err := parseDOM(r)
	if err != nil {
		return nil, nil, fmt.Errorf("kompendium: parse XML: %w", err)
	}
	if book.Local != "book" {
		return nil, nil, fmt.Errorf("kompendium: not a DocBook book (root %q)", book.Local)
	}
	edition := ""
	for _, info := range book.children("info") {
		if m := reEdition.FindStringSubmatch(info.text()); m != nil {
			edition = m[1]
		}
	}
	if edition == "" {
		// The BSI file names the edition only in the text (which also refers
		// to earlier editions): take the highest one mentioned.
		for _, ch := range book.children("chapter") {
			for _, m := range reEdition.FindAllStringSubmatch(ch.text(), -1) {
				if m[1] > edition {
					edition = m[1]
				}
			}
		}
	}
	komp = &Catalog{UUID: "", Title: "IT-Grundschutz-Kompendium", Version: edition}
	gef = &Catalog{Title: "Elementare Gefährdungen (IT-Grundschutz-Kompendium)", Version: edition}
	gefGroup := &Group{Kennung: "G0", Titel: "Elementare Gefährdungen"}

	for _, ch := range book.children("chapter") {
		t := ch.title()
		switch {
		case t == "Elementare Gefährdungen":
			for _, s := range ch.sections() {
				m := reGefaehrdung.FindStringSubmatch(s.title())
				if m == nil {
					continue
				}
				gef.Requirements++
				gefGroup.Controls = append(gefGroup.Controls, &Requirement{
					Kennung: m[1], Titel: m[2], Text: s.prose(), Relevanz: map[string]int{}, Props: map[string]string{},
				})
			}
		case reSchicht.MatchString(t):
			m := reSchicht.FindStringSubmatch(t)
			schicht := &Group{Kennung: m[1], Titel: m[2]}
			for _, b := range ch.sections() {
				parseBaustein(b, schicht, komp)
			}
			komp.Groups = append(komp.Groups, schicht)
		}
	}
	gef.Groups = []*Group{gefGroup}
	if komp.Requirements == 0 {
		return nil, nil, fmt.Errorf("kompendium: no requirements found")
	}
	if edition == "" {
		return nil, nil, fmt.Errorf("kompendium: edition not found in book info")
	}
	komp.Title = "IT-Grundschutz-Kompendium Edition " + edition
	return komp, gef, nil
}

func parseBaustein(b *dbNode, schicht *Group, cat *Catalog) {
	m := reBaustein.FindStringSubmatch(b.title())
	if m == nil {
		return
	}
	g := &Group{Kennung: m[1], Titel: m[2]}
	prozess := false
	for _, s := range ProzessSchichten {
		if schicht.Kennung == s {
			prozess = true
		}
	}
	kat := KompendiumKategorie(m[1], m[2])
	var walk func(s *dbNode)
	walk = func(s *dbNode) {
		for _, c := range s.sections() {
			if am := reAnforderung.FindStringSubmatch(c.title()); am != nil {
				if strings.HasPrefix(strings.ToUpper(am[2]), "ENTFALLEN") {
					continue
				}
				r := &Requirement{
					Kennung: am[1], Titel: am[2], Text: c.prose(), Relevanz: map[string]int{}, Props: map[string]string{},
				}
				switch am[3] {
				case "B":
					r.Modalverb, r.Sicherheitsniveau = "MUSS", "basis"
				case "S":
					r.Modalverb, r.Sicherheitsniveau = "SOLLTE", "standard"
				case "H":
					r.Modalverb, r.Sicherheitsniveau = "SOLLTE", "erhöht"
				}
				r.Props["kategorie"] = am[3]
				if am[4] != "" {
					r.Props["zustaendig"] = am[4]
				}
				if !prozess {
					// System-Bausteine are modelled per object (no Verbund fallback).
					r.ZielobjektKategorien = []string{kat}
				}
				g.Controls = append(g.Controls, r)
				cat.Requirements++
				continue
			}
			walk(c)
		}
	}
	walk(b)
	if len(g.Controls) > 0 {
		schicht.Groups = append(schicht.Groups, g)
	}
}
