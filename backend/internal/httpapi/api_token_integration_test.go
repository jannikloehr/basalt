package httpapi

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/auth"
)

// API tokens: ISB/administration create and revoke them; a token acts in
// its tenant with its role, never sees restricted Verbünde, cannot use
// personal endpoints and stops working when revoked or expired.
func TestApiToken(t *testing.T) {
	ctx := context.Background()
	ts, tdb := newDBServer(t)
	admin, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	do(t, ts, "alice", "GET", "/api/v1/me", "")

	for _, u := range []string{"eve", "bob", "uta"} {
		if c, _ := do(t, ts, u, "POST", "/api/v1/api-token", `{"name":"x","rolle":"reader"}`); c != 403 {
			t.Errorf("%s legt Token an: %d", u, c)
		}
	}
	for _, in := range []string{`{"name":"x","rolle":"isb"}`, `{"name":"x","rolle":"auditor"}`, `{"name":"","rolle":"reader"}`, `{"name":"x","rolle":"reader","gueltigTage":400}`} {
		if c, _ := do(t, ts, "alice", "POST", "/api/v1/api-token", in); c != 422 {
			t.Errorf("%s: %d", in, c)
		}
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/api-token", `{"name":"CMDB","rolle":"reader","gueltigTage":30}`)
	leser := mustJSON[ApiToken](t, code, 201, body)
	if !strings.HasPrefix(leser.Token, apiTokenPraefix) || len(leser.Token) != apiTokenLaenge || !strings.HasPrefix(leser.Token, leser.Anzeige) {
		t.Fatalf("Token: %+v", leser)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/api-token", "")
	if s := string(body); code != 200 || !strings.Contains(s, "CMDB") || strings.Contains(s, leser.Token) {
		t.Errorf("Liste: %d %s", code, s)
	}
	if c, b := do(t, ts, "carol", "GET", "/api/v1/api-token", ""); c != 200 || strings.Contains(string(b), "CMDB") {
		t.Errorf("anderer Mandant sieht Token: %s", b)
	}

	// A restricted Verbund stays hidden from tokens.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Vertraulich"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff", `{"beschraenkt":true,"personen":[{"username":"alice","zugriff":"bearbeiten"}]}`); c != 200 {
		t.Fatalf("zugriff: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Offen"}`); c != 201 {
		t.Fatal(c)
	}
	code, body = do(t, ts, leser.Token, "GET", "/api/v1/verbuende", "")
	if s := string(body); code != 200 || !strings.Contains(s, "Offen") || strings.Contains(s, "Vertraulich") {
		t.Errorf("Token-Lesen: %d %s", code, s)
	}
	if c, _ := do(t, ts, leser.Token, "GET", "/api/v1/verbuende/"+vid, ""); c != 404 {
		t.Errorf("eingeschränkter Verbund: %d", c)
	}
	if c, _ := do(t, ts, leser.Token, "POST", "/api/v1/verbuende", `{"name":"x"}`); c != 403 {
		t.Errorf("Lese-Token schreibt: %d", c)
	}
	for _, pfad := range []string{"/api/v1/me/einstellungen", "/api/v1/me/kalender-abo", "/api/v1/api-token", "/api/v1/einrichtung"} {
		if c, _ := do(t, ts, leser.Token, "GET", pfad, ""); c != 403 {
			t.Errorf("Token %s: %d", pfad, c)
		}
	}
	code, body = do(t, ts, leser.Token, "GET", "/api/v1/me", "")
	me := mustJSON[auth.Principal](t, code, 200, body)
	if !me.APIToken || me.TenantID != "acme" {
		t.Errorf("me: %+v", me)
	}
	var n int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM benutzer WHERE username LIKE '#api-token:%'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("Token im Personenverzeichnis: %d %v", n, err)
	}
	// Another tenant cannot be selected.
	req, _ := http.NewRequest("GET", ts.URL+"/api/v1/verbuende", nil)
	req.Header.Set("Authorization", "Bearer "+leser.Token)
	req.Header.Set(auth.TenantHeader, "globex")
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 403 {
		t.Errorf("X-Mandant: %v %v", res.StatusCode, err)
	} else {
		_, _ = io.Copy(io.Discard, res.Body)
		res.Body.Close()
	}

	// A reader token is read-only, also where human readers may write.
	if c, _ := do(t, ts, leser.Token, "POST", "/api/v1/vorfaelle", `{"titel":"x","entdecktAm":"2026-12-01T10:00:00Z"}`); c != 403 {
		t.Errorf("Lese-Token erfasst Vorfall: %d", c)
	}
	if c, _ := do(t, ts, leser.Token, "POST", "/api/v1/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); c == 403 || c == 401 {
		t.Errorf("Lese-Token MCP: %d", c)
	}

	// An editor token writes; the change log names the token.
	code, body = do(t, ts, "frank", "POST", "/api/v1/api-token", `{"name":"Sync","rolle":"editor"}`)
	editor := mustJSON[ApiToken](t, code, 201, body)
	if c, b := do(t, ts, editor.Token, "POST", "/api/v1/verbuende", `{"name":"Aus der CMDB"}`); c != 201 {
		t.Fatalf("Editor-Token: %d %s", c, b)
	}
	// It cannot create restricted Verbünde (it would have to list itself).
	if c, _ := do(t, ts, editor.Token, "POST", "/api/v1/verbuende", `{"name":"Geheim","zugriffBeschraenkt":true}`); c != 422 {
		t.Errorf("Token legt eingeschränkten Verbund an: %d", c)
	}
	if c, _ := do(t, ts, editor.Token, "POST", "/api/v1/verbuende/aus-vorlage", `{"mitgeliefert":"beispiel-handwerk"}`); c != 403 {
		t.Errorf("Token legt Verbund aus Vorlage an: %d", c)
	}
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM verbund_berechtigung WHERE username LIKE '#%'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("Token in Zugriffslisten: %d %v", n, err)
	}
	var akteur string
	if err := admin.QueryRow(ctx, `SELECT actor_name FROM change_event WHERE entity_type = 'informationsverbund' ORDER BY id DESC LIMIT 1`).Scan(&akteur); err != nil || akteur != "API-Token „Sync“" {
		t.Errorf("Akteur: %q %v", akteur, err)
	}

	// Revoked and expired tokens stop working; the last use is not logged.
	if _, err := admin.Exec(ctx, `SELECT set_config('app.actor_sub', 'test', false)`); err != nil {
		t.Fatal(err)
	}
	var vorher int
	_ = admin.QueryRow(ctx, `SELECT count(*) FROM change_event WHERE entity_type = 'api_token'`).Scan(&vorher)
	if c, _ := do(t, ts, "carol", "DELETE", "/api/v1/api-token/"+leser.ID.String(), ""); c != 404 {
		t.Errorf("anderer Mandant widerruft: %d", c)
	}
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/api-token/"+leser.ID.String(), ""); c != 204 {
		t.Errorf("widerrufen: %d", c)
	}
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/api-token/"+leser.ID.String(), ""); c != 404 {
		t.Errorf("doppelt widerrufen: %d", c)
	}
	if c, _ := do(t, ts, leser.Token, "GET", "/api/v1/verbuende", ""); c != 401 {
		t.Errorf("widerrufener Token: %d", c)
	}
	var nachher int
	_ = admin.QueryRow(ctx, `SELECT count(*) FROM change_event WHERE entity_type = 'api_token'`).Scan(&nachher)
	if nachher != vorher+1 {
		t.Errorf("Änderungsprotokoll: %d → %d", vorher, nachher)
	}
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM change_event WHERE entity_type = 'api_token' AND (after ? 'token_sha256' OR before ? 'token_sha256')`).Scan(&n); err != nil || n != 0 {
		t.Errorf("Prüfsumme im Änderungsprotokoll: %d %v", n, err)
	}
	if _, err := admin.Exec(ctx, `UPDATE api_token SET gueltig_bis = now() - interval '1 second' WHERE id = '`+editor.ID.String()+`'`); err != nil {
		t.Fatal(err)
	}
	if c, _ := do(t, ts, editor.Token, "GET", "/api/v1/verbuende", ""); c != 401 {
		t.Errorf("abgelaufener Token: %d", c)
	}
	if c, _ := do(t, ts, apiTokenPraefix+strings.Repeat("A", 43), "GET", "/api/v1/verbuende", ""); c != 401 {
		t.Errorf("unbekannter Token: %d", c)
	}

	// The runtime role can only revoke.
	app, err := pgx.Connect(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close(ctx)
	if _, err := app.Exec(ctx, `SELECT set_config('app.tenant_id', 'acme', false), set_config('app.actor_sub', 'x', false)`); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{`UPDATE api_token SET rolle = 'editor'`, `UPDATE api_token SET gueltig_bis = now() + interval '1 day'`,
		`INSERT INTO api_token (tenant_id, name, anzeige, rolle, gueltig_bis, created_by, created_at) VALUES ('acme', 'x', 'x', 'reader', now() + interval '50 years', 'x', now() + interval '50 years')`,
		`UPDATE api_token_pruefsumme SET token_sha256 = token_sha256`,
		`UPDATE api_token SET widerrufen_am = NULL, widerrufen_von = ''`, `UPDATE api_token SET widerrufen_von = 'x' WHERE widerrufen_am IS NOT NULL`, `DELETE FROM api_token`} {
		if _, err := app.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), "revoked tokens cannot be changed") && !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%s: %v", sql, err)
		}
	}

	// Repeated failed attempts from one address are refused before the
	// lookup (last: the limit also hits valid tokens from that address).
	gesperrt := false
	for range apiTokenFehlversuche + 2 {
		if c, _ := do(t, ts, apiTokenPraefix+strings.Repeat("B", 43), "GET", "/api/v1/verbuende", ""); c == 429 {
			gesperrt = true
			break
		}
	}
	if !gesperrt {
		t.Errorf("keine Sperre nach %d Fehlversuchen", apiTokenFehlversuche)
	}
}
