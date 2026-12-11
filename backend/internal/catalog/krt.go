package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"
)

// Kreuzreferenz maps the requirements of a Kompendium Baustein to the
// elementary threats (BSI "Kreuzreferenztabellen", one sheet per Baustein).
type Kreuzreferenz struct {
	Gefaehrdungen map[string][]string // requirement Kennung → G 0.x
	Grundwerte    map[string]map[string]int
	Bausteine     int
}

// ParseKRT reads the Excel edition of the Kreuzreferenztabellen: every sheet
// has a header row "<Baustein> | Name | CIA | G 0.x …" and an "X" per
// requirement and threat. Requirements marked ENTFALLEN are skipped.
func ParseKRT(r io.Reader) (*Kreuzreferenz, error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 32 << 20})
	if err != nil {
		return nil, fmt.Errorf("krt: keine gültige XLSX-Datei: %w", err)
	}
	defer f.Close()
	k := &Kreuzreferenz{Gefaehrdungen: map[string][]string{}, Grundwerte: map[string]map[string]int{}}
	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet)
		if err != nil || len(rows) < 2 || len(rows[0]) < 4 {
			continue
		}
		head := rows[0]
		baustein := strings.TrimSpace(head[0])
		cols := map[int]string{}
		cia := -1
		for i, h := range head {
			h = strings.TrimSpace(h)
			if m := reGef.FindStringSubmatch(h); m != nil {
				cols[i] = "G 0." + strings.TrimLeft(m[1], "0")
			} else if strings.EqualFold(h, "CIA") {
				cia = i
			}
		}
		if baustein == "" || len(cols) == 0 {
			continue
		}
		k.Bausteine++
		for _, row := range rows[1:] {
			if len(row) < 2 {
				continue
			}
			kennung := strings.TrimSpace(row[0])
			if !strings.HasPrefix(kennung, baustein+".A") || strings.EqualFold(strings.TrimSpace(row[1]), "ENTFALLEN") {
				continue
			}
			var gs []string
			for i, g := range cols {
				if i < len(row) && strings.EqualFold(strings.TrimSpace(row[i]), "x") {
					gs = append(gs, g)
				}
			}
			sortGef(gs)
			k.Gefaehrdungen[kennung] = gs
			if cia >= 0 && cia < len(row) {
				gw := map[string]int{}
				for _, c := range strings.ToUpper(row[cia]) {
					switch c {
					case 'C':
						gw["vertraulichkeit"] = 1
					case 'I':
						gw["integritaet"] = 1
					case 'A':
						gw["verfuegbarkeit"] = 1
					}
				}
				if len(gw) > 0 {
					k.Grundwerte[kennung] = gw
				}
			}
		}
	}
	if len(k.Gefaehrdungen) == 0 {
		return nil, errors.New("krt: keine Kreuzreferenzen gefunden")
	}
	return k, nil
}

func sortGef(gs []string) {
	num := func(s string) int {
		n := 0
		fmt.Sscanf(strings.TrimPrefix(s, "G 0."), "%d", &n)
		return n
	}
	for i := 1; i < len(gs); i++ {
		for j := i; j > 0 && num(gs[j]) < num(gs[j-1]); j-- {
			gs[j], gs[j-1] = gs[j-1], gs[j]
		}
	}
}

// ImportKRT stores the threat references at the requirements of the current
// Kompendium (system catalog, schema owner role).
func ImportKRT(ctx context.Context, url string, r io.Reader, log *slog.Logger) error {
	k, err := ParseKRT(r)
	if err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var id, kuerzel string
		err := tx.QueryRow(ctx, `SELECT id::text, kuerzel FROM katalog WHERE tenant_id IS NULL AND typ = 'kompendium' AND aktuell
			ORDER BY importiert_am DESC LIMIT 1`).Scan(&id, &kuerzel)
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("krt: zuerst das Kompendium importieren (grc import-kompendium)")
		}
		if err != nil {
			return err
		}
		n, fehlt := 0, 0
		for kennung, gs := range k.Gefaehrdungen {
			if gs == nil {
				gs = []string{}
			}
			tag, err := tx.Exec(ctx, `UPDATE anforderung SET gefaehrdungen = $3,
				props = props || jsonb_build_object('gefaehrdungen_quelle', 'BSI-Kreuzreferenztabelle')
				WHERE katalog_id = $1::uuid AND kennung = $2`, id, kennung, gs)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				fehlt++
				continue
			}
			n++
		}
		if _, err := tx.Exec(ctx, `UPDATE katalog SET metadata = metadata || jsonb_build_object('kreuzreferenz', true) WHERE id = $1::uuid`, id); err != nil {
			return err
		}
		log.Info("kreuzreferenztabellen imported", "katalog", kuerzel, "bausteine", k.Bausteine, "anforderungen", n, "nicht_gefunden", fehlt)
		return nil
	})
}
