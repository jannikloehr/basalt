package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/catalogs"
	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// Musterverbünde: a consultancy maintains a Verbund once (in its own tenant
// or at a client) and uses it as the starting point for another client.
// The copy reads the source with the person's rights in the source tenant
// and writes the target with the rights in the selected tenant; the two
// transactions never mix tenants. By default only the methodical frame is
// copied – structure, modelling, catalogs – and nothing that describes the
// source client's actual state.

// VorlagenAntwort lists shipped templates and, per tenant of the person,
// the Verbünde usable as template (marked templates first).
type VorlagenAntwort struct {
	Mitgeliefert []MitgelieferteVorlage `json:"mitgeliefert"`
	Mandanten    []VorlagenQuelle       `json:"mandanten"`
}

type MitgelieferteVorlage struct {
	Schluessel     string      `json:"schluessel"`
	Vorlage        VorlageMeta `json:"vorlage"`
	Vorgehensweise string      `json:"vorgehensweise"`
	Objekte        int         `json:"objekte"`
}

type VorlagenQuelle struct {
	Mandant     string           `json:"mandant"`
	MandantName string           `json:"mandantName"`
	Verbuende   []VorlageVerbund `json:"verbuende"`
}

type VorlageVerbund struct {
	ID             uuid.UUID    `json:"id"`
	Name           string       `json:"name"`
	Vorgehensweise string       `json:"vorgehensweise"`
	Vorlage        *VorlageMeta `json:"vorlage,omitempty"` // marked as template
}

type VorlageInput struct {
	// Mitgeliefert: key of a shipped template (instead of a tenant source).
	Mitgeliefert    string    `json:"mitgeliefert"`
	QuelleMandant   string    `json:"quelleMandant"`
	QuelleVerbundID leereUUID `json:"quelleVerbundId"`
	Name            string    `json:"name"`
	// Optional parts that may describe the source client.
	Schutzbedarf bool `json:"schutzbedarf"` // protection needs with justification
	Details      bool `json:"details"`      // descriptions and attributes of objects and relations
	Probelauf    bool `json:"probelauf"`
}

var errKeinVollzugriff = errors.New("no full access")

// leereUUID accepts an empty string (or null) as "no id": clients send
// quelleVerbundId "" with a shipped template.
type leereUUID uuid.UUID

func (o *leereUUID) UnmarshalJSON(b []byte) error {
	if s := string(b); s == `""` || s == "null" {
		*o = leereUUID(uuid.Nil)
		return nil
	}
	return json.Unmarshal(b, (*uuid.UUID)(o))
}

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
			vls, err := dq.ListVerbundVorlagen(r.Context(), m.ID)
			if err != nil {
				return err
			}
			meta := map[uuid.UUID]*VorlageMeta{}
			for _, vl := range vls {
				meta[vl.VerbundID] = &VorlageMeta{Titel: vl.Titel, Herausgeber: vl.Herausgeber, Version: vl.ProfilVersion, Quelle: vl.Quelle, Hinweis: vl.Hinweis, Branche: vl.Branche}
			}
			rechte, err := rechteFuerListe(rm, dq, m.ID, vs)
			if err != nil {
				return err
			}
			for _, v := range vs {
				if rechte[v.ID].Erlaubt("") {
					q.Verbuende = append(q.Verbuende, VorlageVerbund{ID: v.ID, Name: v.Name, Vorgehensweise: v.Vorgehensweise, Vorlage: meta[v.ID]})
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
				if (a.Vorlage != nil) != (b.Vorlage != nil) {
					if a.Vorlage != nil {
						return -1
					}
					return 1
				}
				return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
			})
			out = append(out, q)
		}
	}
	slices.SortFunc(out, func(a, b VorlagenQuelle) int {
		return strings.Compare(strings.ToLower(a.MandantName), strings.ToLower(b.MandantName))
	})
	mit := []MitgelieferteVorlage{}
	for _, k := range mitgelieferteSchluessel() {
		a, err := mitgelieferteVorlage(k)
		if err != nil {
			s.log.Error("shipped template unreadable", "vorlage", k, "err", err)
			continue
		}
		mit = append(mit, MitgelieferteVorlage{Schluessel: k, Vorlage: *a.Vorlage, Vorgehensweise: a.Verbund.Vorgehensweise, Objekte: len(a.Objekte)})
	}
	writeJSON(w, http.StatusOK, VorlagenAntwort{Mitgeliefert: mit, Mandanten: out})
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
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 200 ||
		(in.Mitgeliefert == "" && (in.QuelleMandant == "" || uuid.UUID(in.QuelleVerbundID) == uuid.Nil)) {
		writeProblem(w, http.StatusBadRequest, "name (max. 200 characters) and either mitgeliefert or quelleMandant and quelleVerbundId are required")
		return
	}
	p := principal(r)
	ziel := scope(r)
	if in.Mitgeliefert != "" {
		s.ausMitgelieferterVorlage(w, r, in)
		return
	}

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
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: in.QuelleMandant, ID: uuid.UUID(in.QuelleVerbundID)})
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
		a, err = exportArchiv(rq, q, uuid.UUID(in.QuelleVerbundID))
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
	herkunft := &Herkunft{Art: "mandant", Titel: quellName}
	if in.QuelleMandant != ziel.TenantID {
		// Never the other client's Verbund name in this tenant.
		herkunft = &Herkunft{Art: "anderer_mandant", Titel: "Verbund aus einem anderen Mandanten",
			QuelleVerbund: uuid.UUID(in.QuelleVerbundID), QuelleMandant: in.QuelleMandant}
		// The version (internal, for updates; not shown in this tenant).
		if a.Vorlage != nil {
			herkunft.Version = truncateRunes(a.Vorlage.Version, 60)
		}
	}
	// Template details are free text of the source tenant: only within the
	// same tenant (another client's names must not appear here).
	if vl := a.Vorlage; vl != nil && herkunft.Art == "mandant" {
		herkunft.Titel, herkunft.Herausgeber, herkunft.Version, herkunft.Quelle = vl.Titel, vl.Herausgeber, vl.Version, vl.Quelle
		herkunft.QuelleVerbund = uuid.UUID(in.QuelleVerbundID)
	}
	a.Vorlage = nil // the copy is a Verbund, not a template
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
		Herkunft:      herkunft,
	})
	if !s.einspielFehlerMelden(w, r, err, "Vorlage") {
		return
	}
	if !in.Probelauf {
		s.weitergabeVermerken(rq, in, quellName, in.QuelleMandant != ziel.TenantID)
	}
	s.log.Info("security", "event", "verbund_aus_vorlage", "sub", ziel.ActorSub, "tenant", ziel.TenantID,
		"quelle_mandant", in.QuelleMandant, "quelle_verbund", uuid.UUID(in.QuelleVerbundID), "probelauf", in.Probelauf,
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
		"quelle_mandant", in.QuelleMandant, "quelle_verbund", uuid.UUID(in.QuelleVerbundID), "request_id", middleware.GetReqID(r.Context()))
}

// vorlageFiltern removes everything that describes the source client's
// actual state: implementation, risks, persons, external ids; protection
// needs and free text (descriptions, attributes, justifications) only on
// request.
func vorlageFiltern(a *Archiv, in VorlageInput) {
	// The template is the structure and modelling, not the state of the
	// source: no implementation, risks, BIA, SoA or TISAX assessment (they
	// may also come from another client). The test TestVorlageFilterVollstaendig
	// fails for archive fields not decided here.
	a.Umsetzung = nil
	a.Risiken = nil
	a.RisikoObjekte = nil
	a.Risikomatrix = nil
	a.Nachweise = nil
	a.Bia = nil
	a.BcmRessourcen = nil
	a.Soa = nil
	a.Tisax = nil
	a.TisaxLabel = nil
	a.Audits = nil
	a.Kommentare = nil
	a.Hinweise = nil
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
		return q.CreateVerbundWeitergabe(rq.Context(), db.CreateVerbundWeitergabeParams{TenantID: in.QuelleMandant, VerbundID: uuid.UUID(in.QuelleVerbundID),
			VerbundName: truncateRunes(name, 200), Art: "vorlage", AndererMandant: anderer, Umfang: umfang, CreatedBy: sc.Username})
	})
	if err != nil {
		s.log.Error("weitergabe not recorded", "err", err, "tenant", in.QuelleMandant, "verbund", uuid.UUID(in.QuelleVerbundID),
			"request_id", middleware.GetReqID(rq.Context()))
	}
}

// --- Mitgelieferte Vorlagen (backend/catalogs/vorlagen) --------------------

func mitgelieferteSchluessel() []string {
	es, _ := fs.ReadDir(catalogs.Vorlagen, "vorlagen")
	var out []string
	for _, e := range es {
		if n := e.Name(); strings.HasSuffix(n, ".grisma.json") {
			out = append(out, strings.TrimSuffix(n, ".grisma.json"))
		}
	}
	return out
}

var reVorlageSchluessel = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,80}$`)

// mitgelieferteVorlage parses a shipped template afresh (callers modify it).
func mitgelieferteVorlage(k string) (*Archiv, error) {
	if !reVorlageSchluessel.MatchString(k) {
		return nil, fs.ErrNotExist
	}
	b, err := fs.ReadFile(catalogs.Vorlagen, "vorlagen/"+k+".grisma.json")
	if err != nil {
		return nil, err
	}
	var a Archiv
	if err := json.Unmarshal(b, &a); err != nil {
		return nil, err
	}
	if a.Format != archivFormat || a.Vorlage == nil {
		return nil, fmt.Errorf("vorlage %s: no Grisma-Archiv with vorlage block", k)
	}
	return &a, nil
}

func (s *Server) ausMitgelieferterVorlage(w http.ResponseWriter, r *http.Request, in VorlageInput) {
	a, err := mitgelieferteVorlage(in.Mitgeliefert)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "Vorlage nicht gefunden")
		return
	}
	p := principal(r)
	ziel := scope(r)
	ziel.Reason = truncate("Neuer Verbund aus Vorlage „"+a.Vorlage.Titel+"“", maxReasonLen)
	herkunft := &Herkunft{Art: "mitgeliefert", Titel: a.Vorlage.Titel, Herausgeber: a.Vorlage.Herausgeber, Version: a.Vorlage.Version, Quelle: a.Vorlage.Quelle}
	a.Vorlage = nil
	a.Verbund.Name = in.Name
	// Shipped templates hold no client data: everything is taken over.
	res, err := s.archivEinspielen(r, ziel, a, in.Probelauf, einspielOptionen{
		Beschraenkt: !p.HasAnyRole(auth.AlleVerbuendeRoles...), KeineKataloge: !p.HasAnyRole(auth.ManageRoles...), Herkunft: herkunft,
	})
	if !s.einspielFehlerMelden(w, r, err, "Vorlage") {
		return
	}
	status := http.StatusCreated
	if in.Probelauf {
		status = http.StatusOK
	}
	writeJSON(w, status, res)
}

// --- Verbund als Vorlage kennzeichnen ---------------------------------------

func (s *Server) putVerbundVorlage(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in VorlageMeta
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := in.normalisieren(); err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	sc := scope(r)
	sc.Reason = "Als Vorlage gekennzeichnet"
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		_, err := q.UpsertVerbundVorlage(r.Context(), db.UpsertVerbundVorlageParams{TenantID: sc.TenantID, VerbundID: vid, Titel: in.Titel,
			Herausgeber: in.Herausgeber, ProfilVersion: in.Version, Quelle: in.Quelle, Hinweis: in.Hinweis, Branche: in.Branche, CreatedBy: sc.Username})
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func (s *Server) deleteVerbundVorlage(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = "Vorlagen-Kennzeichnung entfernt"
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		n, err = q.DeleteVerbundVorlage(r.Context(), db.DeleteVerbundVorlageParams{TenantID: sc.TenantID, VerbundID: vid})
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	if n == 0 {
		writeProblem(w, http.StatusNotFound, "kein als Vorlage gekennzeichneter Verbund")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
