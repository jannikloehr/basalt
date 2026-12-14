package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/propagation"
	"github.com/jannikloehr/basalt/backend/internal/registry"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Grundwerte of information security (BSI 200-2).
var grundwerte = []string{"vertraulichkeit", "integritaet", "verfuegbarkeit"}

const (
	// KumulationSchwelle: from this many dependents the UI suggests checking
	// the Kumulationseffekt (configurable per Verbund later).
	kumulationSchwelle = 5

	hintBegruendungFehlt  = "begruendung_fehlt"
	hintKumulationPruefen = "kumulation_pruefen"
)

// SchutzbedarfWert is the state of one Grundwert of one object.
type SchutzbedarfWert struct {
	Methode     propagation.Method `json:"methode"`
	Wert        *int               `json:"wert"` // entered value (manuell/kumulation/verteilung)
	Begruendung string             `json:"begruendung"`
	Version     int32              `json:"version"` // 0 = not saved yet
	Effektiv    *int               `json:"effektiv"`
	Vererbt     *int               `json:"vererbt"`
	Quellen     []uuid.UUID        `json:"quellen"`
	Abhaengige  int                `json:"abhaengige"`
	Hinweise    []string           `json:"hinweise"`
}

type SchutzbedarfObjekt struct {
	ZielobjektID uuid.UUID                   `json:"zielobjektId"`
	Werte        map[string]SchutzbedarfWert `json:"werte"`
	// Gesamt is the highest effective value over all Grundwerte (for overviews).
	Gesamt *int `json:"gesamt"`
}

// defaultMethode: processes and information are assessed directly; all
// other objects inherit by the maximum principle.
func defaultMethode(typ string) propagation.Method {
	if typ == "geschaeftsprozess" || typ == "information" {
		return propagation.Manual
	}
	return propagation.Inherit
}

func (s *Server) getSchutzbedarf(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var (
		objekte []db.Zielobjekt
		edges   []db.Beziehung
		rows    []db.Schutzbedarf
	)
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		var err error
		if objekte, err = q.ListZielobjekte(r.Context(), db.ListZielobjekteParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		if edges, err = q.ListBeziehungen(r.Context(), db.ListBeziehungenParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		rows, err = q.ListSchutzbedarf(r.Context(), db.ListSchutzbedarfParams{TenantID: sc.TenantID, VerbundID: vid})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out, err := berechneSchutzbedarf(objekte, edges, rows)
	if errors.Is(err, propagation.ErrCycle) {
		writeProblem(w, http.StatusConflict, "the dependencies contain a cycle; remove it in the Strukturanalyse")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// berechneSchutzbedarf runs the inheritance for each Grundwert.
func berechneSchutzbedarf(objekte []db.Zielobjekt, edges []db.Beziehung, rows []db.Schutzbedarf) ([]SchutzbedarfObjekt, error) {
	type key struct {
		id uuid.UUID
		gw string
	}
	saved := make(map[key]db.Schutzbedarf, len(rows))
	for _, row := range rows {
		saved[key{row.ZielobjektID, row.Grundwert}] = row
	}
	var relevant []db.Zielobjekt
	for _, z := range objekte {
		if t, ok := registry.ObjekttypByKey(z.Typ); ok && t.Schutzbedarf {
			relevant = append(relevant, z)
		}
	}
	var pedges []propagation.Edge
	for _, b := range edges {
		if bt, ok := registry.BeziehungstypByKey(b.Typ); ok && bt.Vererbung {
			pedges = append(pedges, propagation.Edge{From: b.QuelleID.String(), To: b.ZielID.String()})
		}
	}

	out := make([]SchutzbedarfObjekt, len(relevant))
	for i, z := range relevant {
		out[i] = SchutzbedarfObjekt{ZielobjektID: z.ID, Werte: map[string]SchutzbedarfWert{}}
	}
	for _, gw := range grundwerte {
		nodes := make([]propagation.Node, len(relevant))
		for i, z := range relevant {
			n := propagation.Node{ID: z.ID.String(), Method: defaultMethode(z.Typ)}
			if row, ok := saved[key{z.ID, gw}]; ok {
				n.Method = propagation.Method(row.Methode)
				if row.Wert.Valid {
					v := int(row.Wert.Int16)
					n.Manual = &v
				}
			}
			nodes[i] = n
		}
		res, err := propagation.Propagate(nodes, pedges, propagation.Max)
		if err != nil {
			return nil, err
		}
		for i, z := range relevant {
			pr := res[z.ID.String()]
			row, hasRow := saved[key{z.ID, gw}]
			sw := SchutzbedarfWert{
				Methode: nodes[i].Method, Wert: nodes[i].Manual, Effektiv: pr.Value, Vererbt: pr.Inherited,
				Abhaengige: pr.Dependents, Hinweise: slices.Clone(pr.Hints), Quellen: []uuid.UUID{},
			}
			if sw.Hinweise == nil {
				sw.Hinweise = []string{}
			}
			if hasRow {
				sw.Begruendung, sw.Version = row.Begruendung, row.Version
			}
			for _, src := range pr.Sources {
				sw.Quellen = append(sw.Quellen, uuid.MustParse(src))
			}
			// BSI 200-2: deviations from the maximum principle must be justified.
			if (sw.Methode == propagation.Accumulation || sw.Methode == propagation.Distribution ||
				(sw.Methode == propagation.Manual && defaultMethode(z.Typ) != propagation.Manual)) &&
				strings.TrimSpace(sw.Begruendung) == "" {
				sw.Hinweise = append(sw.Hinweise, hintBegruendungFehlt)
			}
			if sw.Methode == propagation.Inherit && pr.Dependents >= kumulationSchwelle {
				sw.Hinweise = append(sw.Hinweise, hintKumulationPruefen)
			}
			out[i].Werte[gw] = sw
			if pr.Value != nil && (out[i].Gesamt == nil || *pr.Value > *out[i].Gesamt) {
				v := *pr.Value
				out[i].Gesamt = &v
			}
		}
	}
	return out, nil
}

var errNotRelevant = errors.New("no protection requirement is assessed for this object type")

func (s *Server) putSchutzbedarf(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Grundwert   string             `json:"grundwert"`
		Methode     propagation.Method `json:"methode"`
		Wert        *int               `json:"wert"`
		Begruendung string             `json:"begruendung"`
		Version     int32              `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Begruendung = strings.TrimSpace(in.Begruendung)
	switch {
	case !slices.Contains(grundwerte, in.Grundwert):
		writeProblem(w, http.StatusUnprocessableEntity, "grundwert must be vertraulichkeit, integritaet or verfuegbarkeit")
		return
	case !in.Methode.Valid():
		writeProblem(w, http.StatusUnprocessableEntity, "methode must be maximum, manuell, kumulation or verteilung")
		return
	case in.Wert != nil && (*in.Wert < 1 || *in.Wert > 4):
		writeProblem(w, http.StatusUnprocessableEntity, "wert must be between 1 and 4")
		return
	case (in.Methode == propagation.Accumulation || in.Methode == propagation.Distribution) && (in.Wert == nil || in.Begruendung == ""):
		writeProblem(w, http.StatusUnprocessableEntity, "kumulation and verteilung require wert and begruendung")
		return
	case utf8.RuneCountInString(in.Begruendung) > 4000:
		writeProblem(w, http.StatusUnprocessableEntity, "begruendung must be at most 4000 characters")
		return
	}
	if in.Methode == propagation.Inherit {
		in.Wert = nil // the value is derived
	}
	wert := pgtype.Int2{}
	if in.Wert != nil {
		wert = pgtype.Int2{Int16: int16(*in.Wert), Valid: true}
	}
	sc := scope(r)
	p := principal(r)
	var saved db.Schutzbedarf
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		z, err := q.GetZielobjekt(r.Context(), db.GetZielobjektParams{TenantID: sc.TenantID, ID: id})
		if err != nil {
			return err
		}
		if t, ok := registry.ObjekttypByKey(z.Typ); !ok || !t.Schutzbedarf {
			return errNotRelevant
		}
		if in.Version == 0 {
			saved, err = q.UpsertSchutzbedarf(r.Context(), db.UpsertSchutzbedarfParams{
				TenantID: sc.TenantID, Grundwert: in.Grundwert, Methode: string(in.Methode), Wert: wert,
				Begruendung: in.Begruendung, CreatedBy: p.Username, ZielobjektID: id, Version: 0,
			})
		} else {
			saved, err = q.UpdateSchutzbedarf(r.Context(), db.UpdateSchutzbedarfParams{
				Methode: string(in.Methode), Wert: wert, Begruendung: in.Begruendung,
				TenantID: sc.TenantID, ZielobjektID: id, Grundwert: in.Grundwert, Version: in.Version,
			})
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict // exists already (version 0) or stale version
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
	case errors.Is(err, errNotRelevant):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "schutzbedarf was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]any{
			"grundwert": saved.Grundwert, "methode": saved.Methode, "version": saved.Version,
		})
	}
}
