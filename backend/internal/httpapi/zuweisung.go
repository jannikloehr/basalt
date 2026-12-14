package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Assignment of the implementation of requirements to people, who then
// document it. People are known from their sign-ins (no e-mail stored).

type Benutzer struct {
	Username     string    `json:"username"`
	Name         string    `json:"name"`
	Bearbeiten   bool      `json:"bearbeiten"` // may document implementation (write role)
	ZuletztAktiv time.Time `json:"zuletztAktiv"`
	// AlleVerbuende: sees every Verbund (ISB, administration, auditors).
	AlleVerbuende bool `json:"alleVerbuende"`
}

type Aufgabe struct {
	VerbundID     uuid.UUID  `json:"verbundId"`
	Verbund       string     `json:"verbund"`
	ZielobjektID  *uuid.UUID `json:"zielobjektId"`
	Zielobjekt    string     `json:"zielobjekt"`
	AnforderungID uuid.UUID  `json:"anforderungId"`
	Kennung       string     `json:"kennung"`
	Titel         string     `json:"titel"`
	Modalverb     string     `json:"modalverb"`
	Status        string     `json:"status"`
	Termin        *string    `json:"termin"`
	Ueberfaellig  bool       `json:"ueberfaellig"`
}

// merkeBenutzer refreshes the directory entry of the signed-in person.
func (s *Server) merkeBenutzer(r *http.Request, p auth.Principal) {
	if p.TenantID == "" || p.Username == "" {
		return
	}
	rollen := slices.DeleteFunc(slices.Clone(p.Roles), func(x string) bool { return !slices.Contains(auth.ReadRoles, x) })
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		if err := q.UpsertBenutzer(r.Context(), db.UpsertBenutzerParams{TenantID: p.TenantID, Username: truncateRunes(p.Username, 200),
			Name: truncateRunes(p.Name, 200), Rollen: rollen, Email: verifizierteMail(p)}); err != nil {
			return err
		}
		return syncIdpGruppen(r, q, p)
	})
	if err != nil {
		s.log.Warn("benutzer not recorded", "err", err)
	}
}

func (s *Server) listBenutzer(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := []Benutzer{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		rows, err := q.ListBenutzer(r.Context(), sc.TenantID)
		for _, b := range rows {
			out = append(out, Benutzer{Username: b.Username, Name: b.Name, ZuletztAktiv: b.ZuletztAktiv,
				Bearbeiten:    slices.ContainsFunc(b.Rollen, func(x string) bool { return slices.Contains(auth.WriteRoles, x) }),
				AlleVerbuende: slices.ContainsFunc(b.Rollen, func(x string) bool { return slices.Contains(auth.AlleVerbuendeRoles, x) })})
		}
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

var errNichtZuweisbar = errors.New("Zuweisen kann man nur an Personen dieses Mandanten mit Bearbeitungsrecht, die sich schon einmal angemeldet haben")

// zuweisenUmsetzung handles POST /verbuende/{id}/umsetzung/zuweisen.
func (s *Server) zuweisenUmsetzung(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Benutzer  string `json:"benutzer"` // "" removes the assignment
		Eintraege []struct {
			ZielobjektID  *uuid.UUID `json:"zielobjektId"`
			AnforderungID uuid.UUID  `json:"anforderungId"`
		} `json:"eintraege"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Benutzer = strings.TrimSpace(in.Benutzer)
	if len(in.Eintraege) == 0 || len(in.Eintraege) > maxBulk {
		writeProblem(w, http.StatusUnprocessableEntity, "between 1 and 2000 entries")
		return
	}
	sc := scope(r)
	p := principal(r)
	if in.Benutzer == "" {
		sc.Reason = "Zuweisung aufgehoben"
	} else {
		sc.Reason = truncate("Zugewiesen an "+in.Benutzer, maxReasonLen)
	}
	n := 0
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid})
		if err != nil {
			return err
		}
		if in.Benutzer != "" {
			b, err := q.GetBenutzer(r.Context(), db.GetBenutzerParams{TenantID: sc.TenantID, Username: in.Benutzer})
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && !slices.ContainsFunc(b.Rollen, func(x string) bool { return slices.Contains(auth.WriteRoles, x) })) {
				return errNichtZuweisbar
			}
			if err != nil {
				return err
			}
			// The person must be able to edit this Verbund (access list).
			if ok, err := hatVerbundZugriff(r, q, v, b.Username, b.Rollen); err != nil {
				return err
			} else if !ok {
				return errNichtZuweisbar
			}
		}
		for _, e := range in.Eintraege {
			_, err := q.ZuweisenUmsetzung(r.Context(), db.ZuweisenUmsetzungParams{TenantID: sc.TenantID, VerbundID: vid,
				ZielobjektID: optUUID(e.ZielobjektID), AnforderungID: e.AnforderungID, ZugewiesenAn: in.Benutzer, CreatedBy: p.Username})
			if errors.Is(err, pgx.ErrNoRows) { // unchanged
				continue
			}
			if err != nil {
				return err
			}
			n++
		}
		return nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errNichtZuweisbar):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusUnprocessableEntity, "unknown requirement or target object")
	case err != nil:
		s.internalError(w, r, err)
	default:
		s.zuweisungMelden(r, vid, in.Benutzer, n)
		writeJSON(w, http.StatusOK, map[string]int{"geaendert": n})
	}
}

// meineAufgaben handles GET /aufgaben: open requirements assigned to me.
func (s *Server) meineAufgaben(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	p := principal(r)
	heute := time.Now().Format(time.DateOnly)
	out := []Aufgabe{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		rows, err := q.MeineAufgaben(r.Context(), db.MeineAufgabenParams{TenantID: sc.TenantID, Username: p.Username})
		for _, a := range rows {
			name := strings.TrimSpace(a.ZielobjektKuerzel + " " + a.Zielobjekt)
			t := dateStr(a.Termin)
			out = append(out, Aufgabe{VerbundID: a.VerbundID, Verbund: a.Verbund, ZielobjektID: uuidPtr(a.ZielobjektID), Zielobjekt: name,
				AnforderungID: a.AnforderungID, Kennung: a.Kennung, Titel: a.Titel, Modalverb: a.Modalverb, Status: a.Status,
				Termin: t, Ueberfaellig: t != nil && *t < heute})
		}
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

const maxEinstellungen = 16 << 10

// getEinstellungen handles GET /me/einstellungen: personal settings (JSON
// object, e.g. the cockpit layout); {} when none are stored.
func (s *Server) getEinstellungen(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	var out json.RawMessage = []byte("{}")
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		e, err := q.GetEinstellungen(r.Context(), db.GetEinstellungenParams{TenantID: p.TenantID, Username: p.Username})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err == nil && len(e) > 0 {
			out = e
		}
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(out)
}

// putEinstellungen replaces the caller's own settings.
func (s *Server) putEinstellungen(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxEinstellungen)
	var in map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in == nil {
		writeProblem(w, http.StatusBadRequest, "settings must be a JSON object of at most 16 KB")
		return
	}
	raw, _ := json.Marshal(in)
	p := principal(r)
	s.merkeBenutzer(r, p) // the directory entry exists after the first sign-in
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		_, err := q.SetEinstellungen(r.Context(), db.SetEinstellungenParams{Einstellungen: raw, TenantID: p.TenantID, Username: p.Username})
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}
