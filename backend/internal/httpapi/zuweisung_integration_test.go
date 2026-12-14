package httpapi

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

func TestZuweisung(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	// People become known when they sign in.
	for _, u := range []string{"alice", "eve", "bob", "carol"} {
		do(t, ts, u, "GET", "/api/v1/me", "")
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/benutzer", "")
	bs := mustJSON[[]Benutzer](t, code, 200, body)
	rechte := map[string]bool{}
	for _, b := range bs {
		rechte[b.Username] = b.Bearbeiten
	}
	if len(bs) != 3 || !rechte["eve"] || rechte["bob"] {
		t.Fatalf("benutzer: %+v", bs)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	e := mustJSON[ModellierungResponse](t, code, 200, body).Ziele[0].Eintraege
	a1, a2 := e[0].AnforderungID.String(), e[1].AnforderungID.String()
	zuweisen := func(token, wem string, ids ...string) (int, string) {
		ein := ""
		for i, id := range ids {
			if i > 0 {
				ein += ","
			}
			ein += `{"anforderungId":"` + id + `"}`
		}
		c, b := do(t, ts, token, "POST", "/api/v1/verbuende/"+vid+"/umsetzung/zuweisen", `{"benutzer":"`+wem+`","eintraege":[`+ein+`]}`)
		return c, string(b)
	}
	if c, b := zuweisen("alice", "bob", a1); c != 422 {
		t.Errorf("assign to reader: %d %s", c, b)
	}
	if c, b := zuweisen("alice", "carol", a1); c != 422 {
		t.Errorf("assign to other tenant: %d %s", c, b)
	}
	if c, _ := zuweisen("bob", "eve", a1); c != 403 {
		t.Errorf("reader assigns: %d", c)
	}
	if c, b := zuweisen("alice", "eve", a1, a2); c != 200 {
		t.Fatalf("assign: %d %s", c, b)
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/aufgaben", "")
	if as := mustJSON[[]Aufgabe](t, code, 200, body); len(as) != 2 || as[0].Verbund != "Werk" {
		t.Fatalf("aufgaben: %+v", as)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	if u := mustJSON[ModellierungResponse](t, code, 200, body).Umsetzung["verbund:"+a1]; u.ZugewiesenAn != "eve" {
		t.Errorf("modellierung: %+v", u)
	}
	// Eve documents the implementation; done items leave her list.
	u := mustJSON[ModellierungResponse](t, code, 200, body).Umsetzung["verbund:"+a1]
	if c, b := do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+a1+`","status":"ja","beschreibung":"umgesetzt durch Eve","version":`+itoa(int(u.Version))+`}`); c != 200 {
		t.Fatalf("document: %d %s", c, b)
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/aufgaben", "")
	if as := mustJSON[[]Aufgabe](t, code, 200, body); len(as) != 1 {
		t.Errorf("after documenting: %d", len(as))
	}
	// The assignment survives documenting; it can be removed again.
	if c, _ := zuweisen("alice", "", a2); c != 200 {
		t.Errorf("unassign: %d", c)
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/aufgaben", "")
	if as := mustJSON[[]Aufgabe](t, code, 200, body); len(as) != 0 {
		t.Errorf("after unassign: %d", len(as))
	}
	if c, b := do(t, ts, "carol", "GET", "/api/v1/aufgaben", ""); c != 200 || strings.TrimSpace(string(b)) != "[]" {
		t.Errorf("other tenant: %d %s", c, b)
	}
}

// Personal settings belong to the caller only.
func TestEinstellungen(t *testing.T) {
	ts, _ := newDBServer(t)
	if c, b := do(t, ts, "eve", "GET", "/api/v1/me/einstellungen", ""); c != 200 || strings.TrimSpace(string(b)) != "{}" {
		t.Fatalf("empty: %d %s", c, b)
	}
	if c, b := do(t, ts, "eve", "PUT", "/api/v1/me/einstellungen", `{"cockpit":{"bloecke":[{"id":"faellig","sichtbar":false}]}}`); c != 200 {
		t.Fatalf("put: %d %s", c, b)
	}
	if c, _ := do(t, ts, "eve", "PUT", "/api/v1/me/einstellungen", `[1,2]`); c != 400 {
		t.Errorf("array accepted: %d", c)
	}
	if c, _ := do(t, ts, "eve", "PUT", "/api/v1/me/einstellungen", `{"x":"`+strings.Repeat("a", 20000)+`"}`); c != 400 {
		t.Errorf("oversized accepted: %d", c)
	}
	_, b := do(t, ts, "eve", "GET", "/api/v1/me/einstellungen", "")
	if !strings.Contains(string(b), "faellig") {
		t.Errorf("not stored: %s", b)
	}
	for _, u := range []string{"alice", "carol"} {
		if _, b := do(t, ts, u, "GET", "/api/v1/me/einstellungen", ""); strings.Contains(string(b), "faellig") {
			t.Errorf("%s sees eve's settings", u)
		}
	}
}
