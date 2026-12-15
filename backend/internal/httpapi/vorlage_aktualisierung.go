package httpapi

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Update from a newer template version: a Verbund built from a shipped
// template or a template of the same tenant learns that the template has a
// newer version and can take over what is new in its structure. The
// structure import does the work: objects are matched by type and name,
// relations are added (allowed types, no cycles), nothing is deleted or
// overwritten. Templates of another tenant are not traceable (their origin
// is recorded without their name) and are not offered.

type VorlageAktualisierung struct {
	Verfuegbar  bool   `json:"verfuegbar"`
	Titel       string `json:"titel,omitempty"`
	VersionHier string `json:"versionHier,omitempty"`
	VersionNeu  string `json:"versionNeu,omitempty"`
	// Vorschau: what taking it over would add (dry run of the import).
	Vorschau *StrukturImportErgebnis `json:"vorschau,omitempty"`
}

// neuereVorlage finds the newest version of the template a Verbund came
// from, if newer than the recorded one.
func (s *Server) neuereVorlage(r *http.Request, q db.Querier, tenant string, vid uuid.UUID) (*Archiv, db.VerbundHerkunft, error) {
	h, err := q.GetVerbundHerkunft(r.Context(), db.GetVerbundHerkunftParams{TenantID: tenant, VerbundID: vid})
	if err != nil {
		return nil, h, err
	}
	var best *Archiv
	besser := func(version string) bool {
		if versionVergleich(version, h.ProfilVersion) <= 0 {
			return false
		}
		return best == nil || versionVergleich(version, best.Vorlage.Version) > 0
	}
	switch h.Art {
	case "mitgeliefert":
		for _, k := range mitgelieferteSchluessel() {
			a, err := mitgelieferteVorlage(k)
			if err != nil {
				continue
			}
			if a.Vorlage.Titel == h.Titel && a.Vorlage.Herausgeber == h.Herausgeber && besser(a.Vorlage.Version) {
				best = a
			}
		}
	case "mandant":
		vls, err := q.ListVerbundVorlagen(r.Context(), tenant)
		if err != nil {
			return nil, h, err
		}
		var quelle uuid.UUID
		version := ""
		for _, vl := range vls {
			if vl.VerbundID != vid && vl.Titel == h.Titel && vl.Herausgeber == h.Herausgeber && versionVergleich(vl.ProfilVersion, h.ProfilVersion) > 0 &&
				(version == "" || versionVergleich(vl.ProfilVersion, version) > 0) {
				quelle, version = vl.VerbundID, vl.ProfilVersion
			}
		}
		if version == "" {
			break
		}
		// Only from a template the person may read completely.
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: tenant, ID: quelle})
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, h, err
		}
		if ich, err := meineRechte(r, q, v); err != nil || !ich.Erlaubt("") {
			return nil, h, err
		}
		a, err := exportArchiv(r, q, quelle)
		if err != nil {
			return nil, h, err
		}
		best = a
	}
	return best, h, nil
}

// vorlageZeilen: the structure of a template as rows of the structure
// import – names, types and relations only (no descriptions, no state).
func vorlageZeilen(a *Archiv) [][]string {
	spalten := map[string]int{"angebunden_an": 2, "befindet_sich_in": 3, "laeuft_auf": 4, "abhaengig_von": 5, "nutzt": 5, "kommuniziert_mit": 6}
	rows := [][]string{{"Name", "Typ", "Netz", "Raum", "Läuft auf", "Hängt ab von", "Kommuniziert mit"}}
	zeile := map[string]int{}
	name := map[string]string{}
	for _, o := range a.Objekte {
		zeile[o.ID] = len(rows)
		name[o.ID] = o.Name
		rows = append(rows, []string{o.Name, o.Typ, "", "", "", "", ""})
	}
	for _, b := range a.Beziehungen {
		i, ok := zeile[b.Quelle]
		sp, ok2 := spalten[b.Typ]
		if !ok || !ok2 || name[b.Ziel] == "" {
			continue
		}
		if rows[i][sp] != "" {
			rows[i][sp] += "\n"
		}
		rows[i][sp] += name[b.Ziel]
	}
	return rows
}

// vorlageAktualisierung handles GET (check with preview) and POST (take
// over) of /verbuende/{id}/vorlage-aktualisierung.
func (s *Server) vorlageAktualisierung(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	uebernehmen := r.Method == http.MethodPost
	sc := scope(r)
	sc.Reason = "Aktualisierung aus neuerer Vorlage"
	out := VorlageAktualisierung{}
	errRollback := errors.New("dry run")
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		a, h, err := s.neuereVorlage(r, q, sc.TenantID, vid)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // not built from a template
		}
		if err != nil || a == nil {
			return err
		}
		out = VorlageAktualisierung{Verfuegbar: true, Titel: h.Titel, VersionHier: h.ProfilVersion, VersionNeu: a.Vorlage.Version}
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid})
		if err != nil {
			return err
		}
		if ich, err := meineRechte(r, q, v); err != nil {
			return err
		} else if ich.Zugriff == "lesen" || ich.Zugriff == "" {
			if uebernehmen {
				return errKeinSchreibrecht
			}
			return nil // the hint, without preview
		}
		zeilen, warn, uebersprungen, err := strukturZeilen(vorlageZeilen(a))
		if err != nil {
			return err
		}
		res := StrukturImportErgebnis{Probelauf: !uebernehmen, NichtInDatei: []string{}, Warnungen: warn, Uebersprungen: uebersprungen}
		if err := strukturEinspielen(r, q, sc.TenantID, vid, zeilen, &res); err != nil {
			return err
		}
		res.NichtInDatei = []string{} // objects of the Verbund itself, not of the template
		out.Vorschau = &res
		if !uebernehmen {
			return errRollback
		}
		return q.UpdateVerbundHerkunftVersion(r.Context(), db.UpdateVerbundHerkunftVersionParams{TenantID: sc.TenantID, VerbundID: vid,
			ProfilVersion: a.Vorlage.Version})
	})
	switch {
	case errors.Is(err, errRollback):
	case errors.Is(err, errKeinSchreibrecht):
		writeProblem(w, http.StatusForbidden, "Keine Schreibrechte für diesen Informationsverbund")
		return
	case err != nil:
		if !s.handleLadeFehler(w, r, err) {
			return
		}
	}
	if uebernehmen && !out.Verfuegbar {
		writeProblem(w, http.StatusConflict, "Keine neuere Version der Vorlage verfügbar")
		return
	}
	writeJSON(w, http.StatusOK, out)
}
