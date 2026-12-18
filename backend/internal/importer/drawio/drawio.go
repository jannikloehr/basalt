// Package drawio reads a network plan drawn in draw.io (diagrams.net) or
// Visio (.vsdx, see visio.go) into
// the rows of the structure import: shapes become target objects, containers
// (swimlanes, groups) networks, shapes inside a container are connected to
// that network, lines between systems "communicate with". Grisma's own
// draw.io export carries object id and type, so an exported plan comes back
// exactly; for other drawings the type is derived from the shape.
package drawio

import (
	"bytes"
	"cmp"
	"compress/flate"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Kopf: columns of the structure import produced here.
var Kopf = []string{"Grisma-ID", "Kürzel", "Name", "Typ", "Netz", "Kommuniziert mit"}

type cell struct {
	ID     string `xml:"id,attr"`
	Value  string `xml:"value,attr"`
	Label  string `xml:"label,attr"` // <object label=…> wrappers
	Style  string `xml:"style,attr"`
	Vertex string `xml:"vertex,attr"`
	Edge   string `xml:"edge,attr"`
	Parent string `xml:"parent,attr"`
	Source string `xml:"source,attr"`
	Target string `xml:"target,attr"`
	// From Grisma's own export (<object grisma_…>).
	bKuerzel, bName, bTyp string
}

// object is draw.io's wrapper for cells with custom properties.
type object struct {
	ID       string `xml:"id,attr"`
	Label    string `xml:"label,attr"`
	BKuerzel string `xml:"grisma_kuerzel,attr"`
	BName    string `xml:"grisma_name,attr"`
	BTyp     string `xml:"grisma_typ,attr"`
	// Exports written before the rename to Grisma (version 1.5 and older).
	AltKuerzel string `xml:"basalt_kuerzel,attr"`
	AltName    string `xml:"basalt_name,attr"`
	AltTyp     string `xml:"basalt_typ,attr"`
	Cell       cell   `xml:"mxCell"`
}

type model struct {
	Cells   []cell   `xml:"root>mxCell"`
	Objects []object `xml:"root>object"`
	User    []object `xml:"root>UserObject"`
}

type diagram struct {
	Name  string `xml:"name,attr"`
	Model *model `xml:"mxGraphModel"`
	Raw   string `xml:",chardata"`
}

type file struct {
	XMLName  xml.Name
	Diagrams []diagram `xml:"diagram"`
}

// IstDrawio reports whether a file looks like a draw.io drawing.
func IstDrawio(name string, data []byte) bool {
	n := strings.ToLower(name)
	if strings.HasSuffix(n, ".drawio") {
		return true
	}
	kopf := string(bytes.TrimSpace(data[:min(len(data), 512)]))
	return strings.Contains(kopf, "<mxfile") || strings.Contains(kopf, "<mxGraphModel")
}

var (
	reKuerzel = regexp.MustCompile(`^[A-ZÄÖÜ]{1,4}-\d{2,}$`)
	reTag     = regexp.MustCompile(`(?s)<[^>]*>`)
	reBreak   = regexp.MustCompile(`(?i)<br\s*/?>|</div>|</p>`)
)

// text turns a cell label into lines of plain text; markup is removed only
// for labels draw.io renders as HTML (html=1).
func text(v string, istHTML bool) []string {
	if istHTML {
		v = reBreak.ReplaceAllString(v, "\n")
		v = html.UnescapeString(reTag.ReplaceAllString(v, ""))
	}
	var out []string
	for _, l := range strings.Split(v, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func styleWert(style, key string) string {
	for _, p := range strings.Split(style, ";") {
		if k, v, ok := strings.Cut(p, "="); ok && k == key {
			return v
		}
	}
	return ""
}

// eigenerTyp is the object type Grisma's own export writes into the style
// ("grisma=<typ>"; before the rename "basalt=<typ>").
func eigenerTyp(style string) string {
	return cmp.Or(styleWert(style, "grisma"), styleWert(style, "basalt"))
}

// typAusForm derives the object type from the shape and label.
func typAusForm(style, label string, container bool) (typ string, geraten bool) {
	if t := eigenerTyp(style); t != "" {
		return t, false
	}
	if container {
		return "netz", false
	}
	s := strings.ToLower(style + " " + label)
	has := func(xs ...string) bool {
		for _, x := range xs {
			if strings.Contains(s, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has("plc", "scada", "hmi", "industrial", "sps"):
		return "ics_system", false
	case has("firewall", "router", "switch", "hub", "bridge", "access_point", "accesspoint", "wireless", "load_balancer", "loadbalancer", "printer", "drucker", "camera", "kamera", "sensor", "iot"):
		return "geraet", false
	case has("cloud", "internet", "wolke", "ethernet"):
		return "netz", false
	case has("server", "database", "datenbank", "storage", "mainframe", "pc", "desktop", "laptop", "notebook", "workstation", "client", "computer", "mobile", "phone", "tablet", "virtual", "vm"):
		return "it_system", false
	}
	return "it_system", true
}

// decode returns the graph model of a diagram, also when it is stored
// compressed (base64 of raw deflate of the URL-encoded XML).
func decode(d diagram) (*model, error) {
	if d.Model != nil {
		return d.Model, nil
	}
	raw := strings.TrimSpace(d.Raw)
	if raw == "" {
		return nil, nil
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("draw.io: Seite nicht lesbar: %w", err)
	}
	inflated, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(b)), 32<<20+1))
	if err != nil {
		return nil, fmt.Errorf("draw.io: Seite nicht entpackbar: %w", err)
	}
	if len(inflated) > 32<<20 {
		return nil, errors.New("draw.io: Seite zu groß")
	}
	xmlText, err := url.QueryUnescape(string(inflated))
	if err != nil {
		xmlText = string(inflated)
	}
	var m model
	if err := xml.Unmarshal([]byte(xmlText), &m); err != nil {
		return nil, fmt.Errorf("draw.io: Seite nicht lesbar: %w", err)
	}
	return &m, nil
}

// Zeilen converts the first page of a drawing into rows (with Kopf) for the
// structure import, plus notes.
func Zeilen(data []byte, maxZeilen int) ([][]string, []string, error) {
	var f file
	dec := xml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&f); err != nil {
		return nil, nil, fmt.Errorf("keine draw.io-Datei: %w", err)
	}
	var m *model
	if f.XMLName.Local == "mxGraphModel" {
		var mm model
		if err := xml.Unmarshal(data, &mm); err != nil {
			return nil, nil, fmt.Errorf("keine draw.io-Datei: %w", err)
		}
		m = &mm
	}
	var hinweise []string
	// Only the first page with content is unpacked (each page may be a
	// compressed blob; the others are only named).
	for _, d := range f.Diagrams {
		if m != nil {
			if d.Model != nil || strings.TrimSpace(d.Raw) != "" {
				hinweise = append(hinweise, fmt.Sprintf("Seite „%s“ nicht übernommen – nur die erste Seite wird gelesen", d.Name))
			}
			continue
		}
		dm, err := decode(d)
		if err != nil {
			return nil, nil, err
		}
		m = dm
	}
	if m == nil {
		return nil, nil, errors.New("draw.io-Datei ohne Zeichnung")
	}
	cells := m.Cells
	for _, o := range append(m.Objects, m.User...) {
		c := o.Cell
		c.ID, c.Label = o.ID, o.Label
		c.bKuerzel, c.bName, c.bTyp = cmp.Or(o.BKuerzel, o.AltKuerzel), cmp.Or(o.BName, o.AltName), cmp.Or(o.BTyp, o.AltTyp)
		cells = append(cells, c)
	}
	return ausZellen(cells, maxZeilen, hinweise)
}

// ausZellen turns the shapes and lines of a drawing (draw.io or Visio,
// converted to cells) into rows of the structure import.
func ausZellen(cells []cell, maxZeilen int, hinweise []string) ([][]string, []string, error) {
	byID := map[string]*cell{}
	kinder := map[string]int{}
	for i := range cells {
		byID[cells[i].ID] = &cells[i]
		if cells[i].Vertex == "1" {
			kinder[cells[i].Parent]++
		}
	}
	// A vertex is a container (network) if drawn as swimlane/group or if it
	// holds other shapes.
	istContainer := func(c *cell) bool {
		st := strings.ToLower(c.Style)
		return strings.HasPrefix(st, "swimlane") || strings.Contains(st, ";swimlane") || strings.Contains(st, "container=1") ||
			strings.HasPrefix(st, "group") || kinder[c.ID] > 0
	}
	type zeile struct {
		grismaID, kuerzel, name, typ string
		netze, komm                  []string
	}
	zeilen := map[string]*zeile{}
	var reihenfolge []string
	geraten := 0
	for i := range cells {
		c := &cells[i]
		if c.Vertex != "1" {
			continue
		}
		st := strings.ToLower(c.Style)
		if strings.HasPrefix(st, "text") || strings.Contains(st, "shape=note") || strings.HasPrefix(st, "edgelabel") {
			continue
		}
		zeilenText := text(c.Value+c.Label, styleWert(c.Style, "html") == "1")
		if len(zeilenText) == 0 {
			continue
		}
		z := &zeile{name: zeilenText[0]}
		eigen := c.bName != "" || eigenerTyp(c.Style) != ""
		if id, ok := strings.CutPrefix(c.ID, "n"); ok && len(id) == 36 && eigen {
			z.grismaID = id // Grisma's own export
		}
		var g bool
		// A shape of Grisma's export: its data hold Kürzel and name, as long
		// as the label still starts with them (draw.io may turn the line
		// break into a space). A renamed label wins. Copies of a shape get a
		// new id and are read from their label like any other shape.
		bezeichnung := strings.TrimSpace(c.bKuerzel + " " + c.bName)
		switch {
		case z.grismaID == "":
		case c.bName != "" && (z.name == bezeichnung || strings.HasPrefix(z.name, bezeichnung+" ")):
			z.name, z.kuerzel = c.bName, c.bKuerzel
		case c.bKuerzel != "" && strings.HasPrefix(z.name, c.bKuerzel+" "):
			z.kuerzel, z.name = c.bKuerzel, strings.TrimSpace(strings.TrimPrefix(z.name, c.bKuerzel+" "))
		default:
			// Older Grisma export: "<Kürzel> <Name>" in the first line.
			if k, rest, ok := strings.Cut(z.name, " "); ok && reKuerzel.MatchString(k) {
				z.kuerzel, z.name = k, strings.TrimSpace(rest)
			}
		}
		if c.bTyp != "" {
			z.typ = c.bTyp
		} else {
			z.typ, g = typAusForm(c.Style, strings.Join(zeilenText, " "), istContainer(c))
		}
		if g {
			geraten++
		}
		zeilen[c.ID] = z
		reihenfolge = append(reihenfolge, c.ID)
	}
	if len(reihenfolge) > maxZeilen {
		return nil, nil, fmt.Errorf("höchstens %d Formen je Zeichnung", maxZeilen)
	}
	ref := func(z *zeile) string {
		if z.grismaID != "" {
			return z.grismaID
		}
		return z.name
	}
	// Shapes inside a network container are connected to it, also when
	// grouped (a group without label is no row: look further up).
	for _, id := range reihenfolge {
		z := zeilen[id]
		if z.typ == "netz" {
			continue
		}
		p := byID[id].Parent
		for tiefe := 0; tiefe < 50 && p != ""; tiefe++ {
			if pz, ok := zeilen[p]; ok {
				if pz.typ == "netz" {
					z.netze = append(z.netze, ref(pz))
				}
				break
			}
			c, ok := byID[p]
			if !ok {
				break
			}
			p = c.Parent
		}
	}
	verworfen := 0
	for i := range cells {
		c := &cells[i]
		if c.Edge != "1" {
			continue
		}
		q, ok1 := zeilen[c.Source]
		z, ok2 := zeilen[c.Target]
		if !ok1 || !ok2 || q == z {
			verworfen++
			continue
		}
		// Grisma's own export: a dashed line is a further network
		// connection, a solid one communication.
		eigen := q.grismaID != "" && z.grismaID != ""
		gestrichelt := styleWert(c.Style, "dashed") == "1"
		switch {
		case eigen && !gestrichelt:
			q.komm = append(q.komm, ref(z))
		case q.typ != "netz" && z.typ == "netz":
			q.netze = append(q.netze, ref(z))
		case q.typ == "netz" && z.typ != "netz":
			z.netze = append(z.netze, ref(q))
		default:
			q.komm = append(q.komm, ref(z))
		}
	}
	if geraten > 0 {
		hinweise = append(hinweise, fmt.Sprintf("%d Form(en) ohne erkennbaren Typ als IT-System übernommen – in der Vorschau prüfen", geraten))
	}
	if verworfen > 0 {
		hinweise = append(hinweise, fmt.Sprintf("%d Linie(n) ohne Anfang oder Ende an einer Form nicht übernommen", verworfen))
	}
	rows := [][]string{Kopf}
	// Networks first, so references are easy to read in the preview.
	sort.SliceStable(reihenfolge, func(i, j int) bool {
		return zeilen[reihenfolge[i]].typ == "netz" && zeilen[reihenfolge[j]].typ != "netz"
	})
	for _, id := range reihenfolge {
		z := zeilen[id]
		rows = append(rows, []string{z.grismaID, z.kuerzel, z.name, z.typ, strings.Join(z.netze, "\n"), strings.Join(z.komm, "\n")})
	}
	return rows, hinweise, nil
}
