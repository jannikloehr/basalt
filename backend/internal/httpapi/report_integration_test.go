package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
	"github.com/jannikloehr/basalt/backend/internal/report"
)

var kennungText = regexp.MustCompile(`^(G \d+\.\d+|[A-Z]{1,5}-\d{3}|[A-Z]{2,5})( |$)`)

func TestReportsUndBranding(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"RECPLAST","beschreibung":"Zentrale"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(typ, name string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp, app, srv := mk("geschaeftsprozess", "Auftrag"), mk("anwendung", "=cmd|' /C calc'!A0"), mk("it_system", "Server")
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+gp+`","zielId":"`+app+`","typ":"nutzt"}`)
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/beziehungen", `{"quelleId":"`+app+`","zielId":"`+srv+`","typ":"laeuft_auf"}`)
	do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+gp+"/schutzbedarf", `{"grundwert":"vertraulichkeit","methode":"manuell","wert":3,"begruendung":"Kundendaten"}`)
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	for _, z := range m.Ziele {
		if z.ZielobjektID != nil && z.ZielobjektID.String() == srv {
			do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/umsetzung",
				`{"zielobjektId":"`+srv+`","anforderungId":"`+z.Eintraege[0].AnforderungID.String()+`","status":"nein","verantwortlich":"IT","termin":"2020-01-01"}`)
		}
	}

	// Branding with a real PNG logo; a fake "PNG" is rejected.
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	logo := base64.StdEncoding.EncodeToString(pngBuf.Bytes())
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/branding", `{"organisation":"RECPLAST GmbH","primaerfarbe":"#0A7E3B","fusszeile":"Vertraulich","einstufung":"VS-NfD","logo":"data:image/png;base64,`+logo+`"}`); c != 200 {
		t.Fatalf("branding: %d %s", c, b)
	}
	fake := base64.StdEncoding.EncodeToString([]byte("<svg onload=alert(1)>"))
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/branding", `{"primaerfarbe":"#000000","logo":"`+fake+`"}`); c != 422 {
		t.Errorf("fake logo accepted: %d", c)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/branding", `{"primaerfarbe":"red"}`); c != 422 {
		t.Errorf("invalid color accepted: %d", c)
	}
	if c, _ := do(t, ts, "bob", "PUT", "/api/v1/branding", `{"primaerfarbe":"#000000"}`); c != 403 {
		t.Errorf("reader changed branding: %d", c)
	}

	get := func(token, typ, format string) (*http.Response, []byte) {
		t.Helper()
		req, _ := http.NewRequest("GET", ts.URL+"/api/v1/verbuende/"+vid+"/reports/"+typ+"?format="+format, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res, b
	}
	formats := []string{"docx", "xlsx", "csv"}
	// Only the reports available for the catalogs of the Verbund are offered;
	// the others are refused.
	type angebot struct{ Key string }
	_, lb := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports", "")
	verfuegbar := mustJSON[[]angebot](t, 200, 200, lb)
	for _, x := range verfuegbar {
		if x.Key == "soa" || x.Key == "tisax" {
			t.Errorf("report %s offered without catalog", x.Key)
		}
	}
	if res, _ := get("bob", "soa", "csv"); res.StatusCode != 409 {
		t.Errorf("soa without ISO catalog: %d", res.StatusCode)
	}
	for _, typ := range verfuegbar {
		for _, f := range formats {
			res, b := get("bob", typ.Key, f)
			if res.StatusCode != 200 || len(b) < 50 {
				t.Errorf("%s.%s: %d (%d bytes) %s", typ.Key, f, res.StatusCode, len(b), b[:min(len(b), 200)])
				continue
			}
			if !strings.Contains(res.Header.Get("Content-Disposition"), "attachment") || res.Header.Get("Content-Type") != reportFormate[f] {
				t.Errorf("%s.%s headers: %v", typ.Key, f, res.Header)
			}
		}
	}
	// English: every heading, column head and key figure label is translated
	// (cells may hold catalog content and names, which stay as they are).
	var mu sync.Mutex
	unuebersetzt := map[string]bool{}
	reportFehlt = func(s string, struktur bool) {
		// IDs with names (threats "G 0.1", catalog chapters, target objects)
		// are data.
		if struktur && strings.ContainsFunc(s, unicode.IsLetter) && !kennungText.MatchString(s) {
			mu.Lock()
			unuebersetzt[s] = true
			mu.Unlock()
		}
	}
	t.Cleanup(func() { reportFehlt = nil })
	for _, typ := range verfuegbar {
		req, _ := http.NewRequest("GET", ts.URL+"/api/v1/verbuende/"+vid+"/reports/"+typ.Key+"?format=docx&sprache=en", nil)
		req.Header.Set("Authorization", "Bearer bob")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Errorf("%s en: %d", typ.Key, res.StatusCode)
			continue
		}
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		f, err := zr.Open("word/document.xml")
		if err != nil {
			t.Fatal(err)
		}
		doc, _ := io.ReadAll(f)
		f.Close()
		if !strings.Contains(string(doc), "Information domain") || strings.Contains(string(doc), "Erstellt am") {
			t.Errorf("%s en: frame not English", typ.Key)
		}
	}
	reportFehlt = nil
	for s := range unuebersetzt {
		t.Errorf("not translated: %q", s)
	}

	// The malicious object name must be neutralized in CSV exports.
	_, csvBody := get("bob", "strukturanalyse", "csv")
	if !strings.Contains(string(csvBody), "'=cmd") {
		t.Errorf("formula not neutralized in CSV: %s", csvBody)
	}
	// Realisierungsplan lists the overdue item.
	_, rp := get("bob", "realisierungsplan", "csv")
	if !strings.Contains(string(rp), "2020-01-01") {
		t.Errorf("realisierungsplan misses overdue item: %s", rp)
	}
	if res, _ := get("bob", "check", "pdf"); res.StatusCode != 501 {
		t.Errorf("pdf without gotenberg: %d", res.StatusCode)
	}
	if res, _ := get("bob", "unbekannt", "csv"); res.StatusCode != 404 {
		t.Errorf("unknown report: %d", res.StatusCode)
	}
	if res, _ := get("carol", "check", "csv"); res.StatusCode != 404 {
		t.Errorf("cross-tenant report: %d", res.StatusCode)
	}

	// Real PDF if Gotenberg is available.
	if u := os.Getenv("GRC_TEST_GOTENBERG_URL"); u != "" {
		pdfSrv := newDBServerWithPDF(t, tdb, u)
		req, _ := http.NewRequest("GET", pdfSrv.URL+"/api/v1/verbuende/"+vid+"/reports/management?format=pdf", nil)
		req.Header.Set("Authorization", "Bearer alice")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || !bytes.HasPrefix(b, []byte("%PDF-")) {
			t.Errorf("pdf: %d %q", res.StatusCode, b[:min(len(b), 100)])
		}
		if p := os.Getenv("GRC_TEST_PDF_OUT"); p != "" {
			_ = os.WriteFile(p, b, 0o600)
		}
	}
	_ = report.TonRot
}

// englischPruefen fetches a report in English and fails for every heading,
// column head or key figure label without translation.
// daten lists names from the test data that appear in headings.
func englischPruefen(t *testing.T, ts *httptest.Server, token, pfad string, daten ...string) {
	t.Helper()
	var mu sync.Mutex
	var fehlt []string
	reportFehlt = func(s string, struktur bool) {
		if struktur && strings.ContainsFunc(s, unicode.IsLetter) && !kennungText.MatchString(s) && !slices.Contains(daten, s) {
			mu.Lock()
			fehlt = append(fehlt, s)
			mu.Unlock()
		}
	}
	defer func() { reportFehlt = nil }()
	sep := "?"
	if strings.Contains(pfad, "?") {
		sep = "&"
	}
	if c, b := do(t, ts, token, "GET", pfad+sep+"sprache=en", ""); c != 200 {
		t.Errorf("%s en: %d %s", pfad, c, b[:min(len(b), 200)])
	}
	for _, s := range fehlt {
		t.Errorf("%s: not translated: %q", pfad, s)
	}
}
