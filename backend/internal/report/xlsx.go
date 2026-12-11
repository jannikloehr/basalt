package report

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

// XLSX writes an overview sheet plus one sheet per table, with frozen header,
// autofilter and traffic-light colors.
func XLSX(w io.Writer, d *Dokument) error {
	f := excelize.NewFile()
	defer f.Close()

	head, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{d.Branding.farbe()}},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
	})
	if err != nil {
		return err
	}
	wrap, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Vertical: "top", WrapText: true}})
	title, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 16, Color: d.Branding.farbe()}})
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	tones := map[Ton]int{}
	for _, t := range []Ton{TonGruen, TonGelb, TonOrange, TonRot, TonBlau, TonGrau} {
		hell, kraeftig := t.Hex()
		id, err := f.NewStyle(&excelize.Style{
			Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{hell}},
			Font:      &excelize.Font{Color: kraeftig, Bold: true},
			Alignment: &excelize.Alignment{Vertical: "top", WrapText: true},
		})
		if err != nil {
			return err
		}
		tones[t] = id
	}

	// Overview sheet.
	const ov = "Übersicht"
	f.SetSheetName("Sheet1", ov)
	row := 1
	set := func(vals ...any) {
		for i, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(i+1, row)
			if s, ok := v.(string); ok {
				v = EntschaerfeFormel(s)
			}
			_ = f.SetCellValue(ov, cell, v)
		}
		row++
	}
	if len(d.Branding.Logo) > 0 {
		ext := ".png"
		if d.Branding.LogoMime == "image/jpeg" {
			ext = ".jpg"
		}
		_ = f.AddPictureFromBytes(ov, "D1", &excelize.Picture{
			Extension: ext, File: d.Branding.Logo,
			Format: &excelize.GraphicOptions{AutoFit: false, ScaleX: 0.4, ScaleY: 0.4, LockAspectRatio: true},
		})
	}
	set(strings.TrimSpace(d.Kennung + " " + d.Titel))
	_ = f.SetCellStyle(ov, "A1", "A1", title)
	set("Informationsverbund", d.Verbund)
	if d.Branding.Organisation != "" {
		set("Organisation", d.Branding.Organisation)
	}
	set("Erstellt", d.Erstellt.Format("02.01.2006 15:04"), d.ErstelltVon)
	if d.Branding.Einstufung != "" {
		set("Einstufung", d.Branding.Einstufung)
	}
	row++
	for _, a := range d.Abschnitte {
		if len(a.Kennzahlen) == 0 && len(a.Balken) == 0 {
			continue
		}
		set(a.Titel)
		cell, _ := excelize.CoordinatesToCellName(1, row-1)
		_ = f.SetCellStyle(ov, cell, cell, bold)
		for _, k := range a.Kennzahlen {
			set(k.Titel, k.Wert, k.Hinweis)
		}
		for _, b := range a.Balken {
			set(b.Titel, b.Text)
		}
		row++
	}
	_ = f.SetColWidth(ov, "A", "A", 34)
	_ = f.SetColWidth(ov, "B", "C", 28)

	used := map[string]bool{ov: true}
	for _, t := range d.Tabellen() {
		name := sheetName(firstNonEmpty(t.BlattName, t.Titel), used)
		if _, err := f.NewSheet(name); err != nil {
			return err
		}
		hdr := make([]any, len(t.Spalten))
		for i, s := range t.Spalten {
			hdr[i] = s
		}
		_ = f.SetSheetRow(name, "A1", &hdr)
		last, _ := excelize.CoordinatesToCellName(max(len(t.Spalten), 1), 1)
		_ = f.SetCellStyle(name, "A1", last, head)
		for r, z := range t.Zeilen {
			for c, cell := range z {
				ref, _ := excelize.CoordinatesToCellName(c+1, r+2)
				_ = f.SetCellValue(name, ref, EntschaerfeFormel(cell.Text))
				style := wrap
				if id, ok := tones[cell.Ton]; ok {
					style = id
				}
				_ = f.SetCellStyle(name, ref, ref, style)
			}
		}
		for c := range t.Spalten {
			col, _ := excelize.ColumnNumberToName(c + 1)
			_ = f.SetColWidth(name, col, col, colWidth(t, c))
		}
		_ = f.SetPanes(name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
		if len(t.Zeilen) > 0 {
			end, _ := excelize.CoordinatesToCellName(len(t.Spalten), len(t.Zeilen)+1)
			_ = f.AutoFilter(name, "A1:"+end, nil)
		}
	}
	f.SetActiveSheet(0)
	_ = f.SetDocProps(&excelize.DocProperties{Title: d.Titel, Creator: "Basalt", Subject: d.Verbund})
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return err
	}
	_, err = w.Write(buf.Bytes())
	return err
}

func colWidth(t Tabelle, c int) float64 {
	if c < len(t.Breiten) && len(t.Breiten) == len(t.Spalten) {
		sum := 0
		for _, b := range t.Breiten {
			sum += b
		}
		if sum > 0 {
			return max(8, min(80, float64(t.Breiten[c])*140/float64(sum)))
		}
	}
	longest := utf8.RuneCountInString(t.Spalten[c])
	for _, z := range t.Zeilen {
		if c < len(z) {
			longest = max(longest, min(60, utf8.RuneCountInString(z[c].Text)))
		}
	}
	return float64(max(8, longest+2))
}

// sheetName makes a valid, unique worksheet name (max. 31 chars, no []:*?/\).
func sheetName(s string, used map[string]bool) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return '-'
		}
		return r
	}, s)
	if s == "" {
		s = "Tabelle"
	}
	base := truncateRunes(s, 31)
	name := base
	for i := 2; used[name]; i++ {
		suffix := fmt.Sprintf(" (%d)", i)
		name = truncateRunes(base, 31-len(suffix)) + suffix
	}
	used[name] = true
	return name
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
