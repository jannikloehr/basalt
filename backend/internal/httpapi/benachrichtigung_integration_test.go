package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/catalog"
	basaltmail "github.com/jannikloehr/basalt/backend/internal/mail"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/storetest"
)

type postfach struct {
	mu   sync.Mutex
	alle []basaltmail.Nachricht
}

func (p *postfach) Senden(_ context.Context, n basaltmail.Nachricht) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.alle = append(p.alle, n)
	return nil
}

// warten returns the messages once n have arrived (queue is asynchronous).
func (p *postfach) warten(t *testing.T, n int) []basaltmail.Nachricht {
	t.Helper()
	for i := 0; i < 100; i++ {
		p.mu.Lock()
		k := len(p.alle)
		p.mu.Unlock()
		if k >= n {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(30 * time.Millisecond) // no extra mails
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]basaltmail.Nachricht(nil), p.alle...)
}

func TestBenachrichtigungen(t *testing.T) {
	tdb := storetest.New(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	st, err := store.New(context.Background(), tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	v := fakeVerifier{
		"alice": {Subject: "sub-alice", Username: "alice", Name: "Alice ISB", Email: "alice@acme.example", EmailVerified: true, TenantID: "acme", Roles: []string{auth.RoleISB}},
		"eve":   {Subject: "sub-eve", Username: "eve", Name: "Eve Editor", Email: "eve@acme.example", EmailVerified: true, TenantID: "acme", Roles: []string{auth.RoleEditor}},
		"bob":   {Subject: "sub-bob", Username: "bob", Name: "Bob", Email: "keine adresse", EmailVerified: true, TenantID: "acme", Roles: []string{auth.RoleReader}},
	}
	srv := New(st, st, v, testLogger())
	fach := &postfach{}
	srv.Mail = basaltmail.NewPostausgang(fach, testLogger())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	srv.Mail.Starten(ctx)
	srv.Options.AppURL = "https://basalt.example"
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	for _, u := range []string{"alice", "eve", "bob"} {
		do(t, ts, u, "GET", "/api/v1/me", "")
	}

	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk 1"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	ids := map[string]string{}
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		ids[k.Kuerzel] = k.ID.String()
	}
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/kataloge", `{"katalogIds":["`+ids["GSPP"]+`"]}`)
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	mod := mustJSON[ModellierungResponse](t, code, 200, body)
	var anf []uuid.UUID
	for _, z := range mod.Ziele {
		for _, e := range z.Eintraege {
			if z.ZielobjektID == nil && len(anf) < 3 {
				anf = append(anf, e.AnforderungID)
			}
		}
	}
	eintraege := func(xs []uuid.UUID) string {
		var b []string
		for _, x := range xs {
			b = append(b, `{"zielobjektId":null,"anforderungId":"`+x.String()+`"}`)
		}
		return "[" + strings.Join(b, ",") + "]"
	}

	// Assignment → mail to eve with a link; never to oneself.
	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/umsetzung/zuweisen", `{"benutzer":"eve","eintraege":`+eintraege(anf[:2])+`}`); c != 200 {
		t.Fatalf("zuweisen: %d %s", c, b)
	}
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/umsetzung/zuweisen", `{"benutzer":"alice","eintraege":`+eintraege(anf[2:3])+`}`)
	m := fach.warten(t, 1)
	if len(m) != 1 || !strings.Contains(m[0].An, "eve@acme.example") || !strings.Contains(m[0].Text, "2 Anforderung(en)") ||
		!strings.Contains(m[0].Text, "https://basalt.example/aufgaben") || m[0].Art != "zuweisung" {
		t.Fatalf("zuweisung: %+v", m)
	}

	// Mention → mail; bob has no valid address → nothing.
	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/kommentare", `{"objekt":"verbund","text":"@eve @bob bitte bis Freitag prüfen"}`); c != 201 {
		t.Fatalf("kommentar: %d %s", c, b)
	}
	m = fach.warten(t, 2)
	if len(m) != 2 || !strings.Contains(m[1].An, "eve@") || strings.Contains(m[1].Text, "bitte bis Freitag") {
		t.Fatalf("erwaehnung (no comment text in the mail): %+v", m)
	}
	// A second mention in the same Verbund within 15 minutes: no new mail.
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/kommentare", `{"objekt":"verbund","text":"@eve noch etwas"}`)
	if m = fach.warten(t, 3); len(m) != 2 {
		t.Errorf("mention throttle: %d mails", len(m))
	}

	// A restricted Verbund eve cannot see: mentioning her reveals nothing.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Geheimprojekt","zugriffBeschraenkt":true}`)
	geheim := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+geheim+"/kommentare", `{"objekt":"verbund","text":"@eve Übernahme vertraulich"}`)
	if k := mustJSON[KommentarDTO](t, code, 201, body); len(k.Erwaehnt) != 0 {
		t.Errorf("mention of a person without access stored: %v", k.Erwaehnt)
	}
	if m = fach.warten(t, 3); len(m) != 2 {
		t.Errorf("mail about a restricted Verbund: %+v", m[len(m)-1])
	}
	if _, b := do(t, ts, "eve", "GET", "/api/v1/rueckfragen", ""); strings.Contains(string(b), "Geheimprojekt") {
		t.Error("restricted Verbund in eve's Rückfragen")
	}

	// eve switches assignment mails off.
	code, body = do(t, ts, "eve", "GET", "/api/v1/me/mail", "")
	if st := mustJSON[MailStatus](t, code, 200, body); !st.Aktiv || st.Adresse != "eve@acme.example" || !st.Einstellungen.Zuweisung {
		t.Errorf("status: %+v", st)
	}
	einst, _ := json.Marshal(map[string]any{"mail": MailEinstellungen{Zuweisung: false, Erwaehnung: true, Erinnerung: "taeglich"}})
	if c, b := do(t, ts, "eve", "PUT", "/api/v1/me/einstellungen", string(einst)); c != 200 && c != 204 {
		t.Fatalf("einstellungen: %d %s", c, b)
	}
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/umsetzung/zuweisen", `{"benutzer":"eve","eintraege":`+eintraege(anf[2:3])+`}`)
	if m = fach.warten(t, 3); len(m) != 2 {
		t.Errorf("mail despite opt-out: %+v", m[len(m)-1])
	}

	// Reminder: an overdue task of eve, once per day.
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung",
		`{"zielobjektId":null,"anforderungId":"`+anf[0].String()+`","status":"nein","beschreibung":"","verantwortlich":"Eve","termin":"2026-01-01","begruendung":"","geprueftAm":null,"version":1}`); c != 200 {
		t.Fatalf("termin: %d %s", c, b)
	}
	jetzt := time.Now()
	if err := srv.erinnerungenMandant(context.Background(), "acme", jetzt); err != nil {
		t.Fatal(err)
	}
	if err := srv.erinnerungenMandant(context.Background(), "acme", jetzt); err != nil {
		t.Fatal(err)
	}
	m = fach.warten(t, 3)
	var erinnerungen []basaltmail.Nachricht
	for _, x := range m {
		if x.Art == "erinnerung" {
			erinnerungen = append(erinnerungen, x)
		}
	}
	if len(erinnerungen) != 1 || !strings.Contains(erinnerungen[0].Betreff, "überfällig") || !strings.Contains(erinnerungen[0].Text, "01.01.2026") ||
		!strings.Contains(erinnerungen[0].An, "eve@") {
		t.Errorf("erinnerungen: %+v", erinnerungen)
	}
	// alice has no due task and no access review is planned: no reminder.
	for _, x := range erinnerungen {
		if strings.Contains(x.An, "alice@") {
			t.Errorf("reminder without due items: %+v", x)
		}
	}

	// A TISAX assessment starts in 10 days (the run below is 7 days ahead,
	// so 3 days before it): alice (ISB) is reminded, eve
	// (editor) is not.
	beginn := time.Now().AddDate(0, 0, 10).Format(time.DateOnly)
	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben",
		`{"titel":"TISAX AL2","art":"tisax","beginn":"`+beginn+`","ende":"`+beginn+`"}`); c != 201 {
		t.Fatalf("audit: %d %s", c, b)
	}
	// The TISAX label expires in 60 days: re-assessment to be planned.
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/tisax/label",
		`{"assessmentLevel":"AL2","scopeId":"S12345","ziele":["info_hoch"],"gueltigBis":"`+time.Now().AddDate(0, 0, 60).Format(time.DateOnly)+`"}`); c != 200 {
		t.Fatalf("label: %d %s", c, b)
	}

	// Time-limited access to the restricted Verbund ends in 5 days: alice
	// (manages access) gets the list, eve her own entry, bob nothing.
	bald := time.Now().AddDate(0, 0, 5)
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+geheim+"/zugriff",
		`{"beschraenkt":true,"personen":[{"username":"eve","zugriff":"lesen","gueltigBis":"`+bald.Format(time.DateOnly)+`"}]}`); c != 200 {
		t.Fatalf("befristung: %d %s", c, b)
	}
	vorher := len(fach.warten(t, 3))
	if err := srv.erinnerungenMandant(context.Background(), "acme", jetzt.AddDate(0, 0, 7)); err != nil {
		t.Fatal(err)
	}
	m = fach.warten(t, vorher+2)
	var aliceMail, eveMail *basaltmail.Nachricht
	for i := vorher; i < len(m); i++ {
		switch {
		case strings.Contains(m[i].An, "alice@"):
			aliceMail = &m[i]
		case strings.Contains(m[i].An, "eve@"):
			eveMail = &m[i]
		}
	}
	if aliceMail == nil || !strings.Contains(aliceMail.Text, "TISAX AL2 – Werk 1 (TISAX-Assessment, ab ") {
		t.Errorf("audit reminder: %+v", aliceMail)
	}
	if eveMail != nil && strings.Contains(eveMail.Text, "TISAX AL2") {
		t.Error("audit reminder for an editor")
	}
	if aliceMail == nil || !strings.Contains(aliceMail.Text, "TISAX-Labels, die bald ablaufen") || !strings.Contains(aliceMail.Text, "Werk 1 – AL2 S12345, läuft am") {
		t.Errorf("label reminder: %+v", aliceMail)
	}
	if eveMail != nil && strings.Contains(eveMail.Text, "TISAX-Label") {
		t.Error("label reminder for an editor")
	}
	if aliceMail == nil || !strings.Contains(aliceMail.Text, "Geheimprojekt – Eve Editor (bis "+bald.Format("02.01.2006")+")") ||
		!strings.Contains(aliceMail.Betreff, "befristete Zugänge") {
		t.Errorf("alice: %+v", aliceMail)
	}
	if eveMail == nil || !strings.Contains(eveMail.Text, "Dein Zugriff auf diese Informationsverbünde endet bald") ||
		!strings.Contains(eveMail.Text, "Geheimprojekt (bis ") {
		t.Errorf("eve: %+v", eveMail)
	}

	// Test mail: synchronous; without a valid address 422.
	if c, _ := do(t, ts, "eve", "POST", "/api/v1/me/testmail", ""); c != 200 {
		t.Errorf("testmail: %d", c)
	}
	if c, _ := do(t, ts, "bob", "POST", "/api/v1/me/testmail", ""); c != 422 {
		t.Errorf("testmail without address: %d", c)
	}
}
