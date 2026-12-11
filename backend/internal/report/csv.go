package report

import (
	"encoding/csv"
	"io"
	"strings"
)

// CSV writes the selected table for German Excel: UTF-8 with BOM and ';'.
// Cells starting with = + - @ (or tab/CR) are prefixed with an apostrophe
// to prevent formula injection (CSV injection, OWASP).
func CSV(w io.Writer, d *Dokument) error {
	tabs := d.Tabellen()
	if len(tabs) == 0 {
		_, err := io.WriteString(w, "\xEF\xBB\xBF")
		return err
	}
	t := tabs[0]
	if d.CSVTabelle >= 0 && d.CSVTabelle < len(tabs) {
		t = tabs[d.CSVTabelle]
	}
	if _, err := io.WriteString(w, "\xEF\xBB\xBF"); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	if err := cw.Write(t.Spalten); err != nil {
		return err
	}
	for _, z := range t.Zeilen {
		row := make([]string, len(z))
		for i, c := range z {
			row[i] = EntschaerfeFormel(c.Text)
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// EntschaerfeFormel neutralizes spreadsheet formulas in untrusted text.
func EntschaerfeFormel(s string) string {
	if s == "" {
		return s
	}
	if strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
