package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// TISAX label of a Verbund (assessment scope). The label is valid for three
// years from the assessment; Basalt reminds of the expiry so the
// re-assessment is planned in time.

// tisaxZiele are the TISAX assessment objectives (ENX), by key.
var tisaxZiele = map[string]string{
	"info_hoch":                "Informationen mit hohem Schutzbedarf",
	"info_sehr_hoch":           "Informationen mit sehr hohem Schutzbedarf",
	"verfuegbarkeit_hoch":      "Hohe Verfügbarkeit",
	"verfuegbarkeit_sehr_hoch": "Sehr hohe Verfügbarkeit",
	"prototyp_bauteile":        "Schutz von Prototypen: Bauteile und Komponenten",
	"prototyp_fahrzeuge":       "Schutz von Prototypen: Fahrzeuge",
	"prototyp_erprobung":       "Schutz von Prototypen: Erprobungsfahrzeuge",
	"prototyp_veranstaltungen": "Schutz von Prototypen: Veranstaltungen und Shootings",
	"datenschutz":              "Datenschutz",
	"datenschutz_besondere":    "Datenschutz mit besonderen Kategorien personenbezogener Daten",
}

// tisaxVorlauf: from this many days before the expiry, the label appears in
// reminders (re-assessment needs months of preparation).
const tisaxVorlauf = 90

type TisaxLabelDTO struct {
	ScopeID         string   `json:"scopeId"`
	AssessmentLevel string   `json:"assessmentLevel"`
	Ziele           []string `json:"ziele"`
	AssessmentAm    *string  `json:"assessmentAm"`
	GueltigBis      *string  `json:"gueltigBis"`
	Bemerkung       string   `json:"bemerkung"`
	Version         int32    `json:"version"`
	// Status: gueltig | laeuft_ab (within tisaxVorlauf days) | abgelaufen | ohne_datum
	Status string `json:"status"`
}

func toTisaxLabel(l db.TisaxLabel, heute string) TisaxLabelDTO {
	d := TisaxLabelDTO{ScopeID: l.ScopeID, AssessmentLevel: l.AssessmentLevel, Ziele: nonNilStr(l.Ziele), AssessmentAm: dateStr(l.AssessmentAm),
		GueltigBis: dateStr(l.GueltigBis), Bemerkung: l.Bemerkung, Version: l.Version, Status: "ohne_datum"}
	if d.GueltigBis != nil {
		h, _ := time.Parse(time.DateOnly, heute)
		switch {
		case *d.GueltigBis < heute:
			d.Status = "abgelaufen"
		case *d.GueltigBis <= h.AddDate(0, 0, tisaxVorlauf).Format(time.DateOnly):
			d.Status = "laeuft_ab"
		default:
			d.Status = "gueltig"
		}
	}
	return d
}

type tisaxLabelInput struct {
	ScopeID         string   `json:"scopeId"`
	AssessmentLevel string   `json:"assessmentLevel"`
	Ziele           []string `json:"ziele"`
	AssessmentAm    *string  `json:"assessmentAm"`
	GueltigBis      *string  `json:"gueltigBis"`
	Bemerkung       string   `json:"bemerkung"`
	Version         int32    `json:"version,omitempty"`
}

// pruefen normalises the input (also from an archive); the label is valid
// for three years unless given otherwise. Returns a message or "".
func (in *tisaxLabelInput) pruefen() (assessment, gueltig pgtype.Date, msg string) {
	in.ScopeID, in.Bemerkung = strings.TrimSpace(in.ScopeID), strings.TrimSpace(in.Bemerkung)
	if in.AssessmentLevel != "AL2" && in.AssessmentLevel != "AL3" {
		return assessment, gueltig, "Assessment-Level AL2 oder AL3"
	}
	in.Ziele = nonNilStr(in.Ziele)
	for _, z := range in.Ziele {
		if tisaxZiele[z] == "" {
			return assessment, gueltig, "unbekanntes Assessment-Ziel " + z
		}
	}
	slices.Sort(in.Ziele)
	in.Ziele = slices.Compact(in.Ziele)
	if utf8.RuneCountInString(in.ScopeID) > 50 || utf8.RuneCountInString(in.Bemerkung) > 4000 {
		return assessment, gueltig, "Scope-ID höchstens 50, Bemerkung höchstens 4000 Zeichen"
	}
	var e1, e2 error
	assessment, e1 = parseDate(in.AssessmentAm)
	gueltig, e2 = parseDate(in.GueltigBis)
	if e1 != nil || e2 != nil {
		return assessment, gueltig, "Datum im Format JJJJ-MM-TT"
	}
	if assessment.Valid && !gueltig.Valid {
		gueltig = pgtype.Date{Time: assessment.Time.AddDate(3, 0, 0), Valid: true}
	}
	if assessment.Valid && gueltig.Valid && !gueltig.Time.After(assessment.Time) {
		return assessment, gueltig, "Das Label muss nach dem Assessment ablaufen"
	}
	return assessment, gueltig, ""
}

// putTisaxLabel handles PUT /verbuende/{id}/tisax/label (version 0 creates).
func (s *Server) putTisaxLabel(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	var in tisaxLabelInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	am, bis, msg := in.pruefen()
	if msg != "" {
		writeProblem(w, http.StatusUnprocessableEntity, msg)
		return
	}
	sc := scope(r)
	var saved db.TisaxLabel
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		var err error
		if in.Version == 0 {
			saved, err = q.InsertTisaxLabel(r.Context(), db.InsertTisaxLabelParams{TenantID: sc.TenantID, VerbundID: vid, ScopeID: in.ScopeID,
				AssessmentLevel: in.AssessmentLevel, Ziele: in.Ziele, AssessmentAm: am, GueltigBis: bis, Bemerkung: in.Bemerkung, CreatedBy: principal(r).Username})
			if pgCode(err) == pgUniqueViolation {
				return errVersionConflict
			}
			return err
		}
		saved, err = q.UpdateTisaxLabel(r.Context(), db.UpdateTisaxLabelParams{TenantID: sc.TenantID, VerbundID: vid, ScopeID: in.ScopeID,
			AssessmentLevel: in.AssessmentLevel, Ziele: in.Ziele, AssessmentAm: am, GueltigBis: bis, Bemerkung: in.Bemerkung,
			CreatedBy: principal(r).Username, Version: in.Version})
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, toTisaxLabel(saved, heuteStr()))
	}
}

// deleteTisaxLabel handles DELETE /verbuende/{id}/tisax/label.
func (s *Server) deleteTisaxLabel(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	sc.Reason = changeReason(r)
	var n int64
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) (err error) {
		n, err = q.DeleteTisaxLabel(r.Context(), db.DeleteTisaxLabelParams{TenantID: sc.TenantID, VerbundID: vid})
		return err
	})
	switch {
	case err != nil:
		s.internalError(w, r, err)
	case n == 0:
		writeProblem(w, http.StatusNotFound, "no TISAX label")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// heuteStr is today in the local time zone (GRC_ZEITZONE).
func heuteStr() string { return time.Now().Format(time.DateOnly) }

// tisaxTermine are the label expiries up to bis (and expired ones) as dates
// for the portfolio and the calendar subscription.
func tisaxTermine(ctx context.Context, q db.Querier, tenant, bis, heute string) ([]PortfolioTermin, error) {
	b, err := time.Parse(time.DateOnly, bis)
	if err != nil {
		return nil, err
	}
	ls, err := q.TisaxLabelsAblaufend(ctx, db.TisaxLabelsAblaufendParams{TenantID: tenant, Bis: pgtype.Date{Time: b, Valid: true}})
	if err != nil {
		return nil, err
	}
	out := make([]PortfolioTermin, 0, len(ls))
	for _, l := range ls {
		d := l.GueltigBis.Time.Format(time.DateOnly)
		status := "laeuft_ab"
		if d < heute {
			status = "abgelaufen"
		}
		out = append(out, PortfolioTermin{Mandant: tenant, Typ: "tisax", ID: "t-" + l.VerbundID.String(), VerbundID: l.VerbundID, Verbund: l.Verbund,
			Titel: strings.TrimSpace("TISAX-Label " + l.AssessmentLevel + " " + l.ScopeID), Detail: "Re-Assessment rechtzeitig planen",
			Datum: d, Status: status, Ueberfaellig: d < heute})
	}
	return out, nil
}
