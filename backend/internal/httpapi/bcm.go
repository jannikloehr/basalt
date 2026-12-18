package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/propagation"
	"github.com/jannikloehr/grisma/backend/internal/registry"
	"github.com/jannikloehr/grisma/backend/internal/report"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// Business Continuity Management nach BSI-Standard 200-4: Business-Impact-
// Analyse je Geschäftsprozess (Schadensmatrix über Zeitfenster → maximal
// tolerierbare Ausfallzeit, Wiederanlaufziele), Vererbung der RTO auf die
// unterstützenden Ressourcen nach dem Minimumprinzip und Abgleich mit der
// tatsächlichen Wiederanlaufzeit (WAZ).

var biaZeitfenster = []struct {
	Stunden int    `json:"stunden"`
	Label   string `json:"label"`
}{{4, "4 Stunden"}, {24, "1 Tag"}, {72, "3 Tage"}, {168, "1 Woche"}, {336, "2 Wochen"}, {720, "1 Monat"}}

var biaKategorien = []struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}{
	{"aufgabe", "Beeinträchtigung der Aufgabenerfüllung"},
	{"finanziell", "Finanzielle Auswirkungen"},
	{"reputation", "Ansehen / Reputation"},
	{"recht", "Verstoß gegen Gesetze, Vorschriften, Verträge"},
	{"personen", "Beeinträchtigung der körperlichen Unversehrtheit"},
}

var biaStufen = []string{"keine", "gering", "mittel", "hoch", "sehr hoch"}

const (
	biaSchwelle        = 4  // Schadenshöhe, ab der der Ausfall nicht mehr tolerierbar ist (sehr hoch)
	biaZeitkritischBis = 72 // MTA bis einschließlich 72 h: zeitkritischer Prozess
)

type BiaDTO struct {
	ZielobjektID  uuid.UUID        `json:"zielobjektId"`
	Schaden       map[string][]int `json:"schaden"`
	MtaManuell    *int             `json:"mtaManuell"`
	MtaAbgeleitet *int             `json:"mtaAbgeleitet"`
	Mta           *int             `json:"mta"`
	Rto           *int             `json:"rto"`
	Rpo           *int             `json:"rpo"`
	Notbetrieb    string           `json:"notbetrieb"`
	Begruendung   string           `json:"begruendung"`
	Zeitkritisch  bool             `json:"zeitkritisch"`
	Version       int32            `json:"version"`
}

type BcmRessource struct {
	ZielobjektID uuid.UUID   `json:"zielobjektId"`
	RtoBenoetigt *int        `json:"rtoBenoetigt"` // strictest RTO of the dependent processes
	Quellen      []uuid.UUID `json:"quellen"`      // processes determining it
	Waz          *int        `json:"waz"`
	RpoIst       *int        `json:"rpoIst"`
	RpoBenoetigt *int        `json:"rpoBenoetigt"`
	Bemerkung    string      `json:"bemerkung"`
	Luecke       bool        `json:"luecke"` // WAZ above the required RTO (or RPO)
	Version      int32       `json:"version"`
}

type BcmResponse struct {
	Zeitfenster any            `json:"zeitfenster"`
	Kategorien  any            `json:"kategorien"`
	Stufen      []string       `json:"stufen"`
	Prozesse    []BiaDTO       `json:"prozesse"`
	Ressourcen  []BcmRessource `json:"ressourcen"`
	Statistik   map[string]int `json:"statistik"`
}

func i4(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

func toI4(v *int) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*v), Valid: true}
}

// mtaAus derives the MTA: the first time window in which any damage
// category reaches the threshold.
func mtaAus(schaden map[string][]int) *int {
	for i, z := range biaZeitfenster {
		for _, k := range biaKategorien {
			if s := schaden[k.Key]; i < len(s) && s[i] >= biaSchwelle {
				h := z.Stunden
				return &h
			}
		}
	}
	return nil
}

func ladeBcm(r *http.Request, q db.Querier, vid uuid.UUID) (*BcmResponse, *VerbundDaten, error) {
	ctx := r.Context()
	sc := scope(r)
	d, err := ladeVerbundDatenIn(r, q, vid)
	if err != nil {
		return nil, nil, err
	}
	bias, err := q.ListBia(ctx, db.ListBiaParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, nil, err
	}
	ress, err := q.ListBcmRessourcen(ctx, db.ListBcmRessourcenParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, nil, err
	}
	biaVon := map[uuid.UUID]db.Bium{}
	for _, x := range bias {
		biaVon[x.ZielobjektID] = x
	}
	resVon := map[uuid.UUID]db.BcmRessource{}
	for _, x := range ress {
		resVon[x.ZielobjektID] = x
	}
	res := &BcmResponse{Zeitfenster: biaZeitfenster, Kategorien: biaKategorien, Stufen: biaStufen, Prozesse: []BiaDTO{}, Ressourcen: []BcmRessource{}, Statistik: map[string]int{}}
	b := reportBuilder{d: d, objekte: map[uuid.UUID]db.Zielobjekt{}}
	for _, o := range d.Objekte {
		b.objekte[o.ID] = o
	}
	var nodesRTO, nodesRPO []propagation.Node
	for _, o := range b.sortedObjekte() {
		if o.Typ == "geschaeftsprozess" {
			dto := BiaDTO{ZielobjektID: o.ID, Schaden: map[string][]int{}}
			if x, ok := biaVon[o.ID]; ok {
				_ = json.Unmarshal(x.Schaden, &dto.Schaden)
				dto.MtaManuell, dto.Rto, dto.Rpo = i4(x.MtaStunden), i4(x.RtoStunden), i4(x.RpoStunden)
				dto.Notbetrieb, dto.Begruendung, dto.Version = x.Notbetrieb, x.Begruendung, x.Version
			}
			dto.MtaAbgeleitet = mtaAus(dto.Schaden)
			dto.Mta = dto.MtaAbgeleitet
			if dto.MtaManuell != nil {
				dto.Mta = dto.MtaManuell
			}
			dto.Zeitkritisch = dto.Mta != nil && *dto.Mta <= biaZeitkritischBis
			if dto.Zeitkritisch {
				res.Statistik["zeitkritisch"]++
			}
			if dto.Version > 0 {
				res.Statistik["bia"]++
			}
			res.Prozesse = append(res.Prozesse, dto)
			nodesRTO = append(nodesRTO, propagation.Node{ID: o.ID.String(), Method: propagation.Manual, Manual: dto.Rto})
			nodesRPO = append(nodesRPO, propagation.Node{ID: o.ID.String(), Method: propagation.Manual, Manual: dto.Rpo})
			continue
		}
		if t, ok := registry.ObjekttypByKey(o.Typ); ok && t.Kategorie != registry.KatOrganisation {
			nodesRTO = append(nodesRTO, propagation.Node{ID: o.ID.String(), Method: propagation.Inherit})
			nodesRPO = append(nodesRPO, propagation.Node{ID: o.ID.String(), Method: propagation.Inherit})
		}
	}
	vererbung := registry.VererbungTypen()
	var edges []propagation.Edge
	for _, e := range d.Beziehungen {
		if slices.Contains(vererbung, e.Typ) {
			edges = append(edges, propagation.Edge{From: e.QuelleID.String(), To: e.ZielID.String()})
		}
	}
	rto, err := propagation.Propagate(nodesRTO, edges, propagation.Min)
	if err != nil {
		return nil, nil, err
	}
	rpo, err := propagation.Propagate(nodesRPO, edges, propagation.Min)
	if err != nil {
		return nil, nil, err
	}
	for _, n := range nodesRTO {
		if n.Method != propagation.Inherit {
			continue
		}
		id := uuid.MustParse(n.ID)
		r := BcmRessource{ZielobjektID: id, RtoBenoetigt: rto[n.ID].Inherited, RpoBenoetigt: rpo[n.ID].Inherited, Quellen: []uuid.UUID{}}
		for _, s := range rto[n.ID].Sources {
			r.Quellen = append(r.Quellen, uuid.MustParse(s))
		}
		if x, ok := resVon[id]; ok {
			r.Waz, r.RpoIst, r.Bemerkung, r.Version = i4(x.WazStunden), i4(x.RpoStunden), x.Bemerkung, x.Version
		}
		r.Luecke = (r.RtoBenoetigt != nil && r.Waz != nil && *r.Waz > *r.RtoBenoetigt) ||
			(r.RpoBenoetigt != nil && r.RpoIst != nil && *r.RpoIst > *r.RpoBenoetigt)
		if r.RtoBenoetigt == nil && r.Version == 0 {
			continue // not needed by any assessed process
		}
		if r.RtoBenoetigt != nil {
			res.Statistik["ressourcen"]++
			if r.Waz == nil {
				res.Statistik["ohne_waz"]++
			}
		}
		if r.Luecke {
			res.Statistik["luecken"]++
		}
		res.Ressourcen = append(res.Ressourcen, r)
	}
	return res, d, nil
}

func (s *Server) getBcm(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var res *BcmResponse
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		res, _, err = ladeBcm(r, q, vid)
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func stunden(v *int) bool { return v == nil || (*v >= 0 && *v <= 100000) }

// biaFehler checks a business impact analysis (also from an archive); ""
// when valid.
func biaFehler(schadenIn map[string][]int, mtaManuell, rto, rpo *int, notbetrieb, begruendung string) string {
	for k, v := range schadenIn {
		if !slices.ContainsFunc(biaKategorien, func(c struct {
			Key   string `json:"key"`
			Label string `json:"label"`
		}) bool {
			return c.Key == k
		}) || len(v) > len(biaZeitfenster) {
			return "schaden: unbekannte Kategorie oder zu viele Zeitfenster"
		}
		for i, x := range v {
			if x < 0 || x > 4 || (i > 0 && x < v[i-1]) {
				return "Schadenshöhe 0–4, über die Zeit nicht abnehmend"
			}
		}
	}
	mta := mtaManuell
	if mta == nil {
		mta = mtaAus(schadenIn)
	}
	switch {
	case !stunden(mtaManuell) || !stunden(rto) || !stunden(rpo) || (mtaManuell != nil && *mtaManuell < 1):
		return "Stundenangaben 0–100000"
	case rto != nil && mta != nil && *rto > *mta:
		return fmt.Sprintf("Die Wiederanlaufzeit (RTO) muss kleiner oder gleich der maximal tolerierbaren Ausfallzeit (%d h) sein", *mta)
	case mtaManuell != nil && strings.TrimSpace(begruendung) == "":
		return "Eine manuell festgelegte MTA muss begründet werden"
	case utf8.RuneCountInString(notbetrieb) > 4000 || utf8.RuneCountInString(begruendung) > 4000:
		return "text too long"
	}
	return ""
}

func (s *Server) putBia(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	zid, err := uuid.Parse(chi.URLParam(r, "zid"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid zielobjekt id")
		return
	}
	var in struct {
		Schaden     map[string][]int `json:"schaden"`
		MtaManuell  *int             `json:"mtaManuell"`
		Rto         *int             `json:"rto"`
		Rpo         *int             `json:"rpo"`
		Notbetrieb  string           `json:"notbetrieb"`
		Begruendung string           `json:"begruendung"`
		Version     int32            `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if msg := biaFehler(in.Schaden, in.MtaManuell, in.Rto, in.Rpo, in.Notbetrieb, in.Begruendung); msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	mta := in.MtaManuell
	if mta == nil {
		mta = mtaAus(in.Schaden)
	}
	schaden, _ := json.Marshal(in.Schaden)
	if in.Schaden == nil {
		schaden = []byte("{}")
	}
	sc := scope(r)
	var saved db.Bium
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		z, err := q.GetZielobjekt(r.Context(), db.GetZielobjektParams{TenantID: sc.TenantID, ID: zid})
		if err != nil || z.VerbundID != vid || z.Typ != "geschaeftsprozess" {
			return errZielFremd
		}
		if in.Version == 0 {
			saved, err = q.InsertBia(r.Context(), db.InsertBiaParams{TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: zid, Schaden: schaden,
				MtaStunden: toI4(in.MtaManuell), RtoStunden: toI4(in.Rto), RpoStunden: toI4(in.Rpo), Notbetrieb: in.Notbetrieb,
				Begruendung: strings.TrimSpace(in.Begruendung), CreatedBy: principal(r).Username})
			if pgCode(err) == pgUniqueViolation {
				return errVersionConflict
			}
			return err
		}
		saved, err = q.UpdateBia(r.Context(), db.UpdateBiaParams{Schaden: schaden, MtaStunden: toI4(in.MtaManuell), RtoStunden: toI4(in.Rto),
			RpoStunden: toI4(in.Rpo), Notbetrieb: in.Notbetrieb, Begruendung: strings.TrimSpace(in.Begruendung), CreatedBy: principal(r).Username,
			TenantID: sc.TenantID, ZielobjektID: zid, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, errZielFremd):
		writeProblem(w, http.StatusUnprocessableEntity, "Geschäftsprozess dieses Informationsverbunds erwartet")
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "BIA was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int32{"version": saved.Version})
	}
}

func (s *Server) putBcmRessource(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	zid, err := uuid.Parse(chi.URLParam(r, "zid"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid zielobjekt id")
		return
	}
	var in struct {
		Waz       *int   `json:"waz"`
		RpoIst    *int   `json:"rpoIst"`
		Bemerkung string `json:"bemerkung"`
		Version   int32  `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if !stunden(in.Waz) || !stunden(in.RpoIst) || utf8.RuneCountInString(in.Bemerkung) > 4000 {
		writeProblem(w, http.StatusUnprocessableEntity, "Stundenangaben 0–100000, Bemerkung max. 4000 Zeichen")
		return
	}
	sc := scope(r)
	var saved db.BcmRessource
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		z, err := q.GetZielobjekt(r.Context(), db.GetZielobjektParams{TenantID: sc.TenantID, ID: zid})
		if err != nil || z.VerbundID != vid || z.Typ == "geschaeftsprozess" {
			return errZielFremd
		}
		if in.Version == 0 {
			saved, err = q.InsertBcmRessource(r.Context(), db.InsertBcmRessourceParams{TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: zid,
				WazStunden: toI4(in.Waz), RpoStunden: toI4(in.RpoIst), Bemerkung: in.Bemerkung, CreatedBy: principal(r).Username})
			if pgCode(err) == pgUniqueViolation {
				return errVersionConflict
			}
			return err
		}
		saved, err = q.UpdateBcmRessource(r.Context(), db.UpdateBcmRessourceParams{WazStunden: toI4(in.Waz), RpoStunden: toI4(in.RpoIst),
			Bemerkung: in.Bemerkung, CreatedBy: principal(r).Username, TenantID: sc.TenantID, ZielobjektID: zid, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, errZielFremd):
		writeProblem(w, http.StatusUnprocessableEntity, "Ressource dieses Informationsverbunds erwartet")
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "resource was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int32{"version": saved.Version})
	}
}

func stdText(v *int) string {
	if v == nil {
		return "–"
	}
	switch {
	case *v%720 == 0 && *v >= 720:
		return fmt.Sprintf("%d Monat(e)", *v/720)
	case *v%168 == 0 && *v >= 168:
		return fmt.Sprintf("%d Woche(n)", *v/168)
	case *v%24 == 0 && *v >= 24:
		return fmt.Sprintf("%d Tag(e)", *v/24)
	}
	return fmt.Sprintf("%d h", *v)
}

// biaReport renders the Business-Impact-Analyse (BSI 200-4).
func (b *reportBuilder) biaReport(doc *report.Dokument, res *BcmResponse) {
	pt := report.Tabelle{Titel: "Geschäftsprozesse", Spalten: []string{"Geschäftsprozess", "MTA", "RTO", "RPO", "zeitkritisch", "Notbetrieb", "Begründung"},
		Breiten: []int{5, 2, 2, 2, 2, 6, 6}, BlattName: "Prozesse"}
	for _, p := range res.Prozesse {
		zk := report.Zelle{Text: "nein"}
		if p.Zeitkritisch {
			zk = report.Zelle{Text: "ja", Ton: report.TonOrange, Fett: true}
		}
		mta := stdText(p.Mta)
		if p.MtaManuell != nil {
			mta += " (manuell)"
		}
		pt.Zeilen = append(pt.Zeilen, []report.Zelle{{Text: b.zielName(&p.ZielobjektID), Fett: true}, {Text: mta}, {Text: stdText(p.Rto)}, {Text: stdText(p.Rpo)}, zk,
			{Text: p.Notbetrieb}, {Text: p.Begruendung}})
	}
	sp := []string{"Geschäftsprozess", "Schadenskategorie"}
	br := []int{5, 6}
	for _, z := range biaZeitfenster {
		sp = append(sp, z.Label)
		br = append(br, 2)
	}
	st := report.Tabelle{Titel: "Schadensanalyse", Spalten: sp, Breiten: br, BlattName: "Schadensanalyse"}
	tone := []report.Ton{report.TonKein, report.TonGruen, report.TonGelb, report.TonOrange, report.TonRot}
	for _, p := range res.Prozesse {
		for _, k := range biaKategorien {
			v := p.Schaden[k.Key]
			if len(v) == 0 {
				continue
			}
			row := []report.Zelle{{Text: b.zielName(&p.ZielobjektID)}, {Text: k.Label}}
			for i := range biaZeitfenster {
				if i < len(v) {
					row = append(row, report.Zelle{Text: biaStufen[v[i]], Ton: tone[v[i]]})
				} else {
					row = append(row, report.Zelle{})
				}
			}
			st.Zeilen = append(st.Zeilen, row)
		}
	}
	rt := report.Tabelle{Titel: "Ressourcen und Wiederanlauf", Spalten: []string{"Ressource", "benötigte RTO", "bestimmt durch", "WAZ (tatsächlich)", "RPO benötigt / ist", "Bewertung"},
		Breiten: []int{5, 2, 6, 2, 3, 3}, BlattName: "Ressourcen"}
	for _, x := range res.Ressourcen {
		var q []string
		for _, id := range x.Quellen {
			q = append(q, b.zielName(&id))
		}
		bew := report.Zelle{Text: "ausreichend", Ton: report.TonGruen}
		switch {
		case x.Luecke:
			bew = report.Zelle{Text: "Lücke", Ton: report.TonRot, Fett: true}
		case x.Waz == nil:
			bew = report.Zelle{Text: "WAZ fehlt", Ton: report.TonGelb}
		}
		rt.Zeilen = append(rt.Zeilen, []report.Zelle{{Text: b.zielName(&x.ZielobjektID)}, {Text: stdText(x.RtoBenoetigt)}, {Text: strings.Join(q, ", ")},
			{Text: stdText(x.Waz)}, {Text: stdText(x.RpoBenoetigt) + " / " + stdText(x.RpoIst)}, bew})
	}
	s := res.Statistik
	doc.Abschnitte = []report.Abschnitt{
		{Titel: "Übersicht", Absaetze: []string{
			"Business-Impact-Analyse nach BSI-Standard 200-4. Die maximal tolerierbare Ausfallzeit (MTA) ergibt sich aus dem ersten Zeitfenster, in dem ein Schaden „sehr hoch“ erreicht; zeitkritisch sind Prozesse mit einer MTA bis 72 Stunden.",
			"Die Wiederanlaufzeiten (RTO) der Prozesse werden über die Abhängigkeiten nach dem Minimumprinzip auf die unterstützenden Ressourcen übertragen und mit deren tatsächlicher Wiederanlaufzeit (WAZ) verglichen.",
		}, Kennzahlen: []report.Kennzahl{
			{Titel: "Prozesse mit BIA", Wert: fmt.Sprintf("%d von %d", s["bia"], len(res.Prozesse))},
			{Titel: "Zeitkritische Prozesse", Wert: fmt.Sprint(s["zeitkritisch"]), Ton: tonWenn(s["zeitkritisch"] > 0, report.TonOrange)},
			{Titel: "Ressourcen ohne WAZ", Wert: fmt.Sprint(s["ohne_waz"]), Ton: tonWenn(s["ohne_waz"] > 0, report.TonGelb)},
			{Titel: "Wiederanlauf-Lücken", Wert: fmt.Sprint(s["luecken"]), Ton: tonWenn(s["luecken"] > 0, report.TonRot)},
		}, Tabellen: []report.Tabelle{pt}},
		{Titel: "Schadensanalyse", Tabellen: []report.Tabelle{st}, Seitenumbruch: true},
		{Titel: "Ressourcen und Wiederanlauf", Tabellen: []report.Tabelle{rt}, Seitenumbruch: true},
	}
	doc.CSVTabelle = 2
}
