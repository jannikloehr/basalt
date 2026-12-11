package report

import (
	"fmt"
	"html"
	"slices"
	"strings"
)

// GraphKnoten and GraphKante describe the dependency graph of a Verbund.
type GraphKnoten struct {
	ID, Titel, Untertitel string
	Ebene                 int // column: 0 Prozesse … 5 Organisation
}

type GraphKante struct {
	Von, Nach, Label string
	Vererbung        bool
}

// Grafik is an inline SVG drawing (rendered in PDF/HTML; other formats show
// the hint instead).
type Grafik struct {
	Titel   string
	SVG     string
	Hinweis string
}

var ebenenFarbe = []string{"#3044AF", "#2F8F6B", "#B7791F", "#7B4BB7", "#8A6D3B", "#5A6472"}

const (
	knotenB = 190
	knotenH = 42
	spaltB  = 270
	zeileH  = 58
	rand    = 20
)

// AbhaengigkeitsSVG draws a layered dependency graph (left to right by
// layer, nodes ordered by the position of their predecessors to reduce
// crossings). All text is escaped.
func AbhaengigkeitsSVG(knoten []GraphKnoten, kanten []GraphKante, ebenen []string) string {
	spalten := make([][]*GraphKnoten, len(ebenen))
	pos := map[string]*GraphKnoten{}
	for i := range knoten {
		k := &knoten[i]
		e := min(max(k.Ebene, 0), len(ebenen)-1)
		k.Ebene = e
		spalten[e] = append(spalten[e], k)
		pos[k.ID] = k
	}
	// Barycenter ordering, one sweep left to right.
	zeile := map[string]float64{}
	for e, col := range spalten {
		for _, k := range col {
			sum, n := 0.0, 0
			for _, ka := range kanten {
				if ka.Nach == k.ID {
					if v, ok := pos[ka.Von]; ok && v.Ebene < e {
						sum += zeile[v.ID]
						n++
					}
				}
			}
			if n > 0 {
				zeile[k.ID] = sum / float64(n)
			} else {
				zeile[k.ID] = 1e6 // keep input order for roots
			}
		}
		slices.SortStableFunc(col, func(a, b *GraphKnoten) int {
			switch {
			case zeile[a.ID] < zeile[b.ID]:
				return -1
			case zeile[a.ID] > zeile[b.ID]:
				return 1
			}
			return 0
		})
		for i, k := range col {
			zeile[k.ID] = float64(i)
		}
	}
	maxZeilen := 1
	var genutzt []int
	for e, col := range spalten {
		if len(col) > 0 {
			genutzt = append(genutzt, e)
			maxZeilen = max(maxZeilen, len(col))
		}
	}
	x := map[int]int{}
	for i, e := range genutzt {
		x[e] = rand + i*spaltB
	}
	breite := rand*2 + max(1, len(genutzt)-1)*spaltB + knotenB
	hoehe := rand*2 + 24 + maxZeilen*zeileH
	xy := func(k *GraphKnoten) (int, int) { return x[k.Ebene], rand + 24 + int(zeile[k.ID])*zeileH }

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" font-family="Inter, Arial, sans-serif">`, breite, hoehe, breite, hoehe)
	b.WriteString(`<defs><marker id="pfeil" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="#7A8290"/></marker></defs>`)
	for _, e := range genutzt {
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="12" font-weight="700" fill="%s">%s</text>`, x[e], rand+10, ebenenFarbe[e%len(ebenenFarbe)], html.EscapeString(ebenen[e]))
	}
	for _, ka := range kanten {
		von, ok1 := pos[ka.Von]
		nach, ok2 := pos[ka.Nach]
		if !ok1 || !ok2 {
			continue
		}
		x1, y1 := xy(von)
		x2, y2 := xy(nach)
		y1 += knotenH / 2
		y2 += knotenH / 2
		var d string
		switch {
		case von.Ebene < nach.Ebene:
			x1 += knotenB
			d = fmt.Sprintf("M%d,%d C%d,%d %d,%d %d,%d", x1, y1, x1+40, y1, x2-40, y2, x2, y2)
		case von.Ebene > nach.Ebene:
			x2 += knotenB
			d = fmt.Sprintf("M%d,%d C%d,%d %d,%d %d,%d", x1, y1, x1-40, y1, x2+40, y2, x2, y2)
		default: // same layer: arc on the right
			x1 += knotenB
			x2 += knotenB
			d = fmt.Sprintf("M%d,%d C%d,%d %d,%d %d,%d", x1, y1, x1+45, y1, x2+45, y2, x2, y2)
		}
		dash := ` stroke-dasharray="4 3"`
		if ka.Vererbung {
			dash = ""
		}
		fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="#7A8290" stroke-width="1.2"%s marker-end="url(#pfeil)"><title>%s</title></path>`, d, dash, html.EscapeString(ka.Label))
	}
	for _, col := range spalten {
		for _, k := range col {
			x0, y0 := xy(k)
			farbe := ebenenFarbe[k.Ebene%len(ebenenFarbe)]
			fmt.Fprintf(&b, `<g><rect x="%d" y="%d" width="%d" height="%d" rx="7" fill="#FFFFFF" stroke="%s" stroke-width="1.5"/>`, x0, y0, knotenB, knotenH, farbe)
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="5" height="%d" rx="2" fill="%s"/>`, x0, y0, knotenH, farbe)
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="11.5" font-weight="600" fill="#1D2330">%s</text>`, x0+12, y0+18, html.EscapeString(kuerzen(k.Titel, 27)))
			fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="10" fill="#5A6472">%s</text><title>%s</title></g>`, x0+12, y0+33,
				html.EscapeString(kuerzen(k.Untertitel, 32)), html.EscapeString(k.Titel))
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func kuerzen(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
