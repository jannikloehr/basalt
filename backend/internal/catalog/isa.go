package catalog

import (
	"errors"
	"strings"

	"github.com/xuri/excelize/v2"
)

// parseISA recognises the questionnaire of the VDA Information Security
// Assessment (TISAX): sheets with the header "Kontrollnummer"/"Control
// number" in one of the first rows, title rows (chapters) and control rows.
// The catalog itself is licensed; it is only imported, never shipped.
func parseISA(f *excelize.File) (*TabellenErgebnis, bool, error) {
	// Organisational questionnaire: modelled on the Verbund as a whole
	// (no target objects stated → automatic modelling "zielobjekte").
	res := &TabellenErgebnis{Catalog: &Catalog{Title: "VDA ISA (TISAX)", ZielobjekteExplizit: true}, Warnungen: []string{}}
	gefunden := false
	seen := map[string]bool{}
	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet)
		if err != nil {
			return nil, false, err
		}
		hdr, col := -1, map[string]int{}
		for i := 0; i < min(len(rows), 6) && hdr < 0; i++ {
			for j, c := range rows[i] {
				c = strings.ToLower(strings.Join(strings.Fields(c), " "))
				switch {
				case c == "kontrollnummer" || c == "control number":
					hdr = i
					col["nr"] = j
				case c == "is_title?":
					col["titel?"] = j
				case c == "kontrollfrage" || c == "control question":
					col["frage"] = j
				case c == "ziel" || c == "objective":
					col["ziel"] = j
				case strings.HasPrefix(c, "anforderungen (muss)") || strings.HasPrefix(c, "requirements (must)"):
					col["muss"] = j
				case strings.HasPrefix(c, "anforderungen (sollte)") || strings.HasPrefix(c, "requirements (should)"):
					col["sollte"] = j
				case strings.Contains(c, "bei hohem schutzbedarf") || strings.Contains(c, "high protection"):
					col["hoch"] = j
				case strings.Contains(c, "sehr hohem schutzbedarf") || strings.Contains(c, "very high protection"):
					col["sehrhoch"] = j
				case strings.HasPrefix(c, "verweisung auf andere normen") || strings.HasPrefix(c, "reference to other standards"):
					col["normen"] = j
				}
			}
			// "sehr hohem" also contains "hohem": fix the order of both columns.
			if h, ok := col["hoch"]; ok {
				if sh, ok2 := col["sehrhoch"]; ok2 && h == sh {
					delete(col, "sehrhoch")
				}
			}
		}
		if hdr < 0 || col["frage"] == 0 && col["nr"] == 0 {
			continue
		}
		// Second pass for "sehr hohem" columns (both match "hohem").
		for j, c := range rows[hdr] {
			c = strings.ToLower(strings.Join(strings.Fields(c), " "))
			if strings.Contains(c, "sehr hohem schutzbedarf") || strings.Contains(c, "very high protection") {
				col["sehrhoch"] = j
			} else if strings.Contains(c, "bei hohem schutzbedarf") || (strings.Contains(c, "high protection") && !strings.Contains(c, "very")) {
				col["hoch"] = j
			}
		}
		gefunden = true
		cell := func(r []string, k string) string {
			j, ok := col[k]
			if !ok || j >= len(r) {
				return ""
			}
			v := strings.TrimSpace(r[j])
			if strings.EqualFold(v, "keine") || strings.EqualFold(v, "none") || strings.HasPrefix(v, "Dies ist absichtlich") || strings.HasPrefix(v, "This is intentional") {
				return ""
			}
			return v
		}
		var kapitel, unter *Group
		for _, r := range rows[hdr+1:] {
			nr := cell(r, "nr")
			if nr == "" {
				continue
			}
			titel := cell(r, "frage")
			isTitle := len(r) > 0 && strings.EqualFold(strings.TrimSpace(r[0]), "header") || cell(r, "titel?") != "" && cell(r, "ziel") == "" && cell(r, "muss") == ""
			if isTitle {
				g := &Group{Kennung: "ISA " + nr, Titel: firstNonEmpty(titel, nr)}
				if !strings.Contains(nr, ".") {
					kapitel, unter = g, nil
					res.Catalog.Groups = append(res.Catalog.Groups, g)
				} else if kapitel != nil {
					unter = g
					kapitel.Groups = append(kapitel.Groups, g)
				} else {
					unter = g
					res.Catalog.Groups = append(res.Catalog.Groups, g)
				}
				continue
			}
			if seen[nr] {
				res.Warnungen = append(res.Warnungen, "Kontrolle "+nr+" doppelt – übersprungen")
				continue
			}
			seen[nr] = true
			req := &Requirement{Kennung: nr, Titel: firstNonEmpty(titel, nr), Text: cell(r, "muss"), Erlaeuterung: cell(r, "ziel"),
				Modalverb: "MUSS", Sicherheitsniveau: "basis", Props: map[string]string{}}
			if n := cell(r, "normen"); n != "" {
				req.Props["verweise"] = n
			}
			for _, z := range []struct{ key, suffix, titel, modal, niveau string }{
				{"sollte", "S", "Sollte-Anforderungen", "SOLLTE", "standard"},
				{"hoch", "H", "Zusatzanforderungen bei hohem Schutzbedarf", "MUSS", "erhöht"},
				{"sehrhoch", "SH", "Zusatzanforderungen bei sehr hohem Schutzbedarf", "MUSS", "erhöht"},
			} {
				if t := cell(r, z.key); t != "" {
					req.Children = append(req.Children, &Requirement{Kennung: nr + "-" + z.suffix, Titel: z.titel, Text: t, Modalverb: z.modal, Sicherheitsniveau: z.niveau})
					res.Catalog.Requirements++
				}
			}
			target := unter
			if target == nil {
				target = kapitel
			}
			if target == nil {
				target = &Group{Kennung: "ISA", Titel: sheet}
				kapitel = target
				res.Catalog.Groups = append(res.Catalog.Groups, target)
			}
			target.Controls = append(target.Controls, req)
			res.Catalog.Requirements++
		}
	}
	if !gefunden {
		return nil, false, nil
	}
	if res.Catalog.Requirements == 0 {
		return nil, true, errors.New("catalog: keine Kontrollen im ISA-Fragebogen gefunden")
	}
	return res, true, nil
}
