package httpapi

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// A Verbund moves to a newer version of its catalogue: documentation is
// carried over by requirement identifier, changed requirements are marked
// for review, risk approvals stay, dropped requirements are reported.
func TestKatalogUpdate(t *testing.T) {
	ts, _ := newDBServer(t)
	kopf := "Baustein;Baustein-Titel;Kennung;Titel;Text;Modalverb;Niveau;Zielobjekte;Gefährdungen\n"
	v1 := kopf + "KI;KI-Betrieb;KI-01;Robustheit;Text A;MUSS;basis;;\n" +
		"KI;;KI-02;Tests;Text B;SOLLTE;standard;;\n" +
		"KI;;KI-03;Altlast;Text C;MUSS;basis;;\n"
	v2 := kopf + "KI;KI-Betrieb;KI-01;Robustheit;Text A;MUSS;basis;;\n" +
		"KI;;KI-02;Tests;Text B, verschärft;MUSS;standard;;\n" +
		"KI;;KI-04;Neu;Text D;MUSS;basis;;\n"
	felder := func(v string) map[string]string {
		return map[string]string{"titel": "KI-Katalog", "typ": "aic4", "kuerzel": "KI-KAT", "version": v}
	}
	code, k1, raw := uploadKatalog(t, ts, "alice", "ki.csv", []byte(v1), false, felder("1.0"))
	if code != 200 {
		t.Fatalf("v1: %d %s", code, raw)
	}
	kid := k1.Katalog.ID.String()
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"KI-Plattform","vorgehensweise":"keine","katalogIds":["`+kid+`"]}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge/"+kid+"/anforderungen", "")
	ids := map[string]string{}
	for _, a := range mustJSON[[]AnforderungKurz](t, code, 200, body) {
		ids[a.Kennung] = a.ID.String()
	}
	for _, k := range []string{"KI-01", "KI-02", "KI-03"} {
		if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+ids[k]+`","status":"ja","beschreibung":"umgesetzt `+k+`"}`); c != 200 {
			t.Fatalf("umsetzung %s: %d %s", k, c, b)
		}
	}
	if c, b := uploadNachweisTest(t, ts, "alice", vid, ids["KI-01"], "nachweis.pdf", []byte("%PDF-1.4\n%%EOF\n")); c != 201 {
		t.Fatalf("nachweis: %d %s", c, b)
	}
	// Accepted risk with a measure from the catalogue, approved by alice.
	code, body = do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+vid+"/risiken",
		`{"gefaehrdung":"G 0.1","haeufigkeit":2,"auswirkung":2,"behandlung":"akzeptanz","begruendung":"tragbar","anforderungIds":["`+ids["KI-01"]+`"]}`)
	risk := mustJSON[RisikoDTO](t, code, 200, body)
	code, body = do(t, ts, "alice", "POST", "/api/v1/risiken/"+risk.ID.String()+"/freigabe", `{"entscheidung":"erteilt","kommentar":"ok","version":`+itoa(int(risk.Version))+`}`)
	mustJSON[RisikoDTO](t, code, 200, body)

	// No update yet.
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/katalog-updates", "")
	if u := mustJSON[[]KatalogUpdate](t, code, 200, body); len(u) != 0 {
		t.Fatalf("unexpected update: %+v", u)
	}
	if code, _, raw = uploadKatalog(t, ts, "alice", "ki.csv", []byte(v2), false, felder("2.0")); code != 200 {
		t.Fatalf("v2: %d %s", code, raw)
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/katalog-updates", "")
	ups := mustJSON[[]KatalogUpdate](t, code, 200, body)
	if len(ups) != 1 {
		t.Fatalf("updates: %+v", ups)
	}
	u := ups[0]
	if u.Unveraendert != 1 || u.Geaendert != 1 || u.Hinzu != 1 || u.Entfallen != 1 || u.Uebernommen != 2 ||
		len(u.ZuPruefen) != 1 || u.ZuPruefen[0].Kennung != "KI-02" || len(u.OhneNachfolger) != 1 || u.OhneNachfolger[0].Kennung != "KI-03" {
		t.Fatalf("diff: %+v", u)
	}
	// Other tenants and readers cannot apply it.
	if c, _ := do(t, ts, "bob", "POST", "/api/v1/verbuende/"+vid+"/katalog-updates", `{"altKatalogId":"`+kid+`"}`); c != 403 {
		t.Errorf("reader applies: %d", c)
	}
	if c, _ := do(t, ts, "carol", "POST", "/api/v1/verbuende/"+vid+"/katalog-updates", `{"altKatalogId":"`+kid+`"}`); c != 404 {
		t.Errorf("other tenant applies: %d", c)
	}
	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/katalog-updates", `{"altKatalogId":"`+kid+`"}`); c != 200 {
		t.Fatalf("apply: %d %s", c, b)
	}
	// The Verbund now uses version 2.0 with the documentation carried over.
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	if len(m.Kataloge) != 1 || m.Kataloge[0].Version != "2.0" {
		t.Fatalf("kataloge: %+v", m.Kataloge)
	}
	neu := map[string]UmsetzungDTO{}
	for key, x := range m.Umsetzung {
		an := m.Anforderungen[mustUUID(t, key[strings.Index(key, ":")+1:])]
		neu[an.Kennung] = x
	}
	if neu["KI-01"].Beschreibung != "umgesetzt KI-01" || neu["KI-01"].UpdateHinweis != "" {
		t.Errorf("KI-01: %+v", neu["KI-01"])
	}
	if neu["KI-02"].Status != "ja" || !strings.Contains(neu["KI-02"].UpdateHinweis, "2.0") {
		t.Errorf("KI-02 not marked for review: %+v", neu["KI-02"])
	}
	if _, ok := neu["KI-03"]; ok {
		t.Error("dropped requirement still in the Check")
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/nachweise", "")
	if !strings.Contains(string(body), "nachweis.pdf") || strings.Contains(string(body), ids["KI-01"]) {
		t.Errorf("evidence not moved: %d %s", code, body)
	}
	// The risk refers to the new requirement and keeps its approval.
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/risikoanalyse", "")
	if s := string(body); strings.Contains(s, ids["KI-01"]) || !strings.Contains(s, `"freigabe":"erteilt"`) {
		t.Errorf("risk after update: %s", s)
	}
	// Saving the implementation clears the review mark.
	key := ""
	for k, x := range m.Umsetzung {
		if x.UpdateHinweis != "" {
			key = k
		}
	}
	aid := key[strings.Index(key, ":")+1:]
	code, body = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+aid+`","status":"ja","beschreibung":"geprüft","version":`+itoa(int(m.Umsetzung[key].Version))+`}`)
	if x := mustJSON[UmsetzungDTO](t, code, 200, body); x.UpdateHinweis != "" {
		t.Errorf("review mark not cleared: %+v", x)
	}
	// No further update available.
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/katalog-updates", "")
	if u := mustJSON[[]KatalogUpdate](t, code, 200, body); len(u) != 0 {
		t.Errorf("update still offered: %+v", u)
	}
}

func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatalf("uuid %q: %v", s, err)
	}
	return id
}
