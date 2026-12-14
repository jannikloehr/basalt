package report

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func testLogo(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 120, 40))
	for x := 0; x < 120; x++ {
		for y := 0; y < 40; y++ {
			img.Set(x, y, color.RGBA{48, 68, 175, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func testDoc(t *testing.T) *Dokument {
	return &Dokument{
		Kennung: "A.4", Titel: "IT-Grundschutz-Check", Verbund: "RECPLAST <Zentrale>",
		Erstellt: time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC), ErstelltVon: "Alice",
		Branding: Branding{Organisation: "RECPLAST GmbH", Primaerfarbe: "#123456", Einstufung: "VS-NfD", Logo: testLogo(t), LogoMime: "image/png"},
		Abschnitte: []Abschnitt{
			{Titel: "Zusammenfassung", Absaetze: []string{"Zeile 1\nZeile 2", "<script>alert(1)</script>"},
				Kennzahlen: []Kennzahl{{Titel: "Umsetzungsgrad", Wert: "58 %", Ton: TonGelb}},
				Balken:     []Balken{{Titel: "ARCH", Anteile: []Anteil{{Wert: 40, Ton: TonGruen}, {Wert: 10, Ton: TonRot}}, Text: "40 %"}}},
			{Titel: "Anforderungen", Seitenumbruch: true, Tabellen: []Tabelle{{
				Titel: "Anforderungen", Spalten: []string{"Kennung", "Titel", "Status"}, Breiten: []int{2, 6, 2},
				Zeilen: [][]Zelle{
					{{Text: "ARCH.1.1"}, {Text: "Netzplan & Segmente"}, {Text: "umgesetzt", Ton: TonGruen}},
					{{Text: "=HYPERLINK(\"http://evil\")"}, {Text: "Steuerzeichen \x00\x07 entfernt"}, {Text: "offen", Ton: TonGrau}},
				}}}},
		},
	}
}

func TestCSV(t *testing.T) {
	var b bytes.Buffer
	if err := CSV(&b, testDoc(t)); err != nil {
		t.Fatal(err)
	}
	s := b.String()
	if !strings.HasPrefix(s, "\xEF\xBB\xBF") {
		t.Error("missing UTF-8 BOM")
	}
	if !strings.Contains(s, "Kennung;Titel;Status") || !strings.Contains(s, "ARCH.1.1;Netzplan & Segmente;umgesetzt") {
		t.Errorf("csv content: %q", s)
	}
	if !strings.Contains(s, `"'=HYPERLINK(""http://evil"")"`) {
		t.Errorf("formula not neutralized: %q", s)
	}
}

func TestXLSX(t *testing.T) {
	var b bytes.Buffer
	if err := XLSX(&b, testDoc(t)); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&b)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) != 2 || sheets[0] != "Übersicht" || sheets[1] != "Anforderungen" {
		t.Fatalf("sheets: %v", sheets)
	}
	if v, _ := f.GetCellValue("Anforderungen", "A3"); v != "'=HYPERLINK(\"http://evil\")" {
		t.Errorf("formula cell: %q", v)
	}
	if v, _ := f.GetCellValue("Anforderungen", "C2"); v != "umgesetzt" {
		t.Errorf("C2: %q", v)
	}
	if v, _ := f.GetCellValue("Übersicht", "A1"); v != "A.4 IT-Grundschutz-Check" {
		t.Errorf("title: %q", v)
	}
}

func TestDOCX(t *testing.T) {
	var b bytes.Buffer
	if err := DOCX(&b, testDoc(t)); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, f := range zr.File {
		found[f.Name] = true
		if !strings.HasSuffix(f.Name, ".xml") && !strings.HasSuffix(f.Name, ".rels") {
			continue
		}
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		// Every part must be well-formed XML.
		dec := xml.NewDecoder(bytes.NewReader(data))
		for {
			if _, err := dec.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s is not well-formed: %v", f.Name, err)
			}
		}
		if f.Name == "word/document.xml" {
			s := string(data)
			for _, want := range []string{"A.4 IT-Grundschutz-Check", "RECPLAST &lt;Zentrale&gt;", "Netzplan &amp; Segmente", `w:fill="EEF7F0"`, "<w:tblHeader/>", `<w:br w:type="page"/>`} {
				if !strings.Contains(s, want) {
					t.Errorf("document.xml lacks %q", want)
				}
			}
		}
		if f.Name == "word/header1.xml" && !strings.Contains(string(data), "VS-NfD") {
			t.Error("classification missing in header")
		}
	}
	for _, want := range []string{"[Content_Types].xml", "word/media/logo.png", "word/_rels/header1.xml.rels", "word/styles.xml"} {
		if !found[want] {
			t.Errorf("missing part %s", want)
		}
	}
}

func TestHTMLEscaping(t *testing.T) {
	h, err := HTML(testDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	s := string(h)
	if strings.Contains(s, "<script>") || !strings.Contains(s, "&lt;script&gt;") {
		t.Error("user content not escaped")
	}
	if !strings.Contains(s, "data:image/png;base64,") || !strings.Contains(s, "Zeile 1<br>Zeile 2") {
		t.Error("logo data URI or line breaks missing")
	}
}

// Real PDF rendering if a Gotenberg instance is available (docker compose).
func TestPDFGotenberg(t *testing.T) {
	url := os.Getenv("GRC_TEST_GOTENBERG_URL")
	if url == "" {
		t.Skip("GRC_TEST_GOTENBERG_URL not set")
	}
	var b bytes.Buffer
	if err := (&Gotenberg{URL: url}).PDF(context.Background(), &b, testDoc(t)); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b.Bytes(), []byte("%PDF-")) || b.Len() < 5000 {
		t.Errorf("not a PDF (%d bytes)", b.Len())
	}
	if p := os.Getenv("GRC_TEST_PDF_OUT"); p != "" {
		_ = os.WriteFile(p, b.Bytes(), 0o600)
	}
}

func TestSheetNames(t *testing.T) {
	used := map[string]bool{}
	a := sheetName("Sehr langer Tabellenname mit Sonderzeichen [x]/y", used)
	bName := sheetName("Sehr langer Tabellenname mit Sonderzeichen [x]/y", used)
	if len([]rune(a)) > 31 || len([]rune(bName)) > 31 || a == bName || strings.ContainsAny(a, "[]/") {
		t.Errorf("sheet names: %q %q", a, bName)
	}
}
