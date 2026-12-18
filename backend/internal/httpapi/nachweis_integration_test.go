package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

func uploadNachweisTest(t *testing.T, ts *httptest.Server, token, vid, aid, name string, data []byte) (int, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("anforderungId", aid)
	_ = mw.WriteField("beschreibung", "Richtlinie, Stand 2026")
	fw, _ := mw.CreateFormFile("datei", name)
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/verbuende/"+vid+"/nachweise", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}

func TestNachweise(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Belege"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	aid := mustJSON[ModellierungResponse](t, code, 200, body).Ziele[0].Eintraege[0].AnforderungID.String()

	pdf := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")
	c, raw := uploadNachweisTest(t, ts, "alice", vid, aid, "../../Richtlinie.pdf", pdf)
	if c != 201 {
		t.Fatalf("upload: %d %s", c, raw)
	}
	n := mustJSON[Nachweis](t, c, 201, []byte(raw))
	if n.Dateiname != "Richtlinie.pdf" || n.Mime != "application/pdf" || n.Groesse != int32(len(pdf)) {
		t.Errorf("nachweis: %+v", n)
	}
	// Disguised or unsupported content is refused; readers cannot upload.
	if c, raw := uploadNachweisTest(t, ts, "alice", vid, aid, "x.pdf", []byte("<html><script>alert(1)</script></html>")); c != 415 {
		t.Errorf("html as pdf: %d %s", c, raw)
	}
	if c, _ := uploadNachweisTest(t, ts, "alice", vid, aid, "tool.exe", []byte("MZ\x90\x00\x03")); c != 415 {
		t.Errorf("exe: %d", c)
	}
	if c, _ := uploadNachweisTest(t, ts, "bob", vid, aid, "a.pdf", pdf); c != 403 {
		t.Errorf("reader upload: %d", c)
	}

	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/nachweise?anforderung="+aid, "")
	if l := mustJSON[[]Nachweis](t, code, 200, body); len(l) != 1 {
		t.Fatalf("list: %d", len(l))
	}
	req, _ := http.NewRequest("GET", ts.URL+"/api/v1/nachweise/"+n.ID.String()+"/datei", nil)
	req.Header.Set("Authorization", "Bearer bob")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	res.Body.Close()
	sum := sha256.Sum256(got)
	if res.StatusCode != 200 || !bytes.Equal(got, pdf) || hex.EncodeToString(sum[:]) != n.SHA256 ||
		!strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") || res.Header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("download: %d %v", res.StatusCode, res.Header)
	}
	// Other tenant: invisible.
	if c, _ := do(t, ts, "carol", "GET", "/api/v1/nachweise/"+n.ID.String()+"/datei", ""); c != 404 {
		t.Errorf("cross-tenant download: %d", c)
	}
	if c, _ := do(t, ts, "carol", "DELETE", "/api/v1/nachweise/"+n.ID.String(), ""); c != 404 {
		t.Errorf("cross-tenant delete: %d", c)
	}
	// Audit records metadata, not the content.
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?entityType=nachweis", "")
	if ev := mustJSON[[]ChangeEvent](t, code, 200, body); len(ev) != 1 || strings.Contains(string(body), "PDF-1.4") {
		t.Errorf("audit: %d events", len(ev))
	}
	// Deleting the Verbund removes its evidence as well.
	uploadNachweisTest(t, ts, "alice", vid, aid, "zwei.pdf", pdf)
	if c, b := do(t, ts, "alice", "DELETE", "/api/v1/verbuende/"+vid, ""); c != 204 {
		t.Fatalf("delete verbund: %d %s", c, b)
	}
	if c, _ := do(t, ts, "alice", "GET", "/api/v1/nachweise/"+n.ID.String()+"/datei", ""); c != 404 {
		t.Errorf("evidence survived Verbund deletion: %d", c)
	}
}
