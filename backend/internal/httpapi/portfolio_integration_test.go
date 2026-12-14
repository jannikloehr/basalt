package httpapi

import (
	"strings"
	"testing"
	"time"
)

// The portfolio reads every tenant of a consultant in its own transaction;
// figures and dates stay with their tenant.
func TestPortfolio(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := doMandant(t, ts, "kai", "globex", "POST", "/api/v1/verbuende", `{"name":"Globex ISMS"}`)
	g := mustJSON[Verbund](t, code, 201, body)
	if c, b := doMandant(t, ts, "kai", "acme", "POST", "/api/v1/verbuende", `{"name":"Acme Beratung"}`); c != 201 {
		t.Fatalf("acme: %d %s", c, b)
	}
	beginn := time.Now().AddDate(0, 1, 0).Format(time.DateOnly)
	ende := time.Now().AddDate(0, 1, 2).Format(time.DateOnly)
	if c, b := doMandant(t, ts, "kai", "globex", "POST", "/api/v1/verbuende/"+g.ID.String()+"/audit-vorhaben",
		`{"titel":"Überwachungsaudit; Teil 1","art":"ueberwachung","beginn":"`+beginn+`","ende":"`+ende+`"}`); c != 201 {
		t.Fatalf("audit: %d %s", c, b)
	}

	code, body = do(t, ts, "kai", "GET", "/api/v1/portfolio", "")
	p := mustJSON[PortfolioResponse](t, code, 200, body)
	if len(p.Mandanten) != 2 {
		t.Fatalf("mandanten: %+v", p.Mandanten)
	}
	var acme, globex PortfolioMandant
	for _, m := range p.Mandanten {
		switch m.ID {
		case "acme":
			acme = m
		case "globex":
			globex = m
		}
	}
	if !acme.Lesbar || acme.Verbuende != 1 || acme.NaechstesAudit != nil || acme.Fehler {
		t.Errorf("acme: %+v", acme)
	}
	if globex.Verbuende != 1 || globex.NaechstesAudit == nil || globex.NaechstesAudit.Datum != beginn {
		t.Errorf("globex: %+v", globex)
	}
	if len(p.Termine) != 1 || p.Termine[0].Mandant != "globex" || p.Termine[0].Typ != "audit" || p.Termine[0].Ende != ende {
		t.Errorf("termine: %+v", p.Termine)
	}

	// Single-tenant people see only their tenant.
	code, body = do(t, ts, "carol", "GET", "/api/v1/portfolio", "")
	if c := mustJSON[PortfolioResponse](t, code, 200, body); len(c.Mandanten) != 1 || c.Mandanten[0].ID != "globex" {
		t.Errorf("carol: %+v", c.Mandanten)
	}
	if _, b := do(t, ts, "alice", "GET", "/api/v1/portfolio", ""); strings.Contains(string(b), "Überwachungsaudit") {
		t.Errorf("alice sees globex audit: %s", b)
	}

	code, body = do(t, ts, "kai", "GET", "/api/v1/portfolio/kalender.ics", "")
	ics := string(body)
	if code != 200 || !strings.HasPrefix(ics, "BEGIN:VCALENDAR\r\n") || !strings.Contains(ics, "DTSTART;VALUE=DATE:"+strings.ReplaceAll(beginn, "-", "")) ||
		!strings.Contains(ics, `Überwachungsaudit\; Teil 1`) {
		t.Errorf("ics %d:\n%s", code, ics)
	}
	// Management report across tenants.
	englischPruefen(t, ts, "kai", "/api/v1/portfolio/report?format=docx")
	code, body = do(t, ts, "kai", "GET", "/api/v1/portfolio/report?format=docx", "")
	if code != 200 || !docxEnthaelt(t, body, "Mandanten-Portfolio") || !docxEnthaelt(t, body, "Überwachungsaudit") ||
		!docxEnthaelt(t, body, "globex") || !docxEnthaelt(t, body, "acme") {
		t.Errorf("portfolio docx: %d", code)
	}
	code, body = do(t, ts, "kai", "GET", "/api/v1/portfolio/report?format=csv", "")
	if code != 200 || !strings.Contains(string(body), "Mandant") {
		t.Errorf("portfolio csv: %d %.300s", code, body)
	}
	if c, _ := do(t, ts, "kai", "GET", "/api/v1/portfolio/report?format=exe", ""); c != 404 {
		t.Errorf("bad format: %d", c)
	}
}

func TestICalendarFaltenUndEnde(t *testing.T) {
	lang := strings.Repeat("ä", 60)
	ics := ICalendar([]PortfolioTermin{{Typ: "massnahme", ID: "m-1", Mandant: "acme", MandantName: "ACME, AG", Titel: lang,
		Datum: "2027-03-01", Status: "nein"}, {Typ: "audit", ID: "a-2", Titel: "ohne Datum"}}, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	for _, z := range strings.Split(strings.TrimSuffix(ics, "\r\n"), "\r\n") {
		if len(z) > 75 {
			t.Errorf("line longer than 75 octets: %q", z)
		}
	}
	if strings.Count(ics, "BEGIN:VEVENT") != 1 || !strings.Contains(ics, "DTEND;VALUE=DATE:20270302") || !strings.Contains(ics, `ACME\, AG`) {
		t.Errorf("ics:\n%s", ics)
	}
}

func TestPortfolioRateLimit(t *testing.T) {
	ts, _ := newDBServer(t)
	codes := map[int]int{}
	for range portfolioJeMinute + 2 {
		c, _ := do(t, ts, "kai", "GET", "/api/v1/portfolio", "")
		codes[c]++
	}
	if codes[200] != portfolioJeMinute || codes[429] != 2 {
		t.Errorf("codes: %v", codes)
	}
	// Other people keep their own budget.
	if c, _ := do(t, ts, "carol", "GET", "/api/v1/portfolio", ""); c != 200 {
		t.Errorf("carol limited by kai: %d", c)
	}
}
