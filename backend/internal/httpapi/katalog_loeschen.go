package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

type KatalogVerwendung struct {
	Loeschbar   bool     `json:"loeschbar"`
	System      bool     `json:"system"`
	Verbuende   []string `json:"verbuende"`
	Umsetzungen int      `json:"umsetzungen"` // implementation records that would be removed
}

func katalogVerwendung(r *http.Request, q db.Querier, k db.Katalog) (KatalogVerwendung, error) {
	tenant := scope(r).TenantID
	out := KatalogVerwendung{System: !k.TenantID.Valid, Verbuende: []string{}}
	if out.System {
		return out, nil
	}
	vs, err := q.KatalogVerbuende(r.Context(), db.KatalogVerbuendeParams{TenantID: tenant, KatalogID: k.ID})
	if err != nil {
		return out, err
	}
	n, err := q.KatalogUmsetzungen(r.Context(), db.KatalogUmsetzungenParams{TenantID: tenant, KatalogID: k.ID})
	if err != nil {
		return out, err
	}
	out.Verbuende, out.Umsetzungen = append(out.Verbuende, vs...), int(n)
	out.Loeschbar = len(vs) == 0
	return out, nil
}

// getKatalogVerwendung handles GET /kataloge/{id}/verwendung.
func (s *Server) getKatalogVerwendung(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var out KatalogVerwendung
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		k, err := q.GetKatalog(r.Context(), id)
		if err != nil {
			return err
		}
		out, err = katalogVerwendung(r, q, k)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "katalog not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

var errKatalogInVerwendung = errors.New("in use")

// deleteKatalog handles DELETE /kataloge/{id}: own catalogs only, and only
// when no Informationsverbund uses them. Implementation records of the
// catalog are removed with it (recorded in the audit trail).
func (s *Server) deleteKatalog(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	var v KatalogVerwendung
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		k, err := q.GetKatalog(r.Context(), id)
		if err != nil {
			return err
		}
		if v, err = katalogVerwendung(r, q, k); err != nil {
			return err
		}
		if v.System || !v.Loeschbar {
			return errKatalogInVerwendung
		}
		n, err := q.DeleteEigenerKatalog(r.Context(), db.DeleteEigenerKatalogParams{ID: id, TenantID: sc.TenantID})
		if err == nil && n == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "katalog not found")
	case errors.Is(err, errKatalogInVerwendung) && v.System:
		writeProblem(w, http.StatusForbidden, "mitgelieferte Kataloge können nicht gelöscht werden")
	case errors.Is(err, errKatalogInVerwendung):
		writeProblem(w, http.StatusConflict, "Der Katalog wird noch verwendet in: "+strings.Join(v.Verbuende, ", ")+". Bitte dort zuerst abwählen.")
	case err != nil:
		s.internalError(w, r, err)
	default:
		s.log.Info("security", "event", "katalog_geloescht", "sub", sc.ActorSub, "tenant", sc.TenantID, "katalog", id, "umsetzungen", v.Umsetzungen)
		w.WriteHeader(http.StatusNoContent)
	}
}
