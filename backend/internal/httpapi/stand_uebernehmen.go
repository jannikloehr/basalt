package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Stand übernehmen: when a Verbund changes catalogue (IT-Grundschutz-
// Kompendium → Grundschutz++, ISO → GS++ …), the assessments of the old
// catalogue stay in the database. Through the published mappings they
// become proposals for the requirements of the new catalogue that are not
// assessed yet – never overwriting an existing assessment, always marked
// with their source, so the ISB reviews them instead of starting from zero.
//
// Rules (conservative, the BSI mapping is partial and a draft):
//   - "ja" only if every mapped source requirement is implemented and every
//     relationship is equal-to/equivalent-to; partial coverage (subset-of,
//     superset-of, intersects-with) gives at most "teilweise".
//   - some source implemented, some not → "teilweise"; none → "nein".
//   - no assessed source requirement on the same target object → nothing.

type StandQuelle struct {
	Kuerzel     string `json:"kuerzel"`
	Bewertet    int    `json:"bewertet"`    // assessed requirements of that catalogue
	Vorschlaege int    `json:"vorschlaege"` // open requirements that would get a proposal
}

type StandUebernahme struct {
	Quelle        string         `json:"quelle"`
	Probelauf     bool           `json:"probelauf"`
	Je            map[string]int `json:"je"` // status → count
	OhneGrundlage int            `json:"ohneGrundlage"`
	Beispiele     []string       `json:"beispiele"`
}

type standVorschlag struct {
	ziel        *uuid.UUID
	anforderung uuid.UUID
	status      string
	begruendung string
	text        string
}

var errKeineStandQuelle = errors.New("keine Bewertungen aus diesem Katalog")

// standVorschlaege computes the proposals from catalogue quelle ("" = for
// every source with mappings into the assigned catalogues).
func standVorschlaege(r *http.Request, q db.Querier, vid uuid.UUID, quelle string) (map[string][]standVorschlag, map[string]int, map[string]int, error) {
	d, err := ladeVerbundDatenIn(r, q, vid)
	if err != nil {
		return nil, nil, nil, err
	}
	sc := scope(r)
	zugeordnet := map[uuid.UUID]string{}
	var ziele []string
	for _, k := range d.Modellierung.Kataloge {
		zugeordnet[k.ID] = k.Kuerzel
		ziele = append(ziele, k.Kuerzel)
	}
	bew, err := q.BewertungenNachKatalog(r.Context(), db.BewertungenNachKatalogParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, nil, nil, err
	}
	type schluessel struct {
		ziel    string
		kennung string
	}
	stand := map[string]map[schluessel]string{} // source catalogue → (object, Kennung) → status
	bewertet := map[string]int{}
	for _, b := range bew {
		if slices.Contains(ziele, b.Kuerzel) || (quelle != "" && b.Kuerzel != quelle) {
			continue
		}
		if stand[b.Kuerzel] == nil {
			stand[b.Kuerzel] = map[schluessel]string{}
		}
		stand[b.Kuerzel][schluessel{uuidStr(b.ZielobjektID), b.Kennung}] = b.Status
		bewertet[b.Kuerzel]++
	}
	quellen := make([]string, 0, len(stand))
	for k := range stand {
		quellen = append(quellen, k)
	}
	if len(quellen) == 0 || len(ziele) == 0 {
		return map[string][]standVorschlag{}, bewertet, map[string]int{}, nil
	}
	maps, err := q.MappingsZwischen(r.Context(), db.MappingsZwischenParams{Quellen: quellen, Ziele: ziele})
	if err != nil {
		return nil, nil, nil, err
	}
	type quelleVon struct {
		kennung, beziehung string
	}
	// (source catalogue, target catalogue, target Kennung) → source requirements
	von := map[[3]string][]quelleVon{}
	for _, m := range maps {
		// Kompendium mappings refer to implementation statements
		// ("SYS.1.1.A16-UA.3") of a requirement.
		k := m.QuelleKennung
		if i := strings.Index(k, "-UA."); i > 0 {
			k = k[:i]
		}
		key := [3]string{m.QuelleKatalog, m.ZielKatalog, m.ZielKennung}
		von[key] = append(von[key], quelleVon{k, m.Beziehung})
	}
	out := map[string][]standVorschlag{}
	ohne := map[string]int{}
	for _, z := range d.Modellierung.Ziele {
		zs := ""
		if z.ZielobjektID != nil {
			zs = z.ZielobjektID.String()
		}
		for _, e := range z.Eintraege {
			if e.Status != "" && e.Status != "offen" {
				continue // never overwrite an assessment
			}
			a, ok := d.Modellierung.Anforderungen[e.AnforderungID]
			if !ok {
				continue
			}
			zk := zugeordnet[a.KatalogID]
			for _, qk := range quellen {
				srcs := von[[3]string{qk, zk, a.Kennung}]
				if len(srcs) == 0 {
					continue
				}
				var st, teile []string
				gleich := true
				gesehen := map[string]bool{}
				for _, sq := range srcs {
					s, ok := stand[qk][schluessel{zs, sq.kennung}]
					// "entbehrlich" says nothing about the new requirement
					// (not applicable is no implementation): no proposal.
					if !ok || s == "entbehrlich" {
						continue
					}
					// Every mapping entry counts for the coverage, also
					// several statements of one source requirement.
					gleich = gleich && (sq.beziehung == "equal-to" || sq.beziehung == "equivalent-to")
					if gesehen[sq.kennung] {
						continue
					}
					gesehen[sq.kennung] = true
					st = append(st, s)
					teile = append(teile, sq.kennung+": "+s)
				}
				if len(st) == 0 {
					ohne[qk]++
					continue
				}
				status := ""
				switch soaAggregat(st) {
				case "umgesetzt":
					status = "teilweise"
					if gleich {
						status = "ja"
					}
				case "teilweise":
					status = "teilweise"
				case "nicht_umgesetzt":
					status = "nein"
				}
				if status == "" {
					continue
				}
				sort.Strings(teile)
				art := "gleichwertig"
				if !gleich {
					art = "teilweise überdeckt"
				}
				begr := truncateRunes(fmt.Sprintf("Aus %s übernommen (%s; %s) – bitte prüfen", qk, strings.Join(teile, ", "), art), 1000)
				ziel := z.ZielobjektID
				out[qk] = append(out[qk], standVorschlag{ziel: ziel, anforderung: e.AnforderungID, status: status, begruendung: begr,
					text: cmpOr(zielName(d, ziel), "Informationsverbund") + ": " + a.Kennung + " → " + status})
				break
			}
		}
	}
	return out, bewertet, ohne, nil
}

func zielName(d *VerbundDaten, id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	for _, o := range d.Objekte {
		if o.ID == *id {
			return o.Name
		}
	}
	return ""
}

// getStandQuellen lists catalogues whose assessments could be taken over.
func (s *Server) getStandQuellen(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var out []StandQuelle
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		vs, bewertet, _, err := standVorschlaege(r, q, vid, "")
		for k, n := range bewertet {
			if len(vs[k]) > 0 {
				out = append(out, StandQuelle{Kuerzel: k, Bewertet: n, Vorschlaege: len(vs[k])})
			}
		}
		return err
	})
	if !s.handleLadeFehler(w, r, err) {
		return
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kuerzel < out[j].Kuerzel })
	if out == nil {
		out = []StandQuelle{}
	}
	writeJSON(w, http.StatusOK, out)
}

// postStandUebernehmen handles POST /verbuende/{id}/stand-uebernehmen.
func (s *Server) postStandUebernehmen(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Quelle    string `json:"quelle"`
		Probelauf bool   `json:"probelauf"`
	}
	if err := decodeJSON(r, &in); err != nil || in.Quelle == "" {
		writeProblem(w, http.StatusBadRequest, "quelle (Kürzel des bisherigen Katalogs) is required")
		return
	}
	sc := scope(r)
	sc.Reason = truncate("Umsetzungsstand aus "+in.Quelle+" übernommen", maxReasonLen)
	res := StandUebernahme{Quelle: in.Quelle, Probelauf: in.Probelauf, Je: map[string]int{}, Beispiele: []string{}}
	errRollback := errors.New("dry run")
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		vs, bewertet, ohne, err := standVorschlaege(r, q, vid, in.Quelle)
		if err != nil {
			return err
		}
		if bewertet[in.Quelle] == 0 {
			return errKeineStandQuelle
		}
		res.OhneGrundlage = ohne[in.Quelle]
		for _, v := range vs[in.Quelle] {
			res.Je[v.status]++
			if len(res.Beispiele) < 20 {
				res.Beispiele = append(res.Beispiele, v.text)
			}
			if in.Probelauf {
				continue
			}
			zid := pgtype.UUID{}
			if v.ziel != nil {
				zid = pgtype.UUID{Bytes: *v.ziel, Valid: true}
			}
			n, err := q.UmsetzungVorschlagen(r.Context(), db.UmsetzungVorschlagenParams{TenantID: sc.TenantID, VerbundID: vid,
				ZielobjektID: zid, AnforderungID: v.anforderung, Status: v.status, Begruendung: v.begruendung,
				Hinweis: "Aus " + in.Quelle + " übernommen – prüfen und speichern", CreatedBy: sc.Username})
			if err != nil {
				return err
			}
			if n == 0 {
				res.Je[v.status]-- // changed meanwhile: not proposed
			}
		}
		if in.Probelauf {
			return errRollback
		}
		return nil
	})
	switch {
	case errors.Is(err, errKeineStandQuelle):
		writeProblem(w, http.StatusUnprocessableEntity, "Aus diesem Katalog liegen in diesem Verbund keine Bewertungen vor")
		return
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
		return
	case err != nil && !errors.Is(err, errRollback):
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
