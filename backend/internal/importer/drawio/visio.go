package drawio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Visio (.vsdx, Office Open XML): the first foreground page is read like a
// draw.io drawing. Shapes become target objects with the type from their
// master (Server, Firewall, Router, Cloud …), containers (Visio's structure
// type "Container") networks with the shapes lying inside them, connectors
// (from the page's Connects) lines. The older binary format .vsd is not
// readable; Visio saves it as .vsdx.

// IstVisio reports whether a file is a Visio drawing (.vsdx).
func IstVisio(name string, data []byte) bool {
	n := strings.ToLower(name)
	if strings.HasSuffix(n, ".vsdx") || strings.HasSuffix(n, ".vsdm") {
		return true
	}
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return false
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	for _, f := range z.File {
		if f.Name == "visio/document.xml" {
			return true
		}
	}
	return false
}

type vsdxCell struct {
	N string `xml:"N,attr"`
	V string `xml:"V,attr"`
}

type vsdxRow struct {
	N     string     `xml:"N,attr"`
	Cells []vsdxCell `xml:"Cell"`
}

type vsdxSection struct {
	N    string    `xml:"N,attr"`
	Rows []vsdxRow `xml:"Row"`
}

type vsdxText struct {
	Inner string `xml:",innerxml"`
}

type vsdxShape struct {
	ID       string        `xml:"ID,attr"`
	Type     string        `xml:"Type,attr"`
	Master   string        `xml:"Master,attr"`
	NameU    string        `xml:"NameU,attr"`
	Cells    []vsdxCell    `xml:"Cell"`
	Sections []vsdxSection `xml:"Section"`
	Text     *vsdxText     `xml:"Text"`
	Shapes   []vsdxShape   `xml:"Shapes>Shape"`
}

type vsdxConnect struct {
	FromSheet string `xml:"FromSheet,attr"`
	FromCell  string `xml:"FromCell,attr"`
	ToSheet   string `xml:"ToSheet,attr"`
}

type vsdxPage struct {
	Shapes   []vsdxShape   `xml:"Shapes>Shape"`
	Connects []vsdxConnect `xml:"Connects>Connect"`
}

func (s vsdxShape) wert(n string) (float64, bool) {
	for _, c := range s.Cells {
		if c.N == n {
			f, err := strconv.ParseFloat(c.V, 64)
			return f, err == nil
		}
	}
	return 0, false
}

// container: Visio's structure type (User row msvStructureType).
func (s vsdxShape) container() bool {
	for _, sec := range s.Sections {
		if sec.N != "User" {
			continue
		}
		for _, r := range sec.Rows {
			if r.N != "msvStructureType" {
				continue
			}
			for _, c := range r.Cells {
				if c.N == "Value" && strings.Contains(strings.ToLower(c.V), "container") {
					return true
				}
			}
		}
	}
	return false
}

var reVisioTag = regexp.MustCompile(`(?s)<(cp|pp|tp|fld)\b[^>]*/>`)

// beschriftung: the shape text without formatting markers (<cp/>, <pp/> …).
func (s vsdxShape) beschriftung() string {
	if s.Text == nil {
		return ""
	}
	t := reVisioTag.ReplaceAllString(s.Text.Inner, "")
	var b strings.Builder
	d := xml.NewDecoder(strings.NewReader("<t>" + t + "</t>"))
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		if cd, ok := tok.(xml.CharData); ok {
			b.Write(cd)
		}
	}
	return strings.ReplaceAll(strings.ReplaceAll(b.String(), "\r\n", "\n"), "\r", "\n")
}

type rechteck struct{ links, unten, rechts, oben float64 }

func (r rechteck) enthaelt(x, y float64) bool {
	return x >= r.links && x <= r.rechts && y >= r.unten && y <= r.oben
}

func (r rechteck) flaeche() float64 { return (r.rechts - r.links) * (r.oben - r.unten) }

// lage: the shape's rectangle in the coordinates of its parent (rotation
// is ignored).
func (s vsdxShape) lage() (rechteck, bool) {
	px, ok1 := s.wert("PinX")
	py, ok2 := s.wert("PinY")
	w, _ := s.wert("Width")
	h, _ := s.wert("Height")
	lx, ok3 := s.wert("LocPinX")
	ly, ok4 := s.wert("LocPinY")
	if !ok3 {
		lx = w / 2
	}
	if !ok4 {
		ly = h / 2
	}
	l, u := px-lx, py-ly
	return rechteck{l, u, l + w, u + h}, ok1 && ok2
}

const vsdxMaxDatei = 32 << 20

func vsdxLesen(z *zip.Reader, name string) ([]byte, error) {
	for _, f := range z.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		b, err := io.ReadAll(io.LimitReader(rc, vsdxMaxDatei+1))
		if err != nil {
			return nil, err
		}
		if len(b) > vsdxMaxDatei {
			return nil, fmt.Errorf("Visio: %s zu groß", name)
		}
		return b, nil
	}
	return nil, nil
}

// vsdxErsteSeite: path of the first foreground page (pages.xml order, file
// from the relationships).
func vsdxErsteSeite(z *zip.Reader) (string, []string, error) {
	var pages struct {
		Pages []struct {
			Name       string `xml:"NameU,attr"`
			Background string `xml:"Background,attr"`
			Rel        struct {
				ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
			} `xml:"Rel"`
		} `xml:"Page"`
	}
	b, err := vsdxLesen(z, "visio/pages/pages.xml")
	if err != nil || b == nil {
		return "", nil, errors.New("Visio-Datei ohne Seiten")
	}
	if err := xml.Unmarshal(b, &pages); err != nil {
		return "", nil, fmt.Errorf("Visio: Seitenliste nicht lesbar: %w", err)
	}
	var rels struct {
		Rel []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if b, _ := vsdxLesen(z, "visio/pages/_rels/pages.xml.rels"); b != nil {
		_ = xml.Unmarshal(b, &rels)
	}
	ziel := map[string]string{}
	for _, r := range rels.Rel {
		ziel[r.ID] = path.Join("visio/pages", r.Target)
	}
	var hinweise []string
	erste := ""
	for _, p := range pages.Pages {
		if p.Background == "1" {
			continue
		}
		if erste != "" {
			hinweise = append(hinweise, fmt.Sprintf("Seite „%s“ nicht übernommen – nur die erste Seite wird gelesen", p.Name))
			continue
		}
		erste = ziel[p.Rel.ID]
	}
	if erste == "" {
		erste = "visio/pages/page1.xml"
	}
	return erste, hinweise, nil
}

// ZeilenVisio converts the first page of a Visio drawing into rows (with
// Kopf) for the structure import, plus notes.
func ZeilenVisio(data []byte, maxZeilen int) ([][]string, []string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, fmt.Errorf("keine Visio-Datei (.vsdx): %w", err)
	}
	if len(z.File) > 5000 {
		return nil, nil, errors.New("Visio: zu viele Teile in der Datei")
	}
	seite, hinweise, err := vsdxErsteSeite(z)
	if err != nil {
		return nil, nil, err
	}
	b, err := vsdxLesen(z, seite)
	if err != nil || b == nil {
		return nil, nil, fmt.Errorf("Visio: Seite %s fehlt", seite)
	}
	var page vsdxPage
	if err := xml.Unmarshal(b, &page); err != nil {
		return nil, nil, fmt.Errorf("Visio: Seite nicht lesbar: %w", err)
	}
	master := map[string]string{}
	if b, _ := vsdxLesen(z, "visio/masters/masters.xml"); b != nil {
		var ms struct {
			Master []struct {
				ID    string `xml:"ID,attr"`
				NameU string `xml:"NameU,attr"`
				Name  string `xml:"Name,attr"`
			} `xml:"Master"`
		}
		_ = xml.Unmarshal(b, &ms)
		for _, m := range ms.Master {
			master[m.ID] = m.NameU + " " + m.Name
		}
	}

	// Connectors: shapes that are the "from" side of a connection, and
	// connector masters.
	enden := map[string][2]string{}
	for _, c := range page.Connects {
		e := enden[c.FromSheet]
		switch c.FromCell {
		case "BeginX":
			e[0] = c.ToSheet
		case "EndX":
			e[1] = c.ToSheet
		default:
			continue
		}
		enden[c.FromSheet] = e
	}
	istLinie := func(s vsdxShape) bool {
		_, ok := enden[s.ID]
		m := strings.ToLower(master[s.Master] + " " + s.NameU)
		return ok || strings.Contains(m, "connector") || strings.Contains(m, "verbinder")
	}

	// Top-level shapes; plain groups (no master, no text) are opened up.
	type form struct {
		s   vsdxShape
		pos rechteck
		ok  bool
	}
	var formen []form
	var sammeln func(xs []vsdxShape, dx, dy float64, tiefe int)
	sammeln = func(xs []vsdxShape, dx, dy float64, tiefe int) {
		for _, s := range xs {
			r, ok := s.lage()
			r = rechteck{r.links + dx, r.unten + dy, r.rechts + dx, r.oben + dy}
			if s.Type == "Group" && s.Master == "" && strings.TrimSpace(s.beschriftung()) == "" && tiefe < 20 {
				sammeln(s.Shapes, r.links, r.unten, tiefe+1)
				continue
			}
			formen = append(formen, form{s, r, ok})
		}
	}
	sammeln(page.Shapes, 0, 0, 0)
	// Lines count as shapes here; the row limit applies later. Bounded
	// before the containment check (shapes × containers).
	if len(formen) > 4*maxZeilen+100 {
		return nil, nil, fmt.Errorf("höchstens %d Formen je Zeichnung", maxZeilen)
	}

	var cells []cell
	var container []form
	for _, f := range formen {
		if f.s.container() {
			container = append(container, f)
		}
	}
	if len(container) > 1000 {
		return nil, nil, errors.New("Visio: höchstens 1000 Container je Zeichnung")
	}
	for _, f := range formen {
		s := f.s
		if istLinie(s) {
			e := enden[s.ID]
			cells = append(cells, cell{ID: "v" + s.ID, Edge: "1", Source: vID(e[0]), Target: vID(e[1]), Parent: "1"})
			continue
		}
		style := "visio=" + strings.ToLower(master[s.Master]+" "+s.NameU)
		if f.s.container() {
			style = "container=1;" + style
		}
		// The smallest container holding the shape's centre.
		parent := "1"
		if f.ok && !f.s.container() {
			mx, my := (f.pos.links+f.pos.rechts)/2, (f.pos.unten+f.pos.oben)/2
			best := -1.0
			for _, c := range container {
				if c.ok && c.pos.enthaelt(mx, my) && (best < 0 || c.pos.flaeche() < best) {
					best, parent = c.pos.flaeche(), "v"+c.s.ID
				}
			}
		}
		cells = append(cells, cell{ID: "v" + s.ID, Value: s.beschriftung(), Style: style, Vertex: "1", Parent: parent})
	}
	return ausZellen(cells, maxZeilen, hinweise)
}

func vID(id string) string {
	if id == "" {
		return ""
	}
	return "v" + id
}
