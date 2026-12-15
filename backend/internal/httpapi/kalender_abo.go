package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Subscribable calendar (ICS) with a personal secret address, for calendar
// apps that cannot send a sign-in token. Only the SHA-256 of the token is
// stored; the feed is built with the person's current rights (row level
// security, access per Verbund) and ends when the person has not signed in
// for kalenderAboInaktiv – role changes in the identity provider arrive with
// the next sign-in.

const (
	kalenderAboPfad    = "/api/v1/kalender/"
	kalenderAboInaktiv = 30 * 24 * time.Hour
)

type KalenderAboStatus struct {
	Aktiv   bool       `json:"aktiv"`
	Seit    *time.Time `json:"seit,omitempty"`
	Zuletzt *time.Time `json:"zuletzt,omitempty"`
	// URL is returned once, right after creating; it cannot be read again.
	URL string `json:"url,omitempty"`
}

func (s *Server) getKalenderAbo(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	out := KalenderAboStatus{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		st, err := q.KalenderAboStatus(r.Context(), db.KalenderAboStatusParams{TenantID: sc.TenantID, Username: principal(r).Username})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out.Aktiv, out.Seit = true, &st.CreatedAt
		if st.Zuletzt.Valid {
			z := st.Zuletzt.Time
			out.Zuletzt = &z
		}
		return nil
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// postKalenderAbo creates a new secret address; an existing one stops working.
func (s *Server) postKalenderAbo(w http.ResponseWriter, r *http.Request) {
	roh := make([]byte, 32)
	if _, err := rand.Read(roh); err != nil {
		s.internalError(w, r, err)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(roh)
	sum := sha256.Sum256([]byte(token))
	sc := scope(r)
	sc.Reason = "Kalender-Abo angelegt"
	if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		return q.KalenderAboSetzen(r.Context(), db.KalenderAboSetzenParams{TenantID: sc.TenantID, Username: principal(r).Username, TokenSha256: sum[:]})
	}); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "kalender_abo_angelegt", "sub", sc.ActorSub, "tenant", sc.TenantID, "request_id", middleware.GetReqID(r.Context()))
	jetzt := time.Now()
	writeJSON(w, http.StatusCreated, KalenderAboStatus{Aktiv: true, Seit: &jetzt, URL: s.appLink(kalenderAboPfad + token + ".ics")})
}

func (s *Server) deleteKalenderAbo(w http.ResponseWriter, r *http.Request) {
	sc := scope(r)
	if err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		_, err := q.KalenderAboLoeschen(r.Context(), db.KalenderAboLoeschenParams{TenantID: sc.TenantID, Username: principal(r).Username})
		return err
	}); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "kalender_abo_widerrufen", "sub", sc.ActorSub, "tenant", sc.TenantID, "request_id", middleware.GetReqID(r.Context()))
	w.WriteHeader(http.StatusNoContent)
}

// getKalenderFeed serves GET /api/v1/kalender/{token}.ics without a session.
// Unknown tokens and inactive people get the same 404.
func (s *Server) getKalenderFeed(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutSuffix(chi.URLParam(r, "datei"), ".ics")
	if !ok || len(token) != 43 {
		http.NotFound(w, r)
		return
	}
	sum := sha256.Sum256([]byte(token))
	var abo db.KalenderAboAufloesenRow
	inst := s.inst
	if inst == nil {
		var ok bool
		if inst, ok = s.tx.(InstanzRunner); !ok {
			http.NotFound(w, r)
			return
		}
	}
	err := inst.Instanzweit(r.Context(), store.Scope{ActorSub: "system:kalender"}, func(q db.Querier) error {
		var err error
		abo, err = q.KalenderAboAufloesen(r.Context(), sum[:])
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		s.log.Warn("security", "event", "authn_failed", "reason", "kalender_abo unbekannt", "request_id", middleware.GetReqID(r.Context()))
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	jetzt := time.Now()
	heute, bis := jetzt.Format(time.DateOnly), jetzt.AddDate(1, 0, 0).Format(time.DateOnly)
	var termine []PortfolioTermin
	sys := store.Scope{TenantID: abo.TenantID, ActorSub: "system:kalender", ActorName: "Kalender-Abo"}
	err = s.tx.InTenant(r.Context(), sys, func(q db.Querier) error {
		b, err := q.BenutzerFuerKalender(r.Context(), db.BenutzerFuerKalenderParams{TenantID: abo.TenantID, Username: abo.Username})
		if err != nil {
			return err
		}
		if jetzt.Sub(b.ZuletztAktiv) > kalenderAboInaktiv {
			return pgx.ErrNoRows
		}
		person := sys
		person.Username = abo.Username
		person.AlleVerbuende = slices.ContainsFunc(b.Rollen, func(r string) bool { return slices.Contains(auth.AlleVerbuendeRoles, r) })
		return s.tx.InTenant(r.Context(), person, func(q db.Querier) error {
			as, err := q.MeineAufgaben(r.Context(), db.MeineAufgabenParams{TenantID: abo.TenantID, Username: abo.Username})
			if err != nil {
				return err
			}
			for _, a := range as {
				if !a.Termin.Valid {
					continue
				}
				d := a.Termin.Time.Format(time.DateOnly)
				h := sha256.Sum256([]byte(abo.TenantID + "|" + a.VerbundID.String() + "|" + uuidStr(a.ZielobjektID) + "|" + a.AnforderungID.String()))
				termine = append(termine, PortfolioTermin{Mandant: abo.TenantID, Typ: "massnahme", ID: "m-" + hex.EncodeToString(h[:12]),
					VerbundID: a.VerbundID, Verbund: a.Verbund, Titel: strings.TrimSpace(a.Kennung + " " + a.Titel), Detail: a.Zielobjekt,
					Datum: d, Status: a.Status, Ueberfaellig: d < heute})
			}
			fs, err := meineFeststellungen(r.Context(), q, abo.TenantID, abo.Username, heute)
			if err != nil {
				return err
			}
			for _, f := range fs {
				if f.Termin == nil {
					continue
				}
				termine = append(termine, PortfolioTermin{Mandant: abo.TenantID, Typ: "massnahme", ID: "f-" + f.PruefpunktID.String(),
					VerbundID: f.VerbundID, Verbund: f.Verbund, Titel: strings.TrimSpace("Feststellung " + f.Kennung + " " + f.Titel),
					Detail: f.AuditTitel, Datum: *f.Termin, Status: f.Status, Ueberfaellig: f.Ueberfaellig})
			}
			if slices.ContainsFunc(b.Rollen, func(r string) bool { return slices.Contains(auth.AuditRoles, r) }) {
				tx, err := tisaxTermine(r.Context(), q, abo.TenantID, bis, heute)
				if err != nil {
					return err
				}
				termine = append(termine, tx...)
				audits, err := q.KommendeAudits(r.Context(), db.KommendeAuditsParams{TenantID: abo.TenantID, Grenze: portfolioAuditsJeMandant})
				if err != nil {
					return err
				}
				for _, a := range audits {
					t := PortfolioTermin{Mandant: abo.TenantID, Typ: "audit", ID: "a-" + a.ID.String(), VerbundID: a.VerbundID,
						Verbund: a.Verbund, Titel: a.Titel, Detail: a.Art, Datum: datum(a.Beginn), Ende: datum(a.Ende), Status: a.Status}
					if t.Datum != "" && t.Datum <= bis {
						termine = append(termine, t)
					}
				}
			}
			return nil
		})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=900")
	_, _ = w.Write([]byte(ICalendar(termine, jetzt)))
}

// redigierterPfad hides the secret of calendar addresses in logs.
func redigierterPfad(p string) string {
	if strings.HasPrefix(p, kalenderAboPfad) {
		return kalenderAboPfad + "…"
	}
	return p
}
