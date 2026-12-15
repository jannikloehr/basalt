package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Follow-up of audit findings (ISO/IEC 27001 10.2): a deviation, or a note
// with a corrective action, is assigned, its cause and implementation are
// recorded, and the audit side closes it after checking its effectiveness.
// The person who implemented it cannot confirm its effectiveness.

// istFeststellung: the checkpoint result needs a follow-up.
func istFeststellung(ergebnis, massnahme string) bool {
	return ergebnis == "nebenabweichung" || ergebnis == "hauptabweichung" || (ergebnis == "hinweis" && massnahme != "")
}

var verfolgungen = map[string]string{
	"offen":        "offen",
	"in_umsetzung": "in Umsetzung",
	"umgesetzt":    "umgesetzt, Wirksamkeit offen",
	"geschlossen":  "geschlossen (wirksam)",
}

// Verfolgung is the follow-up part of a checkpoint.
type Verfolgung struct {
	ZugewiesenAn     string     `json:"zugewiesenAn"`
	Verfolgung       string     `json:"verfolgung"`
	Ursache          string     `json:"ursache"`
	UmsetzungVermerk string     `json:"umsetzungVermerk"`
	UmgesetztVon     string     `json:"umgesetztVon"`
	UmgesetztAm      *time.Time `json:"umgesetztAm"`
	Wirksamkeit      string     `json:"wirksamkeit"`
	GeprueftVon      string     `json:"geprueftVon"`
	GeprueftAm       *time.Time `json:"geprueftAm"`
}

func zeitPtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func pruefpunktDTO(p db.AuditPruefpunkt) PruefpunktDTO {
	return PruefpunktDTO{ID: p.ID, ZielobjektID: uuidPtr(p.ZielobjektID), AnforderungID: p.AnforderungID,
		Stichprobe: p.Stichprobe, Ergebnis: p.Ergebnis, Feststellung: p.Feststellung, Massnahme: p.Massnahme,
		Verantwortlich: p.Verantwortlich, Termin: dateStr(p.Termin), Version: p.Version, UpdatedBy: p.UpdatedBy, UpdatedAt: p.UpdatedAt,
		Verfolgung: Verfolgung{ZugewiesenAn: p.ZugewiesenAn, Verfolgung: p.Verfolgung, Ursache: p.Ursache,
			UmsetzungVermerk: p.UmsetzungVermerk, UmgesetztVon: p.UmgesetztVon, UmgesetztAm: zeitPtr(p.UmgesetztAm),
			Wirksamkeit: p.Wirksamkeit, GeprueftVon: p.GeprueftVon, GeprueftAm: zeitPtr(p.GeprueftAm)}}
}

// FeststellungDTO is a finding in the list across the audits of a Verbund.
type FeststellungDTO struct {
	PruefpunktDTO
	AuditID          uuid.UUID `json:"auditId"`
	AuditTitel       string    `json:"auditTitel"`
	AuditArt         string    `json:"auditArt"`
	AuditBeginn      *string   `json:"auditBeginn"`
	Kennung          string    `json:"kennung"`
	AnforderungTitel string    `json:"anforderungTitel"`
	Zielobjekt       string    `json:"zielobjekt"`
	Ueberfaellig     bool      `json:"ueberfaellig"`
}

// listFeststellungen handles GET /verbuende/{id}/feststellungen.
func (s *Server) listFeststellungen(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	sc := scope(r)
	heute := time.Now().Format(time.DateOnly)
	out := []FeststellungDTO{}
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		if _, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: vid}); err != nil {
			return err
		}
		rows, err := q.ListFeststellungen(r.Context(), db.ListFeststellungenParams{TenantID: sc.TenantID, VerbundID: vid})
		for _, x := range rows {
			p := db.AuditPruefpunkt{ID: x.ID, TenantID: x.TenantID, AuditID: x.AuditID, VerbundID: x.VerbundID, ZielobjektID: x.ZielobjektID,
				AnforderungID: x.AnforderungID, Stichprobe: x.Stichprobe, Ergebnis: x.Ergebnis, Feststellung: x.Feststellung,
				Massnahme: x.Massnahme, Verantwortlich: x.Verantwortlich, Termin: x.Termin, Version: x.Version, UpdatedBy: x.UpdatedBy,
				UpdatedAt: x.UpdatedAt, ZugewiesenAn: x.ZugewiesenAn, Verfolgung: x.Verfolgung, Ursache: x.Ursache,
				UmsetzungVermerk: x.UmsetzungVermerk, UmgesetztVon: x.UmgesetztVon, UmgesetztAm: x.UmgesetztAm,
				Wirksamkeit: x.Wirksamkeit, GeprueftVon: x.GeprueftVon, GeprueftAm: x.GeprueftAm}
			t := dateStr(x.Termin)
			out = append(out, FeststellungDTO{PruefpunktDTO: pruefpunktDTO(p), AuditID: x.AuditID, AuditTitel: x.AuditTitel,
				AuditArt: x.AuditArt, AuditBeginn: dateStr(x.AuditBeginn), Kennung: x.Kennung, AnforderungTitel: x.AnforderungTitel,
				Zielobjekt:   strings.TrimSpace(x.ZielobjektKuerzel + " " + x.Zielobjekt),
				Ueberfaellig: x.Verfolgung != "geschlossen" && t != nil && *t < heute})
		}
		return err
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}

var (
	errKeineFeststellung        = errors.New("Nachverfolgt werden nur Abweichungen und Hinweise mit Maßnahme")
	errFeststellungInVerfolgung = errors.New("Die Feststellung wird nachverfolgt; schließen oder Zuweisung und Status zurücksetzen, dann löschen")
	errFeststellungGeschlossen  = errors.New("Die Feststellung ist geschlossen; zum Ändern wieder öffnen")
)

// verfolgungFehler carries a message for the person (422 or 403).
type verfolgungFehler struct {
	status int
	text   string
}

func (e verfolgungFehler) Error() string { return e.text }

// updateVerfolgung handles PUT /audit-pruefpunkte/{id}/verfolgung.
func (s *Server) updateVerfolgung(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		ZugewiesenAn     string `json:"zugewiesenAn"`
		Verfolgung       string `json:"verfolgung"`
		Ursache          string `json:"ursache"`
		UmsetzungVermerk string `json:"umsetzungVermerk"`
		Wirksamkeit      string `json:"wirksamkeit"`
		Version          int32  `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	in.ZugewiesenAn, in.Ursache = strings.TrimSpace(in.ZugewiesenAn), strings.TrimSpace(in.Ursache)
	in.UmsetzungVermerk, in.Wirksamkeit = strings.TrimSpace(in.UmsetzungVermerk), strings.TrimSpace(in.Wirksamkeit)
	if verfolgungen[in.Verfolgung] == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "unknown verfolgung")
		return
	}
	if utf8.RuneCountInString(in.Ursache) > 4000 || utf8.RuneCountInString(in.UmsetzungVermerk) > 4000 ||
		utf8.RuneCountInString(in.Wirksamkeit) > 4000 || utf8.RuneCountInString(in.ZugewiesenAn) > 200 {
		writeProblem(w, http.StatusUnprocessableEntity, "text too long")
		return
	}
	p := principal(r)
	auditseite := p.HasAnyRole(auth.AuditResultRoles...)
	sc := scope(r)
	var neu db.AuditPruefpunkt
	var neuZugewiesen bool
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		alt, err := q.GetAuditPruefpunkt(r.Context(), db.GetAuditPruefpunktParams{TenantID: sc.TenantID, ID: id})
		if err != nil {
			return err
		}
		if !istFeststellung(alt.Ergebnis, alt.Massnahme) {
			return verfolgungFehler{http.StatusUnprocessableEntity, errKeineFeststellung.Error()}
		}
		if alt.Version != in.Version {
			return errVersionConflict
		}
		par := db.UpdatePruefpunktVerfolgungParams{TenantID: sc.TenantID, ID: id, Version: in.Version, UpdatedBy: p.Username,
			ZugewiesenAn: in.ZugewiesenAn, Verfolgung: in.Verfolgung, Ursache: in.Ursache, UmsetzungVermerk: in.UmsetzungVermerk,
			UmgesetztVon: alt.UmgesetztVon, UmgesetztAm: alt.UmgesetztAm, Wirksamkeit: in.Wirksamkeit,
			GeprueftVon: alt.GeprueftVon, GeprueftAm: alt.GeprueftAm}
		jetzt := pgtype.Timestamptz{Time: time.Now(), Valid: true}
		gruende := []string{}
		switch {
		case alt.Verfolgung == "geschlossen" && in.Verfolgung == "geschlossen":
			return verfolgungFehler{http.StatusConflict, "Die Feststellung ist geschlossen; zum Ändern wieder öffnen"}
		case alt.Verfolgung == "geschlossen":
			// Reopening: the effectiveness was not confirmed after all.
			if !auditseite {
				return verfolgungFehler{http.StatusForbidden, "Wieder öffnen können nur Auditoren, ISB und Administration"}
			}
			par.GeprueftVon, par.GeprueftAm = "", pgtype.Timestamptz{}
			gruende = append(gruende, "Feststellung wieder geöffnet")
		case in.Verfolgung == "geschlossen":
			if !auditseite {
				return verfolgungFehler{http.StatusForbidden, "Schließen (Wirksamkeit bestätigen) können nur Auditoren, ISB und Administration"}
			}
			if alt.Verfolgung != "umgesetzt" {
				return verfolgungFehler{http.StatusUnprocessableEntity, "Schließen kann man nur eine umgesetzte Maßnahme"}
			}
			if in.Wirksamkeit == "" {
				return verfolgungFehler{http.StatusUnprocessableEntity, "Zum Schließen das Ergebnis der Wirksamkeitsprüfung angeben"}
			}
			if strings.EqualFold(alt.UmgesetztVon, p.Username) {
				return verfolgungFehler{http.StatusForbidden, "Die Wirksamkeit prüft jemand anderes als die Person, die die Maßnahme umgesetzt hat"}
			}
			par.GeprueftVon, par.GeprueftAm = p.Username, jetzt
			gruende = append(gruende, "Wirksamkeit geprüft, Feststellung geschlossen")
		}
		// Implemented: described, with the cause for deviations (10.2 b).
		if in.Verfolgung == "umgesetzt" || in.Verfolgung == "geschlossen" {
			if in.UmsetzungVermerk == "" {
				return verfolgungFehler{http.StatusUnprocessableEntity, "Beschreibe, wie die Maßnahme umgesetzt wurde"}
			}
			if alt.Ergebnis != "hinweis" && in.Ursache == "" {
				return verfolgungFehler{http.StatusUnprocessableEntity, "Gib die Ursache der Abweichung an"}
			}
		}
		if in.Verfolgung == "umgesetzt" && alt.Verfolgung != "umgesetzt" {
			par.UmgesetztVon, par.UmgesetztAm = p.Username, jetzt
			gruende = append(gruende, "Maßnahme umgesetzt")
		}
		if in.Verfolgung == "offen" || in.Verfolgung == "in_umsetzung" {
			par.UmgesetztVon, par.UmgesetztAm = "", pgtype.Timestamptz{}
			if alt.Verfolgung != in.Verfolgung && alt.Verfolgung != "geschlossen" {
				gruende = append(gruende, "Feststellung: "+verfolgungen[in.Verfolgung])
			}
		}
		if in.ZugewiesenAn != alt.ZugewiesenAn {
			if in.ZugewiesenAn != "" {
				v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: sc.TenantID, ID: alt.VerbundID})
				if err != nil {
					return err
				}
				b, err := q.GetBenutzer(r.Context(), db.GetBenutzerParams{TenantID: sc.TenantID, Username: in.ZugewiesenAn})
				if errors.Is(err, pgx.ErrNoRows) || (err == nil && !slices.ContainsFunc(b.Rollen, func(x string) bool { return slices.Contains(auth.WriteRoles, x) })) {
					return verfolgungFehler{http.StatusUnprocessableEntity, errNichtZuweisbar.Error()}
				}
				if err != nil {
					return err
				}
				if ok, err := hatVerbundZugriff(r, q, v, b.Username, b.Rollen); err != nil {
					return err
				} else if !ok {
					return verfolgungFehler{http.StatusUnprocessableEntity, errNichtZuweisbar.Error()}
				}
				gruende = append(gruende, "Feststellung zugewiesen an "+in.ZugewiesenAn)
				neuZugewiesen = true
			} else {
				gruende = append(gruende, "Zuweisung der Feststellung aufgehoben")
			}
		}
		sc.Reason = truncate(cmpOr(changeReason(r), strings.Join(cmpOrListe(gruende, "Feststellung bearbeitet"), "; ")), maxReasonLen)
		// The reason is set per transaction: write it before the update.
		if err := q.SetzeAenderungsgrund(r.Context(), sc.Reason); err != nil {
			return err
		}
		neu, err = q.UpdatePruefpunktVerfolgung(r.Context(), par)
		if errors.Is(err, pgx.ErrNoRows) {
			return errVersionConflict
		}
		return err
	})
	var vf verfolgungFehler
	switch {
	case errors.As(err, &vf):
		writeProblem(w, vf.status, vf.text)
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "checkpoint not found")
	case errors.Is(err, errVersionConflict):
		writeProblem(w, http.StatusConflict, "checkpoint was modified by someone else; reload and retry")
	case err != nil:
		s.internalError(w, r, err)
	default:
		if neuZugewiesen {
			s.feststellungMelden(r, neu)
		}
		writeJSON(w, http.StatusOK, pruefpunktDTO(neu))
	}
}

func cmpOrListe(xs []string, ersatz string) []string {
	if len(xs) == 0 {
		return []string{ersatz}
	}
	return xs
}

// feststellungMelden informs the person a finding was assigned to.
func (s *Server) feststellungMelden(r *http.Request, f db.AuditPruefpunkt) {
	p := principal(r)
	if s.Mail == nil || f.ZugewiesenAn == "" || strings.EqualFold(f.ZugewiesenAn, p.Username) {
		return
	}
	verbund, audit := "", ""
	_ = s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: p.TenantID, ID: f.VerbundID})
		if err != nil {
			return err
		}
		a, err := q.GetAuditVorhaben(r.Context(), db.GetAuditVorhabenParams{TenantID: p.TenantID, ID: f.AuditID})
		verbund, audit = v.Name, a.Titel
		return err
	})
	text := fmt.Sprintf("%s hat dir eine Feststellung aus dem Audit „%s“ (Informationsverbund „%s“) zugewiesen.",
		cmpOr(p.Name, p.Username), audit, verbund)
	if t := dateStr(f.Termin); t != nil {
		d, _ := time.Parse(time.DateOnly, *t)
		text += fmt.Sprintf(" Termin: %s.", d.Format("02.01.2006"))
	}
	if l := s.appLink("/aufgaben"); l != "" {
		text += "\n\nMeine Aufgaben: " + l
	}
	s.benachrichtigen(context.WithoutCancel(r.Context()), p.TenantID, f.ZugewiesenAn, "zuweisung", "Neue Feststellung in Basalt: "+verbund, text)
}

// nachverfolgungZelle: follow-up state of a finding for the reports.
func nachverfolgungZelle(p PruefpunktDTO) report.Zelle {
	if !istFeststellung(p.Ergebnis, p.Massnahme) {
		return report.Zelle{}
	}
	ton := report.TonOrange
	switch p.Verfolgung.Verfolgung {
	case "geschlossen":
		ton = report.TonGruen
	case "umgesetzt":
		ton = report.TonBlau
	}
	return report.Zelle{Text: verfolgungen[p.Verfolgung.Verfolgung], Ton: ton}
}
