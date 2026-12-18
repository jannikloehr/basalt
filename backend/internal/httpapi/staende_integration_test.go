package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// Stände: frozen, comparable, downloadable, in the trend of the management
// summary; immutable for the runtime role, not in the change log as a
// whole, gone with the Verbund.
func TestStaende(t *testing.T) {
	ctx := context.Background()
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(ctx, tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	base := "/api/v1/verbuende/" + vid + "/staende"
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"ERP"}`)

	code, body = do(t, ts, "alice", "POST", base, `{"titel":"Stand Zertifizierungsaudit 2027","anlass":"vor dem Audit"}`)
	a := mustJSON[StandDTO](t, code, 201, body)
	if a.Kennzahlen.Zielobjekte != 1 || a.KetteLetzteID == nil || len(a.InhaltSha256) != 64 || a.Kennzahlen.Check.Gesamt == 0 {
		t.Fatalf("Stand: %+v", a)
	}
	if c, _ := do(t, ts, "bob", "POST", base, `{"titel":"x"}`); c != http.StatusForbidden {
		t.Errorf("Leser legt Stand an: %d", c)
	}
	if c, _ := do(t, ts, "alice", "POST", base, `{"titel":""}`); c != 422 {
		t.Errorf("ohne Titel: %d", c)
	}

	// Change something: a new object, one requirement implemented.
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"it_system","name":"Server"}`)
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	anf := mustJSON[ModellierungResponse](t, code, 200, body).Ziele[0].Eintraege[0].AnforderungID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung", `{"anforderungId":"`+anf+`","status":"ja"}`); c != 200 {
		t.Fatalf("umsetzung: %d %s", c, b)
	}

	code, body = do(t, ts, "bob", "GET", base+"/vergleich?von="+a.ID.String()+"&bis=aktuell", "")
	v := mustJSON[StandVergleich](t, code, 200, body)
	if !slices.ContainsFunc(v.ObjekteNeu, func(s string) bool { return strings.Contains(s, "Server") }) || v.Anzahl["umsetzung"] != 1 ||
		v.Umsetzung[0].Nachher != "umgesetzt" || v.Bis.ID != nil || v.Von.Titel != a.Titel {
		t.Errorf("Vergleich mit heute: %s", body)
	}
	if v.Bis.Kennzahlen.Check.Ja != v.Von.Kennzahlen.Check.Ja+1 {
		t.Errorf("Kennzahlen: %+v → %+v", v.Von.Kennzahlen.Check, v.Bis.Kennzahlen.Check)
	}
	if c, _ := do(t, ts, "alice", "GET", base+"/vergleich?von=aktuell&bis="+a.ID.String(), ""); c != 422 {
		t.Errorf("heute als Ausgangsstand: %d", c)
	}
	code, body = do(t, ts, "alice", "POST", base, `{"titel":"Stand nach Umsetzung"}`)
	b := mustJSON[StandDTO](t, code, 201, body)
	code, body = do(t, ts, "alice", "GET", base+"/vergleich?von="+a.ID.String()+"&bis="+b.ID.String(), "")
	if v2 := mustJSON[StandVergleich](t, code, 200, body); v2.Anzahl["umsetzung"] != 1 || v2.Anzahl["objekteNeu"] != 1 || v2.Bis.ID == nil {
		t.Errorf("Vergleich zweier Stände: %s", body)
	}
	code, body = do(t, ts, "alice", "GET", base, "")
	if l := mustJSON[[]StandDTO](t, code, 200, body); len(l) != 2 || l[0].ID != b.ID {
		t.Errorf("Liste: %s", body)
	}

	// The download is the archive as checksummed, importable as a Verbund.
	code, body = do(t, ts, "alice", "GET", base+"/"+a.ID.String()+"/archiv", "")
	if summe := sha256.Sum256(body); code != 200 || hex.EncodeToString(summe[:]) != a.InhaltSha256 {
		t.Errorf("Archiv: %d, Prüfsumme passt nicht", code)
	}
	if !strings.Contains(string(body), `"name":"ERP"`) || strings.Contains(string(body), `"name":"Server"`) {
		t.Errorf("Archiv zeigt nicht den alten Stand")
	}
	if c, _ := do(t, ts, "carol", "GET", base, ""); c == 200 {
		t.Errorf("fremder Mandant sieht Stände")
	}
	if c, _ := do(t, ts, "carol", "GET", base+"/"+a.ID.String()+"/archiv", ""); c == 200 {
		t.Errorf("fremder Mandant lädt Stand")
	}

	// Immutable for the runtime role; the change log holds the metadata
	// (with the checksum), not the content.
	app, err := pgx.Connect(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close(ctx)
	for _, sql := range []string{`UPDATE verbund_stand SET titel = 'x'`, `DELETE FROM verbund_stand`, `DELETE FROM verbund_stand_inhalt`} {
		if _, err := app.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%s: %v", sql, err)
		}
	}
	admin, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	var n, laenge int
	if err := admin.QueryRow(ctx, `SELECT count(*), max(length(after::text)) FROM change_event WHERE entity_type = 'verbund_stand'`).Scan(&n, &laenge); err != nil {
		t.Fatal(err)
	}
	if n != 2 || laenge > 4000 {
		t.Errorf("Änderungsprotokoll: %d Einträge, %d Zeichen", n, laenge)
	}

	// Reports: comparison and trend, in English without German leftovers.
	var mu sync.Mutex
	fehlt := map[string]bool{}
	reportFehlt = func(s string, struktur bool) {
		if struktur && strings.ContainsFunc(s, unicode.IsLetter) && !kennungText.MatchString(s) {
			mu.Lock()
			fehlt[s] = true
			mu.Unlock()
		}
	}
	defer func() { reportFehlt = nil }()
	for _, pfad := range []string{base + "/vergleich/report?format=docx&sprache=en&von=" + a.ID.String(),
		"/api/v1/verbuende/" + vid + "/reports/management?format=docx&sprache=en"} {
		code, body = do(t, ts, "alice", "GET", pfad, "")
		if code != 200 {
			t.Fatalf("%s: %d %s", pfad, code, body)
		}
		if strings.Contains(pfad, "management") && !strings.Contains(docxText(t, body), "Development since the last snapshot") {
			t.Errorf("Management Summary ohne Trend")
		}
	}
	for s := range fehlt {
		t.Errorf("nicht übersetzt: %q", s)
	}
	for _, f := range []string{"pdf", "xlsx", "csv"} {
		if c, _ := do(t, ts, "alice", "GET", base+"/vergleich/report?format="+f+"&von="+a.ID.String()+"&bis="+b.ID.String(), ""); c != 200 && !(f == "pdf" && c == 501) {
			t.Errorf("Vergleich %s: %d", f, c)
		}
	}

	// The delete preview names them; deleting the Verbund removes them.
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/inhalt", "")
	if !strings.Contains(string(body), `"staende":2`) {
		t.Errorf("Löschvorschau: %s", body)
	}
	if c, b := do(t, ts, "alice", "DELETE", "/api/v1/verbuende/"+vid, ""); c != 204 {
		t.Fatalf("Verbund löschen: %d %s", c, b)
	}
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM verbund_stand) + (SELECT count(*) FROM verbund_stand_inhalt)`).Scan(&n); err != nil || n != 0 {
		t.Errorf("Stände nach dem Löschen: %d %v", n, err)
	}
}

func docxText(t *testing.T, b []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := zr.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	x, _ := io.ReadAll(f)
	return string(x)
}
