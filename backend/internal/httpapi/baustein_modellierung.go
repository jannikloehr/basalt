package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// Modelling on Baustein level (BSI 200-2 Kap. 8.3): every Baustein is
// checked for relevance; one that does not apply (e.g. OPS.3.2 Anbieten von
// Outsourcing for a company that offers none) is decided "not relevant" with
// one justification. The decision is a row of its own (baustein_ausschluss,
// in the change log) and applies to every requirement of the Baustein when
// the modelling is computed, also to requirements that come into scope later.

var (
	reBaustein        = regexp.MustCompile(`^(.+)\.A\d+$`)
	reBausteinKennung = regexp.MustCompile(`^[A-Z][A-Za-z0-9.]{1,39}$`) // as the DB check
)

// bausteinVon returns the Baustein of a Kompendium requirement id
// ("OPS.3.2.A1" → "OPS.3.2"), "" for ids of other catalogs.
func bausteinVon(kennung string) string {
	if m := reBaustein.FindStringSubmatch(kennung); m != nil {
		return m[1]
	}
	return ""
}

// pflichtBausteine apply to every Informationsverbund (process Bausteine of
// the security management and the organisation); they cannot be decided
// "not relevant".
var pflichtBausteine = []string{"ISMS.1", "ORP.1", "ORP.2", "ORP.3", "ORP.4", "ORP.5"}

type bausteinAusschlussInput struct {
	ZielobjektID *uuid.UUID `json:"zielobjektId"` // nil = Informationsverbund
	Baustein     string     `json:"baustein"`
	Begruendung  string     `json:"begruendung"`
	Aufheben     bool       `json:"aufheben"` // true: take the Baustein back in
}

var (
	errBausteinUnbekannt = errors.New("Der Baustein ist diesem Ziel nicht zugeordnet")
	errBausteinPflicht   = errors.New("Dieser Baustein gilt für jeden Informationsverbund (BSI 200-2) und kann nicht als nicht relevant ausgeschlossen werden")
	errBausteinManuell   = errors.New("Anforderungen dieses Bausteins wurden für dieses Ziel bewusst manuell ergänzt – entferne sie zuerst oder schließe nur einzelne Anforderungen aus")
	errBausteinDoppelt   = errors.New("Für diesen Baustein gibt es bereits eine Entscheidung")
	errBausteinFehlt     = errors.New("Für diesen Baustein gibt es keine Entscheidung „nicht relevant“")
)

// postBausteinAusschluss handles POST /verbuende/{id}/bausteine/ausschluss.
func (s *Server) postBausteinAusschluss(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in bausteinAusschlussInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Baustein, in.Begruendung = strings.TrimSpace(in.Baustein), strings.TrimSpace(in.Begruendung)
	if !reBausteinKennung.MatchString(in.Baustein) {
		writeProblem(w, http.StatusUnprocessableEntity, "baustein must be a Baustein id such as OPS.3.2")
		return
	}
	if !in.Aufheben && (in.Begruendung == "" || utf8.RuneCountInString(in.Begruendung) > 4000) {
		writeProblem(w, http.StatusUnprocessableEntity, "Die Begründung, warum der Baustein nicht zutrifft, ist Pflicht (max. 4000 Zeichen)")
		return
	}
	if !in.Aufheben && slices.Contains(pflichtBausteine, in.Baustein) {
		writeProblem(w, http.StatusUnprocessableEntity, errBausteinPflicht.Error())
		return
	}
	sc := scope(r)
	p := principal(r)
	n := 0
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if in.Aufheben {
			k, err := q.DeleteBausteinAusschluss(r.Context(), db.DeleteBausteinAusschlussParams{
				TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(in.ZielobjektID), Baustein: in.Baustein})
			if err == nil && k == 0 {
				err = errBausteinFehlt
			}
			return err
		}
		vorhanden, err := q.ListBausteinAusschluesse(r.Context(), db.ListBausteinAusschluesseParams{TenantID: sc.TenantID, VerbundID: vid})
		if err != nil {
			return err
		}
		for _, x := range vorhanden {
			if x.Baustein == in.Baustein && uuidPtr(x.ZielobjektID) != nil == (in.ZielobjektID != nil) &&
				(in.ZielobjektID == nil || uuid.UUID(x.ZielobjektID.Bytes) == *in.ZielobjektID) {
				return errBausteinDoppelt
			}
		}
		d, err := ladeVerbundDatenIn(r, q, vid)
		if err != nil {
			return err
		}
		ks, err := schreibbareKataloge(r, q, sc.TenantID, vid)
		if err != nil {
			return err
		}
		erlaubt := map[uuid.UUID]bool{}
		for _, k := range ks {
			erlaubt[k.ID] = true
		}
		m := d.Modellierung
		for _, z := range m.Ziele {
			if (z.ZielobjektID == nil) != (in.ZielobjektID == nil) || (z.ZielobjektID != nil && *z.ZielobjektID != *in.ZielobjektID) {
				continue
			}
			for _, e := range z.Eintraege {
				an := m.Anforderungen[e.AnforderungID]
				if bausteinVon(an.Kennung) != in.Baustein || !erlaubt[an.KatalogID] {
					continue
				}
				if e.Grund == "manuell" {
					return errBausteinManuell
				}
				n++
			}
		}
		if n == 0 {
			return errBausteinUnbekannt
		}
		_, err = q.CreateBausteinAusschluss(r.Context(), db.CreateBausteinAusschlussParams{
			TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(in.ZielobjektID), Baustein: in.Baustein,
			Begruendung: in.Begruendung, CreatedBy: p.Username,
		})
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errBausteinUnbekannt), errors.Is(err, errBausteinManuell):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, errBausteinFehlt):
		writeProblem(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errBausteinDoppelt), pgCode(err) == pgUniqueViolation:
		writeProblem(w, http.StatusConflict, errBausteinDoppelt.Error())
	case pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int{"anforderungen": n})
	}
}
