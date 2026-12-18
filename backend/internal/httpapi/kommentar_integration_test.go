package httpapi

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// Comments on a requirement: questions with mentions, replies, resolving,
// open counts, tenant isolation and who may write or delete.
func TestKommentare(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"alice", "eve", "uta"} {
		do(t, ts, u, "GET", "/api/v1/me", "")
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	aid := mustJSON[ModellierungResponse](t, code, 200, body).Ziele[0].Eintraege[0].AnforderungID.String()
	base := "/api/v1/verbuende/" + vid + "/kommentare"

	// The auditor asks the editor; unknown names are not stored as mentions.
	code, body = do(t, ts, "uta", "POST", base, `{"objekt":"umsetzung","anforderungId":"`+aid+`","text":"@eve Wo liegt der Nachweis? cc @niemand"}`)
	k := mustJSON[KommentarDTO](t, code, 201, body)
	if len(k.Erwaehnt) != 1 || k.Erwaehnt[0] != "eve" || k.AutorName != "Uta Auditorin" {
		t.Fatalf("comment: %+v", k)
	}
	if c, _ := do(t, ts, "bob", "POST", base, `{"objekt":"verbund","text":"x"}`); c != 403 {
		t.Errorf("reader comments: %d", c)
	}
	if c, _ := do(t, ts, "alice", "POST", base, `{"objekt":"umsetzung","text":"ohne Anforderung"}`); c != 422 {
		t.Errorf("missing target: %d", c)
	}
	if c, _ := do(t, ts, "alice", "POST", base, `{"objekt":"zielobjekt","zielobjektId":"00000000-0000-0000-0000-000000000001","text":"x"}`); c != 422 {
		t.Errorf("foreign target object: %d", c)
	}
	// eve sees the question under her tasks and answers.
	code, body = do(t, ts, "eve", "GET", "/api/v1/rueckfragen", "")
	if rf := mustJSON[[]Rueckfrage](t, code, 200, body); len(rf) != 1 || rf[0].Verbund != "Werk" || rf[0].Kennung == "" {
		t.Fatalf("rueckfragen: %+v", rf)
	}
	code, body = do(t, ts, "eve", "POST", base, `{"antwortAuf":"`+k.ID.String()+`","text":"Im Ordner Richtlinien, hochgeladen."}`)
	antwort := mustJSON[KommentarDTO](t, code, 201, body)
	code, body = do(t, ts, "bob", "GET", base+"?objekt=umsetzung&anforderung="+aid, "")
	if l := mustJSON[[]KommentarDTO](t, code, 200, body); len(l) != 2 || l[1].AntwortAuf == nil || *l[1].AntwortAuf != k.ID {
		t.Fatalf("thread: %+v", l)
	}
	code, body = do(t, ts, "bob", "GET", base+"/offen", "")
	if o := mustJSON[[]OffeneKommentare](t, code, 200, body); len(o) != 1 || o[0].Anzahl != 1 {
		t.Fatalf("offen: %+v", o)
	}
	// Replies cannot be resolved; the root can.
	if c, _ := do(t, ts, "uta", "POST", "/api/v1/kommentare/"+antwort.ID.String()+"/erledigt", `{"erledigt":true}`); c != 404 {
		t.Errorf("resolve reply: %d", c)
	}
	if c, _ := do(t, ts, "uta", "POST", "/api/v1/kommentare/"+k.ID.String()+"/erledigt", `{"erledigt":true}`); c != 200 {
		t.Fatalf("resolve: %d", c)
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/rueckfragen", "")
	if rf := mustJSON[[]Rueckfrage](t, code, 200, body); len(rf) != 0 {
		t.Errorf("resolved question still open: %+v", rf)
	}
	// Other tenant sees nothing and cannot touch it.
	code, body = do(t, ts, "carol", "GET", base+"?objekt=verbund", "")
	if code != 404 {
		t.Errorf("cross tenant list: %d %s", code, body)
	}
	if c, _ := do(t, ts, "carol", "DELETE", "/api/v1/kommentare/"+k.ID.String(), ""); c != 404 {
		t.Errorf("cross tenant delete: %d", c)
	}
	// Only the author (or ISB) deletes.
	if c, _ := do(t, ts, "eve", "DELETE", "/api/v1/kommentare/"+k.ID.String(), ""); c != 403 {
		t.Errorf("foreign delete: %d", c)
	}
	if c, _ := do(t, ts, "eve", "DELETE", "/api/v1/kommentare/"+antwort.ID.String(), ""); c != 204 {
		t.Errorf("own delete: %d", c)
	}
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/kommentare/"+k.ID.String(), ""); c != 204 {
		t.Errorf("isb delete: %d", c)
	}
}
