package catalog

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseCSV(t *testing.T) {
	csv := "\xEF\xBB\xBFBaustein;Baustein-Titel;Kennung;Titel;Text;Modalverb;Niveau;Zielobjekte;Gefährdungen;Grundwerte\n" +
		"AIC4-SR;Security & Robustness;SR-01;Risikoanalyse;Text;MUSS;B;Anwendung;G0.14, g 0.029;C,I\n" +
		"AIC4-SR;;SR-02;Adversarial;Text;kann;hoch;;Eigene Gefährdung KI-01;A\n" +
		";;;;\n" +
		"AIC4-SR;;SR-01;Doppelt;;;;;;\n" +
		";;X-1;Ohne Baustein;;FOO;;;;\n"
	res, err := ParseCSV(strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	c := res.Catalog
	if c.Requirements != 3 || len(c.Groups) != 2 || c.Groups[0].Titel != "Security & Robustness" {
		t.Fatalf("catalog: %+v", c)
	}
	r := c.Groups[0].Controls[0]
	if r.Modalverb != "MUSS" || r.Sicherheitsniveau != "basis" || len(r.Gefaehrdungen) != 2 || r.Gefaehrdungen[1] != "G 0.29" ||
		r.Relevanz["vertraulichkeit"] != 1 || r.ZielobjektKategorien[0] != "Anwendung" {
		t.Errorf("req: %+v", r)
	}
	r2 := c.Groups[0].Controls[1]
	if r2.Modalverb != "KANN" || r2.Sicherheitsniveau != "erhöht" || r2.Gefaehrdungen[0] != "Eigene Gefährdung KI-01" {
		t.Errorf("req2: %+v", r2)
	}
	if len(res.Warnungen) != 2 {
		t.Errorf("warnings: %v", res.Warnungen)
	}
}

func TestVorlageRoundTrip(t *testing.T) {
	var b bytes.Buffer
	if err := Vorlage(&b); err != nil {
		t.Fatal(err)
	}
	res, err := ParseXLSX(&b)
	if err != nil {
		t.Fatal(err)
	}
	if res.Catalog.Requirements != 3 || len(res.Catalog.Groups) != 1 || res.Catalog.Groups[0].Titel != "Betrieb von KI-Assistenzsystemen" {
		t.Fatalf("template: %+v %v", res.Catalog, res.Warnungen)
	}
}

func TestParseMissingColumns(t *testing.T) {
	if _, err := ParseCSV(strings.NewReader("Titel;Text\na;b\n")); err != ErrKeineKennung {
		t.Errorf("err: %v", err)
	}
}

func TestKuerzel(t *testing.T) {
	if k := Kuerzel("AIC4 (2021)"); k != "AIC4-2021" {
		t.Errorf("kuerzel: %s", k)
	}
}

func TestParseVDAISAHeader(t *testing.T) {
	csv := "Chapter;Control number;Control question;Objective;Requirements (must);Requirements (should)\n" +
		"1;1.1.1;To what extent are information security policies available?;Ziel;Muss-Text;Sollte-Text\n"
	res, err := ParseCSV(strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	r := res.Catalog.Groups[0].Controls[0]
	if r.Kennung != "1.1.1" || r.Titel == "" || r.Erlaeuterung != "Sollte-Text" {
		t.Errorf("isa: %+v", r)
	}
}

// Real VDA ISA file (licensed, not in the repository).
func TestParseISAReal(t *testing.T) {
	dir := os.Getenv("GRC_SAMPLES_DIR")
	if dir == "" {
		t.Skip("GRC_SAMPLES_DIR not set")
	}
	f, err := os.Open(filepath.Join(dir, "tisax", "ISA2027_1_DE.xlsx"))
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	res, err := ParseXLSX(f)
	if err != nil {
		t.Fatal(err)
	}
	k, c := 0, 0
	var walk func(gs []*Group)
	walk = func(gs []*Group) {
		for _, g := range gs {
			k++
			c += len(g.Controls)
			walk(g.Groups)
		}
	}
	walk(res.Catalog.Groups)
	r := res.Catalog.Groups[0].Groups[0].Controls[0]
	t.Logf("%d Gruppen (%d Kapitel), %d Kontrollen, %d Anforderungen gesamt; erste: %s %q, %d Unteranforderungen; Warnungen %v",
		k, len(res.Catalog.Groups), c, res.Catalog.Requirements, r.Kennung, r.Titel, len(r.Children), res.Warnungen)
	if c < 50 {
		t.Error("too few controls")
	}
}
