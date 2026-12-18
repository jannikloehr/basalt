package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/risiko"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

const pgCheckViolation = "23514"

// --- Risk matrix -----------------------------------------------------------

type RisikoMatrixDTO struct {
	risiko.Matrix
	Version  int32 `json:"version"` // 0 = BSI default, not saved
	Standard bool  `json:"standard"`
}

func ladeMatrix(r *http.Request, q db.Querier, tenant string) (RisikoMatrixDTO, error) {
	e, err := q.GetRisikoEinstellung(r.Context(), tenant)
	if errors.Is(err, pgx.ErrNoRows) {
		return RisikoMatrixDTO{Matrix: risiko.Default(), Standard: true}, nil
	}
	if err != nil {
		return RisikoMatrixDTO{}, err
	}
	m := risiko.Matrix{Haeufigkeiten: e.Haeufigkeiten, Auswirkungen: e.Auswirkungen, Kategorien: e.Kategorien, AkzeptanzBis: int(e.AkzeptanzBis)}
	m.FromFlat(e.Matrix)
	return RisikoMatrixDTO{Matrix: m, Version: e.Version}, nil
}

func (s *Server) getRisikoMatrix(w http.ResponseWriter, r *http.Request) {
	var m RisikoMatrixDTO
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		m, err = ladeMatrix(r, q, scope(r).TenantID)
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) putRisikoMatrix(w http.ResponseWriter, r *http.Request) {
	var in RisikoMatrixDTO
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	for _, ls := range [][]string{in.Haeufigkeiten, in.Auswirkungen, in.Kategorien} {
		for i := range ls {
			ls[i] = strings.TrimSpace(ls[i])
		}
	}
	if err := in.Validate(); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, strings.TrimPrefix(err.Error(), "risiko: "))
		return
	}
	sc := scope(r)
	var out RisikoMatrixDTO
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		e, err := q.UpsertRisikoEinstellung(r.Context(), db.UpsertRisikoEinstellungParams{
			TenantID: sc.TenantID, Haeufigkeiten: in.Haeufigkeiten, Auswirkungen: in.Auswirkungen, Kategorien: in.Kategorien,
			Matrix: in.Flat(), AkzeptanzBis: int16(in.AkzeptanzBis), CreatedBy: principal(r).Username, Version: in.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		if err != nil {
			return err
		}
		out = RisikoMatrixDTO{Matrix: in.Matrix, Version: e.Version}
		return nil
	})
	switch {
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "risikomatrix was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

// --- Overview --------------------------------------------------------------

type RisikoDTO struct {
	ID              uuid.UUID   `json:"id"`
	ZielobjektID    *uuid.UUID  `json:"zielobjektId"`
	Gefaehrdung     string      `json:"gefaehrdung"`
	Titel           string      `json:"titel"`
	Beschreibung    string      `json:"beschreibung"`
	Grundwerte      []string    `json:"grundwerte"`
	Haeufigkeit     *int        `json:"haeufigkeit"`
	Auswirkung      *int        `json:"auswirkung"`
	Kategorie       int         `json:"kategorie"` // 0 = not assessed
	Behandlung      string      `json:"behandlung"`
	Massnahmen      string      `json:"massnahmen"`
	AnforderungIDs  []uuid.UUID `json:"anforderungIds"`
	HaeufigkeitRest *int        `json:"haeufigkeitRest"`
	AuswirkungRest  *int        `json:"auswirkungRest"`
	KategorieRest   int         `json:"kategorieRest"`
	Begruendung     string      `json:"begruendung"`
	Verantwortlich  string      `json:"verantwortlich"`
	Termin          *string     `json:"termin"`
	Version         int32       `json:"version"`
	UpdatedAt       time.Time   `json:"updatedAt"`
	UpdatedBy       string      `json:"updatedBy"`
	// Approval of an accepted risk: "" (pending), "erteilt", "abgelehnt".
	Freigabe          string     `json:"freigabe"`
	FreigabeVon       string     `json:"freigabeVon"`
	FreigabeAm        *time.Time `json:"freigabeAm"`
	FreigabeKommentar string     `json:"freigabeKommentar"`
}

func int2(v pgtype.Int2) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int16)
	return &n
}

func toRisiko(x db.Risiko, m risiko.Matrix) RisikoDTO {
	var zid *uuid.UUID
	if x.ZielobjektID.Valid {
		id := uuid.UUID(x.ZielobjektID.Bytes)
		zid = &id
	}
	d := RisikoDTO{
		ID: x.ID, ZielobjektID: zid, Gefaehrdung: x.Gefaehrdung, Titel: x.Titel, Beschreibung: x.Beschreibung,
		Grundwerte: nonNilStr(x.Grundwerte), Haeufigkeit: int2(x.Haeufigkeit), Auswirkung: int2(x.Auswirkung),
		Behandlung: x.Behandlung, Massnahmen: x.Massnahmen, AnforderungIDs: x.AnforderungIds,
		HaeufigkeitRest: int2(x.HaeufigkeitRest), AuswirkungRest: int2(x.AuswirkungRest), Begruendung: x.Begruendung,
		Verantwortlich: x.Verantwortlich, Termin: dateStr(x.Termin), Version: x.Version, UpdatedAt: x.UpdatedAt,
		UpdatedBy: x.UpdatedBy, Freigabe: x.Freigabe, FreigabeVon: x.FreigabeVon, FreigabeKommentar: x.FreigabeKommentar,
	}
	if x.FreigabeAm.Valid {
		t := x.FreigabeAm.Time
		d.FreigabeAm = &t
	}
	if d.AnforderungIDs == nil {
		d.AnforderungIDs = []uuid.UUID{}
	}
	d.Kategorie = m.Kategorie(d.Haeufigkeit, d.Auswirkung)
	d.KategorieRest = m.Kategorie(d.HaeufigkeitRest, d.AuswirkungRest)
	return d
}

// RisikoMassnahme is a modelled requirement on the object that mitigates the threat.
type RisikoMassnahme struct {
	AnforderungID uuid.UUID `json:"anforderungId"`
	Status        string    `json:"status"`
	Abgeleitet    bool      `json:"abgeleitet"` // threat reference derived via catalog mapping
}

type RisikoGefaehrdung struct {
	Kennung    string            `json:"kennung"`
	Titel      string            `json:"titel"`
	Massnahmen []RisikoMassnahme `json:"massnahmen"`
	Risiko     *RisikoDTO        `json:"risiko"`
}

type RisikoObjekt struct {
	ZielobjektID  *uuid.UUID          `json:"zielobjektId"` // null = Informationsverbund
	Erforderlich  bool                `json:"erforderlich"`
	Gruende       []string            `json:"gruende"`
	Manuell       *bool               `json:"manuell"` // manual decision (include/exclude)
	ManuellGrund  string              `json:"manuellGrund"`
	Gefaehrdungen []RisikoGefaehrdung `json:"gefaehrdungen"`
	// AnzahlGefaehrdungen is set even when the response carries the threats
	// of another object only (?ziel=).
	AnzahlGefaehrdungen int `json:"anzahlGefaehrdungen"`
	Bewertet            int `json:"bewertet"`
	OffeneRisiken       int `json:"offeneRisiken"` // above acceptance and not treated
	HoechsteKlasse      int `json:"hoechsteKategorie"`
}

type RisikoanalyseResponse struct {
	Matrix        RisikoMatrixDTO                `json:"matrix"`
	Objekte       []RisikoObjekt                 `json:"objekte"`
	Anforderungen map[uuid.UUID]CheckAnforderung `json:"anforderungen"`
	Gefaehrdungen map[string]string              `json:"gefaehrdungen"` // Kennung → Titel (elementary threats)
	Statistik     map[string]int                 `json:"statistik"`
	// Ziel: the object whose threats are included when the response was
	// trimmed (?ziel= or ?risiko=); "" = none or the whole Verbund.
	Ziel string `json:"ziel,omitempty"`
}

func (s *Server) getRisikoanalyse(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	ziel, ok := zielParameter(w, r)
	if !ok {
		return
	}
	var risikoID uuid.UUID
	if x := r.URL.Query().Get("risiko"); x != "" {
		id, err := uuid.Parse(x)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "risiko: ID erwartet")
			return
		}
		risikoID = id
	}
	var res *RisikoanalyseResponse
	var risiken []db.Risiko
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		res, risiken, err = ladeRisikoanalyseMit(r, q, vid)
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	if risikoID != uuid.Nil {
		// Deep link to a risk: the object it belongs to.
		ziel = "keins"
		for _, x := range risiken {
			if x.ID == risikoID {
				ziel = zielKey(x.ZielobjektID)
				break
			}
		}
	}
	if ziel != "" {
		risikoAuszug(res, risiken, ziel)
	}
	writeJSON(w, http.StatusOK, res)
}

// risikoAuszug keeps the threats of one object only (10,000 objects: 118 MB
// as a whole); the list needs just the counts per object.
func risikoAuszug(res *RisikoanalyseResponse, risiken []db.Risiko, ziel string) {
	anf := map[uuid.UUID]CheckAnforderung{}
	nimm := func(id uuid.UUID) {
		if a, ok := res.Anforderungen[id]; ok {
			anf[id] = a
		}
	}
	for i := range res.Objekte {
		o := &res.Objekte[i]
		if zielKeyPtr(o.ZielobjektID) != ziel {
			o.Gefaehrdungen = []RisikoGefaehrdung{}
			continue
		}
		res.Ziel = ziel
		for _, g := range o.Gefaehrdungen {
			for _, m := range g.Massnahmen {
				nimm(m.AnforderungID)
			}
		}
	}
	for _, x := range risiken {
		if zielKey(x.ZielobjektID) == ziel {
			for _, id := range x.AnforderungIds {
				nimm(id)
			}
		}
	}
	res.Anforderungen = anf
}

func ladeRisikoanalyse(r *http.Request, q db.Querier, vid uuid.UUID) (*RisikoanalyseResponse, error) {
	res, _, err := ladeRisikoanalyseMit(r, q, vid)
	return res, err
}

// ladeRisikoanalyseMit also returns the stored risks.
func ladeRisikoanalyseMit(r *http.Request, q db.Querier, vid uuid.UUID) (*RisikoanalyseResponse, []db.Risiko, error) {
	ctx := r.Context()
	sc := scope(r)
	if v, err := q.GetVerbund(ctx, db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
		return nil, nil, err
	} else if ich, err := meineRechte(r, q, v); err != nil {
		return nil, nil, err
	} else if !ich.Erlaubt("grundschutz") {
		return nil, nil, errRegelwerk // risk analysis after BSI 200-3
	}
	d, err := ladeVerbundDatenIn(r, q, vid)
	if err != nil {
		return nil, nil, err
	}
	matrix, err := ladeMatrix(r, q, sc.TenantID)
	if err != nil {
		return nil, nil, err
	}
	risiken, err := q.ListRisiken(ctx, db.ListRisikenParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, nil, err
	}
	manuell, err := q.ListRisikoObjekte(ctx, db.ListRisikoObjekteParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, nil, err
	}
	titelRows, err := q.ListGefaehrdungsTitel(ctx)
	if err != nil {
		return nil, nil, err
	}
	titel := map[string]string{}
	for k, v := range risiko.Elementare {
		titel[k] = v
	}
	for _, t := range titelRows {
		titel[t.Kennung] = t.Titel
	}
	ids := make([]uuid.UUID, 0, len(d.Modellierung.Anforderungen))
	for id := range d.Modellierung.Anforderungen {
		ids = append(ids, id)
	}
	gefRows, err := q.ListAnforderungGefaehrdungen(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	gefVon := map[uuid.UUID]db.ListAnforderungGefaehrdungenRow{}
	for _, g := range gefRows {
		gefVon[g.ID] = g
	}

	res := &RisikoanalyseResponse{
		Matrix: matrix, Objekte: []RisikoObjekt{}, Anforderungen: map[uuid.UUID]CheckAnforderung{},
		Gefaehrdungen: titel, Statistik: map[string]int{},
	}
	schutz := map[uuid.UUID]SchutzbedarfObjekt{}
	for _, sb := range d.Schutzbedarf {
		schutz[sb.ZielobjektID] = sb
	}
	man := map[uuid.UUID]db.RisikoObjekt{}
	for _, m := range manuell {
		man[m.ZielobjektID] = m
	}
	risikoVon := map[string]db.Risiko{}
	risikenVon := map[string][]db.Risiko{} // by object key
	for _, x := range risiken {
		risikoVon[zielKey(x.ZielobjektID)+"|"+x.Gefaehrdung] = x
		risikenVon[zielKey(x.ZielobjektID)] = append(risikenVon[zielKey(x.ZielobjektID)], x)
	}

	// "No Baustein" (200-3: objects not covered by the Kompendium) counts
	// IT-Grundschutz requirements only; processes and information are
	// modelled through the Verbund-wide process Bausteine (200-2, 8.3).
	typVon := map[uuid.UUID]string{}
	for _, o := range d.Objekte {
		typVon[o.ID] = o.Typ
	}
	gs := map[uuid.UUID]bool{}
	for _, k := range d.Modellierung.Kataloge {
		if slices.Contains(bsiKatalogTypen, k.Typ) {
			gs[k.ID] = true
		}
	}
	for _, z := range d.Modellierung.Ziele {
		ro := RisikoObjekt{ZielobjektID: z.ZielobjektID, Gruende: []string{}, Gefaehrdungen: []RisikoGefaehrdung{}}
		key := "verbund"
		if z.ZielobjektID != nil {
			key = z.ZielobjektID.String()
			sb := schutz[*z.ZielobjektID]
			for _, gw := range []string{"vertraulichkeit", "integritaet", "verfuegbarkeit"} {
				if v := sb.Werte[gw].Effektiv; v != nil && *v >= 3 {
					ro.Gruende = append(ro.Gruende, "Schutzbedarf "+map[int]string{3: "hoch", 4: "sehr hoch"}[*v]+" ("+grundwertName[gw]+")")
				}
			}
			typ := typVon[*z.ZielobjektID]
			ohneBaustein := !slices.ContainsFunc(z.Eintraege, func(e CheckEintrag) bool {
				return gs[d.Modellierung.Anforderungen[e.AnforderungID].KatalogID]
			})
			if ohneBaustein && len(gs) > 0 && typ != "geschaeftsprozess" && typ != "information" {
				ro.Gruende = append(ro.Gruende, "Kein Baustein bzw. keine Anforderung modelliert")
			}
			if m, ok := man[*z.ZielobjektID]; ok {
				v := m.Erforderlich
				ro.Manuell = &v
				ro.ManuellGrund = m.Begruendung
				if v {
					ro.Gruende = append(ro.Gruende, "Besondere Einsatzbedingungen: "+m.Begruendung)
				}
			}
			ro.Erforderlich = len(ro.Gruende) > 0
			if ro.Manuell != nil && !*ro.Manuell {
				ro.Erforderlich = false
			}
		}
		// Threats: from the requirements modelled on the object.
		massn := map[string][]RisikoMassnahme{}
		for _, e := range z.Eintraege {
			g, ok := gefVon[e.AnforderungID]
			if !ok {
				continue
			}
			for _, k := range g.Gefaehrdungen {
				massn[k] = append(massn[k], RisikoMassnahme{AnforderungID: e.AnforderungID, Status: e.Status, Abgeleitet: g.Abgeleitet})
				res.Anforderungen[e.AnforderungID] = d.Modellierung.Anforderungen[e.AnforderungID]
			}
		}
		// plus threats assessed manually.
		for _, x := range risikenVon[key] {
			if _, ok := massn[x.Gefaehrdung]; !ok {
				massn[x.Gefaehrdung] = nil
			}
		}
		ks := make([]string, 0, len(massn))
		for k := range massn {
			ks = append(ks, k)
		}
		risiko.SortKennungen(ks)
		for _, k := range ks {
			g := RisikoGefaehrdung{Kennung: k, Titel: titel[k], Massnahmen: massn[k]}
			if g.Massnahmen == nil {
				g.Massnahmen = []RisikoMassnahme{}
			}
			if x, ok := risikoVon[key+"|"+k]; ok {
				dto := toRisiko(x, matrix.Matrix)
				g.Risiko = &dto
				if g.Titel == "" {
					g.Titel = x.Titel
				}
				// An entry without classification or decision (e.g. a threat
				// taken over from verinice) is listed, not assessed.
				if !(x.Haeufigkeit.Valid && x.Auswirkung.Valid) && dto.Behandlung == "offen" {
					ro.Gefaehrdungen = append(ro.Gefaehrdungen, g)
					continue
				}
				ro.Bewertet++
				kat := max(dto.Kategorie, 0)
				if dto.Behandlung != "offen" && dto.KategorieRest > 0 {
					kat = dto.KategorieRest
				}
				ro.HoechsteKlasse = max(ro.HoechsteKlasse, kat)
				if dto.Kategorie > matrix.AkzeptanzBis && dto.Behandlung == "offen" {
					ro.OffeneRisiken++
				}
				res.Statistik["kategorie_"+itoa(dto.Kategorie)]++
				res.Statistik["behandlung_"+dto.Behandlung]++
			}
			ro.Gefaehrdungen = append(ro.Gefaehrdungen, g)
		}
		if ro.Erforderlich {
			res.Statistik["objekte_erforderlich"]++
		}
		ro.AnzahlGefaehrdungen = len(ro.Gefaehrdungen)
		res.Statistik["risiken"] += ro.Bewertet
		res.Statistik["offen"] += ro.OffeneRisiken
		res.Objekte = append(res.Objekte, ro)
	}
	for _, x := range risiken {
		for _, aid := range x.AnforderungIds {
			if a, ok := d.Modellierung.Anforderungen[aid]; ok {
				res.Anforderungen[aid] = a
			}
		}
	}
	return res, risiken, nil
}

var grundwertName = map[string]string{"vertraulichkeit": "Vertraulichkeit", "integritaet": "Integrität", "verfuegbarkeit": "Verfügbarkeit"}

func itoa(n int) string { return strconv.Itoa(n) }

// --- Risk assessment -------------------------------------------------------

type risikoInput struct {
	ZielobjektID    *uuid.UUID  `json:"zielobjektId"`
	Gefaehrdung     string      `json:"gefaehrdung"`
	Titel           string      `json:"titel"`
	Beschreibung    string      `json:"beschreibung"`
	Grundwerte      []string    `json:"grundwerte"`
	Haeufigkeit     *int        `json:"haeufigkeit"`
	Auswirkung      *int        `json:"auswirkung"`
	Behandlung      string      `json:"behandlung"`
	Massnahmen      string      `json:"massnahmen"`
	AnforderungIDs  []uuid.UUID `json:"anforderungIds"`
	HaeufigkeitRest *int        `json:"haeufigkeitRest"`
	AuswirkungRest  *int        `json:"auswirkungRest"`
	Begruendung     string      `json:"begruendung"`
	Verantwortlich  string      `json:"verantwortlich"`
	Termin          *string     `json:"termin"`
	Version         int32       `json:"version"` // 0 = new
}

func stufe(v *int) (pgtype.Int2, bool) {
	if v == nil {
		return pgtype.Int2{}, true
	}
	if *v < 1 || *v > 4 {
		return pgtype.Int2{}, false
	}
	return pgtype.Int2{Int16: int16(*v), Valid: true}, true
}

func (in *risikoInput) validate() string {
	in.Gefaehrdung = strings.TrimSpace(in.Gefaehrdung)
	in.Begruendung = strings.TrimSpace(in.Begruendung)
	if in.Behandlung == "" {
		in.Behandlung = "offen"
	}
	if in.Grundwerte == nil {
		in.Grundwerte = []string{}
	}
	if in.AnforderungIDs == nil {
		in.AnforderungIDs = []uuid.UUID{}
	}
	switch {
	case in.Gefaehrdung == "" || utf8.RuneCountInString(in.Gefaehrdung) > 200:
		return "gefaehrdung: 1–200 Zeichen"
	case !slices.Contains(risiko.Behandlungen, in.Behandlung):
		return "behandlung must be offen, vermeidung, reduktion, transfer or akzeptanz"
	case (in.Behandlung == "akzeptanz" || in.Behandlung == "transfer") && in.Begruendung == "":
		return "Risikoübernahme und -transfer müssen begründet werden"
	case utf8.RuneCountInString(in.Titel) > 300 || utf8.RuneCountInString(in.Beschreibung) > 10000 ||
		utf8.RuneCountInString(in.Massnahmen) > 10000 || utf8.RuneCountInString(in.Begruendung) > 4000 ||
		utf8.RuneCountInString(in.Verantwortlich) > 200:
		return "text too long"
	case len(in.AnforderungIDs) > 200:
		return "too many anforderungIds"
	}
	for _, g := range in.Grundwerte {
		if _, ok := grundwertName[g]; !ok {
			return "grundwerte: vertraulichkeit, integritaet, verfuegbarkeit"
		}
	}
	for _, v := range []*int{in.Haeufigkeit, in.Auswirkung, in.HaeufigkeitRest, in.AuswirkungRest} {
		if _, ok := stufe(v); !ok {
			return "Häufigkeit und Auswirkung: 1–4"
		}
	}
	if _, err := parseDate(in.Termin); err != nil {
		return "termin must be YYYY-MM-DD"
	}
	return ""
}

var errZielFremd = errors.New("zielobjekt does not belong to this informationsverbund")

// putRisiko handles PUT /verbuende/{id}/risiken (create or update by
// target object and threat).
func (s *Server) putRisiko(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in risikoInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if msg := in.validate(); msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	h, _ := stufe(in.Haeufigkeit)
	a, _ := stufe(in.Auswirkung)
	hr, _ := stufe(in.HaeufigkeitRest)
	ar, _ := stufe(in.AuswirkungRest)
	termin, _ := parseDate(in.Termin)
	sc := scope(r)
	var saved db.Risiko
	var matrix RisikoMatrixDTO
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		ctx := r.Context()
		if _, err := q.GetVerbund(ctx, db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		if in.ZielobjektID != nil {
			z, err := q.GetZielobjekt(ctx, db.GetZielobjektParams{TenantID: sc.TenantID, ID: *in.ZielobjektID})
			if err != nil || z.VerbundID != vid {
				return errZielFremd
			}
		}
		var err error
		if matrix, err = ladeMatrix(r, q, sc.TenantID); err != nil {
			return err
		}
		if in.Version == 0 {
			saved, err = q.InsertRisiko(ctx, db.InsertRisikoParams{
				TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(in.ZielobjektID), Gefaehrdung: in.Gefaehrdung,
				Titel: in.Titel, Beschreibung: in.Beschreibung, Grundwerte: in.Grundwerte, Haeufigkeit: h, Auswirkung: a,
				Behandlung: in.Behandlung, Massnahmen: in.Massnahmen, AnforderungIds: in.AnforderungIDs,
				HaeufigkeitRest: hr, AuswirkungRest: ar, Begruendung: in.Begruendung, Verantwortlich: in.Verantwortlich,
				Termin: termin, CreatedBy: principal(r).Username,
			})
			return err
		}
		existing, err := findRisiko(r, q, vid, in.ZielobjektID, in.Gefaehrdung)
		if err != nil {
			return err
		}
		saved, err = q.UpdateRisiko(ctx, db.UpdateRisikoParams{
			Titel: in.Titel, Beschreibung: in.Beschreibung, Grundwerte: in.Grundwerte, Haeufigkeit: h, Auswirkung: a,
			Behandlung: in.Behandlung, Massnahmen: in.Massnahmen, AnforderungIds: in.AnforderungIDs,
			HaeufigkeitRest: hr, AuswirkungRest: ar, Begruendung: in.Begruendung, Verantwortlich: in.Verantwortlich,
			Termin: termin, TenantID: sc.TenantID, ID: existing, Version: in.Version, UpdatedBy: principal(r).Username,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "not found")
	case errors.Is(err, errZielFremd):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "risiko was modified by someone else; reload and retry")
	case pgCode(err) == pgUniqueViolation:
		writeProblem(w, http.StatusConflict, "risiko for this threat already exists; reload and retry")
	case pgCode(err) == pgCheckViolation:
		writeProblem(w, http.StatusUnprocessableEntity, "invalid risiko")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toRisiko(saved, matrix.Matrix))
	}
}

func findRisiko(r *http.Request, q db.Querier, vid uuid.UUID, zid *uuid.UUID, gef string) (uuid.UUID, error) {
	rs, err := q.ListRisiken(r.Context(), db.ListRisikenParams{TenantID: scope(r).TenantID, VerbundID: vid})
	if err != nil {
		return uuid.Nil, err
	}
	want := zielKey(optUUID(zid))
	for _, x := range rs {
		if x.Gefaehrdung == gef && zielKey(x.ZielobjektID) == want {
			return x.ID, nil
		}
	}
	return uuid.Nil, pgx.ErrNoRows
}

func (s *Server) deleteRisiko(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		n, err = q.DeleteRisiko(r.Context(), db.DeleteRisikoParams{TenantID: sc.TenantID, ID: id})
		return err
	})
	switch {
	case err != nil:
		s.internalError(w, r, err)
	case n == 0:
		writeProblem(w, http.StatusNotFound, "risiko not found")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// putRisikoObjekt records the manual decision whether an object needs a
// risk analysis (PUT /verbuende/{id}/risikoobjekte/{zid}); DELETE reverts
// to the computed decision.
func (s *Server) putRisikoObjekt(w http.ResponseWriter, r *http.Request) {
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
		Erforderlich bool   `json:"erforderlich"`
		Begruendung  string `json:"begruendung"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Begruendung = strings.TrimSpace(in.Begruendung)
	if in.Begruendung == "" || utf8.RuneCountInString(in.Begruendung) > 4000 {
		writeProblem(w, http.StatusUnprocessableEntity, "begruendung: 1–4000 Zeichen")
		return
	}
	sc := scope(r)
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		z, err := q.GetZielobjekt(r.Context(), db.GetZielobjektParams{TenantID: sc.TenantID, ID: zid})
		if err != nil || z.VerbundID != vid {
			return pgx.ErrNoRows
		}
		_, err = q.UpsertRisikoObjekt(r.Context(), db.UpsertRisikoObjektParams{
			TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: zid, Erforderlich: in.Erforderlich,
			Begruendung: in.Begruendung, CreatedBy: principal(r).Username,
		})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) deleteRisikoObjekt(w http.ResponseWriter, r *http.Request) {
	if _, ok := pathID(w, r); !ok {
		return
	}
	zid, err := uuid.Parse(chi.URLParam(r, "zid"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid zielobjekt id")
		return
	}
	sc := scope(r)
	err = s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		_, err := q.DeleteRisikoObjekt(r.Context(), db.DeleteRisikoObjektParams{TenantID: sc.TenantID, ZielobjektID: zid})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var errVierAugen = errors.New("Die Freigabe muss eine andere Person erteilen als die, die das Risiko zuletzt geändert hat (Vier-Augen-Prinzip)")

// putRisikoFreigabe handles POST /risiken/{id}/freigabe: approval or
// rejection of an accepted risk by ISB/administration, four-eyes principle.
func (s *Server) putRisikoFreigabe(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Entscheidung string `json:"entscheidung"`
		Kommentar    string `json:"kommentar"`
		Version      int32  `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Kommentar = strings.TrimSpace(in.Kommentar)
	switch {
	case in.Entscheidung != "erteilt" && in.Entscheidung != "abgelehnt":
		writeProblem(w, http.StatusUnprocessableEntity, "entscheidung must be erteilt or abgelehnt")
		return
	case in.Entscheidung == "abgelehnt" && in.Kommentar == "":
		writeProblem(w, http.StatusUnprocessableEntity, "Eine Ablehnung braucht einen Kommentar")
		return
	case utf8.RuneCountInString(in.Kommentar) > 2000:
		writeProblem(w, http.StatusUnprocessableEntity, "kommentar must be at most 2000 characters")
		return
	}
	sc := scope(r)
	p := principal(r)
	sc.Reason = truncate("Risikoübernahme "+in.Entscheidung+": "+in.Kommentar, maxReasonLen)
	var saved db.Risiko
	var matrix RisikoMatrixDTO
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		x, err := q.GetRisiko(r.Context(), db.GetRisikoParams{TenantID: sc.TenantID, ID: id})
		if err != nil {
			return err
		}
		if x.Behandlung != "akzeptanz" {
			return errKeineUebernahme
		}
		zuletzt := x.UpdatedBy
		if zuletzt == "" {
			zuletzt = x.CreatedBy
		}
		if zuletzt == p.Username {
			return errVierAugen
		}
		if matrix, err = ladeMatrix(r, q, sc.TenantID); err != nil {
			return err
		}
		saved, err = q.FreigabeRisiko(r.Context(), db.FreigabeRisikoParams{Freigabe: in.Entscheidung, FreigabeVon: p.Username,
			FreigabeKommentar: in.Kommentar, TenantID: sc.TenantID, ID: id, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "risiko not found")
	case errors.Is(err, errVierAugen), errors.Is(err, errKeineUebernahme):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "risiko was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		s.log.Info("security", "event", "risiko_freigabe", "sub", sc.ActorSub, "tenant", sc.TenantID, "risiko", id, "entscheidung", in.Entscheidung)
		writeJSON(w, http.StatusOK, toRisiko(saved, matrix.Matrix))
	}
}

var errKeineUebernahme = errors.New("Nur übernommene Risiken (Behandlung „Übernahme“) brauchen eine Freigabe")
