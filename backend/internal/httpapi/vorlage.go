package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/grc-tool/grc-tool/backend/internal/auth"
	"github.com/grc-tool/grc-tool/backend/internal/store/db"
)

// Musterverbünde: a consultancy maintains a Verbund once (in its own tenant
// or at a client) and uses it as the starting point for another client.
// The copy reads the source with the person's rights in the source tenant
// and writes the target with the rights in the selected tenant; the two
// transactions never mix tenants. By default only the methodical frame is
// copied – structure, modelling, catalogs – and nothing that describes the
// source client's actual state.

type VorlagenQuelle struct {
	Mandant     string           `json:"mandant"`
	MandantName string           `json:"mandantName"`
	Verbuende   []VorlageVerbund `json:"verbuende"`
}

type VorlageVerbund struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Vorgehensweise string    `json:"vorgehensweise"`
}

type VorlageInput struct {
	QuelleMandant   string    `json:"quelleMandant"`
	QuelleVerbundID uuid.UUID `json:"quelleVerbundId"`
	Name            string    `json:"name"`
	// Optional parts that may describe the source client.
	Schutzbedarf bool `json:"schutzbedarf"` // protection needs with justification
	Details      bool `json:"details"`      // descriptions and attributes of objects and relations
	Probelauf    bool `json:"probelauf"`
}

var errKeinVollzugriff = errors.New("no full access")

const begruendungAusVorlage = "Aus Vorlage übernommen – Begründung prüfen und anpassen"

// getVorlagenQuellen lists, per tenant of the person, the Verbünde they may
// read completely (no framework limits) – only tenants where they have a
// read role, and only Verbünde visible to them there.
func (s *Server) getVorlagenQuellen(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	mandanten := p.Mandanten
	if len(mandanten) == 0 && p.TenantID != "" {
		mandanten = []auth.Mandant{{ID: p.TenantID, Roles: p.Roles}}
	}
	namen := s.registerNamen(r.Context())
	out := []VorlagenQuelle{}
	for _, m := range mandanten {
		pm, err := p.Select(m.ID)
		if err != nil && m.ID == p.TenantID {
			pm, err = p, nil
		}
		if err != nil || !pm.HasAnyRole(auth.ReadRoles...) {
			continue
		}
		rm := r.WithContext(auth.WithPrincipal(r.Context(), pm))
		q := VorlagenQuelle{Mandant: m.ID, MandantName: cmpOr(namen[m.ID], m.ID), Verbuende: []VorlageVerbund{}}
		err = s.tx.InTenant(r.Context(), scope(rm), func(dq db.Querier) error {
			vs, err := dq.ListVerbuende(r.Context(), m.ID)
			if err != nil {
				return err
			}
			for _, v := range vs {
				ich, err := meineRechte(rm, dq, v)
				if err != nil {
					return err
				}
				if ich.Erlaubt("") {
					q.Verbuende = append(q.Verbuende, VorlageVerbund{ID: v.ID, Name: v.Name, Vorgehensweise: v.Vorgehensweise})
				}
			}
			return nil
		})
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if len(q.Verbuende) > 0 {
			slices.SortFunc(q.Verbuende, func(a, b VorlageVerbund) int {
				return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
			})
			out = append(out, q)
		}
	}
	slices.SortFunc(out, func(a, b VorlagenQuelle) int {
		return strings.Compare(strings.ToLower(a.MandantName), strings.ToLower(b.MandantName))
	})
	writeJSON(w, http.StatusOK, out)
}

// postAusVorlage handles POST /verbuende/aus-vorlage: a new Verbund in the
// selected tenant, built from a Verbund of any tenant of the person.
func (s *Server) postAusVorlage(w http.ResponseWriter, r *http.Request) {
	var in VorlageInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.QuelleMandant == "" || in.QuelleVerbundID == uuid.Nil || in.Name == "" || utf8.RuneCountInString(in.Name) > 200 {
		writeProblem(w, http.StatusBadRequest, "quelleMandant, quelleVerbundId and name (max. 200 characters) are required")
		return
	}
	p := principal(r)
	ziel := scope(r)

	// Source: the person's own rights in the source tenant.
	pq, err := p.Select(in.QuelleMandant)
	if err != nil && in.QuelleMandant == p.TenantID {
		pq, err = p, nil // single-tenant principals
	}
	if err != nil || !pq.HasAnyRole(auth.ReadRoles...) {
		s.vorlageVerweigert(r, in, "source tenant")
		writeProblem(w, http.StatusForbidden, "Kein Lesezugriff auf den Quell-Mandanten")
		return
	}
	rq := r.WithContext(auth.WithPrincipal(r.Context(), pq))
	var a *Archiv
	err = s.tx.InTenant(r.Context(), scope(rq), func(q db.Querier) error {
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: in.QuelleMandant, ID: in.QuelleVerbundID})
		if err != nil {
			return err
		}
		ich, err := meineRechte(rq, q, v)
		if err != nil {
			return err
		}
		if !ich.Erlaubt("") {
			return errKeinVollzugriff
		}
		a, err = exportArchiv(rq, q, in.QuelleVerbundID)
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
		return
	case errors.Is(err, errKeinVollzugriff):
		s.vorlageVerweigert(r, in, "regelwerk")
		writeProblem(w, http.StatusForbidden, "Für eine Vorlage brauchst du Zugriff auf alle Regelwerke des Quell-Verbunds")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}

	quellName := a.Verbund.Name
	vorlageFiltern(a, in)
	// The reason is visible to everyone in the target tenant: it must not
	// name the source client (that goes to the security log only).
	ziel.Reason = "Neuer Verbund aus Vorlage"
	a.Verbund.Name = in.Name
	// The copy starts restricted to its creator: the source may be a
	// restricted Verbund, and a person must not share what they can read
	// with the whole target tenant. They open it up deliberately under
	// "Zugriff". Own catalogs are created only with a managing role.
	res, err := s.archivEinspielen(r, ziel, a, in.Probelauf, einspielOptionen{
		Beschraenkt:   true,
		KeineKataloge: !p.HasAnyRole(auth.ManageRoles...),
	})
	if !s.archivFehlerMelden(w, r, err) {
		return
	}
	if !in.Probelauf {
		s.weitergabeVermerken(rq, in, quellName, in.QuelleMandant != ziel.TenantID)
	}
	s.log.Info("security", "event", "verbund_aus_vorlage", "sub", ziel.ActorSub, "tenant", ziel.TenantID,
		"quelle_mandant", in.QuelleMandant, "quelle_verbund", in.QuelleVerbundID, "probelauf", in.Probelauf,
		"schutzbedarf", in.Schutzbedarf, "details", in.Details, "request_id", middleware.GetReqID(r.Context()))
	status := http.StatusCreated
	if in.Probelauf {
		status = http.StatusOK
	}
	writeJSON(w, status, res)
}

func (s *Server) vorlageVerweigert(r *http.Request, in VorlageInput, grund string) {
	p := principal(r)
	s.log.Warn("security", "event", "authz_denied", "reason", "vorlage: "+grund, "sub", p.Subject, "tenant", p.TenantID,
		"quelle_mandant", in.QuelleMandant, "quelle_verbund", in.QuelleVerbundID, "request_id", middleware.GetReqID(r.Context()))
}

// vorlageFiltern removes everything that describes the source client's
// actual state: implementation, risks, persons, external ids; protection
// needs and free text (descriptions, attributes, justifications) only on
// request.
func vorlageFiltern(a *Archiv, in VorlageInput) {
	a.Umsetzung = nil
	a.Risiken = nil
	a.RisikoObjekte = nil
	a.Risikomatrix = nil
	for i := range a.Objekte {
		o := &a.Objekte[i]
		o.Verantwortlich, o.ExternalID = "", ""
		if !in.Details {
			o.Beschreibung, o.Attribute = "", nil
		}
	}
	if !in.Details {
		a.Verbund.Beschreibung = ""
		for i := range a.Beziehungen {
			a.Beziehungen[i].Beschreibung, a.Beziehungen[i].Attribute = "", nil
		}
		// Justifications often name the client's specifics ("RZ Köln,
		// betrieben von …"); the decision itself is the template.
		for i := range a.Ausnahmen {
			a.Ausnahmen[i].Begruendung = begruendungAusVorlage
		}
		for i := range a.BausteinAusschluesse {
			a.BausteinAusschluesse[i].Begruendung = begruendungAusVorlage
		}
	}
	if !in.Schutzbedarf {
		a.Schutzbedarf = nil
	}
}

// weitergabeVermerken records in the source tenant that its Verbund was
// used as a template (after the copy succeeded). The target tenant is not
// named – it is another client; the security log has it.
func (s *Server) weitergabeVermerken(rq *http.Request, in VorlageInput, name string, anderer bool) {
	umfang := "struktur"
	if in.Schutzbedarf {
		umfang += "+schutzbedarf"
	}
	if in.Details {
		umfang += "+details"
	}
	sc := scope(rq)
	sc.Reason = "Verbund als Vorlage verwendet"
	err := s.tx.InTenant(rq.Context(), sc, func(q db.Querier) error {
		return q.CreateVerbundWeitergabe(rq.Context(), db.CreateVerbundWeitergabeParams{TenantID: in.QuelleMandant, VerbundID: in.QuelleVerbundID,
			VerbundName: truncateRunes(name, 200), Art: "vorlage", AndererMandant: anderer, Umfang: umfang, CreatedBy: sc.Username})
	})
	if err != nil {
		s.log.Error("weitergabe not recorded", "err", err, "tenant", in.QuelleMandant, "verbund", in.QuelleVerbundID,
			"request_id", middleware.GetReqID(rq.Context()))
	}
}
