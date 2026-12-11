package catalog

import (
	"bytes"
	"os"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestParseKRT(t *testing.T) {
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "KRT_APP.1.1.xlsx")
	rows := [][]any{
		{"APP.1.1", "Name", "CIA", "G 0.14", "G 0.18", "G 0.28"},
		{"APP.1.1.A1", "ENTFALLEN"},
		{"APP.1.1.A2", "Aktive Inhalte", "IA", "", "X", "x"},
		{"APP.1.1.A3", "Sicheres Öffnen", "", "", "", ""},
	}
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetSheetRow("KRT_APP.1.1.xlsx", cell, &r)
	}
	var b bytes.Buffer
	_ = f.Write(&b)
	k, err := ParseKRT(&b)
	if err != nil {
		t.Fatal(err)
	}
	if g := k.Gefaehrdungen["APP.1.1.A2"]; len(g) != 2 || g[0] != "G 0.18" || g[1] != "G 0.28" {
		t.Errorf("A2: %v", g)
	}
	if _, ok := k.Gefaehrdungen["APP.1.1.A1"]; ok {
		t.Error("ENTFALLEN imported")
	}
	if g, ok := k.Gefaehrdungen["APP.1.1.A3"]; !ok || len(g) != 0 {
		t.Errorf("A3 without threats: %v %v", g, ok)
	}
	if k.Grundwerte["APP.1.1.A2"]["integritaet"] != 1 || k.Grundwerte["APP.1.1.A2"]["vertraulichkeit"] != 0 {
		t.Errorf("cia: %v", k.Grundwerte)
	}
}

// Real BSI file, not part of the repository.
func TestParseKRTReal(t *testing.T) {
	dir := os.Getenv("GRC_SAMPLES_DIR")
	if dir == "" {
		t.Skip("GRC_SAMPLES_DIR not set")
	}
	f, err := os.Open(dir + "/krt/krt2023_Excel.xlsx")
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	k, err := ParseKRT(f)
	if err != nil {
		t.Fatal(err)
	}
	mit := 0
	for _, g := range k.Gefaehrdungen {
		if len(g) > 0 {
			mit++
		}
	}
	t.Logf("%d Bausteine, %d Anforderungen, davon %d mit Gefährdungen, %d mit CIA", k.Bausteine, len(k.Gefaehrdungen), mit, len(k.Grundwerte))
	if k.Bausteine < 100 || mit < 1000 {
		t.Error("unexpectedly few references")
	}
}
