package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	grismamail "github.com/jannikloehr/grisma/backend/internal/mail"
	"github.com/jannikloehr/grisma/backend/internal/store"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// E-mail notifications (optional: GRC_SMTP_HOST). Each person decides in
// the settings what they receive:
//
//	zuweisung   a requirement is assigned to me            (default on)
//	erwaehnung  someone mentions me (@name) in a comment   (default on)
//	erinnerung  overdue / due tasks, access review due     (default weekly)
//
// Mails contain titles and a link, no content beyond that (the app stays
// the place of record). The address comes from the identity provider.

type MailEinstellungen struct {
	Zuweisung  bool   `json:"zuweisung"`
	Erwaehnung bool   `json:"erwaehnung"`
	Erinnerung string `json:"erinnerung"` // aus | taeglich | woechentlich
}

func standardMail() MailEinstellungen {
	return MailEinstellungen{Zuweisung: true, Erwaehnung: true, Erinnerung: "woechentlich"}
}

// mailEinstellungen reads the "mail" block of the personal settings.
func mailEinstellungen(raw []byte) MailEinstellungen {
	e := standardMail()
	var x struct {
		Mail *MailEinstellungen `json:"mail"`
	}
	if json.Unmarshal(raw, &x) == nil && x.Mail != nil {
		e = *x.Mail
		if e.Erinnerung != "aus" && e.Erinnerung != "taeglich" && e.Erinnerung != "woechentlich" {
			e.Erinnerung = "woechentlich"
		}
	}
	return e
}

func gueltigeMail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 320 {
		return ""
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return ""
	}
	return s
}

// verifizierteMail: only addresses the identity provider confirmed
// (otherwise a person could redirect notifications to any address).
func verifizierteMail(p auth.Principal) string {
	if !p.EmailVerified {
		return ""
	}
	return gueltigeMail(p.Email)
}

func (s *Server) appLink(pfad string) string {
	if s.Options.AppURL == "" {
		return ""
	}
	return strings.TrimRight(s.Options.AppURL, "/") + pfad
}

const mailFuss = "\n\n—\nDiese Nachricht hat Grisma automatisch verschickt. Welche E-Mails du bekommst, stellst du unter Einstellungen → E-Mail-Benachrichtigungen ein."

// benachrichtigen queues a mail to a person of the tenant if they have an
// address and want this kind of message.
func (s *Server) benachrichtigen(ctx context.Context, tenant, username, art, betreff, text string) {
	if s.Mail == nil || username == "" {
		return
	}
	var emp db.MailEmpfaengerRow
	err := s.tx.InTenant(ctx, store.Scope{TenantID: tenant, ActorSub: "system:mail"}, func(q db.Querier) (err error) {
		emp, err = q.MailEmpfaenger(ctx, db.MailEmpfaengerParams{TenantID: tenant, Username: username})
		return err
	})
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.log.Warn("mail recipient not loaded", "err", err, "art", art)
		}
		return
	}
	e := mailEinstellungen(emp.Einstellungen)
	if emp.Email == "" || (art == "zuweisung" && !e.Zuweisung) || (art == "erwaehnung" && !e.Erwaehnung) {
		return
	}
	an := (&mail.Address{Name: emp.Name, Address: emp.Email}).String()
	s.Mail.Einreihen(grismamail.Nachricht{An: an, Betreff: betreff, Text: text + mailFuss, Art: art})
}

// zuweisungMelden: after an assignment (not to oneself).
func (s *Server) zuweisungMelden(r *http.Request, vid uuid.UUID, an string, anzahl int) {
	p := principal(r)
	if s.Mail == nil || an == "" || anzahl == 0 || strings.EqualFold(an, p.Username) {
		return
	}
	name := ""
	_ = s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: p.TenantID, ID: vid})
		name = v.Name
		return err
	})
	wer := cmpOr(p.Name, p.Username)
	text := fmt.Sprintf("%s hat dir %d Anforderung(en) im Informationsverbund „%s“ zugewiesen.", wer, anzahl, name)
	if l := s.appLink("/aufgaben"); l != "" {
		text += "\n\nMeine Aufgaben: " + l
	}
	s.benachrichtigen(context.WithoutCancel(r.Context()), p.TenantID, an, "zuweisung", "Neue Aufgabe in Grisma: "+name, text)
}

// erwaehnungMelden: after a comment that mentions people.
func (s *Server) erwaehnungMelden(r *http.Request, vid uuid.UUID, erwaehnt []string) {
	p := principal(r)
	if s.Mail == nil || len(erwaehnt) == 0 {
		return
	}
	name := ""
	_ = s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		v, err := q.GetVerbund(r.Context(), db.GetVerbundParams{TenantID: p.TenantID, ID: vid})
		name = v.Name
		return err
	})
	// No comment text in the mail (the app stays the place of record).
	wer := cmpOr(p.Name, p.Username)
	text := fmt.Sprintf("%s hat dich im Informationsverbund „%s“ in einem Kommentar erwähnt.", wer, name)
	if l := s.appLink("/aufgaben"); l != "" {
		text += "\n\nRückfragen an dich: " + l
	}
	for _, u := range erwaehnt {
		if !strings.EqualFold(u, p.Username) && s.erwaehnungFrei(p.TenantID, u, vid) {
			s.benachrichtigen(context.WithoutCancel(r.Context()), p.TenantID, u, "erwaehnung", wer+" hat dich in Grisma erwähnt", text)
		}
	}
}

// erwaehnungFrei throttles mention mails: at most one per person and
// Verbund within 15 minutes (a discussion does not become a mail flood).
func (s *Server) erwaehnungFrei(tenant, username string, vid uuid.UUID) bool {
	key := tenant + "|" + strings.ToLower(username) + "|" + vid.String()
	jetzt := time.Now()
	s.erwaehnungMu.Lock()
	defer s.erwaehnungMu.Unlock()
	if s.erwaehnungZuletzt == nil {
		s.erwaehnungZuletzt = map[string]time.Time{}
	}
	if t, ok := s.erwaehnungZuletzt[key]; ok && jetzt.Sub(t) < 15*time.Minute {
		return false
	}
	if len(s.erwaehnungZuletzt) > 10000 {
		for k, t := range s.erwaehnungZuletzt {
			if jetzt.Sub(t) >= 15*time.Minute {
				delete(s.erwaehnungZuletzt, k)
			}
		}
	}
	s.erwaehnungZuletzt[key] = jetzt
	return true
}

// --- Erinnerungen (background job) ----------------------------------------

// Erinnerungen sends reminders periodically. Every replica may run it: the
// record in mail_versand (primary key per person and period) makes sure a
// reminder goes out once.
func (s *Server) Erinnerungen(ctx context.Context, interval time.Duration) {
	if s.Mail == nil || s.inst == nil || interval <= 0 {
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		s.erinnerungenSenden(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) erinnerungsMandanten(ctx context.Context) ([]string, error) {
	var out []string
	err := s.inst.Instanzweit(ctx, store.Scope{ActorSub: "system:erinnerung"}, func(q db.Querier) error {
		inst, err := q.GetInstanz(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if inst.Betriebsmodus == auth.Eigenbetrieb {
			if inst.MandantID.Valid {
				out = []string{inst.MandantID.String}
			}
			return nil
		}
		out, err = q.AktiveMandanten(ctx)
		return err
	})
	return out, err
}

func (s *Server) erinnerungenSenden(ctx context.Context, jetzt time.Time) {
	mandanten, err := s.erinnerungsMandanten(ctx)
	if err != nil {
		s.log.Error("reminders: tenants not loaded", "err", err)
		return
	}
	for _, m := range mandanten {
		if err := s.erinnerungenMandant(ctx, m, jetzt); err != nil {
			s.log.Error("reminders failed", "tenant", m, "err", err)
		}
	}
}

// ErinnerungsInhalt is what one person is reminded of.
type ErinnerungsInhalt struct {
	Ueberfaellig []string
	Bald         []string // due within 14 days
	AccessReview string   // "" = nothing due
	// Time-limited Verbund access ending within 14 days: all entries for
	// people who manage access, the own entries for everyone else.
	Befristungen       []string
	EigeneBefristungen []string
	// Audits starting within 14 days (ISB, administration, auditors; only
	// Verbünde the person may see).
	Audits []string
	// Implemented findings waiting for the effectiveness check (audit side).
	Wirksamkeit []string
	// TISAX labels expiring within tisaxVorlauf days or expired (ISB,
	// administration, auditors; visible Verbünde only).
	TisaxLabels []string
}

func (s *Server) erinnerungenMandant(ctx context.Context, tenant string, jetzt time.Time) error {
	sys := store.Scope{TenantID: tenant, ActorSub: "system:erinnerung", ActorName: "Erinnerungen"}
	var emp []db.ListMailEmpfaengerRow
	var reviewFaellig *string
	var befristet []db.BefristungenBaldRow
	// All Verbünde, including restricted ones: the list only goes to people
	// who manage access (they see every Verbund) and to the person whose
	// own, still valid entry it is.
	alle := sys
	alle.AlleVerbuende = true
	if err := s.tx.InTenant(ctx, alle, func(q db.Querier) (err error) {
		befristet, err = q.BefristungenBald(ctx, db.BefristungenBaldParams{TenantID: tenant, Tage: 14})
		return err
	}); err != nil {
		return err
	}
	err := s.tx.InTenant(ctx, sys, func(q db.Querier) error {
		var err error
		if emp, err = q.ListMailEmpfaenger(ctx, tenant); err != nil {
			return err
		}
		rows, err := q.ListAccessReviews(ctx, tenant)
		if err != nil {
			return err
		}
		var rs []AccessReview
		for _, x := range rows {
			rs = append(rs, toAccessReview(db.AccessReview{Status: x.Status, FaelligAm: x.FaelligAm, IntervallMonate: x.IntervallMonate, AbgeschlossenAm: x.AbgeschlossenAm}))
		}
		reviewFaellig = naechsteFaelligkeit(rs)
		return nil
	})
	if err != nil {
		return err
	}
	for _, e := range emp {
		// People who left (no sign-in for 90 days) get no reminders.
		if jetzt.Sub(e.ZuletztAktiv) > inaktivNach {
			continue
		}
		if err := s.erinnerungPerson(ctx, tenant, e, reviewFaellig, befristet, jetzt); err != nil {
			s.log.Error("reminder failed", "tenant", tenant, "err", err)
		}
	}
	return nil
}

func (s *Server) erinnerungPerson(ctx context.Context, tenant string, e db.ListMailEmpfaengerRow, reviewFaellig *string, befristet []db.BefristungenBaldRow, jetzt time.Time) error {
	sys := store.Scope{TenantID: tenant, ActorSub: "system:erinnerung", ActorName: "Erinnerungen"}
	heute := jetzt.Format(time.DateOnly)
	bald := jetzt.AddDate(0, 0, 14).Format(time.DateOnly)
	{
		einst := mailEinstellungen(e.Einstellungen)
		periode := ""
		switch einst.Erinnerung {
		case "taeglich":
			periode = heute
		case "woechentlich":
			y, w := jetzt.ISOWeek()
			periode = fmt.Sprintf("%d-W%02d", y, w)
		default:
			return nil
		}
		inhalt := ErinnerungsInhalt{}
		person := store.Scope{TenantID: tenant, ActorSub: "system:erinnerung", ActorName: "Erinnerungen", Username: e.Username,
			AlleVerbuende: slices.ContainsFunc(e.Rollen, func(r string) bool { return slices.Contains(auth.AlleVerbuendeRoles, r) })}
		err := s.tx.InTenant(ctx, person, func(q db.Querier) error {
			as, err := q.MeineAufgaben(ctx, db.MeineAufgabenParams{TenantID: tenant, Username: e.Username})
			if err != nil {
				return err
			}
			if slices.ContainsFunc(e.Rollen, func(r string) bool { return slices.Contains(auth.AuditRoles, r) }) {
				audits, err := q.KommendeAudits(ctx, db.KommendeAuditsParams{TenantID: tenant, Grenze: 50})
				if err != nil {
					return err
				}
				for _, x := range audits {
					if !x.Beginn.Valid {
						continue
					}
					d := x.Beginn.Time.Format(time.DateOnly)
					if d >= heute && d <= bald {
						inhalt.Audits = append(inhalt.Audits, fmt.Sprintf("%s – %s (%s, ab %s)", x.Titel, x.Verbund,
							cmpOr(auditArten[x.Art], x.Art), x.Beginn.Time.Format("02.01.2006")))
					}
				}
				h, _ := time.Parse(time.DateOnly, heute)
				labels, err := q.TisaxLabelsAblaufend(ctx, db.TisaxLabelsAblaufendParams{TenantID: tenant,
					Bis: pgtype.Date{Time: h.AddDate(0, 0, tisaxVorlauf), Valid: true}})
				if err != nil {
					return err
				}
				for _, l := range labels {
					zustand := "läuft am %s ab"
					if l.GueltigBis.Time.Format(time.DateOnly) < heute {
						zustand = "seit %s abgelaufen"
					}
					scopeID := ""
					if l.ScopeID != "" {
						scopeID = " " + l.ScopeID
					}
					inhalt.TisaxLabels = append(inhalt.TisaxLabels, fmt.Sprintf("%s – %s%s, "+zustand, l.Verbund, l.AssessmentLevel,
						scopeID, l.GueltigBis.Time.Format("02.01.2006")))
				}
			}
			fs, err := meineFeststellungen(ctx, q, tenant, e.Username, heute)
			if err != nil {
				return err
			}
			for _, f := range fs {
				if f.Termin == nil {
					continue
				}
				d, _ := time.Parse(time.DateOnly, *f.Termin)
				zeile := fmt.Sprintf("Feststellung %s %s – %s, %s (%s)", f.Kennung, f.Titel, f.Verbund, f.AuditTitel, d.Format("02.01.2006"))
				switch {
				case *f.Termin < heute:
					inhalt.Ueberfaellig = append(inhalt.Ueberfaellig, zeile)
				case *f.Termin <= bald:
					inhalt.Bald = append(inhalt.Bald, zeile)
				}
			}
			if slices.ContainsFunc(e.Rollen, func(r string) bool { return slices.Contains(auth.AuditResultRoles, r) }) {
				pr, err := zurPruefung(ctx, q, tenant, e.Username)
				if err != nil {
					return err
				}
				for _, f := range pr {
					inhalt.Wirksamkeit = append(inhalt.Wirksamkeit, fmt.Sprintf("%s %s – %s, %s", f.Kennung, f.Titel, f.Verbund, f.AuditTitel))
				}
			}
			for _, a := range as {
				if !a.Termin.Valid {
					continue
				}
				d := a.Termin.Time.Format(time.DateOnly)
				zeile := fmt.Sprintf("%s %s – %s (%s)", a.Kennung, a.Titel, a.Verbund, a.Termin.Time.Format("02.01.2006"))
				switch {
				case d < heute:
					inhalt.Ueberfaellig = append(inhalt.Ueberfaellig, zeile)
				case d <= bald:
					inhalt.Bald = append(inhalt.Bald, zeile)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if reviewFaellig != nil && *reviewFaellig <= bald &&
			slices.ContainsFunc(e.Rollen, func(r string) bool { return slices.Contains(reviewRollen, r) }) {
			inhalt.AccessReview = *reviewFaellig
		}
		verwaltet := slices.ContainsFunc(e.Rollen, func(r string) bool { return slices.Contains(reviewRollen, r) })
		for _, b := range befristet {
			bis := b.GueltigBis.Time.Format("02.01.2006")
			switch {
			case verwaltet:
				wer := b.Anzeige
				if b.Gruppe {
					wer = "Gruppe " + wer
				}
				inhalt.Befristungen = append(inhalt.Befristungen, fmt.Sprintf("%s – %s (bis %s)", b.Verbund, wer, bis))
			case !b.Gruppe && b.Wer == e.Username:
				inhalt.EigeneBefristungen = append(inhalt.EigeneBefristungen, fmt.Sprintf("%s (bis %s)", b.Verbund, bis))
			}
		}
		if len(inhalt.Ueberfaellig)+len(inhalt.Bald)+len(inhalt.Befristungen)+len(inhalt.EigeneBefristungen)+len(inhalt.Audits)+len(inhalt.Wirksamkeit)+len(inhalt.TisaxLabels) == 0 && inhalt.AccessReview == "" {
			return nil
		}
		if !s.Mail.Platz() {
			return nil // queue full: try again in the next run, period not claimed
		}
		// Claim the period first: with several replicas only one sends.
		var neu int64
		if err := s.tx.InTenant(ctx, sys, func(q db.Querier) (err error) {
			neu, err = q.MailVersandVermerken(ctx, db.MailVersandVermerkenParams{TenantID: tenant, Username: e.Username, Art: "erinnerung", Periode: periode})
			return err
		}); err != nil {
			return err
		}
		if neu == 0 {
			return nil
		}
		an := (&mail.Address{Name: e.Name, Address: e.Email}).String()
		if !s.Mail.Einreihen(grismamail.Nachricht{An: an, Betreff: erinnerungsBetreff(inhalt), Text: s.erinnerungsText(e.Name, inhalt) + mailFuss, Art: "erinnerung"}) {
			// Queue filled up meanwhile: release the period for the next run.
			if err := s.tx.InTenant(ctx, sys, func(q db.Querier) error {
				return q.MailVersandFreigeben(ctx, db.MailVersandFreigebenParams{TenantID: tenant, Username: e.Username, Art: "erinnerung", Periode: periode})
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func erinnerungsBetreff(i ErinnerungsInhalt) string {
	switch {
	case len(i.Ueberfaellig) > 0:
		return fmt.Sprintf("Grisma: %d überfällige Aufgabe(n)", len(i.Ueberfaellig))
	case len(i.Bald) > 0:
		return fmt.Sprintf("Grisma: %d Aufgabe(n) bald fällig", len(i.Bald))
	case len(i.Wirksamkeit) > 0:
		return fmt.Sprintf("Grisma: Wirksamkeit von %d Maßnahme(n) prüfen", len(i.Wirksamkeit))
	case i.AccessReview == "" && len(i.Audits) > 0 && len(i.Befristungen)+len(i.EigeneBefristungen) == 0:
		return fmt.Sprintf("Grisma: %d Audit(s) in den nächsten 14 Tagen", len(i.Audits))
	case i.AccessReview == "" && len(i.TisaxLabels) > 0 && len(i.Audits)+len(i.Befristungen)+len(i.EigeneBefristungen) == 0:
		return "Grisma: TISAX-Label läuft ab – Re-Assessment planen"
	case i.AccessReview == "" && len(i.EigeneBefristungen) > 0 && len(i.Befristungen) == 0:
		return "Grisma: dein befristeter Zugriff endet bald"
	case i.AccessReview == "":
		return fmt.Sprintf("Grisma: befristete Zugänge enden bald (%d)", len(i.Befristungen))
	default:
		return "Grisma: Access Review fällig"
	}
}

func (s *Server) erinnerungsText(name string, i ErinnerungsInhalt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Hallo %s,\n", cmpOr(name, ""))
	liste := func(titel string, xs []string) {
		if len(xs) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n%s:\n", titel)
		for i, x := range xs {
			if i == 20 {
				fmt.Fprintf(&b, "  … und %d weitere\n", len(xs)-20)
				break
			}
			b.WriteString("  • " + x + "\n")
		}
	}
	liste("Überfällig", i.Ueberfaellig)
	liste("In den nächsten 14 Tagen fällig", i.Bald)
	if len(i.Ueberfaellig)+len(i.Bald) > 0 {
		if l := s.appLink("/aufgaben"); l != "" {
			b.WriteString("\nMeine Aufgaben: " + l + "\n")
		}
	}
	if i.AccessReview != "" {
		d, _ := time.Parse(time.DateOnly, i.AccessReview)
		fmt.Fprintf(&b, "\nDas Access Review (Überprüfung der Zugriffsrechte) ist am %s fällig.\n", d.Format("02.01.2006"))
		if l := s.appLink("/personen"); l != "" {
			b.WriteString("Personen & Rechte: " + l + "\n")
		}
	}
	liste("Umgesetzte Maßnahmen aus Audits, deren Wirksamkeit zu prüfen ist", i.Wirksamkeit)
	if len(i.Wirksamkeit) > 0 {
		if l := s.appLink("/aufgaben"); l != "" {
			b.WriteString("\nMeine Aufgaben: " + l + "\n")
		}
	}
	liste("Audits in den nächsten 14 Tagen", i.Audits)
	if len(i.Audits) > 0 {
		if l := s.appLink("/"); l != "" {
			b.WriteString("\nCockpit: " + l + "\n")
		}
	}
	liste("TISAX-Labels, die bald ablaufen (Re-Assessment rechtzeitig planen)", i.TisaxLabels)
	liste("Befristete Zugänge, die in den nächsten 14 Tagen enden", i.Befristungen)
	if len(i.Befristungen) > 0 {
		b.WriteString("\nVerlängern oder auslaufen lassen: in den Stammdaten des Informationsverbunds unter „Zugriff“.\n")
	}
	liste("Dein Zugriff auf diese Informationsverbünde endet bald", i.EigeneBefristungen)
	if len(i.EigeneBefristungen) > 0 {
		b.WriteString("\nWenn du den Zugriff länger brauchst, wende dich an das Informationssicherheitsmanagement.\n")
	}
	return b.String()
}

// --- Status und Testmail ------------------------------------------------------

type MailStatus struct {
	Aktiv         bool              `json:"aktiv"`
	Adresse       string            `json:"adresse"` // the person's address from the identity provider
	Einstellungen MailEinstellungen `json:"einstellungen"`
}

func (s *Server) getMailStatus(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	out := MailStatus{Aktiv: s.Mail != nil, Adresse: verifizierteMail(p), Einstellungen: standardMail()}
	_ = s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		raw, err := q.GetEinstellungen(r.Context(), db.GetEinstellungenParams{TenantID: p.TenantID, Username: p.Username})
		if err == nil {
			out.Einstellungen = mailEinstellungen(raw)
		}
		return nil
	})
	writeJSON(w, http.StatusOK, out)
}

// postTestmail sends a test message to the signed-in person, synchronously.
func (s *Server) postTestmail(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if s.Mail == nil {
		writeProblem(w, http.StatusConflict, "E-Mail-Versand ist nicht eingerichtet (GRC_SMTP_HOST)")
		return
	}
	adr := verifizierteMail(p)
	if adr == "" {
		writeProblem(w, http.StatusUnprocessableEntity, "Für dein Konto ist im Identity Provider keine bestätigte E-Mail-Adresse hinterlegt")
		return
	}
	n := grismamail.Nachricht{An: (&mail.Address{Name: p.Name, Address: adr}).String(), Betreff: "Grisma: Testnachricht",
		Text: "Hallo " + cmpOr(p.Name, p.Username) + ",\n\ndiese Testnachricht zeigt, dass Grisma E-Mails zustellen kann." + mailFuss, Art: "test"}
	if err := s.Mail.SofortSenden(r.Context(), n); err != nil {
		s.log.Warn("test mail failed", "err", err)
		writeProblem(w, http.StatusBadGateway, "Der Mailserver hat die Nachricht nicht angenommen. Details stehen im Log der API.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"an": adr})
}
