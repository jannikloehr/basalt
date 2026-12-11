package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"
)

// Several brandings per tenant (e.g. one per client); a Verbund uses its own
// branding, otherwise the default.
func TestBrandings(t *testing.T) {
	ts, _ := newDBServer(t)
	png := "data:image/png;base64," + base64.StdEncoding.EncodeToString(testPNG(t))
	// Legacy endpoint creates the default branding.
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/branding", `{"organisation":"Beratung GmbH","primaerfarbe":"#123456","einstufung":"Intern"}`); c != 200 {
		t.Fatalf("legacy: %d %s", c, b)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/brandings", `{"name":"Kunde A","organisation":"Kunde A AG","primaerfarbe":"#AA0000","einstufung":"Vertraulich","logo":"`+png+`"}`)
	a := mustJSON[BrandingDTO](t, code, 201, body)
	if a.Standard || a.Logo == nil {
		t.Fatalf("kunde a: %+v", a)
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/brandings", `{"name":"Kunde A","primaerfarbe":"#000000"}`); c != 409 {
		t.Errorf("duplicate name: %d", c)
	}
	if c, _ := do(t, ts, "bob", "POST", "/api/v1/brandings", `{"name":"X","primaerfarbe":"#000000"}`); c != 403 {
		t.Errorf("reader creates: %d", c)
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/brandings", "")
	if l := mustJSON[[]BrandingDTO](t, code, 200, body); len(l) != 2 || !l[0].Standard || l[0].Organisation != "Beratung GmbH" {
		t.Fatalf("list: %+v", l)
	}
	// The Verbund of client A uses its branding in reports.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Kunde A – ISMS"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/branding", `{"brandingId":"`+a.ID.String()+`"}`); c != 204 {
		t.Fatalf("assign: %d %s", c, b)
	}
	// The DOCX header carries the client's organisation name.
	_, docx := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid+"/reports/management?format=docx", "")
	if !docxEnthaelt(t, docx, "Kunde A AG") {
		t.Error("report does not use the branding of the Verbund")
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid, "")
	if v := mustJSON[Verbund](t, code, 200, body); v.BrandingID == nil || *v.BrandingID != *a.ID {
		t.Errorf("verbund branding: %+v", v.BrandingID)
	}
	// Other tenant cannot use or see it.
	if c, _ := do(t, ts, "carol", "PUT", "/api/v1/verbuende/"+vid+"/branding", `{"brandingId":"`+a.ID.String()+`"}`); c != 404 {
		t.Errorf("cross tenant: %d", c)
	}
	code, body = do(t, ts, "carol", "GET", "/api/v1/brandings", "")
	if l := mustJSON[[]BrandingDTO](t, code, 200, body); len(l) != 0 {
		t.Errorf("carol sees %d brandings", len(l))
	}
	// Default cannot be deleted; switching the default makes it deletable.
	code, body = do(t, ts, "alice", "GET", "/api/v1/brandings", "")
	std := mustJSON[[]BrandingDTO](t, code, 200, body)[0]
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/brandings/"+std.ID.String(), ""); c != 422 {
		t.Errorf("delete default: %d", c)
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/brandings/"+a.ID.String()+"/standard", ""); c != 204 {
		t.Fatalf("set default: %d", c)
	}
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/brandings/"+std.ID.String(), ""); c != 204 {
		t.Errorf("delete former default: %d", c)
	}
	// Deleting the Verbund branding falls back to the default (no dangling id).
	code, body = do(t, ts, "alice", "POST", "/api/v1/brandings", `{"name":"Kunde B","primaerfarbe":"#00AA00"}`)
	bb := mustJSON[BrandingDTO](t, code, 201, body)
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/branding", `{"brandingId":"`+bb.ID.String()+`"}`)
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/brandings/"+bb.ID.String(), ""); c != 204 {
		t.Fatalf("delete kunde b: %d", c)
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/verbuende/"+vid, "")
	if v := mustJSON[Verbund](t, code, 200, body); v.BrandingID != nil {
		t.Errorf("dangling branding id: %v", v.BrandingID)
	}
	// The audit trail records the logo checksum, not the image.
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit?entityType=branding", "")
	if strings.Contains(string(body), "iVBOR") {
		t.Error("logo bytes in audit trail")
	}
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 64, 32))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// docxEnthaelt reports whether any XML part of a DOCX contains s.
func docxEnthaelt(t *testing.T, docx []byte, s string) bool {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatalf("no docx: %v", err)
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		if strings.Contains(string(b), s) {
			return true
		}
	}
	return false
}
