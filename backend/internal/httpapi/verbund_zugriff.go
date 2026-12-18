package httpapi

import (
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// Access per information domain. A restricted Verbund is visible only to
// the listed people and to roles that see all Verbünde (ISB,
// administration, auditors). The database enforces it (row level security);
// these handlers maintain the list.

// Regelwerke (frameworks) an access entry can be limited to. Empty = all.
var Regelwerke = []string{"grundschutz", "iso27001", "tisax", "nis2", "dora", "bcm", "sonstige"}

// regelwerkVonKatalog maps a catalogue type to its framework.
func regelwerkVonKatalog(typ string) string {
	switch typ {
	case "grundschutz++", "kompendium", "verinice":
		return "grundschutz"
	case "iso27001", "tisax", "nis2", "dora":
		return typ
	}
	return "sonstige"
}

type VerbundPerson struct {
	Username   string   `json:"username"`
	Name       string   `json:"name"`
	Zugriff    string   `json:"zugriff"`    // lesen | bearbeiten
	Regelwerke []string `json:"regelwerke"` // empty = all
	// GueltigBis: last day of access (inclusive); nil = unlimited.
	GueltigBis *string `json:"gueltigBis"`
	Abgelaufen bool    `json:"abgelaufen"`
}

type VerbundGruppe struct {
	GruppeID   uuid.UUID `json:"gruppeId"`
	Name       string    `json:"name"`
	Zugriff    string    `json:"zugriff"`
	Regelwerke []string  `json:"regelwerke"`
	GueltigBis *string   `json:"gueltigBis"`
	Abgelaufen bool      `json:"abgelaufen"`
}

type VerbundZugriff struct {
	Beschraenkt bool            `json:"beschraenkt"`
	Personen    []VerbundPerson `json:"personen"`
	Gruppen     []VerbundGruppe `json:"gruppen"`
	// MeinZugriff of the caller: alle | bearbeiten | lesen | offen.
	MeinZugriff string `json:"meinZugriff"`
	// MeineRegelwerke of the caller; null = all frameworks.
	MeineRegelwerke []string `json:"meineRegelwerke"`
}

// Rechte of one person in a Verbund.
type Rechte struct {
	Zugriff    string   // alle | offen | bearbeiten | lesen | "" (none)
	Regelwerke []string // readable frameworks; nil = all
	// Schreiben: frameworks the person may edit (nil = all, when Zugriff
	// allows writing at all). "lesen: all" plus "bearbeiten: NIS2" edits
	// NIS2 only.
	Schreiben []string
}

// Erlaubt reports whether a framework is readable ("" = all frameworks).
func (x Rechte) Erlaubt(rw string) bool {
	return x.Regelwerke == nil || (rw != "" && slices.Contains(x.Regelwerke, rw))
}

// ErlaubtSchreiben reports whether a framework is editable.
func (x Rechte) ErlaubtSchreiben(rw string) bool {
	if x.Zugriff == "lesen" || x.Zugriff == "" {
		return false
	}
	return x.Schreiben == nil || (rw != "" && slices.Contains(x.Schreiben, rw))
}

// rechteVon computes the access of a person (by name and roles) to a
// Verbund: the union of direct and group entries.
func rechteVon(r *http.Request, q db.Querier, v db.Informationsverbund, username string, rollen []string) (Rechte, error) {
	if slices.ContainsFunc(rollen, func(x string) bool { return slices.Contains(auth.AlleVerbuendeRoles, x) }) {
		return Rechte{Zugriff: "alle"}, nil
	}
	if !v.ZugriffBeschraenkt {
		return Rechte{Zugriff: "offen"}, nil
	}
	rows, err := q.VerbundRechteVon(r.Context(), db.VerbundRechteVonParams{TenantID: v.TenantID, VerbundID: v.ID, Username: username})
	if err != nil {
		return Rechte{}, err
	}
	return rechteAus(rows), nil
}

// rechteAus combines the access entries of one person for one Verbund.
func rechteAus(rows []db.VerbundRechteVonRow) Rechte {
	out := Rechte{Regelwerke: []string{}, Schreiben: []string{}}
	lesenAlle, schreibenAlle := false, false
	add := func(set *[]string, rws []string) {
		for _, rw := range rws {
			if !slices.Contains(*set, rw) {
				*set = append(*set, rw)
			}
		}
	}
	for _, x := range rows {
		if x.Zugriff == "bearbeiten" || out.Zugriff == "" {
			out.Zugriff = x.Zugriff
		}
		lesenAlle = lesenAlle || len(x.Regelwerke) == 0
		add(&out.Regelwerke, x.Regelwerke)
		if x.Zugriff == "bearbeiten" {
			schreibenAlle = schreibenAlle || len(x.Regelwerke) == 0
			add(&out.Schreiben, x.Regelwerke)
		}
	}
	if lesenAlle || out.Zugriff == "" {
		out.Regelwerke = nil
	}
	if schreibenAlle {
		out.Schreiben = nil
	}
	return out
}

// rechteFuerListe computes the caller's access to many Verbünde with one
// query instead of one per restricted Verbund.
func rechteFuerListe(r *http.Request, q db.Querier, tenant string, vs []db.Informationsverbund) (map[uuid.UUID]Rechte, error) {
	p := principal(r)
	out := make(map[uuid.UUID]Rechte, len(vs))
	var eintraege map[uuid.UUID][]db.VerbundRechteVonRow
	for _, v := range vs {
		if !v.ZugriffBeschraenkt || slices.ContainsFunc(p.Roles, func(x string) bool { return slices.Contains(auth.AlleVerbuendeRoles, x) }) {
			out[v.ID], _ = rechteVon(r, q, v, p.Username, p.Roles) // no query on these paths
			continue
		}
		if eintraege == nil {
			rows, err := q.AlleVerbundRechteVon(r.Context(), db.AlleVerbundRechteVonParams{TenantID: tenant, Username: p.Username})
			if err != nil {
				return nil, err
			}
			eintraege = map[uuid.UUID][]db.VerbundRechteVonRow{}
			for _, x := range rows {
				eintraege[x.VerbundID] = append(eintraege[x.VerbundID], db.VerbundRechteVonRow{Zugriff: x.Zugriff, Regelwerke: x.Regelwerke})
			}
		}
		out[v.ID] = rechteAus(eintraege[v.ID])
	}
	return out, nil
}

// meineRechte computes the caller's access to a visible Verbund.
func meineRechte(r *http.Request, q db.Querier, v db.Informationsverbund) (Rechte, error) {
	p := principal(r)
	return rechteVon(r, q, v, p.Username, p.Roles)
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
		ich, err := meineRechte(r, q, v)
		if err != nil {
			return err
		}
		out.MeinZugriff, out.MeineRegelwerke = ich.Zugriff, ich.Regelwerke
		rows, err := q.ListVerbundBerechtigungen(r.Context(), db.ListVerbundBerechtigungenParams{TenantID: sc.TenantID, VerbundID: vid})
		if err != nil {
			return err
		}
		out.Personen = []VerbundPerson{}
		for _, x := range rows {
			out.Personen = append(out.Personen, VerbundPerson{Username: x.Username, Name: x.Name, Zugriff: x.Zugriff, Regelwerke: nonNil(x.Regelwerke),
				GueltigBis: datumText(x.GueltigBis), Abgelaufen: x.Abgelaufen})
		}
		gs, err := q.ListVerbundGruppenBerechtigungen(r.Context(), db.ListVerbundGruppenBerechtigungenParams{TenantID: sc.TenantID, VerbundID: vid})
		out.Gruppen = []VerbundGruppe{}
		for _, x := range gs {
			out.Gruppen = append(out.Gruppen, VerbundGruppe{GruppeID: x.GruppeID, Name: x.Name, Zugriff: x.Zugriff, Regelwerke: nonNil(x.Regelwerke),
				GueltigBis: datumText(x.GueltigBis), Abgelaufen: x.Abgelaufen})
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

func nonNil(x []string) []string {
	if x == nil {
		return []string{}
	}
	return x
}

var (
	errUnbekannterBenutzer = errors.New("unknown user")
	errUnbekannteGruppe    = errors.New("unknown group")
)

// pruefeEintrag validates access level and frameworks of one entry.
func pruefeEintrag(zugriff string, regelwerke []string) string {
	if zugriff != "lesen" && zugriff != "bearbeiten" {
		return "zugriff must be lesen or bearbeiten"
	}
	for _, rw := range regelwerke {
		if !slices.Contains(Regelwerke, rw) {
			return "unknown Regelwerk: " + rw
		}
	}
	return ""
}

// putVerbundZugriff replaces the access list (ISB/administration).
func (s *Server) putVerbundZugriff(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	type eintrag struct {
		Zugriff    string   `json:"zugriff"`
		Regelwerke []string `json:"regelwerke"`
		GueltigBis *string  `json:"gueltigBis"`
	}
	var in struct {
		Beschraenkt bool `json:"beschraenkt"`
		Personen    []struct {
			Username string `json:"username"`
			eintrag
		} `json:"personen"`
		Gruppen []struct {
			GruppeID uuid.UUID `json:"gruppeId"`
			eintrag
		} `json:"gruppen"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(in.Personen) > 500 || len(in.Gruppen) > 200 {
		writeProblem(w, http.StatusUnprocessableEntity, "at most 500 people and 200 groups per Verbund")
		return
	}
	personenBis := make([]pgtype.Date, len(in.Personen))
	for i, p := range in.Personen {
		if msg := pruefeEintrag(p.Zugriff, p.Regelwerke); msg != "" {
			writeProblem(w, http.StatusUnprocessableEntity, msg)
			return
		}
		d, err := parseDate(p.GueltigBis)
		if err != nil {
			writeProblem(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		personenBis[i] = d
	}
	gruppenBis := make([]pgtype.Date, len(in.Gruppen))
	for i, g := range in.Gruppen {
		if msg := pruefeEintrag(g.Zugriff, g.Regelwerke); msg != "" {
			writeProblem(w, http.StatusUnprocessableEntity, msg)
			return
		}
		d, err := parseDate(g.GueltigBis)
		if err != nil {
			writeProblem(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		gruppenBis[i] = d
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	ich := principal(r).Username
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		if err := q.DeleteVerbundBerechtigungen(r.Context(), db.DeleteVerbundBerechtigungenParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		if err := q.DeleteVerbundGruppenBerechtigungen(r.Context(), db.DeleteVerbundGruppenBerechtigungenParams{TenantID: sc.TenantID, VerbundID: vid}); err != nil {
			return err
		}
		for i, p := range in.Personen {
			if _, err := q.GetBenutzer(r.Context(), db.GetBenutzerParams{TenantID: sc.TenantID, Username: p.Username}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return errUnbekannterBenutzer
				}
				return err
			}
			if err := q.InsertVerbundBerechtigung(r.Context(), db.InsertVerbundBerechtigungParams{TenantID: sc.TenantID, VerbundID: vid,
				Username: p.Username, Zugriff: p.Zugriff, Regelwerke: nonNil(p.Regelwerke), GueltigBis: personenBis[i], CreatedBy: ich}); err != nil {
				return err
			}
		}
		for i, g := range in.Gruppen {
			if _, err := q.GetGruppe(r.Context(), db.GetGruppeParams{TenantID: sc.TenantID, ID: g.GruppeID}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return errUnbekannteGruppe
				}
				return err
			}
			if err := q.InsertVerbundGruppenBerechtigung(r.Context(), db.InsertVerbundGruppenBerechtigungParams{TenantID: sc.TenantID, VerbundID: vid,
				GruppeID: g.GruppeID, Zugriff: g.Zugriff, Regelwerke: nonNil(g.Regelwerke), GueltigBis: gruppenBis[i], CreatedBy: ich}); err != nil {
				if pgCode(err) == "23505" {
					return errDoppelteGruppe
				}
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
	case errors.Is(err, errUnbekannteGruppe):
		writeProblem(w, http.StatusUnprocessableEntity, "Unbekannte Gruppe")
	case errors.Is(err, errDoppelteGruppe):
		writeProblem(w, http.StatusUnprocessableEntity, "Gruppe mehrfach angegeben")
	case err != nil:
		s.internalError(w, r, err)
	default:
		s.log.Info("security", "event", "verbund_zugriff_geaendert", "sub", principal(r).Subject, "tenant", sc.TenantID,
			"verbund", vid.String(), "beschraenkt", in.Beschraenkt, "personen", len(in.Personen), "gruppen", len(in.Gruppen),
			"request_id", sc.RequestID)
		s.getVerbundZugriff(w, r)
	}
}

var (
	errDoppelteGruppe = errors.New("duplicate group")
	// errRegelwerk: the framework is outside the caller's access.
	errRegelwerk = errors.New("framework not in scope")
)

// errTokenBeschraenkt: API tokens never see restricted Verbünde, so they
// cannot create one (they would have to list themselves).
var errTokenBeschraenkt = errors.New("Ein API-Token kann keinen eingeschränkten Informationsverbund anlegen")

// beschraenkeNeuenVerbund restricts a newly created Verbund to its creator
// (unless the creator sees all Verbünde anyway, then nobody else is listed).
func beschraenkeNeuenVerbund(r *http.Request, q db.Querier, tenant string, vid uuid.UUID) error {
	p := principal(r)
	if p.APIToken {
		return errTokenBeschraenkt
	}
	if !p.HasAnyRole(auth.AlleVerbuendeRoles...) {
		if err := q.InsertVerbundBerechtigung(r.Context(), db.InsertVerbundBerechtigungParams{TenantID: tenant, VerbundID: vid,
			Username: p.Username, Zugriff: "bearbeiten", Regelwerke: []string{}, CreatedBy: p.Username}); err != nil {
			return err
		}
	}
	_, err := q.SetVerbundBeschraenkt(r.Context(), db.SetVerbundBeschraenktParams{Beschraenkt: true, TenantID: tenant, ID: vid})
	return err
}

// hatVerbundZugriff reports whether a person (by roles and name) can edit a
// Verbund: used before assigning requirements to someone.
func hatVerbundZugriff(r *http.Request, q db.Querier, v db.Informationsverbund, username string, rollen []string) (bool, error) {
	x, err := rechteVon(r, q, v, username, rollen)
	return x.Zugriff == "alle" || x.Zugriff == "offen" || x.Zugriff == "bearbeiten", err
}
