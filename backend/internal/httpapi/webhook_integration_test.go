package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/storetest"
)

type empfangen struct {
	body     []byte
	signatur string
}

// webhookEmpfaenger records deliveries and answers with status.
type webhookEmpfaenger struct {
	mu     sync.Mutex
	status int
	alle   []empfangen
}

func (e *webhookEmpfaenger) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.alle = append(e.alle, empfangen{body: b, signatur: r.Header.Get("X-Basalt-Signatur")})
	w.WriteHeader(e.status)
}

func (e *webhookEmpfaenger) anzahl() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.alle)
}

func (e *webhookEmpfaenger) letzte(t *testing.T) (WebhookNachricht, empfangen) {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.alle) == 0 {
		t.Fatal("keine Zustellung")
	}
	x := e.alle[len(e.alle)-1]
	var m WebhookNachricht
	if err := json.Unmarshal(x.body, &m); err != nil {
		t.Fatal(err)
	}
	return m, x
}

// Webhooks: thin, signed notifications of Verbund contents; restricted
// Verbünde and tenant-wide records stay silent; back-off and switching off
// after failures; the secret never enters the change log.
func TestWebhooks(t *testing.T) {
	ctx := context.Background()
	tdb := storetest.New(t)
	st, err := store.New(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	srv := New(st, st, fakeVerifier{
		"alice": {Subject: "sub-alice", Username: "alice", Name: "Alice ISB", TenantID: "acme", Roles: []string{auth.RoleISB}},
		"eve":   {Subject: "sub-eve", Username: "eve", Name: "Eve Editor", TenantID: "acme", Roles: []string{auth.RoleEditor}},
		"carol": {Subject: "sub-carol", Username: "carol", Name: "Carol", TenantID: "globex", Roles: []string{auth.RoleISB}},
	}, testLogger())
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	emp := &webhookEmpfaenger{status: 200}
	ziel := httptest.NewServer(emp)
	t.Cleanup(ziel.Close)
	do(t, ts, "alice", "GET", "/api/v1/me", "")

	// Validation; internal targets only when allowed.
	for _, in := range []string{
		`{"name":"x","url":"` + ziel.URL + `"}`, // http and loopback, not allowed
		`{"name":"x","url":"https://169.254.169.254/latest"}`,
		`{"name":"x","url":"https://u:p@example.org/hook"}`,
		`{"name":"x","url":"ftp://example.org"}`,
		`{"name":"x","url":"https://example.org","ereignisse":["vorfall"]}`,
		`{"name":"","url":"https://example.org"}`,
	} {
		if c, b := do(t, ts, "alice", "POST", "/api/v1/webhooks", in); c != 422 {
			t.Errorf("%s: %d %s", in, c, b)
		}
	}
	if c, _ := do(t, ts, "eve", "POST", "/api/v1/webhooks", `{"name":"x","url":"https://example.org"}`); c != 403 {
		t.Errorf("Bearbeitung legt Webhook an: %d", c)
	}
	srv.Options.WebhookIntern = true
	if c, b := do(t, ts, "alice", "POST", "/api/v1/webhooks", `{"name":"x","url":"https://169.254.169.254/"}`); c != 422 {
		t.Errorf("Metadaten-Adresse trotz intern: %d %s", c, b)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/webhooks", `{"name":"CMDB","url":"`+ziel.URL+`/hook"}`)
	hook := mustJSON[Webhook](t, code, 201, body)
	if !strings.HasPrefix(hook.Geheimnis, webhookGeheimnisPraefix) || !hook.Aktiv {
		t.Fatalf("Webhook: %+v", hook)
	}
	if c, b := do(t, ts, "carol", "GET", "/api/v1/webhooks", ""); c != 200 || strings.Contains(string(b), "CMDB") {
		t.Errorf("anderer Mandant: %s", b)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/webhooks", "")
	if s := string(body); code != 200 || strings.Contains(s, hook.Geheimnis) {
		t.Errorf("Geheimnis in der Liste: %s", s)
	}

	// Changes: an open and a restricted Verbund, an incident.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Offen"}`)
	offen := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Vertraulich"}`)
	geheim := mustJSON[Verbund](t, code, 201, body).ID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+geheim+"/zugriff", `{"beschraenkt":true,"personen":[{"username":"alice","zugriff":"bearbeiten"}]}`); c != 200 {
		t.Fatalf("zugriff: %d %s", c, b)
	}
	for _, v := range []string{offen, geheim} {
		if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+v+"/zielobjekte", `{"typ":"anwendung","name":"ERP"}`); c != 201 {
			t.Fatalf("zielobjekt: %d %s", c, b)
		}
	}
	if c, b := do(t, ts, "alice", "POST", "/api/v1/vorfaelle", `{"titel":"Phishing","entdecktAm":"2026-12-01T10:00:00Z"}`); c != 201 {
		t.Fatalf("vorfall: %d %s", c, b)
	}
	jetzt := time.Now()
	if err := srv.WebhookRunde(ctx, jetzt); err != nil {
		t.Fatal(err)
	}
	if emp.anzahl() != 1 {
		t.Fatalf("Zustellungen: %d", emp.anzahl())
	}
	m, roh := emp.letzte(t)
	typen := map[string]bool{}
	for _, e := range m.Ereignisse {
		typen[e.Typ] = true
		if e.VerbundID.String() != offen {
			t.Errorf("Ereignis aus anderem Verbund: %+v", e)
		}
	}
	if !typen["informationsverbund"] || !typen["zielobjekt"] || m.Typ != "ereignisse" || m.Webhook != hook.ID {
		t.Errorf("Nachricht: %+v", m)
	}
	if s := string(roh.body); strings.Contains(s, "Alice") || strings.Contains(s, "ERP") || strings.Contains(s, "Phishing") {
		t.Errorf("Inhalte in der Nachricht: %s", s)
	}
	// The signature checks out with the secret.
	teile := strings.Split(roh.signatur, ",")
	mac := hmac.New(sha256.New, []byte(hook.Geheimnis))
	mac.Write([]byte(strings.TrimPrefix(teile[0], "t=") + "."))
	mac.Write(roh.body)
	if len(teile) != 2 || teile[1] != "v1="+hex.EncodeToString(mac.Sum(nil)) {
		t.Errorf("Signatur: %s", roh.signatur)
	}
	// Nothing new: nothing sent.
	if err := srv.WebhookRunde(ctx, jetzt); err != nil || emp.anzahl() != 1 {
		t.Errorf("ohne Änderung: %d %v", emp.anzahl(), err)
	}

	// The receiver fails: error recorded, back-off, then delivered again.
	emp.status = 500
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+offen+"/zielobjekte", `{"typ":"anwendung","name":"CRM"}`); c != 201 {
		t.Fatal(c)
	}
	_ = srv.WebhookRunde(ctx, time.Now())
	_ = srv.WebhookRunde(ctx, time.Now()) // within the back-off: no attempt
	if emp.anzahl() != 2 {
		t.Errorf("Versuche während der Pause: %d", emp.anzahl())
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/webhooks", "")
	if l := mustJSON[[]Webhook](t, code, 200, body); len(l) != 1 || l[0].Fehler != 1 || !strings.Contains(l[0].LetzterFehler, "500") {
		t.Errorf("Fehlerstand: %+v", l)
	}
	emp.status = 204
	_ = srv.WebhookRunde(ctx, time.Now().Add(2*time.Minute))
	if m, _ := emp.letzte(t); emp.anzahl() != 3 || len(m.Ereignisse) != 1 || m.Ereignisse[0].Typ != "zielobjekt" {
		t.Errorf("erneute Zustellung: %d %+v", emp.anzahl(), m)
	}

	// Filter by object type: other changes advance silently.
	code, body = do(t, ts, "alice", "GET", "/api/v1/webhooks", "")
	hook = mustJSON[[]Webhook](t, code, 200, body)[0]
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/webhooks/"+hook.ID.String(), `{"name":"CMDB","url":"`+ziel.URL+`/hook","ereignisse":["risiko"],"version":`+strconv.Itoa(int(hook.Version))+`}`); c != 200 {
		t.Fatalf("Filter: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+offen+"/zielobjekte", `{"typ":"anwendung","name":"DMS"}`); c != 201 {
		t.Fatal(c)
	}
	_ = srv.WebhookRunde(ctx, time.Now().Add(3*time.Minute))
	if emp.anzahl() != 3 {
		t.Errorf("gefilterter Typ zugestellt: %d", emp.anzahl())
	}

	// A PUT without object types keeps the filter.
	code, body = do(t, ts, "alice", "GET", "/api/v1/webhooks", "")
	hook = mustJSON[[]Webhook](t, code, 200, body)[0]
	code, body = do(t, ts, "alice", "PUT", "/api/v1/webhooks/"+hook.ID.String(), `{"name":"CMDB neu","url":"`+ziel.URL+`/hook","version":`+strconv.Itoa(int(hook.Version))+`}`)
	if h := mustJSON[Webhook](t, code, 200, body); len(h.Ereignisse) != 1 || h.Ereignisse[0] != "risiko" {
		t.Errorf("Filter ohne Angabe verändert: %+v", h.Ereignisse)
	}

	// Test delivery.
	code, body = do(t, ts, "alice", "POST", "/api/v1/webhooks/"+hook.ID.String()+"/test", "")
	if r := mustJSON[WebhookTest](t, code, 200, body); !r.OK {
		t.Errorf("Test: %+v", r)
	}
	if m, _ := emp.letzte(t); m.Typ != "ping" {
		t.Errorf("Test-Nachricht: %+v", m)
	}

	// Persistent failures switch the webhook off (logged as the system).
	emp.status = 503
	admin, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	code, body = do(t, ts, "alice", "GET", "/api/v1/webhooks", "")
	hook = mustJSON[[]Webhook](t, code, 200, body)[0]
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/webhooks/"+hook.ID.String(), `{"name":"CMDB","url":"`+ziel.URL+`/hook","ereignisse":[],"version":`+strconv.Itoa(int(hook.Version))+`}`); c != 200 {
		t.Fatalf("Filter zurück: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+offen+"/zielobjekte", `{"typ":"anwendung","name":"Wiki"}`); c != 201 {
		t.Fatal(c)
	}
	spaeter := time.Now()
	for range webhookAbschalten {
		spaeter = spaeter.Add(webhookMaxPause + time.Minute)
		_ = srv.WebhookRunde(ctx, spaeter)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/webhooks", "")
	hook = mustJSON[[]Webhook](t, code, 200, body)[0]
	if hook.Aktiv || hook.Fehler != webhookAbschalten {
		t.Errorf("nicht abgeschaltet: %+v", hook)
	}
	var akteur string
	if err := admin.QueryRow(ctx, `SELECT actor_sub FROM change_event WHERE entity_type = 'webhook' ORDER BY id DESC LIMIT 1`).Scan(&akteur); err != nil || akteur != "system:webhook" {
		t.Errorf("Abschalten protokolliert: %q %v", akteur, err)
	}
	// Switched on again: the back-off starts over, pending events arrive.
	emp.status = 200
	vorher := emp.anzahl()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/webhooks/"+hook.ID.String(), `{"name":"CMDB","url":"`+ziel.URL+`/hook","aktiv":true,"version":`+strconv.Itoa(int(hook.Version))+`}`); c != 200 || !strings.Contains(string(b), `"fehler":0`) {
		t.Fatalf("einschalten: %d %s", c, b)
	}
	_ = srv.WebhookRunde(ctx, time.Now())
	if emp.anzahl() != vorher+1 {
		t.Errorf("nach dem Einschalten: %d", emp.anzahl()-vorher)
	}

	// The secret never enters the change log.
	var n int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM change_event WHERE coalesce(after::text, '') || coalesce(before::text, '') LIKE '%whsec_%'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("Geheimnis im Änderungsprotokoll: %d %v", n, err)
	}
	// At most webhookMaxJeMandant per tenant.
	for i := 1; i < webhookMaxJeMandant; i++ {
		if c, b := do(t, ts, "alice", "POST", "/api/v1/webhooks", `{"name":"W`+strconv.Itoa(i)+`","url":"`+ziel.URL+`/x"}`); c != 201 {
			t.Fatalf("Webhook %d: %d %s", i, c, b)
		}
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/webhooks", `{"name":"zu viel","url":"`+ziel.URL+`/x"}`); c != 422 {
		t.Errorf("Obergrenze: %d", c)
	}
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/webhooks/"+hook.ID.String(), ""); c != 204 {
		t.Errorf("löschen: %d", c)
	}
}

// Chat formats: Teams gets an Adaptive Card, Slack a text – both only kinds
// and numbers of changes and a link, no names or contents.
func TestWebhookChat(t *testing.T) {
	ctx := context.Background()
	tdb := storetest.New(t)
	st, err := store.New(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	srv := New(st, st, fakeVerifier{
		"alice": {Subject: "sub-alice", Username: "alice", Name: "Alice ISB", TenantID: "acme", Roles: []string{auth.RoleISB}},
	}, testLogger())
	srv.Options.WebhookIntern = true
	srv.Options.AppURL = "https://basalt.example.org"
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	emp := &webhookEmpfaenger{status: 200}
	ziel := httptest.NewServer(emp)
	t.Cleanup(ziel.Close)
	do(t, ts, "alice", "GET", "/api/v1/me", "")

	if c, _ := do(t, ts, "alice", "POST", "/api/v1/webhooks", `{"name":"x","url":"`+ziel.URL+`","format":"discord"}`); c != 422 {
		t.Errorf("unknown format: %d", c)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/webhooks", `{"name":"ISMS-Kanal","url":"`+ziel.URL+`/teams","format":"teams"}`)
	hook := mustJSON[Webhook](t, code, 201, body)
	if hook.Format != "teams" {
		t.Fatalf("format: %+v", hook)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk Nord"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	for _, n := range []string{"ERP", "CRM"} {
		do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"`+n+`"}`)
	}
	if err := srv.WebhookRunde(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if emp.anzahl() != 1 {
		t.Fatalf("deliveries: %d", emp.anzahl())
	}
	var card struct {
		Type        string `json:"type"`
		Attachments []struct {
			ContentType string `json:"contentType"`
			Content     struct {
				Type string `json:"type"`
				Body []struct {
					Text string `json:"text"`
				} `json:"body"`
			} `json:"content"`
		} `json:"attachments"`
	}
	emp.mu.Lock()
	raw := emp.alle[0].body
	emp.mu.Unlock()
	if err := json.Unmarshal(raw, &card); err != nil || card.Type != "message" || len(card.Attachments) != 1 ||
		card.Attachments[0].ContentType != "application/vnd.microsoft.card.adaptive" || card.Attachments[0].Content.Type != "AdaptiveCard" {
		t.Fatalf("teams card: %s", raw)
	}
	text := card.Attachments[0].Content.Body[0].Text
	if !strings.Contains(text, "Zielobjekte: 2 neu") || !strings.Contains(text, "https://basalt.example.org/verbuende/"+vid) ||
		strings.Contains(text, "ERP") || strings.Contains(text, "Werk Nord") || strings.Contains(text, "Alice") {
		t.Errorf("teams text: %q", text)
	}
	// Switched to Slack; an update without format keeps it.
	upd := `{"name":"ISMS-Kanal","url":"` + ziel.URL + `/slack","format":"slack","version":` + strconv.Itoa(int(hook.Version)) + `}`
	code, body = do(t, ts, "alice", "PUT", "/api/v1/webhooks/"+hook.ID.String(), upd)
	hook = mustJSON[Webhook](t, code, 200, body)
	code, body = do(t, ts, "alice", "PUT", "/api/v1/webhooks/"+hook.ID.String(), `{"name":"ISMS","url":"`+ziel.URL+`/slack","version":`+strconv.Itoa(int(hook.Version))+`}`)
	if h := mustJSON[Webhook](t, code, 200, body); h.Format != "slack" {
		t.Errorf("format lost on update: %+v", h)
	}
	if c, b := do(t, ts, "alice", "POST", "/api/v1/webhooks/"+hook.ID.String()+"/test", ""); c != 200 || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("test: %d %s", c, b)
	}
	emp.mu.Lock()
	raw = emp.alle[len(emp.alle)-1].body
	emp.mu.Unlock()
	var slack map[string]string
	if err := json.Unmarshal(raw, &slack); err != nil || !strings.Contains(slack["text"], "Testnachricht") || len(slack) != 1 {
		t.Errorf("slack ping: %s", raw)
	}
}
