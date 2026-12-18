package httpapi

import (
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

	"github.com/jannikloehr/grisma/backend/internal/report"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// TISAX (VDA ISA): maturity 0–5 per control of an imported ISA catalog. A
// suggestion is derived from the IT-Grundschutz-Check via the ISO/IEC 27001
// references of the ISA (ISA → ISO 27001 → Grundschutz++ → modelled
// requirements).

const tisaxZiel = 3

var reifegradName = []string{"unvollständig", "durchgeführt", "gesteuert", "etabliert", "vorhersagbar", "optimierend"}

type TisaxKontrolle struct {
	AnforderungID  uuid.UUID `json:"anforderungId"`
	Kennung        string    `json:"kennung"`
	Titel          string    `json:"titel"`
	Kapitel        string    `json:"kapitel"`
	Reifegrad      *int      `json:"reifegrad"`
	Bemerkung      string    `json:"bemerkung"`
	ISO            []string  `json:"iso"`
	Vorschlag      *int      `json:"vorschlag"`
	VorschlagBasis string    `json:"vorschlagBasis"` // derived status of the Grundschutz requirements
	Grundlage      int       `json:"grundlage"`      // modelled requirements behind the suggestion
	Version        int32     `json:"version"`
}

type TisaxResponse struct {
	Katalog    *Katalog         `json:"katalog"`
	Ziel       int              `json:"ziel"`
	Reifegrade []string         `json:"reifegrade"`
	Kontrollen []TisaxKontrolle `json:"kontrollen"`
	Statistik  map[string]int   `json:"statistik"`
	Label      *TisaxLabelDTO   `json:"label"`
	// ZielNamen: assessment objectives by key (for the form).
	ZielNamen map[string]string `json:"zielNamen"`
}

var vorschlagAus = map[string]int{"umgesetzt": 3, "teilweise": 2, "nicht_umgesetzt": 1}

func ladeTisax(r *http.Request, q db.Querier, vid uuid.UUID) (*TisaxResponse, error) {
	ctx := r.Context()
	sc := scope(r)
	ks, err := verbundKataloge(r, q, sc.TenantID, vid)
	if err != nil {
		return nil, err
	}
	res := &TisaxResponse{Ziel: tisaxZiel, Reifegrade: reifegradName, Kontrollen: []TisaxKontrolle{}, Statistik: map[string]int{}}
	res.ZielNamen = tisaxZiele
	if l, err := q.GetTisaxLabel(r.Context(), db.GetTisaxLabelParams{TenantID: scope(r).TenantID, VerbundID: vid}); err == nil {
		d := toTisaxLabel(l, heuteStr())
		res.Label = &d
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var kat *db.Katalog
	for i, k := range ks {
		if k.Typ == "tisax" {
			kat = &ks[i]
		}
	}
	if kat == nil {
		return res, nil
	}
	kk := toKatalog(*kat)
	res.Katalog = &kk
	anf, err := q.ListModellierungsAnforderungen(ctx, []uuid.UUID{kat.ID})
	if err != nil {
		return nil, err
	}
	gs, err := q.ListGruppenFuerKataloge(ctx, []uuid.UUID{kat.ID})
	if err != nil {
		return nil, err
	}
	gruppe := map[uuid.UUID]string{}
	for _, g := range gs {
		gruppe[g.ID] = g.Kennung + " " + g.Titel
	}
	maps, err := q.ListMappingsVon(ctx, db.ListMappingsVonParams{Quellen: []string{kat.Kuerzel}, ZielKatalog: "ISO27001"})
	if err != nil {
		return nil, err
	}
	iso := map[string][]string{}
	for _, m := range maps {
		iso[m.QuelleKennung] = append(iso[m.QuelleKennung], m.ZielKennung)
	}
	soa, err := ladeSoa(r, q, vid)
	if err != nil {
		return nil, err
	}
	soaVon := map[string]SoaEintrag{}
	for _, e := range soa.Eintraege {
		soaVon[e.Control] = e
	}
	bew, err := q.ListTisax(ctx, db.ListTisaxParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, err
	}
	bewVon := map[uuid.UUID]db.TisaxBewertung{}
	for _, b := range bew {
		bewVon[b.AnforderungID] = b
	}
	for _, a := range anf {
		if a.ParentID.Valid {
			continue // Sollte-/Zusatzanforderungen belong to the control
		}
		k := TisaxKontrolle{AnforderungID: a.ID, Kennung: a.Kennung, Titel: a.Titel, ISO: nonNilStr(iso[a.Kennung])}
		if a.GruppeID.Valid {
			k.Kapitel = gruppe[uuid.UUID(a.GruppeID.Bytes)]
		}
		var st []string
		for _, c := range k.ISO {
			for _, x := range soaVon[c].Anforderungen {
				st = append(st, x.Status)
			}
		}
		k.Grundlage = len(st)
		k.VorschlagBasis = soaAggregat(st)
		if v, ok := vorschlagAus[k.VorschlagBasis]; ok {
			k.Vorschlag = &v
		}
		if b, ok := bewVon[a.ID]; ok {
			k.Reifegrad, k.Bemerkung, k.Version = int2(b.Reifegrad), b.Bemerkung, b.Version
		}
		switch {
		case k.Reifegrad == nil:
			res.Statistik["offen"]++
		case *k.Reifegrad >= tisaxZiel:
			res.Statistik["erreicht"]++
		default:
			res.Statistik["abweichung"]++
		}
		if k.Vorschlag != nil {
			res.Statistik["mit_vorschlag"]++
		}
		res.Kontrollen = append(res.Kontrollen, k)
	}
	slices.SortStableFunc(res.Kontrollen, func(x, y TisaxKontrolle) int { return compareKennung(x.Kennung, y.Kennung) })
	return res, nil
}

func (s *Server) getTisax(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var res *TisaxResponse
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		res, err = ladeTisax(r, q, vid)
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) putTisax(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	aid, err := uuid.Parse(chi.URLParam(r, "aid"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id")
		return
	}
	var in struct {
		Reifegrad *int   `json:"reifegrad"`
		Bemerkung string `json:"bemerkung"`
		Version   int32  `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if (in.Reifegrad != nil && (*in.Reifegrad < 0 || *in.Reifegrad > 5)) || utf8.RuneCountInString(in.Bemerkung) > 4000 {
		writeProblem(w, http.StatusUnprocessableEntity, "Reifegrad 0–5, Bemerkung max. 4000 Zeichen")
		return
	}
	rg := pgtype.Int2{}
	if in.Reifegrad != nil {
		rg = pgtype.Int2{Int16: int16(*in.Reifegrad), Valid: true}
	}
	sc := scope(r)
	var saved db.TisaxBewertung
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		ks, err := schreibbareKataloge(r, q, sc.TenantID, vid)
		if err != nil {
			return err
		}
		okAnf, err := q.AnforderungInKatalogen(r.Context(), db.AnforderungInKatalogenParams{ID: aid, KatalogIds: katalogIDs(ks)})
		if err != nil {
			return err
		}
		if !okAnf {
			return errAnforderungFremd
		}
		if in.Version == 0 {
			saved, err = q.InsertTisax(r.Context(), db.InsertTisaxParams{TenantID: sc.TenantID, VerbundID: vid, AnforderungID: aid, Reifegrad: rg,
				Bemerkung: strings.TrimSpace(in.Bemerkung), CreatedBy: principal(r).Username})
			if pgCode(err) == pgUniqueViolation {
				return errVersionConflict
			}
			return err
		}
		saved, err = q.UpdateTisax(r.Context(), db.UpdateTisaxParams{Reifegrad: rg, Bemerkung: strings.TrimSpace(in.Bemerkung), CreatedBy: principal(r).Username,
			TenantID: sc.TenantID, VerbundID: vid, AnforderungID: aid, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errAnforderungFremd):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int32{"version": saved.Version})
	}
}

// tisaxReport renders the ISA result (maturity per control vs. target 3).
func (b *reportBuilder) tisaxReport(doc *report.Dokument, res *TisaxResponse) {
	if res.Katalog == nil {
		doc.Abschnitte = []report.Abschnitt{{Titel: "Kein ISA-Katalog", Tabellen: []report.Tabelle{{Titel: "Hinweis", Spalten: []string{"Hinweis"},
			Zeilen: [][]report.Zelle{{{Text: "Dem Informationsverbund ist kein importierter VDA-ISA-Katalog (Typ tisax) zugeordnet."}}}}}}}
		return
	}
	t := report.Tabelle{Titel: "Reifegrade je Kontrolle", Spalten: []string{"Kontrolle", "Kontrollfrage", "Kapitel", "Reifegrad", "Ziel", "Vorschlag aus Grundschutz", "ISO 27001", "Bemerkung"},
		Breiten: []int{2, 8, 4, 3, 1, 3, 3, 6}, BlattName: "ISA-Ergebnis"}
	summe, n := 0, 0
	for _, k := range res.Kontrollen {
		rg := report.Zelle{Text: "–", Ton: report.TonGrau}
		if k.Reifegrad != nil {
			summe += *k.Reifegrad
			n++
			rg = report.Zelle{Text: fmt.Sprintf("%d %s", *k.Reifegrad, reifegradName[*k.Reifegrad]), Ton: tonWenn(*k.Reifegrad < tisaxZiel, report.TonRot), Fett: true}
			if *k.Reifegrad >= tisaxZiel {
				rg.Ton = report.TonGruen
			}
		}
		v := "–"
		if k.Vorschlag != nil {
			v = fmt.Sprintf("%d (%s)", *k.Vorschlag, soaStatusLabel[k.VorschlagBasis].label)
		}
		t.Zeilen = append(t.Zeilen, []report.Zelle{{Text: k.Kennung, Fett: true}, {Text: k.Titel}, {Text: k.Kapitel}, rg, {Text: fmt.Sprint(tisaxZiel)},
			{Text: v}, {Text: strings.Join(k.ISO, ", ")}, {Text: k.Bemerkung}})
	}
	s := res.Statistik
	avg := "–"
	if n > 0 {
		avg = fmt.Sprintf("%.2f", float64(summe)/float64(n))
	}
	doc.Abschnitte = []report.Abschnitt{
		{Titel: "Übersicht", Absaetze: []string{
			"Ergebnis des VDA Information Security Assessment (ISA) für " + res.Katalog.Titel + ". Zielreifegrad je Kontrolle: 3 (etabliert).",
			"Vorschläge leiten sich aus dem IT-Grundschutz-Check ab: über die ISO/IEC-27001-Verweise des ISA und die BSI-Zuordnung ISO 27001 → Grundschutz++.",
		}, Kennzahlen: []report.Kennzahl{
			{Titel: "Kontrollen", Wert: fmt.Sprint(len(res.Kontrollen))},
			{Titel: "Ziel erreicht", Wert: fmt.Sprint(s["erreicht"]), Ton: report.TonGruen},
			{Titel: "Unter Ziel", Wert: fmt.Sprint(s["abweichung"]), Ton: tonWenn(s["abweichung"] > 0, report.TonRot)},
			{Titel: "Nicht bewertet", Wert: fmt.Sprint(s["offen"]), Ton: tonWenn(s["offen"] > 0, report.TonGelb)},
			{Titel: "Mittlerer Reifegrad", Wert: avg},
		}},
		{Titel: "Kontrollen", Tabellen: []report.Tabelle{t}, Seitenumbruch: true},
	}
	doc.CSVTabelle = 0
}
