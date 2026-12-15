package catalog

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

// Spreadsheet import of user-defined catalogs ("eigene Bausteine"), e.g.
// AIC4, C5 or measures resulting from a risk analysis. One row per
// requirement; Bausteine are formed by the Baustein column.

// Column keys and the header names accepted for them (lower case).
var spalten = map[string][]string{
	"baustein":      {"baustein", "baustein-kennung", "bausteinkennung", "gruppe", "domäne", "domain", "kapitel", "chapter"},
	"bausteintitel": {"baustein-titel", "bausteintitel", "gruppentitel", "domänentitel", "titel baustein"},
	"kennung":       {"kennung", "id", "anforderung-kennung", "anforderungskennung", "nr", "nr.", "control-id", "kriterium", "control number", "kontrollnummer", "isa id"},
	"titel":         {"titel", "anforderung", "name", "title", "kurztitel", "control question", "kontrollfrage"},
	"text":          {"text", "anforderungstext", "beschreibung", "description", "statement", "inhalt", "requirements (must)", "anforderungen (muss)", "objective", "zielsetzung"},
	"erlaeuterung":  {"erläuterung", "erlaeuterung", "hinweis", "hinweise", "guidance", "umsetzungshinweis", "requirements (should)", "anforderungen (sollte)"},
	"modalverb":     {"modalverb", "verbindlichkeit", "pflicht"},
	"niveau":        {"niveau", "sicherheitsniveau", "stufe", "kategorie", "anforderungskategorie"},
	"zielobjekte":   {"zielobjekte", "zielobjekt", "zielobjekt-kategorien", "zielobjektkategorien", "gilt für", "anwendbar auf"},
	"gefaehrdungen": {"gefährdungen", "gefaehrdungen", "gefährdung", "bedrohungen", "threats", "risiken"},
	"grundwerte":    {"grundwerte", "schutzziele", "cia"},
	"tags":          {"tags", "schlagworte", "stichworte"},
}

var vorlageBeispiel = [][]string{
	{"KI.1", "Betrieb von KI-Assistenzsystemen", "KI.1.A1", "Festlegung zulässiger Einsatzzwecke", "Die zulässigen Einsatzzwecke des KI-Systems MÜSSEN dokumentiert und freigegeben sein.", "", "MUSS", "basis", "Anwendung", "G 0.18, G 0.29", "V, I", "KI"},
	{"KI.1", "", "KI.1.A2", "Schutz vor Prompt-Injection", "Eingaben aus nicht vertrauenswürdigen Quellen SOLLTEN gefiltert und vom Systemkontext getrennt werden.", "Ergebnis der Risikoanalyse vom …", "SOLLTE", "standard", "Anwendung, Webserver", "G 0.28, G 0.46", "V, I", "KI, Risikoanalyse"},
	{"KI.1", "", "KI.1.A3", "Protokollierung von Modellausgaben", "Ausgaben mit Außenwirkung SOLLTEN nachvollziehbar protokolliert werden.", "", "SOLLTE", "erhöht", "", "G 0.27", "I", ""},
}

// Spaltenreihenfolge of the template.
var VorlageSpalten = []struct{ Key, Name, Hinweis string }{
	{"baustein", "Baustein", "Kennung des Bausteins bzw. der Domäne, z. B. AIC4-DQ oder KI.1"},
	{"bausteintitel", "Baustein-Titel", "Titel des Bausteins (einmal je Baustein genügt)"},
	{"kennung", "Kennung", "Eindeutige Kennung der Anforderung (Pflicht), z. B. KI.1.A1"},
	{"titel", "Titel", "Kurztitel der Anforderung (Pflicht)"},
	{"text", "Text", "Anforderungstext"},
	{"erlaeuterung", "Erläuterung", "Umsetzungshinweise"},
	{"modalverb", "Modalverb", "MUSS, SOLLTE oder KANN (Standard: SOLLTE)"},
	{"niveau", "Niveau", "basis, standard oder erhöht bzw. B/S/H (Standard: standard)"},
	{"zielobjekte", "Zielobjekte", "Zielobjekttypen oder -kategorien, z. B. Anwendung, IT-System, Webserver. Leer: Baustein wird wie im Kompendium Zielobjekten zugeordnet"},
	{"gefaehrdungen", "Gefährdungen", "Gefährdungen, die die Anforderung mindert, z. B. G 0.14, G 0.29"},
	{"grundwerte", "Grundwerte", "Betroffene Grundwerte: V, I, A (bzw. C, I, A)"},
	{"tags", "Tags", "Schlagworte, durch Komma getrennt"},
}

const (
	maxZeilen    = 20000
	maxZellRunes = 20000
)

var (
	ErrKeineKennung = errors.New("catalog: Spalte „Kennung“ fehlt")
	ErrKeinTitel    = errors.New("catalog: Spalte „Titel“ fehlt")
	reGef           = regexp.MustCompile(`(?i)^G\s*0\s*\.\s*(\d+)$`)
	reListe         = regexp.MustCompile(`[,;\n]+`)
	reKuerzel       = regexp.MustCompile(`[^A-Za-z0-9_+.-]+`)
)

// TabellenErgebnis is a parsed spreadsheet with row-level warnings.
type TabellenErgebnis struct {
	Catalog   *Catalog
	Warnungen []string
}

// ParseXLSX reads the sheet "Anforderungen" (or the first sheet).
func ParseXLSX(r io.Reader) (*TabellenErgebnis, error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 32 << 20})
	if err != nil {
		return nil, fmt.Errorf("catalog: keine gültige XLSX-Datei: %w", err)
	}
	defer f.Close()
	if res, ok, err := parseISA(f); ok || err != nil {
		return res, err
	}
	sheet := f.GetSheetName(0)
	for _, s := range f.GetSheetList() {
		if strings.EqualFold(s, "Anforderungen") {
			sheet = s
		}
	}
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, err
	}
	res, err := parseZeilen(rows)
	if err != nil {
		return nil, err
	}
	// Optional sheet with the catalog's own threats.
	for _, s := range f.GetSheetList() {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "gefährdungen", "gefaehrdungen", "threats", "bedrohungen":
			rows, err := f.GetRows(s)
			if err != nil {
				return nil, err
			}
			res.Catalog.Gefaehrdungen = parseGefaehrdungen(rows)
		}
	}
	return res, nil
}

// parseGefaehrdungen reads a threat sheet: Kennung, Titel and optional Text.
func parseGefaehrdungen(rows [][]string) []Gefaehrdung {
	if len(rows) < 2 {
		return nil
	}
	col := map[string]int{"kennung": -1, "titel": -1, "text": -1}
	for i, h := range rows[0] {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "kennung", "id", "nr", "nr.", "nummer":
			col["kennung"] = i
		case "titel", "title", "name", "gefährdung", "gefaehrdung", "threat":
			col["titel"] = i
		case "text", "beschreibung", "description", "erläuterung":
			col["text"] = i
		}
	}
	if col["kennung"] < 0 {
		return nil
	}
	get := func(r []string, k string) string {
		if i := col[k]; i >= 0 && i < len(r) {
			return strings.TrimSpace(r[i])
		}
		return ""
	}
	var out []Gefaehrdung
	seen := map[string]bool{}
	for _, r := range rows[1:] {
		k := get(r, "kennung")
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, Gefaehrdung{Kennung: k, Titel: firstNonEmpty(get(r, "titel"), k), Text: get(r, "text")})
	}
	return out
}

// ParseCSV reads CSV with ";" or "," as separator (detected from the header).
func ParseCSV(r io.Reader) (*TabellenErgebnis, error) {
	data, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(data) {
		return nil, errors.New("catalog: CSV muss UTF-8-kodiert sein")
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	cr := csv.NewReader(bytes.NewReader(data))
	cr.Comma = ';'
	if bytes.Count(first, []byte(",")) > bytes.Count(first, []byte(";")) {
		cr.Comma = ','
	}
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("catalog: CSV: %w", err)
	}
	return parseZeilen(rows)
}

func parseZeilen(rows [][]string) (*TabellenErgebnis, error) {
	if len(rows) == 0 {
		return nil, errors.New("catalog: Tabelle ist leer")
	}
	if len(rows) > maxZeilen+1 {
		return nil, fmt.Errorf("catalog: höchstens %d Zeilen", maxZeilen)
	}
	idx := map[string]int{}
	for i, h := range rows[0] {
		h = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\uFEFF")))
		for key, names := range spalten {
			for _, n := range names {
				if h == n {
					if _, dup := idx[key]; !dup {
						idx[key] = i
					}
				}
			}
		}
	}
	if _, ok := idx["kennung"]; !ok {
		return nil, ErrKeineKennung
	}
	if _, ok := idx["titel"]; !ok {
		return nil, ErrKeinTitel
	}
	res := &TabellenErgebnis{Catalog: &Catalog{}, Warnungen: []string{}}
	cell := func(row []string, key string) string {
		i, ok := idx[key]
		if !ok || i >= len(row) {
			return ""
		}
		v := strings.TrimSpace(row[i])
		if utf8.RuneCountInString(v) > maxZellRunes {
			v = string([]rune(v)[:maxZellRunes])
		}
		return v
	}
	gruppen := map[string]*Group{}
	ohne := &Group{Kennung: "ALLGEMEIN", Titel: "Anforderungen ohne Baustein"}
	seen := map[string]int{}
	for n, row := range rows[1:] {
		zeile := n + 2
		kennung, titel := cell(row, "kennung"), cell(row, "titel")
		if kennung == "" && titel == "" {
			continue // empty row
		}
		if kennung == "" {
			res.Warnungen = append(res.Warnungen, fmt.Sprintf("Zeile %d: keine Kennung – übersprungen", zeile))
			continue
		}
		if len(kennung) > 100 {
			res.Warnungen = append(res.Warnungen, fmt.Sprintf("Zeile %d: Kennung zu lang – übersprungen", zeile))
			continue
		}
		if prev, dup := seen[kennung]; dup {
			res.Warnungen = append(res.Warnungen, fmt.Sprintf("Zeile %d: Kennung %s bereits in Zeile %d – übersprungen", zeile, kennung, prev))
			continue
		}
		seen[kennung] = zeile
		req := &Requirement{
			Kennung: kennung, Titel: firstNonEmpty(titel, kennung), Text: cell(row, "text"),
			Erlaeuterung: cell(row, "erlaeuterung"), Tags: liste(cell(row, "tags")),
		}
		var warn string
		req.Modalverb, warn = modalverb(cell(row, "modalverb"))
		if warn != "" {
			res.Warnungen = append(res.Warnungen, fmt.Sprintf("Zeile %d: %s", zeile, warn))
		}
		req.Sicherheitsniveau, warn = niveau(cell(row, "niveau"))
		if warn != "" {
			res.Warnungen = append(res.Warnungen, fmt.Sprintf("Zeile %d: %s", zeile, warn))
		}
		for _, g := range liste(cell(row, "gefaehrdungen")) {
			if m := reGef.FindStringSubmatch(g); m != nil {
				req.Gefaehrdungen = appendOnce(req.Gefaehrdungen, "G 0."+strings.TrimLeft(m[1], "0"))
			} else {
				req.Gefaehrdungen = appendOnce(req.Gefaehrdungen, g) // own threats, e.g. from a risk analysis
			}
		}
		req.Relevanz = grundwerte(cell(row, "grundwerte"))
		req.ZielobjektKategorien = liste(cell(row, "zielobjekte"))

		bk := cell(row, "baustein")
		g := ohne
		if bk != "" {
			g = gruppen[bk]
			if g == nil {
				g = &Group{Kennung: bk, Titel: bk}
				gruppen[bk] = g
				res.Catalog.Groups = append(res.Catalog.Groups, g)
			}
			if t := cell(row, "bausteintitel"); t != "" && g.Titel == bk {
				g.Titel = t
			}
		}
		g.Controls = append(g.Controls, req)
		res.Catalog.Requirements++
	}
	if len(ohne.Controls) > 0 {
		res.Catalog.Groups = append(res.Catalog.Groups, ohne)
	}
	if res.Catalog.Requirements == 0 {
		return nil, errors.New("catalog: keine Anforderungen gefunden")
	}
	return res, nil
}

func modalverb(s string) (string, string) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "MUSS", "MUST", "SHALL", "M":
		return "MUSS", ""
	case "", "SOLLTE", "SHOULD", "S":
		return "SOLLTE", ""
	case "KANN", "MAY", "K":
		return "KANN", ""
	}
	return "SOLLTE", fmt.Sprintf("Modalverb %q unbekannt – SOLLTE angenommen", s)
}

func niveau(s string) (string, string) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "basis", "b", "basic":
		return "basis", ""
	case "", "standard", "s":
		return "standard", ""
	case "erhöht", "erhoeht", "h", "hoch", "high", "erhöhter schutzbedarf":
		return "erhöht", ""
	}
	return "standard", fmt.Sprintf("Niveau %q unbekannt – standard angenommen", s)
}

func grundwerte(s string) map[string]int {
	out := map[string]int{}
	for _, g := range liste(s) {
		switch strings.ToLower(g) {
		case "v", "c", "vertraulichkeit", "confidentiality":
			out["vertraulichkeit"] = 1
		case "i", "integrität", "integritaet", "integrity":
			out["integritaet"] = 1
		case "a", "verfügbarkeit", "verfuegbarkeit", "availability":
			out["verfuegbarkeit"] = 1
		}
	}
	return out
}

func liste(s string) []string {
	var out []string
	for _, p := range reListe.Split(s, -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = appendOnce(out, p)
		}
	}
	return out
}

func appendOnce(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// Kuerzel derives a valid catalog abbreviation from a title or file name.
func Kuerzel(s string) string {
	k := strings.Trim(reKuerzel.ReplaceAllString(strings.ToUpper(s), "-"), "-.")
	if len(k) > 40 {
		k = k[:40]
	}
	if k == "" {
		k = "EIGEN"
	}
	return k
}

// Vorlage writes the XLSX template with an example and explanations.
func Vorlage(w io.Writer) error {
	return tabelleSchreiben(w, vorlageBeispiel)
}

// TabelleExport writes an own catalogue in the column layout of the import
// template (one row per requirement), so it can be edited and imported
// again under the same code with a new version.
func TabelleExport(w io.Writer, zeilen [][]string) error {
	return tabelleSchreiben(w, zeilen)
}

func tabelleSchreiben(w io.Writer, beispiel [][]string) error {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Anforderungen"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"2F5D50"}}, Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	wrap, _ := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	for i, c := range VorlageSpalten {
		cellName, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellStr(sheet, cellName, c.Name)
		_ = f.AddComment(sheet, excelize.Comment{Cell: cellName, Author: "Basalt", Paragraph: []excelize.RichTextRun{{Text: c.Hinweis}}})
		col, _ := excelize.ColumnNumberToName(i + 1)
		width := 18.0
		if c.Key == "text" || c.Key == "erlaeuterung" {
			width = 50
		}
		_ = f.SetColWidth(sheet, col, col, width)
		for r, row := range beispiel {
			cn, _ := excelize.CoordinatesToCellName(i+1, r+2)
			_ = f.SetCellStr(sheet, cn, row[i])
		}
	}
	last, _ := excelize.CoordinatesToCellName(len(VorlageSpalten), 1)
	_ = f.SetCellStyle(sheet, "A1", last, head)
	lastRow, _ := excelize.CoordinatesToCellName(len(VorlageSpalten), max(500, len(beispiel)+1))
	_ = f.SetCellStyle(sheet, "A2", lastRow, wrap)
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	_ = f.AddDataValidation(sheet, func() *excelize.DataValidation {
		dv := excelize.NewDataValidation(true)
		dv.Sqref = fmt.Sprintf("G2:G%d", max(500, len(beispiel)+1))
		_ = dv.SetDropList([]string{"MUSS", "SOLLTE", "KANN"})
		return dv
	}())
	_ = f.AddDataValidation(sheet, func() *excelize.DataValidation {
		dv := excelize.NewDataValidation(true)
		dv.Sqref = fmt.Sprintf("H2:H%d", max(500, len(beispiel)+1))
		_ = dv.SetDropList([]string{"basis", "standard", "erhöht"})
		return dv
	}())

	const hinweise = "Hinweise"
	if _, err := f.NewSheet(hinweise); err != nil {
		return err
	}
	_ = f.SetColWidth(hinweise, "A", "A", 22)
	_ = f.SetColWidth(hinweise, "B", "B", 100)
	_ = f.SetCellStr(hinweise, "A1", "Eigene Bausteine importieren")
	_ = f.SetCellStr(hinweise, "B1", "Eine Zeile je Anforderung. Anforderungen mit gleicher Baustein-Kennung bilden einen Baustein. "+
		"Gefährdungen verknüpfen die Anforderung mit der Risikoanalyse: Sie gilt dort als Maßnahme, die diese Gefährdungen mindert.")
	for i, c := range VorlageSpalten {
		_ = f.SetCellStr(hinweise, fmt.Sprintf("A%d", i+3), c.Name)
		_ = f.SetCellStr(hinweise, fmt.Sprintf("B%d", i+3), c.Hinweis)
	}
	_ = f.SetCellStyle(hinweise, "B1", fmt.Sprintf("B%d", len(VorlageSpalten)+3), wrap)
	f.SetActiveSheet(0)
	return f.Write(w)
}

// Zeilen reads the rows of a CSV (UTF-8, ";" or ",") or XLSX file (first
// sheet) without interpreting them – for imports with their own columns.
// At most maxZeilen rows of at most maxSpalten cells are read; XLSX is read
// as a stream, so a sheet with far-away cells cannot exhaust memory.
func Zeilen(dateiname string, data []byte, maxZeilen, maxSpalten int) ([][]string, error) {
	zuViel := fmt.Errorf("höchstens %d Zeilen und %d Spalten", maxZeilen-1, maxSpalten)
	if strings.HasSuffix(strings.ToLower(dateiname), ".xlsx") {
		f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 32 << 20})
		if err != nil {
			return nil, fmt.Errorf("keine gültige XLSX-Datei: %w", err)
		}
		defer f.Close()
		rows, err := f.Rows(f.GetSheetName(0))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out [][]string
		for rows.Next() {
			if len(out) >= maxZeilen {
				return nil, zuViel
			}
			cols, err := rows.Columns()
			if err != nil {
				return nil, err
			}
			if len(cols) > maxSpalten {
				// Trailing empty cells are harmless; content beyond the
				// limit is not.
				for _, c := range cols[maxSpalten:] {
					if strings.TrimSpace(c) != "" {
						return nil, zuViel
					}
				}
				cols = cols[:maxSpalten]
			}
			out = append(out, cols)
		}
		return out, rows.Error()
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(data) {
		return nil, errors.New("CSV muss UTF-8-kodiert sein")
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	cr := csv.NewReader(bytes.NewReader(data))
	cr.Comma = ';'
	if bytes.Count(first, []byte(",")) > bytes.Count(first, []byte(";")) {
		cr.Comma = ','
	}
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	cr.ReuseRecord = false
	var out [][]string
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("CSV: %w", err)
		}
		if len(out) >= maxZeilen || len(rec) > maxSpalten {
			return nil, zuViel
		}
		out = append(out, rec)
	}
}
