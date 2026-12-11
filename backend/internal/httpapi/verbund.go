package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/grc-tool/grc-tool/backend/internal/auth"
	"github.com/grc-tool/grc-tool/backend/internal/store/db"
)

// Verbund is the API representation of an Informationsverbund.
type Verbund struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Beschreibung   string    `json:"beschreibung"`
	Vorgehensweise string    `json:"vorgehensweise"`
	Version        int32     `json:"version"`
	CreatedBy      string    `json:"createdBy"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

func toVerbund(v db.Informationsverbund) Verbund {
	return Verbund{
		ID: v.ID, Name: v.Name, Beschreibung: v.Beschreibung, Vorgehensweise: v.Vorgehensweise,
		Version: v.Version, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
	}
}

type verbundInput struct {
	Name           string `json:"name"`
	Beschreibung   string `json:"beschreibung"`
	Vorgehensweise string `json:"vorgehensweise"`
	Version        int32  `json:"version"` // required for updates (optimistic locking)
}

var vorgehensweisen = []string{"basis", "standard", "kern"}

func (in *verbundInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Vorgehensweise == "" {
		in.Vorgehensweise = "standard"
	}
	switch {
	case in.Name == "":
		return errors.New("name is required")
	case utf8.RuneCountInString(in.Name) > 200:
		return errors.New("name must be at most 200 characters")
	case utf8.RuneCountInString(in.Beschreibung) > 10000:
		return errors.New("beschreibung must be at most 10000 characters")
	case !slices.Contains(vorgehensweisen, in.Vorgehensweise):
		return errors.New("vorgehensweise must be one of basis, standard, kern")
	}
	return nil
}

func (s *Server) listVerbuende(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	sc := scope(r)
	var rows []db.Informationsverbund
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		rows, err = q.ListVerbuende(r.Context(), p.TenantID)
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]Verbund, 0, len(rows))
	for _, v := range rows {
		out = append(out, toVerbund(v))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createVerbund(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	sc := scope(r)
	var in verbundInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := in.normalize(); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	var created db.Informationsverbund
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		created, err = q.CreateVerbund(r.Context(), db.CreateVerbundParams{
			TenantID: p.TenantID, Name: in.Name, Beschreibung: in.Beschreibung,
			Vorgehensweise: in.Vorgehensweise, CreatedBy: p.Username,
		})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/verbuende/"+created.ID.String())
	writeJSON(w, http.StatusCreated, toVerbund(created))
}

func (s *Server) getVerbund(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	sc := scope(r)
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var v db.Informationsverbund
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		v, err = q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: p.TenantID, ID: id})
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
	writeJSON(w, http.StatusOK, toVerbund(v))
}

var errVersionConflict = errors.New("version conflict")

func (s *Server) updateVerbund(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	sc := scope(r)
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in verbundInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := in.normalize(); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if in.Version < 1 {
		writeProblem(w, http.StatusUnprocessableEntity, "version is required")
		return
	}
	var updated db.Informationsverbund
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		var err error
		updated, err = q.UpdateVerbund(r.Context(), db.UpdateVerbundParams{
			TenantID: p.TenantID, ID: id, Version: in.Version,
			Name: in.Name, Beschreibung: in.Beschreibung, Vorgehensweise: in.Vorgehensweise,
		})
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// No row updated: either it does not exist or the version is stale.
		if _, getErr := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: p.TenantID, ID: id}); getErr != nil {
			return getErr
		}
		return errVersionConflict
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "informationsverbund was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toVerbund(updated))
	}
}

func (s *Server) deleteVerbund(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	sc := scope(r)
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc.Reason = truncate(r.URL.Query().Get("reason"), maxReasonLen)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		n, err = q.DeleteVerbund(r.Context(), db.DeleteVerbundParams{TenantID: p.TenantID, ID: id})
		return err
	})
	if pgCode(err) == pgForeignKeyViolation {
		writeProblem(w, http.StatusConflict, "informationsverbund still contains zielobjekte; delete them first")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if n == 0 {
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}
