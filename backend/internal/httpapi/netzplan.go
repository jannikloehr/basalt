package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/registry"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Bereinigter Netzplan (BSI 200-2, Kap. 8.1.3): derived from the
// Strukturanalyse – networks are containers, systems are placed in the
// network they are connected to, communication links carry protocol,
// encryption and whether they leave the institution. Groups of similar
// systems appear once with their count.

var netzplanTypen = []string{"it_system", "ics_system", "geraet", "dienstleister"}

type NetzKnoten struct {
	ID           uuid.UUID   `json:"id"`
	Typ          string      `json:"typ"`
	Kuerzel      string      `json:"kuerzel"`
	Name         string      `json:"name"`
	Anzahl       int32       `json:"anzahl"`
	Netze        []uuid.UUID `json:"netze"` // first = container in the plan
	Raum         string      `json:"raum,omitempty"`
	Schutzbedarf *int        `json:"schutzbedarf"`
}

type NetzSegment struct {
	ID           uuid.UUID `json:"id"`
	Kuerzel      string    `json:"kuerzel"`
	Name         string    `json:"name"`
	Zone         string    `json:"zone"`
	Anzahl       int32     `json:"anzahl"`
	Schutzbedarf *int      `json:"schutzbedarf"`
}

type NetzVerbindung struct {
	ID             uuid.UUID `json:"id"`
	Quelle         uuid.UUID `json:"quelle"`
	Ziel           uuid.UUID `json:"ziel"`
	Typ            string    `json:"typ"` // kommuniziert_mit, angebunden_an (additional networks)
	Protokoll      string    `json:"protokoll"`
	Verschluesselt *bool     `json:"verschluesselt"`
	Extern         bool      `json:"extern"`
	Beschreibung   string    `json:"beschreibung"`
	Version        int32     `json:"version"`
}

type NetzPosition struct {
	X float64  `json:"x"`
	Y float64  `json:"y"`
	W *float64 `json:"w,omitempty"`
	H *float64 `json:"h,omitempty"`
}

func (p NetzPosition) gueltig() bool {
	return abs(p.X) <= 1e6 && abs(p.Y) <= 1e6 && (p.W == nil || (*p.W >= 50 && *p.W <= 1e5)) && (p.H == nil || (*p.H >= 30 && *p.H <= 1e5))
}

type NetzplanResponse struct {
	Netze         []NetzSegment           `json:"netze"`
	Knoten        []NetzKnoten            `json:"knoten"`
	Verbindungen  []NetzVerbindung        `json:"verbindungen"`
	Positionen    map[string]NetzPosition `json:"positionen"` // saved or automatic; children relative to their network
	Gespeichert   bool                    `json:"gespeichert"`
	LayoutVersion int32                   `json:"layoutVersion"`
	Pruefung      map[string][]string     `json:"pruefung"` // findings of the completeness check
	// Ausschnitt: the plan shows only what this object (usually a business
	// process) depends on (?prozess=).
	Ausschnitt *NetzAusschnitt `json:"ausschnitt,omitempty"`
}

var zonen = []string{"intern", "server", "client", "dmz", "management", "ot", "extern"}

type kommAttr struct {
	Protokoll      string `json:"protokoll"`
	Verschluesselt *bool  `json:"verschluesselt"`
	Extern         bool   `json:"extern"`
}

func ladeNetzplan(r *http.Request, q db.Querier, vid uuid.UUID) (*NetzplanResponse, *VerbundDaten, error) {
	d, err := ladeVerbundDatenIn(r, q, vid)
	if err != nil {
		return nil, nil, err
	}
	sb := map[uuid.UUID]*int{}
	for _, x := range d.Schutzbedarf {
		sb[x.ZielobjektID] = x.Gesamt
	}
	res := &NetzplanResponse{Netze: []NetzSegment{}, Knoten: []NetzKnoten{}, Verbindungen: []NetzVerbindung{}, Positionen: map[string]NetzPosition{},
		Pruefung: map[string][]string{}}
	b := reportBuilder{d: d, objekte: map[uuid.UUID]db.Zielobjekt{}}
	for _, o := range d.Objekte {
		b.objekte[o.ID] = o
	}
	objs := b.sortedObjekte()
	idx := map[uuid.UUID]int{}
	for _, o := range objs {
		switch {
		case o.Typ == "netz":
			var a struct {
				Zone string `json:"zone"`
			}
			_ = json.Unmarshal(o.Attribute, &a)
			if !slices.Contains(zonen, a.Zone) {
				a.Zone = "intern"
			}
			res.Netze = append(res.Netze, NetzSegment{ID: o.ID, Kuerzel: o.Kuerzel, Name: o.Name, Zone: a.Zone, Anzahl: o.Anzahl, Schutzbedarf: sb[o.ID]})
		case slices.Contains(netzplanTypen, o.Typ):
			idx[o.ID] = len(res.Knoten)
			res.Knoten = append(res.Knoten, NetzKnoten{ID: o.ID, Typ: o.Typ, Kuerzel: o.Kuerzel, Name: o.Name, Anzahl: o.Anzahl, Netze: []uuid.UUID{}, Schutzbedarf: sb[o.ID]})
		}
	}
	istNetz := map[uuid.UUID]bool{}
	for _, n := range res.Netze {
		istNetz[n.ID] = true
	}
	verbunden := map[uuid.UUID]bool{}
	for _, e := range d.Beziehungen {
		switch e.Typ {
		case "angebunden_an":
			if i, ok := idx[e.QuelleID]; ok && istNetz[e.ZielID] {
				res.Knoten[i].Netze = append(res.Knoten[i].Netze, e.ZielID)
				verbunden[e.ZielID] = true
				if len(res.Knoten[i].Netze) > 1 { // additional networks are drawn as edges
					res.Verbindungen = append(res.Verbindungen, NetzVerbindung{ID: e.ID, Quelle: e.QuelleID, Ziel: e.ZielID, Typ: e.Typ, Version: e.Version})
				}
			}
		case "befindet_sich_in":
			if i, ok := idx[e.QuelleID]; ok {
				if r, ok := b.objekte[e.ZielID]; ok {
					res.Knoten[i].Raum = strings.TrimSpace(r.Kuerzel + " " + r.Name)
				}
			}
		case "kommuniziert_mit":
			_, q1 := idx[e.QuelleID]
			_, z1 := idx[e.ZielID]
			if (q1 || istNetz[e.QuelleID]) && (z1 || istNetz[e.ZielID]) {
				var a kommAttr
				_ = json.Unmarshal(e.Attribute, &a)
				res.Verbindungen = append(res.Verbindungen, NetzVerbindung{ID: e.ID, Quelle: e.QuelleID, Ziel: e.ZielID, Typ: e.Typ, Protokoll: a.Protokoll,
					Verschluesselt: a.Verschluesselt, Extern: a.Extern, Beschreibung: e.Beschreibung, Version: e.Version})
				verbunden[e.QuelleID], verbunden[e.ZielID] = true, true
			}
		}
	}
	if p := r.URL.Query().Get("prozess"); p != "" {
		id, err := uuid.Parse(p)
		if err != nil {
			return nil, nil, errAusschnitt
		}
		o, ok := b.objekte[id]
		if !ok {
			return nil, nil, errAusschnitt
		}
		res.Ausschnitt = &NetzAusschnitt{ID: id, Name: b.zielName(&id), Typ: o.Typ}
		ausschnitt(res, d.Beziehungen, id)
	}
	// Completeness check (200-2: the plan must show all relevant components).
	name := func(id uuid.UUID) string { return b.zielName(&id) }
	for _, k := range res.Knoten {
		if k.Typ != "dienstleister" && len(k.Netze) == 0 {
			res.Pruefung["ohneNetz"] = append(res.Pruefung["ohneNetz"], name(k.ID))
		}
		if k.Typ != "dienstleister" && k.Raum == "" {
			res.Pruefung["ohneRaum"] = append(res.Pruefung["ohneRaum"], name(k.ID))
		}
	}
	for _, n := range res.Netze {
		if !verbunden[n.ID] {
			res.Pruefung["netzOhneSysteme"] = append(res.Pruefung["netzOhneSysteme"], name(n.ID))
		}
	}
	for _, v := range res.Verbindungen {
		if v.Typ == "kommuniziert_mit" && v.Extern && (v.Verschluesselt == nil || !*v.Verschluesselt) {
			res.Pruefung["externUnverschluesselt"] = append(res.Pruefung["externUnverschluesselt"], name(v.Quelle)+" ↔ "+name(v.Ziel))
		}
		if v.Typ == "kommuniziert_mit" && v.Protokoll == "" {
			res.Pruefung["ohneProtokoll"] = append(res.Pruefung["ohneProtokoll"], name(v.Quelle)+" ↔ "+name(v.Ziel))
		}
	}

	res.Positionen = autoLayout(res)
	l, err := q.GetNetzplanLayout(r.Context(), db.GetNetzplanLayoutParams{TenantID: scope(r).TenantID, VerbundID: vid})
	switch {
	case err == nil:
		var saved map[string]NetzPosition
		if json.Unmarshal(l.Positionen, &saved) == nil {
			for k, p := range saved {
				if _, ok := res.Positionen[k]; ok { // ignore positions of deleted objects
					res.Positionen[k] = p
				}
			}
		}
		res.Gespeichert, res.LayoutVersion = true, l.Version
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, nil, err
	}
	return res, d, nil
}

type NetzAusschnitt struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Typ  string    `json:"typ"`
}

var errAusschnitt = errors.New("prozess: Zielobjekt dieses Informationsverbunds erwartet")

// ausschnitt reduces the plan to what the object depends on: everything
// reachable along the inheritance relations (process → application →
// IT system → network/room), the networks containing those systems and the
// connections between what is left.
func ausschnitt(p *NetzplanResponse, bz []db.Beziehung, start uuid.UUID) {
	vererbung := registry.VererbungTypen()
	nach := map[uuid.UUID][]uuid.UUID{}
	for _, e := range bz {
		if slices.Contains(vererbung, e.Typ) {
			nach[e.QuelleID] = append(nach[e.QuelleID], e.ZielID)
		}
	}
	drin := map[uuid.UUID]bool{start: true}
	for offen := []uuid.UUID{start}; len(offen) > 0; {
		x := offen[len(offen)-1]
		offen = offen[:len(offen)-1]
		for _, z := range nach[x] {
			if !drin[z] {
				drin[z] = true
				offen = append(offen, z)
			}
		}
	}
	knoten := p.Knoten[:0]
	for _, k := range p.Knoten {
		if drin[k.ID] {
			knoten = append(knoten, k)
			for _, n := range k.Netze {
				drin[n] = true // the network a system sits in belongs to the picture
			}
		}
	}
	p.Knoten = knoten
	netze := p.Netze[:0]
	for _, n := range p.Netze {
		if drin[n.ID] {
			netze = append(netze, n)
		}
	}
	p.Netze = netze
	vb := p.Verbindungen[:0]
	for _, v := range p.Verbindungen {
		if drin[v.Quelle] && drin[v.Ziel] {
			vb = append(vb, v)
		}
	}
	p.Verbindungen = vb
}

const (
	nKnotenB = 190.0
	nKnotenH = 54.0
	nAbstand = 16.0
	nKopf    = 64.0
	nSpalten = 3
)

// autoLayout places networks as containers in a grid and their systems in
// rows inside; systems without network and service providers follow below.
func autoLayout(p *NetzplanResponse) map[string]NetzPosition {
	pos := map[string]NetzPosition{}
	kinder := map[uuid.UUID][]NetzKnoten{}
	var frei []NetzKnoten
	for _, k := range p.Knoten {
		if len(k.Netze) > 0 {
			kinder[k.Netze[0]] = append(kinder[k.Netze[0]], k)
		} else {
			frei = append(frei, k)
		}
	}
	box := func(n int) (float64, float64) {
		cols := min(max(n, 1), nSpalten)
		rows := max((n+nSpalten-1)/nSpalten, 1)
		return nAbstand + float64(cols)*(nKnotenB+nAbstand), nKopf + float64(rows)*(nKnotenH+nAbstand)
	}
	// Zones from outside to inside: extern, dmz, then the rest.
	netze := slices.Clone(p.Netze)
	rang := func(z string) int {
		return slices.Index([]string{"extern", "dmz", "management", "server", "intern", "client", "ot"}, z)
	}
	slices.SortStableFunc(netze, func(a, b NetzSegment) int { return rang(a.Zone) - rang(b.Zone) })
	x, y, zeileH, spalte := 0.0, 0.0, 0.0, 0
	for _, n := range netze {
		w, h := box(len(kinder[n.ID]))
		if spalte == 2 {
			x, y, spalte = 0, y+zeileH+40, 0
			zeileH = 0
		}
		pos[n.ID.String()] = NetzPosition{X: x, Y: y, W: &w, H: &h}
		for i, k := range kinder[n.ID] {
			pos[k.ID.String()] = NetzPosition{X: nAbstand + float64(i%nSpalten)*(nKnotenB+nAbstand), Y: nKopf + float64(i/nSpalten)*(nKnotenH+nAbstand)}
		}
		x += w + 40
		zeileH = max(zeileH, h)
		spalte++
	}
	y += zeileH + 60
	for i, k := range frei {
		pos[k.ID.String()] = NetzPosition{X: float64(i%4) * (nKnotenB + 30), Y: y + float64(i/4)*(nKnotenH+30)}
	}
	return pos
}

func (s *Server) getNetzplan(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var res *NetzplanResponse
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		res, _, err = ladeNetzplan(r, q, vid)
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) putNetzplanLayout(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Positionen map[string]NetzPosition `json:"positionen"`
		Version    int32                   `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.Positionen) > 20000 {
		writeProblem(w, http.StatusUnprocessableEntity, "too many positions")
		return
	}
	for k, p := range in.Positionen {
		if _, err := uuid.Parse(k); err != nil || !p.gueltig() {
			writeProblem(w, http.StatusUnprocessableEntity, "invalid position")
			return
		}
	}
	raw, _ := json.Marshal(in.Positionen)
	sc := scope(r)
	var version int32
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		if in.Version == 0 {
			l, err := q.InsertNetzplanLayout(r.Context(), db.InsertNetzplanLayoutParams{TenantID: sc.TenantID, VerbundID: vid, Positionen: raw, CreatedBy: principal(r).Username})
			if pgCode(err) == pgUniqueViolation {
				return errVersionConflict
			}
			version = l.Version
			return err
		}
		l, err := q.UpdateNetzplanLayout(r.Context(), db.UpdateNetzplanLayoutParams{TenantID: sc.TenantID, VerbundID: vid, Positionen: raw,
			CreatedBy: principal(r).Username, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		version = l.Version
		return err
	})
	switch {
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "layout was modified by someone else; reload and retry")
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int32{"version": version})
	}
}

func (s *Server) deleteNetzplanLayout(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		_, err := q.DeleteNetzplanLayout(r.Context(), db.DeleteNetzplanLayoutParams{TenantID: sc.TenantID, VerbundID: vid})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// putBeziehung updates description and attributes of a relation
// (e.g. protocol and encryption of a communication link).
func (s *Server) putBeziehung(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Beschreibung string          `json:"beschreibung"`
		Attribute    json.RawMessage `json:"attribute"`
		Version      int32           `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	var obj map[string]any
	if len(in.Attribute) == 0 {
		in.Attribute = json.RawMessage("{}")
	}
	if len(in.Attribute) > maxAttrBytes || json.Unmarshal(in.Attribute, &obj) != nil || obj == nil || utf8.RuneCountInString(in.Beschreibung) > 4000 {
		writeProblem(w, http.StatusUnprocessableEntity, "attribute must be a JSON object (max. 64 KB), beschreibung max. 4000 characters")
		return
	}
	var ka kommAttr
	if err := json.Unmarshal(in.Attribute, &ka); err != nil || utf8.RuneCountInString(ka.Protokoll) > 100 {
		writeProblem(w, http.StatusUnprocessableEntity, "protokoll: text (max. 100), verschluesselt/extern: boolean")
		return
	}
	sc := scope(r)
	var saved db.Beziehung
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		saved, err = q.UpdateBeziehung(r.Context(), db.UpdateBeziehungParams{Beschreibung: in.Beschreibung, Attribute: in.Attribute, TenantID: sc.TenantID, ID: id, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			if _, e := q.GetBeziehung(r.Context(), db.GetBeziehungParams{TenantID: sc.TenantID, ID: id}); e == nil {
				return errVersionConflict
			}
		}
		return err
	})
	switch {
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "beziehung was modified by someone else; reload and retry")
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "beziehung not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toBeziehung(saved))
	}
}

// --- Export: draw.io and SVG ---------------------------------------------------

type netzBox struct {
	id, typ, kuerzel, name, label, sub, farbe string
	x, y, w, h                                float64
	parent                                    string
	container                                 bool
}

var zoneFarbe = map[string]string{"extern": "#B23A48", "dmz": "#C77D1A", "management": "#7B4BB7", "server": "#3044AF", "intern": "#2F6F8F", "client": "#2F8F6B", "ot": "#8A6D3B"}

func (p *NetzplanResponse) boxen() ([]netzBox, map[string]netzBox) {
	var out []netzBox
	abs := map[string]netzBox{}
	for _, n := range p.Netze {
		pos := p.Positionen[n.ID.String()]
		w, h := 400.0, 200.0
		if pos.W != nil {
			w = *pos.W
		}
		if pos.H != nil {
			h = *pos.H
		}
		sub := "Zone: " + n.Zone
		b := netzBox{id: n.ID.String(), typ: "netz", kuerzel: n.Kuerzel, name: n.Name, label: strings.TrimSpace(n.Kuerzel + " " + n.Name), sub: sub, farbe: zoneFarbe[n.Zone], x: pos.X, y: pos.Y, w: w, h: h, container: true}
		out = append(out, b)
		abs[b.id] = b
	}
	for _, k := range p.Knoten {
		pos := p.Positionen[k.ID.String()]
		typ, _ := registry.ObjekttypByKey(k.Typ)
		sub := typ.Label
		if k.Anzahl > 1 {
			sub += fmt.Sprintf(" · %d×", k.Anzahl)
		}
		b := netzBox{id: k.ID.String(), typ: k.Typ, kuerzel: k.Kuerzel, name: k.Name, label: strings.TrimSpace(k.Kuerzel + " " + k.Name), sub: sub, farbe: "#5A6472", x: pos.X, y: pos.Y, w: nKnotenB, h: nKnotenH}
		ax, ay := pos.X, pos.Y
		if len(k.Netze) > 0 {
			b.parent = k.Netze[0].String()
			if c, ok := abs[b.parent]; ok {
				ax, ay = c.x+pos.X, c.y+pos.Y
			}
		}
		out = append(out, b)
		a := b
		a.x, a.y = ax, ay
		abs[b.id] = a
	}
	return out, abs
}

func xmlEsc(s string) string { return html.EscapeString(s) }

// xmlAttr escapes for an XML attribute, including line breaks: a raw
// newline in an attribute becomes a space when draw.io reads the file.
func xmlAttr(s string) string {
	return strings.NewReplacer("\n", "&#xa;", "\r", "", "\t", "&#x9;").Replace(html.EscapeString(s))
}

// drawio returns the plan as diagrams.net file (mxGraph XML, uncompressed).
func (p *NetzplanResponse) drawio(titel string) []byte {
	boxen, _ := p.boxen()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	fmt.Fprintf(&b, `<mxfile host="Basalt"><diagram id="netzplan" name="%s"><mxGraphModel dx="1200" dy="800" grid="1" gridSize="10" page="0"><root><mxCell id="0"/><mxCell id="1" parent="0"/>`, xmlEsc(titel))
	for _, x := range boxen {
		parent := "1"
		if x.parent != "" {
			parent = "n" + x.parent
		}
		// <object> carries Kürzel, name and type as data (draw.io keeps
		// them as shape properties), so a re-import does not depend on the
		// label text.
		fmt.Fprintf(&b, `<object id="n%s" label="%s" basalt_kuerzel="%s" basalt_name="%s" basalt_typ="%s">`,
			x.id, xmlAttr(x.label+"\n"+x.sub), xmlAttr(x.kuerzel), xmlAttr(x.name), xmlAttr(x.typ))
		if x.container {
			fmt.Fprintf(&b, `<mxCell style="swimlane;whiteSpace=wrap;html=0;startSize=40;rounded=1;fillColor=%s;fontColor=#FFFFFF;swimlaneFillColor=#F7F8FA;strokeColor=%s;basalt=netz;" vertex="1" parent="%s"><mxGeometry x="%.0f" y="%.0f" width="%.0f" height="%.0f" as="geometry"/></mxCell></object>`,
				x.farbe, x.farbe, parent, x.x, x.y, x.w, x.h)
		} else {
			fmt.Fprintf(&b, `<mxCell style="rounded=1;whiteSpace=wrap;html=0;fillColor=#FFFFFF;strokeColor=%s;fontSize=11;basalt=%s;" vertex="1" parent="%s"><mxGeometry x="%.0f" y="%.0f" width="%.0f" height="%.0f" as="geometry"/></mxCell></object>`,
				x.farbe, xmlAttr(x.typ), parent, x.x, x.y, x.w, x.h)
		}
	}
	for _, v := range p.Verbindungen {
		style := "endArrow=none;html=0;fontSize=10;"
		label := v.Protokoll
		if v.Typ == "angebunden_an" {
			style += "dashed=1;strokeColor=#7A8290;"
		} else {
			if v.Verschluesselt != nil && *v.Verschluesselt {
				label = strings.TrimSpace(label + " 🔒")
			}
			if v.Extern {
				style += "strokeWidth=2;"
				if v.Verschluesselt == nil || !*v.Verschluesselt {
					style += "strokeColor=#B23A48;"
				}
			}
		}
		fmt.Fprintf(&b, `<mxCell id="e%s" value="%s" style="%s" edge="1" parent="1" source="n%s" target="n%s"><mxGeometry relative="1" as="geometry"/></mxCell>`,
			v.ID, xmlAttr(label), style, v.Quelle, v.Ziel)
	}
	b.WriteString(`</root></mxGraphModel></diagram></mxfile>`)
	return []byte(b.String())
}

// svg renders the plan (all text escaped).
func (p *NetzplanResponse) svg() string {
	boxen, abs := p.boxen()
	minX, minY, maxX, maxY := 0.0, 0.0, 400.0, 200.0
	for _, x := range abs {
		minX, minY = min(minX, x.x), min(minY, x.y)
		maxX, maxY = max(maxX, x.x+x.w), max(maxY, x.y+x.h)
	}
	w, h := maxX-minX+40, maxY-minY+40
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="%.0f %.0f %.0f %.0f" width="%.0f" height="%.0f" font-family="Inter, Arial, sans-serif">`, minX-20, minY-20, w, h, w, h)
	for _, x := range boxen {
		if !x.container {
			continue
		}
		fmt.Fprintf(&b, `<rect x="%.0f" y="%.0f" width="%.0f" height="%.0f" rx="10" fill="#F7F8FA" stroke="%s" stroke-width="1.5"/>`, x.x, x.y, x.w, x.h, x.farbe)
		fmt.Fprintf(&b, `<rect x="%.0f" y="%.0f" width="%.0f" height="34" rx="10" fill="%s"/>`, x.x, x.y, x.w, x.farbe)
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" font-size="12" font-weight="700" fill="#FFFFFF">%s</text>`, x.x+12, x.y+15, xmlEsc(kuerzenStr(x.label, 48)))
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" font-size="10" fill="#FFFFFF">%s</text>`, x.x+12, x.y+28, xmlEsc(x.sub))
	}
	for _, v := range p.Verbindungen {
		a, ok1 := abs[v.Quelle.String()]
		z, ok2 := abs[v.Ziel.String()]
		if !ok1 || !ok2 {
			continue
		}
		x1, y1, x2, y2 := a.x+a.w/2, a.y+a.h/2, z.x+z.w/2, z.y+z.h/2
		stroke, extra := "#7A8290", ""
		if v.Typ == "angebunden_an" {
			extra = ` stroke-dasharray="4 3"`
		} else if v.Extern && (v.Verschluesselt == nil || !*v.Verschluesselt) {
			stroke, extra = "#B23A48", ` stroke-width="2.2"`
		} else if v.Extern {
			extra = ` stroke-width="2.2"`
		}
		fmt.Fprintf(&b, `<line x1="%.0f" y1="%.0f" x2="%.0f" y2="%.0f" stroke="%s" stroke-width="1.3"%s/>`, x1, y1, x2, y2, stroke, extra)
		if l := v.Protokoll; l != "" {
			if v.Verschluesselt != nil && *v.Verschluesselt {
				l += " (verschlüsselt)"
			}
			fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" font-size="9" fill="#1D2330" text-anchor="middle" paint-order="stroke" stroke="#FFFFFF" stroke-width="3">%s</text>`, (x1+x2)/2, (y1+y2)/2-3, xmlEsc(l))
		}
	}
	for _, x := range boxen {
		if x.container {
			continue
		}
		a := abs[x.id]
		fmt.Fprintf(&b, `<rect x="%.0f" y="%.0f" width="%.0f" height="%.0f" rx="7" fill="#FFFFFF" stroke="%s" stroke-width="1.3"/>`, a.x, a.y, a.w, a.h, x.farbe)
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" font-size="11" font-weight="600" fill="#1D2330">%s</text>`, a.x+10, a.y+21, xmlEsc(kuerzenStr(x.label, 28)))
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" font-size="10" fill="#5A6472">%s</text>`, a.x+10, a.y+38, xmlEsc(x.sub))
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func kuerzenStr(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// getNetzplanExport handles GET /verbuende/{id}/netzplan.{drawio|svg}.
func (s *Server) getNetzplanExport(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	format := chi.URLParam(r, "format")
	if format != "drawio" && format != "svg" {
		writeProblem(w, http.StatusNotFound, "format must be drawio or svg")
		return
	}
	var p *NetzplanResponse
	var d *VerbundDaten
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		p, d, err = ladeNetzplan(r, q, vid)
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	name := "Netzplan - " + d.Verbund.Name + "." + format
	var body []byte
	if format == "drawio" {
		body = p.drawio("Netzplan " + d.Verbund.Name)
		w.Header().Set("Content-Type", "application/vnd.jgraph.mxfile")
	} else {
		body = []byte(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + p.svg())
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", asciiName(name), url.PathEscape(name)))
	_, _ = w.Write(body)
}
