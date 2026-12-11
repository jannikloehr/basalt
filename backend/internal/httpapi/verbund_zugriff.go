package httpapi

import (
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/grc-tool/grc-tool/backend/internal/auth"
	"github.com/grc-tool/grc-tool/backend/internal/store/db"
)

// Access per information domain. A restricted Verbund is visible only to
// the listed people and to roles that see all Verbünde (ISB,
// administration, auditors). The database enforces it (row level security);
// these handlers maintain the list.

type VerbundPerson struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Zugriff  string `json:"zugriff"` // lesen | bearbeiten
}

type VerbundZugriff struct {
	Beschraenkt bool            `json:"beschraenkt"`
	Personen    []VerbundPerson `json:"personen"`
	// MeinZugriff of the caller: alle | bearbeiten | lesen | offen.
	MeinZugriff string `json:"meinZugriff"`
}

// meinZugriff computes the caller's access to a visible Verbund.
func meinZugriff(r *http.Request, q db.Querier, v db.Informationsverbund) (string, error) {
	p := principal(r)
	switch {
	case p.HasAnyRole(auth.AlleVerbuendeRoles...):
		return "alle", nil
	case !v.ZugriffBeschraenkt:
		return "offen", nil
	}
	z, err := q.MeinVerbundZugriff(r.Context(), db.MeinVerbundZugriffParams{TenantID: v.TenantID, VerbundID: v.ID, Username: p.Username})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil // cannot happen for a visible restricted Verbund
	}
	return z, err
}

func (s *Server) getVerbundZugriff(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	var out VerbundZugriff
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid})
		if err != nil {
			return err
		}
		out.Beschraenkt = v.ZugriffBeschraenkt
		if out.MeinZugriff, err = meinZugriff(r, q, v); err != nil {
			return err
		}
		rows, err := q.ListVerbundBerechtigungen(r.Context(), db.ListVerbundBerechtigungenParams{TenantID: sc.TenantID, VerbundID: vid})
		out.Personen = []VerbundPerson{}
		for _, x := range rows {
			out.Personen = append(out.Personen, VerbundPerson{Username: x.Username, Name: x.Name, Zugriff: x.Zugriff})
		}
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
	writeJSON(w, http.StatusOK, out)
}

var errUnbekannterBenutzer = errors.New("unknown user")

// putVerbundZugriff replaces the access list (ISB/administration).
func (s *Server) putVerbundZugriff(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Beschraenkt bool `json:"beschraenkt"`
		Personen    []struct {
			Username string `json:"username"`
			Zugriff  string `json:"zugriff"`
		} `json:"personen"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.Personen) > 500 {
		writeProblem(w, http.StatusUnprocessableEntity, "at most 500 people per Verbund")
		return
	}
	for _, p := range in.Personen {
		if p.Zugriff != "lesen" && p.Zugriff != "bearbeiten" {
			writeProblem(w, http.StatusUnprocessableEntity, "zugriff must be lesen or bearbeiten")
			return
		}
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		if err := q.DeleteVerbundBerechtigungen(r.Context(), db.DeleteVerbundBerechtigungenParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		for _, p := range in.Personen {
			if _, err := q.GetBenutzer(r.Context(), db.GetBenutzerParams{TenantID: sc.TenantID, Username: p.Username}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return errUnbekannterBenutzer
				}
				return err
			}
			if err := q.InsertVerbundBerechtigung(r.Context(), db.InsertVerbundBerechtigungParams{TenantID: sc.TenantID, VerbundID: vid,
				Username: p.Username, Zugriff: p.Zugriff, CreatedBy: principal(r).Username}); err != nil {
				return err
			}
		}
		_, err := q.SetVerbundBeschraenkt(r.Context(), db.SetVerbundBeschraenktParams{Beschraenkt: in.Beschraenkt, TenantID: sc.TenantID, ID: vid})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errUnbekannterBenutzer):
		writeProblem(w, http.StatusUnprocessableEntity, "Unbekannte Person: Sie muss sich mindestens einmal angemeldet haben")
	case err != nil:
		s.internalError(w, r, err)
	default:
		s.getVerbundZugriff(w, r)
	}
}

// beschraenkeNeuenVerbund restricts a newly created Verbund to its creator
// (unless the creator sees all Verbünde anyway, then nobody else is listed).
func beschraenkeNeuenVerbund(r *http.Request, q db.Querier, tenant string, vid uuid.UUID) error {
	p := principal(r)
	if !p.HasAnyRole(auth.AlleVerbuendeRoles...) {
		if err := q.InsertVerbundBerechtigung(r.Context(), db.InsertVerbundBerechtigungParams{TenantID: tenant, VerbundID: vid,
			Username: p.Username, Zugriff: "bearbeiten", CreatedBy: p.Username}); err != nil {
			return err
		}
	}
	_, err := q.SetVerbundBeschraenkt(r.Context(), db.SetVerbundBeschraenktParams{Beschraenkt: true, TenantID: tenant, ID: vid})
	return err
}

// hatVerbundZugriff reports whether a person (by roles and name) can edit a
// Verbund: used before assigning requirements to someone.
func hatVerbundZugriff(r *http.Request, q db.Querier, v db.Informationsverbund, username string, rollen []string) (bool, error) {
	if !v.ZugriffBeschraenkt || slices.ContainsFunc(rollen, func(x string) bool { return slices.Contains(auth.AlleVerbuendeRoles, x) }) {
		return true, nil
	}
	z, err := q.MeinVerbundZugriff(r.Context(), db.MeinVerbundZugriffParams{TenantID: v.TenantID, VerbundID: v.ID, Username: username})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return z == "bearbeiten", err
}
