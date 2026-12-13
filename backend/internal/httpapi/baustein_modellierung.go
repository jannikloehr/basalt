package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/grc-tool/grc-tool/backend/internal/store/db"
)

// Modelling on Baustein level (BSI 200-2 Kap. 8.3): every Baustein is
// checked for relevance; one that does not apply (e.g. OPS.3.2 Anbieten von
// Outsourcing for a company that offers none) is excluded as a whole with
// one justification. Stored as one exclusion per requirement, so the
// Grundschutz-Check, reports and the change log treat it like any other
// documented exclusion.

var reBaustein = regexp.MustCompile(`^(.+)\.A\d+$`)

// bausteinVon returns the Baustein of a Kompendium requirement id
// ("OPS.3.2.A1" → "OPS.3.2"), "" for ids of other catalogs.
func bausteinVon(kennung string) string {
	if m := reBaustein.FindStringSubmatch(kennung); m != nil {
		return m[1]
	}
	return ""
}

type bausteinAusschlussInput struct {
	ZielobjektID *uuid.UUID `json:"zielobjektId"` // nil = Informationsverbund
	Baustein     string     `json:"baustein"`
	Begruendung  string     `json:"begruendung"`
	Aufheben     bool       `json:"aufheben"` // true: take the Baustein back in
}

var errBausteinUnbekannt = errors.New("Der Baustein ist diesem Zielobjekt nicht zugeordnet")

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
	if in.Baustein == "" || utf8.RuneCountInString(in.Baustein) > 40 {
		writeProblem(w, http.StatusUnprocessableEntity, "baustein is required")
		return
	}
	if !in.Aufheben && (in.Begruendung == "" || utf8.RuneCountInString(in.Begruendung) > 4000) {
		writeProblem(w, http.StatusUnprocessableEntity, "Die Begründung, warum der Baustein nicht zutrifft, ist Pflicht (max. 4000 Zeichen)")
		return
	}
	sc := scope(r)
	p := principal(r)
	n := 0
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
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
		gleichesZiel := func(z *uuid.UUID) bool {
			return (z == nil) == (in.ZielobjektID == nil) && (z == nil || *z == *in.ZielobjektID)
		}
		m := d.Modellierung
		if in.Aufheben {
			as, err := q.ListAusnahmen(r.Context(), db.ListAusnahmenParams{TenantID: sc.TenantID, VerbundID: vid})
			if err != nil {
				return err
			}
			for _, a := range as {
				if a.Art != "ausgeschlossen" || !gleichesZiel(uuidPtr(a.ZielobjektID)) {
					continue
				}
				an, ok := m.Anforderungen[a.AnforderungID]
				if !ok || bausteinVon(an.Kennung) != in.Baustein || !erlaubt[an.KatalogID] {
					continue
				}
				if _, err := q.DeleteAusnahme(r.Context(), db.DeleteAusnahmeParams{TenantID: sc.TenantID, ID: a.ID}); err != nil {
					return err
				}
				n++
			}
			return nil
		}
		for _, z := range m.Ziele {
			if !gleichesZiel(z.ZielobjektID) {
				continue
			}
			for _, e := range z.Eintraege {
				an := m.Anforderungen[e.AnforderungID]
				// Manually added requirements stay: they were a deliberate choice.
				if e.Grund == "manuell" || bausteinVon(an.Kennung) != in.Baustein || !erlaubt[an.KatalogID] {
					continue
				}
				if _, err := q.CreateAusnahme(r.Context(), db.CreateAusnahmeParams{
					TenantID: sc.TenantID, VerbundID: vid, ZielobjektID: optUUID(in.ZielobjektID), AnforderungID: e.AnforderungID,
					Art: "ausgeschlossen", Begruendung: "Baustein " + in.Baustein + " nicht relevant: " + in.Begruendung, CreatedBy: p.Username,
				}); err != nil {
					return err
				}
				n++
			}
		}
		if n == 0 {
			return errBausteinUnbekannt
		}
		return nil
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errBausteinUnbekannt):
		writeProblem(w, http.StatusUnprocessableEntity, err.Error())
	case pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusNotFound, "zielobjekt not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, map[string]int{"anforderungen": n})
	}
}
