package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Erklärung zur Anwendbarkeit (Statement of Applicability) for ISO/IEC 27001
// Annex A. The implementation status is derived from the IT-Grundschutz-Check
// via the BSI mappings ISO 27001 → Grundschutz++ (and Kompendium →
// Grundschutz++ for Verbünde modelled with the Kompendium). Control titles
// are copyrighted by ISO and only shown if the tenant imported the standard
// as own catalog (typ "iso27001").

var soaThemen = map[string]string{"5": "Organisatorische Maßnahmen", "6": "Personenbezogene Maßnahmen", "7": "Physische Maßnahmen", "8": "Technologische Maßnahmen"}
var soaAnzahl = map[string]int{"5": 37, "6": 8, "7": 14, "8": 34}
var soaGruende = []string{"gesetzlich", "vertraglich", "risiko", "geschaeft", "best-practice"}
var soaStatus = []string{"umgesetzt", "teilweise", "geplant", "nicht_umgesetzt"}

type SoaAnforderung struct {
	Kennung string `json:"kennung"`
	Titel   string `json:"titel"`
	Ziel    string `json:"ziel"`
	Status  string `json:"status"`
}

type SoaEintrag struct {
	Control          string           `json:"control"`
	Thema            string           `json:"thema"`
	Titel            string           `json:"titel"`
	Anwendbar        bool             `json:"anwendbar"`
	Gruende          []string         `json:"gruende"`
	Begruendung      string           `json:"begruendung"`
	Status           *string          `json:"status"`           // manual
	StatusAbgeleitet string           `json:"statusAbgeleitet"` // from the check; "" = no mapped requirement modelled
	StatusEffektiv   string           `json:"statusEffektiv"`
	Bemerkung        string           `json:"bemerkung"`
	Zuordnungen      int              `json:"zuordnungen"` // mapped GS++ requirements
	Anforderungen    []SoaAnforderung `json:"anforderungen"`
	Version          int32            `json:"version"`
}

type SoaResponse struct {
	Eintraege []SoaEintrag   `json:"eintraege"`
	Statistik map[string]int `json:"statistik"`
	Titel     bool           `json:"titel"` // titles from an imported ISO catalog
}

func soaControls() []string {
	var out []string
	for _, t := range []string{"5", "6", "7", "8"} {
		for i := 1; i <= soaAnzahl[t]; i++ {
			out = append(out, t+"."+strconv.Itoa(i))
		}
	}
	return out
}

// aggregate derives a status from the statuses of the mapped requirements.
func soaAggregat(st []string) string {
	if len(st) == 0 {
		return ""
	}
	n := map[string]int{}
	for _, s := range st {
		n[s]++
	}
	switch {
	case n["ja"]+n["entbehrlich"] == len(st):
		return "umgesetzt"
	case n["ja"]+n["teilweise"] > 0:
		return "teilweise"
	case n["nein"] > 0:
		return "nicht_umgesetzt"
	}
	return "offen"
}

func ladeSoa(r *http.Request, q db.Querier, vid uuid.UUID) (*SoaResponse, error) {
	ctx := r.Context()
	sc := scope(r)
	d, err := ladeVerbundDatenIn(r, q, vid)
	if err != nil {
		return nil, err
	}
	maps, err := q.ListSystemMappingsNach(ctx, db.ListSystemMappingsNachParams{ZielKatalog: "GSPP", Quellen: []string{"ISO27001", "ITGS2023"}})
	if err != nil {
		return nil, err
	}
	isoZu := map[string][]string{}  // ISO control → GS++ Kennungen
	kompZu := map[string][]string{} // Kompendium Kennung → GS++ Kennungen
	for _, m := range maps {
		switch m.QuelleKatalog {
		case "ISO27001":
			isoZu[m.QuelleKennung] = append(isoZu[m.QuelleKennung], m.ZielKennung)
		case "ITGS2023":
			k, _, _ := strings.Cut(m.QuelleKennung, "-UA.")
			if !slices.Contains(kompZu[k], m.ZielKennung) {
				kompZu[k] = append(kompZu[k], m.ZielKennung)
			}
		}
	}
	// Catalog Kürzel of the modelled requirements.
	kuerzel := map[uuid.UUID]string{}
	for _, k := range d.Modellierung.Kataloge {
		kuerzel[k.ID] = k.Kuerzel
	}
	b := reportBuilder{d: d, objekte: map[uuid.UUID]db.Zielobjekt{}}
	for _, o := range d.Objekte {
		b.objekte[o.ID] = o
	}
	proGSPP := map[string][]SoaAnforderung{}
	for _, c := range b.zeilen(nil) {
		var ziele []string
		switch kuerzel[c.a.KatalogID] {
		case "GSPP":
			ziele = []string{c.a.Kennung}
		case "ITGS2023":
			ziele = kompZu[c.a.Kennung]
		}
		for _, g := range ziele {
			proGSPP[g] = append(proGSPP[g], SoaAnforderung{Kennung: c.a.Kennung, Titel: c.a.Titel, Ziel: b.zielName(c.ziel), Status: c.e.Status})
		}
	}
	gespeichert, err := q.ListSoa(ctx, db.ListSoaParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, err
	}
	byControl := map[string]db.SoaEintrag{}
	for _, e := range gespeichert {
		byControl[e.Control] = e
	}
	titel, err := isoTitel(r, q)
	if err != nil {
		return nil, err
	}
	res := &SoaResponse{Eintraege: []SoaEintrag{}, Statistik: map[string]int{}, Titel: len(titel) > 0}
	for _, c := range soaControls() {
		thema, _, _ := strings.Cut(c, ".")
		e := SoaEintrag{Control: c, Thema: soaThemen[thema], Titel: titel[c], Anwendbar: true, Gruende: []string{}, Anforderungen: []SoaAnforderung{}}
		if x, ok := byControl[c]; ok {
			e.Anwendbar, e.Gruende, e.Begruendung, e.Bemerkung, e.Version = x.Anwendbar, nonNilStr(x.Gruende), x.Begruendung, x.Bemerkung, x.Version
			if x.Status.Valid {
				s := x.Status.String
				e.Status = &s
			}
		}
		var st []string
		for _, g := range isoZu[c] {
			e.Zuordnungen++
			for _, a := range proGSPP[g] {
				st = append(st, a.Status)
				if len(e.Anforderungen) < 50 {
					e.Anforderungen = append(e.Anforderungen, a)
				}
			}
		}
		e.StatusAbgeleitet = soaAggregat(st)
		e.StatusEffektiv = e.StatusAbgeleitet
		if e.Status != nil {
			e.StatusEffektiv = *e.Status
		}
		if !e.Anwendbar {
			e.StatusEffektiv = "nicht_anwendbar"
		}
		res.Statistik[cmpOr(e.StatusEffektiv, "ohne_bezug")]++
		if e.Anwendbar && len(e.Gruende) == 0 {
			res.Statistik["ohne_grund"]++
		}
		res.Eintraege = append(res.Eintraege, e)
	}
	return res, nil
}

// isoTitel reads control titles from an imported own ISO 27001 catalog.
func isoTitel(r *http.Request, q db.Querier) (map[string]string, error) {
	ks, err := q.ListKataloge(r.Context())
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, k := range ks {
		if !k.TenantID.Valid || !k.Aktuell || k.Typ != "iso27001" {
			continue
		}
		rows, err := q.ListModellierungsAnforderungen(r.Context(), []uuid.UUID{k.ID})
		if err != nil {
			return nil, err
		}
		for _, a := range rows {
			id := strings.TrimPrefix(strings.TrimPrefix(a.Kennung, "A."), "A")
			if _, ok := out[id]; !ok {
				out[id] = a.Titel
			}
		}
	}
	return out, nil
}

func (s *Server) getSoa(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var res *SoaResponse
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		res, err = ladeSoa(r, q, vid)
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) putSoa(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	control := chi.URLParam(r, "control")
	if !slices.Contains(soaControls(), control) {
		writeProblem(w, http.StatusNotFound, "unknown control")
		return
	}
	var in struct {
		Anwendbar   bool     `json:"anwendbar"`
		Gruende     []string `json:"gruende"`
		Begruendung string   `json:"begruendung"`
		Status      *string  `json:"status"`
		Bemerkung   string   `json:"bemerkung"`
		Version     int32    `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Begruendung = strings.TrimSpace(in.Begruendung)
	if in.Gruende == nil {
		in.Gruende = []string{}
	}
	for _, g := range in.Gruende {
		if !slices.Contains(soaGruende, g) {
			writeProblem(w, http.StatusUnprocessableEntity, "gruende: "+strings.Join(soaGruende, ", "))
			return
		}
	}
	switch {
	case !in.Anwendbar && in.Begruendung == "":
		writeProblem(w, http.StatusUnprocessableEntity, "Der Ausschluss eines Controls muss begründet werden")
		return
	case in.Status != nil && !slices.Contains(soaStatus, *in.Status):
		writeProblem(w, http.StatusUnprocessableEntity, "status: "+strings.Join(soaStatus, ", "))
		return
	case utf8.RuneCountInString(in.Begruendung) > 4000 || utf8.RuneCountInString(in.Bemerkung) > 4000:
		writeProblem(w, http.StatusUnprocessableEntity, "text too long")
		return
	}
	st := pgtype.Text{}
	if in.Status != nil {
		st = pgtype.Text{String: *in.Status, Valid: true}
	}
	sc := scope(r)
	var saved db.SoaEintrag
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		var err error
		if in.Version == 0 {
			saved, err = q.InsertSoa(r.Context(), db.InsertSoaParams{TenantID: sc.TenantID, VerbundID: vid, Control: control, Anwendbar: in.Anwendbar,
				Gruende: in.Gruende, Begruendung: in.Begruendung, Status: st, Bemerkung: in.Bemerkung, CreatedBy: principal(r).Username})
			if pgCode(err) == pgUniqueViolation {
				return errVersionConflict
			}
			return err
		}
		saved, err = q.UpdateSoa(r.Context(), db.UpdateSoaParams{Anwendbar: in.Anwendbar, Gruende: in.Gruende, Begruendung: in.Begruendung, Status: st,
			Bemerkung: in.Bemerkung, CreatedBy: principal(r).Username, TenantID: sc.TenantID, VerbundID: vid, Control: control, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "SoA entry was modified by someone else; reload and retry")
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int32{"version": saved.Version})
	}
}

var soaStatusLabel = map[string]struct {
	label string
	ton   report.Ton
}{
	"umgesetzt": {"umgesetzt", report.TonGruen}, "teilweise": {"teilweise", report.TonGelb}, "geplant": {"geplant", report.TonBlau},
	"nicht_umgesetzt": {"nicht umgesetzt", report.TonRot}, "offen": {"nicht bewertet", report.TonGrau}, "": {"kein Bezug", report.TonGrau},
	"nicht_anwendbar": {"nicht anwendbar", report.TonGrau},
}

var soaGrundLabel = map[string]string{"gesetzlich": "gesetzlich", "vertraglich": "vertraglich", "risiko": "Risikobehandlung", "geschaeft": "Geschäftsanforderung", "best-practice": "Best Practice"}

// soaReport renders the Statement of Applicability.
func (b *reportBuilder) soaReport(doc *report.Dokument, res *SoaResponse) {
	t := report.Tabelle{Titel: "Erklärung zur Anwendbarkeit", Spalten: []string{"Control", "Thema", "Titel", "anwendbar", "Gründe / Begründung", "Umsetzung", "Grundlage"},
		Breiten: []int{2, 4, 6, 2, 7, 3, 6}, BlattName: "SoA"}
	for _, e := range res.Eintraege {
		gr := make([]string, 0, len(e.Gruende))
		for _, g := range e.Gruende {
			gr = append(gr, soaGrundLabel[g])
		}
		begr := strings.TrimSpace(strings.Join(gr, ", ") + "\n" + e.Begruendung)
		an := report.Zelle{Text: "ja"}
		if !e.Anwendbar {
			an = report.Zelle{Text: "nein", Ton: report.TonGrau}
		}
		st := soaStatusLabel[e.StatusEffektiv]
		grundlage := fmt.Sprintf("%d modellierte Anforderungen zu %d GS++-Zuordnungen", len(e.Anforderungen), e.Zuordnungen)
		if e.Status != nil {
			grundlage += " (manuell festgelegt)"
		}
		t.Zeilen = append(t.Zeilen, []report.Zelle{{Text: "A." + e.Control, Fett: true}, {Text: e.Thema}, {Text: cmpOr(e.Titel, "–")}, an,
			{Text: cmpOr(begr, "–")}, {Text: st.label, Ton: st.ton}, {Text: grundlage}})
	}
	s := res.Statistik
	anw := len(res.Eintraege) - s["nicht_anwendbar"]
	doc.Abschnitte = []report.Abschnitt{
		{Titel: "Übersicht", Absaetze: []string{
			"Erklärung zur Anwendbarkeit nach ISO/IEC 27001:2022, 6.1.3 d) für die Maßnahmen aus Anhang A. Der Umsetzungsstand ergibt sich aus dem IT-Grundschutz-Check über die Zuordnung des BSI (ISO/IEC 27001 Anhang A → Grundschutz++), sofern er nicht manuell festgelegt wurde.",
			map[bool]string{true: "", false: "Die Titel der Controls sind urheberrechtlich geschützt und werden nur angezeigt, wenn die Norm als eigener Katalog importiert wurde."}[res.Titel],
		}, Kennzahlen: []report.Kennzahl{
			{Titel: "Anwendbar", Wert: fmt.Sprintf("%d von %d", anw, len(res.Eintraege))},
			{Titel: "Umgesetzt", Wert: fmt.Sprint(s["umgesetzt"]), Ton: report.TonGruen},
			{Titel: "Teilweise / geplant", Wert: fmt.Sprint(s["teilweise"] + s["geplant"]), Ton: report.TonGelb},
			{Titel: "Nicht umgesetzt", Wert: fmt.Sprint(s["nicht_umgesetzt"]), Ton: tonWenn(s["nicht_umgesetzt"] > 0, report.TonRot)},
			{Titel: "Ohne Begründung der Aufnahme", Wert: fmt.Sprint(s["ohne_grund"]), Ton: tonWenn(s["ohne_grund"] > 0, report.TonGelb)},
		}},
		{Titel: "Maßnahmen nach Anhang A", Tabellen: []report.Tabelle{t}, Seitenumbruch: true},
	}
	doc.CSVTabelle = 0
}
