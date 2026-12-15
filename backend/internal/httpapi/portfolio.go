package httpapi

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Portfolio: key figures and dates across every tenant of a consultant.
// Each tenant is read in its own transaction with the roles granted there
// (same isolation as when working in it); nothing crosses tenants in SQL.

const (
	portfolioParallel        = 4
	portfolioAuditsJeMandant = 20
	portfolioFaelligJe       = 200
	portfolioMaxTermine      = 200
)

type PortfolioMandant struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Rollen         []string         `json:"rollen"`
	Aktiv          bool             `json:"aktiv"`
	Lesbar         bool             `json:"lesbar"` // has a read role there
	Fehler         bool             `json:"fehler"` // figures could not be loaded
	Verbuende      int              `json:"verbuende"`
	Umsetzung      CheckStatistik   `json:"umsetzung"`
	RisikenOffen   int              `json:"risikenOffen"`
	Ueberfaellig   int              `json:"ueberfaellig"`
	Freigaben      int              `json:"freigaben"`
	Aufgaben       int              `json:"aufgaben"` // assigned to the person
	NaechstesAudit *PortfolioTermin `json:"naechstesAudit"`
	// AccessReview: next due date of the access review (roles that see it).
	AccessReview *PortfolioTermin `json:"accessReview,omitempty"`
}

// PortfolioTermin is an audit or a measure deadline of a tenant.
type PortfolioTermin struct {
	Mandant      string    `json:"mandant"`
	MandantName  string    `json:"mandantName"`
	Typ          string    `json:"typ"` // audit | massnahme | access_review | meldung | tisax
	ID           string    `json:"id"`  // stable, also the iCal UID
	VerbundID    uuid.UUID `json:"verbundId"`
	Verbund      string    `json:"verbund"`
	Titel        string    `json:"titel"`
	Detail       string    `json:"detail"` // audit type or requirement id + target object
	Datum        string    `json:"datum"`  // YYYY-MM-DD, "" = not scheduled
	Ende         string    `json:"ende"`
	Status       string    `json:"status"`
	Ueberfaellig bool      `json:"ueberfaellig"`
}

type PortfolioResponse struct {
	Mandanten []PortfolioMandant `json:"mandanten"`
	Termine   []PortfolioTermin  `json:"termine"`
	// Abgeschnitten: more measure deadlines than listed (audits are always
	// complete).
	Abgeschnitten bool `json:"abgeschnitten"`
}

func datum(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

// registerNamen returns the names of the tenant register (service
// providers); empty without deployment model.
func (s *Server) registerNamen(ctx context.Context) map[string]string {
	out := map[string]string{}
	if s.inst == nil {
		return out
	}
	err := s.inst.Instanzweit(ctx, store.Scope{ActorSub: "system:portfolio"}, func(q db.Querier) error {
		ms, err := q.ListMandantRegister(ctx)
		for _, m := range ms {
			out[m.ID] = m.Name
		}
		return err
	})
	if err != nil {
		s.log.Warn("portfolio: tenant register unavailable", "err", err)
	}
	return out
}

func (s *Server) portfolio(r *http.Request) PortfolioResponse {
	p := principal(r)
	if len(p.Mandanten) == 0 && p.TenantID != "" {
		p.Mandanten = []auth.Mandant{{ID: p.TenantID, Roles: p.Roles}}
	}
	namen := s.registerNamen(r.Context())
	res := PortfolioResponse{Mandanten: make([]PortfolioMandant, len(p.Mandanten)), Termine: []PortfolioTermin{}}
	termine := make([][]PortfolioTermin, len(p.Mandanten))
	heute := time.Now().Format(time.DateOnly)

	var abgeschnittenMu sync.Mutex
	abgeschnitten := false
	sem := make(chan struct{}, portfolioParallel)
	var wg sync.WaitGroup
	for i, m := range p.Mandanten {
		pm, err := p.Select(m.ID)
		pf := PortfolioMandant{ID: m.ID, Name: namen[m.ID], Rollen: nonNil(pm.Roles), Aktiv: m.ID == p.TenantID}
		if err != nil || !pm.HasAnyRole(auth.ReadRoles...) {
			res.Mandanten[i] = pf
			continue
		}
		pf.Lesbar = true
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			rm := r.WithContext(auth.WithPrincipal(r.Context(), pm))
			var ts []PortfolioTermin
			err := s.tx.InTenant(r.Context(), scope(rm), func(q db.Querier) error {
				x, err := q.MandantUebersicht(r.Context(), db.MandantUebersichtParams{TenantID: m.ID, Username: p.Username})
				if err != nil {
					return err
				}
				if pf.Name == "" {
					pf.Name = x.Organisation
				}
				pf.Aufgaben = int(x.Aufgaben)
				c, err := cockpitBerechnen(rm, q, portfolioFaelligJe)
				if err != nil {
					return err
				}
				pf.Verbuende, pf.Umsetzung = len(c.Verbuende), c.Gesamt
				pf.RisikenOffen, pf.Ueberfaellig, pf.Freigaben = c.RisikenOffen, c.Ueberfaellig, len(c.Freigaben)
				if len(c.Faellig) >= portfolioFaelligJe {
					abgeschnittenMu.Lock()
					abgeschnitten = true
					abgeschnittenMu.Unlock()
				}
				for _, f := range c.Faellig {
					detail := f.Zielobjekt
					if f.ZielobjektID == nil {
						detail = "" // requirement of the Verbund itself
					}
					// Stable UID from ids, not names (renaming keeps the event).
					ziel := "verbund"
					if f.ZielobjektID != nil {
						ziel = f.ZielobjektID.String()
					}
					h := sha256.Sum256([]byte(m.ID + "|" + f.VerbundID.String() + "|" + ziel + "|" + f.AnforderungID.String()))
					ts = append(ts, PortfolioTermin{Mandant: m.ID, Typ: "massnahme", ID: "m-" + hex.EncodeToString(h[:12]),
						VerbundID: f.VerbundID, Verbund: f.Verbund, Titel: strings.TrimSpace(f.Kennung + " " + f.Titel),
						Detail: detail, Datum: f.Termin, Status: f.Status, Ueberfaellig: f.Ueberfaellig})
				}
				if pm.HasAnyRole(auth.AuditRoles...) {
					rows, err := q.ListAccessReviews(r.Context(), m.ID)
					if err != nil {
						return err
					}
					var rs []AccessReview
					for _, x := range rows {
						a := toAccessReview(db.AccessReview{ID: x.ID, Status: x.Status, FaelligAm: x.FaelligAm, IntervallMonate: x.IntervallMonate, AbgeschlossenAm: x.AbgeschlossenAm})
						rs = append(rs, a)
					}
					d := naechsteFaelligkeit(rs)
					t := PortfolioTermin{Mandant: m.ID, Typ: "access_review", ID: "ar-" + m.ID, Titel: "Access Review", Status: "geplant"}
					switch {
					case d != nil:
						t.Datum = *d
						t.Ueberfaellig = *d < heute
					case len(rs) == 0:
						t.Status = "noch nie durchgeführt"
					}
					pf.AccessReview = &t
					if t.Datum != "" {
						ts = append(ts, t)
					}
				}
				// Reporting periods of security incidents (NIS2 / § 32 BSIG).
				fristen, err := offeneFristenFuer(r.Context(), q, m.ID, pm.Username, pm.HasAnyRole(auth.AuditRoles...))
				if err != nil {
					return err
				}
				for _, f := range fristen {
					lokal := f.Faellig.In(berlin)
					ts = append(ts, PortfolioTermin{Mandant: m.ID, Typ: "meldung", ID: "v-" + f.VorfallID + "-" + f.Art,
						Titel: meldungArten[f.Art] + " bis " + lokal.Format("15:04") + " Uhr", Detail: f.Titel,
						Datum: lokal.Format(time.DateOnly), Status: f.Status, Ueberfaellig: f.Status == "ueberfaellig"})
				}
				h, _ := time.Parse(time.DateOnly, heute)
				tx, err := tisaxTermine(r.Context(), q, m.ID, h.AddDate(0, 0, 2*tisaxVorlauf).Format(time.DateOnly), heute)
				if err != nil {
					return err
				}
				ts = append(ts, tx...)
				as, err := q.KommendeAudits(r.Context(), db.KommendeAuditsParams{TenantID: m.ID, Grenze: portfolioAuditsJeMandant})
				if err != nil {
					return err
				}
				for _, a := range as {
					t := PortfolioTermin{Mandant: m.ID, Typ: "audit", ID: "a-" + a.ID.String(), VerbundID: a.VerbundID,
						Verbund: a.Verbund, Titel: a.Titel, Detail: a.Art, Datum: datum(a.Beginn), Ende: datum(a.Ende), Status: a.Status}
					t.Ueberfaellig = t.Datum != "" && cmp.Or(t.Ende, t.Datum) < heute
					ts = append(ts, t)
					if pf.NaechstesAudit == nil && t.Datum != "" && cmp.Or(t.Ende, t.Datum) >= heute {
						na := t
						pf.NaechstesAudit = &na
					}
				}
				return nil
			})
			if err != nil {
				s.log.Error("portfolio: tenant figures", "tenant", m.ID, "err", err)
				pf = PortfolioMandant{ID: pf.ID, Name: pf.Name, Rollen: pf.Rollen, Aktiv: pf.Aktiv, Lesbar: true, Fehler: true}
				ts = nil
			}
			res.Mandanten[i], termine[i] = pf, ts
		})
	}
	wg.Wait()
	res.Abgeschnitten = abgeschnitten

	for i := range res.Mandanten {
		if res.Mandanten[i].Name == "" {
			res.Mandanten[i].Name = res.Mandanten[i].ID
		}
		for _, t := range termine[i] {
			t.MandantName = res.Mandanten[i].Name
			res.Termine = append(res.Termine, t)
		}
	}
	slices.SortStableFunc(res.Mandanten, func(a, b PortfolioMandant) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	// Dated first, by date; unscheduled audits last.
	slices.SortStableFunc(res.Termine, func(a, b PortfolioTermin) int {
		if (a.Datum == "") != (b.Datum == "") {
			if a.Datum == "" {
				return 1
			}
			return -1
		}
		return strings.Compare(a.Datum, b.Datum)
	})
	// Measures are capped (overdue backlogs must not push audits out); the
	// overdue ones and the next ones per date order are kept.
	massnahmen := 0
	res.Termine = slices.DeleteFunc(res.Termine, func(t PortfolioTermin) bool {
		if t.Typ != "massnahme" {
			return false
		}
		massnahmen++
		if massnahmen > portfolioMaxTermine {
			res.Abgeschnitten = true
			return true
		}
		return false
	})
	return res
}

func (s *Server) getPortfolio(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.portfolio(r))
}

// getPortfolioKalender exports audits and measure deadlines of all tenants
// as iCalendar (RFC 5545), for import into Outlook, Thunderbird etc.
func (s *Server) getPortfolioKalender(w http.ResponseWriter, r *http.Request) {
	res := s.portfolio(r)
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="basalt-termine.ics"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(ICalendar(res.Termine, time.Now())))
}

// ICalendar renders dated appointments as all-day events.
func ICalendar(ts []PortfolioTermin, jetzt time.Time) string {
	var b strings.Builder
	zeile := func(s string) { b.WriteString(icalFalten(s)) }
	zeile("BEGIN:VCALENDAR")
	zeile("VERSION:2.0")
	zeile("PRODID:-//Basalt//GRC//DE")
	zeile("CALSCALE:GREGORIAN")
	zeile("X-WR-CALNAME:Basalt-Termine")
	stamp := jetzt.UTC().Format("20060102T150405Z")
	for _, t := range ts {
		von, err := time.Parse(time.DateOnly, t.Datum)
		if err != nil {
			continue
		}
		bis := von
		if e, err := time.Parse(time.DateOnly, t.Ende); err == nil && !e.Before(von) {
			bis = e
		}
		titel := t.Titel
		switch t.Typ {
		case "massnahme":
			titel = "Frist: " + titel
		case "access_review":
			titel = "Fällig: " + titel
		case "meldung":
			titel = "Meldefrist: " + titel + " – " + t.Detail
		case "tisax":
			titel = "Läuft ab: " + titel
		default:
			titel = "Audit: " + titel
		}
		zeile("BEGIN:VEVENT")
		zeile("UID:" + t.ID + "@" + icalText(t.Mandant) + ".basalt")
		zeile("DTSTAMP:" + stamp)
		zeile("DTSTART;VALUE=DATE:" + von.Format("20060102"))
		zeile("DTEND;VALUE=DATE:" + bis.AddDate(0, 0, 1).Format("20060102"))
		zeile("SUMMARY:" + icalText(titel+" ("+t.MandantName+")"))
		beschr := "Mandant: " + t.MandantName
		if t.Verbund != "" {
			beschr += "\nVerbund: " + t.Verbund
		}
		if t.Detail != "" {
			beschr += "\n" + t.Detail
		}
		beschr += "\nStatus: " + t.Status
		zeile("DESCRIPTION:" + icalText(beschr))
		zeile("CATEGORIES:" + icalText(map[string]string{"audit": "Audit", "massnahme": "Frist", "access_review": "Access Review", "meldung": "Meldefrist", "tisax": "TISAX"}[t.Typ]))
		zeile("TRANSP:TRANSPARENT")
		zeile("END:VEVENT")
	}
	zeile("END:VCALENDAR")
	return b.String()
}

// icalText escapes a TEXT value (RFC 5545 3.3.11).
func icalText(s string) string {
	r := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`)
	return r.Replace(s)
}

// icalFalten folds a content line at 75 octets without splitting UTF-8
// sequences, and ends it with CRLF.
func icalFalten(s string) string {
	var b strings.Builder
	n := 0
	for _, c := range s {
		l := len(string(c))
		if n+l > 75 {
			b.WriteString("\r\n ")
			n = 1
		}
		b.WriteRune(c)
		n += l
	}
	b.WriteString("\r\n")
	return b.String()
}
