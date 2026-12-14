package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/nis2"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

type Nis2DTO struct {
	Angaben      nis2.Angaben      `json:"angaben"`
	Ergebnis     *nis2.Ergebnis    `json:"ergebnis"`
	Notiz        string            `json:"notiz"`
	Version      int32             `json:"version"`
	Aktualisiert *time.Time        `json:"aktualisiert"`
	Von          string            `json:"von"`
	Sektoren     []nis2.Sektor     `json:"sektoren"`
	Sonderfaelle []nis2.Sonderfall `json:"sonderfaelle"`
}

func (s *Server) getNis2(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := Nis2DTO{Sektoren: nis2.Sektoren, Sonderfaelle: nis2.Sonderfaelle}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		x, err := q.GetNis2(r.Context(), sc.TenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_ = json.Unmarshal(x.Angaben, &out.Angaben)
		e := nis2.Pruefen(out.Angaben)
		out.Ergebnis, out.Notiz, out.Version, out.Aktualisiert, out.Von = &e, x.Notiz, x.Version, &x.UpdatedAt, x.CreatedBy
		return nil
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) putNis2(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Angaben nis2.Angaben `json:"angaben"`
		Notiz   string       `json:"notiz"`
		Version int32        `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	a := in.Angaben
	switch {
	case !slices.ContainsFunc(nis2.Sektoren, func(x nis2.Sektor) bool { return x.Key == a.Sektor }):
		writeProblem(w, http.StatusUnprocessableEntity, "unbekannter Sektor")
		return
	case a.Beschaeftigte < 0 || a.Beschaeftigte > 10_000_000 || a.UmsatzMio < 0 || a.UmsatzMio > 1e7 || a.BilanzMio < 0 || a.BilanzMio > 1e7:
		writeProblem(w, http.StatusUnprocessableEntity, "Größenangaben ungültig")
		return
	case utf8.RuneCountInString(in.Notiz) > 4000 || len(a.Sonderfaelle) > len(nis2.Sonderfaelle):
		writeProblem(w, http.StatusUnprocessableEntity, "Angaben ungültig")
		return
	}
	for _, x := range a.Sonderfaelle {
		if !slices.Contains(nis2.Sonderfaelle, x) {
			writeProblem(w, http.StatusUnprocessableEntity, "unbekannter Sonderfall")
			return
		}
	}
	e := nis2.Pruefen(a)
	raw, _ := json.Marshal(a)
	sc := scope(r)
	var saved db.Nis2Betroffenheit
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		saved, err = q.UpsertNis2(r.Context(), db.UpsertNis2Params{TenantID: sc.TenantID, Angaben: raw, Kategorie: e.Kategorie, Notiz: in.Notiz,
			CreatedBy: principal(r).Username, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, Nis2DTO{Angaben: a, Ergebnis: &e, Notiz: saved.Notiz, Version: saved.Version, Aktualisiert: &saved.UpdatedAt,
			Von: saved.CreatedBy, Sektoren: nis2.Sektoren, Sonderfaelle: nis2.Sonderfaelle})
	}
}
