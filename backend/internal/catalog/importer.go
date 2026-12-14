package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/catalogs"
)

// Meta describes a catalog to import.
type Meta struct {
	Kuerzel string // e.g. GSPP
	Typ     string // grundschutz++, kompendium, iso27001, nis2, bcm, eigen
	Quelle  string
	Lizenz  string
}

// ErrExists is returned when this catalog version is already imported.
var ErrExists = errors.New("catalog: version already imported")

// ImportSystemCatalog stores a parsed catalog as system catalog (tenant_id
// NULL) in one transaction. It must run with the schema owner role, because
// the runtime role may not write system rows. Older versions of the same
// Kürzel are marked as no longer current.
func ImportSystemCatalog(ctx context.Context, conn *pgx.Conn, c *Catalog, m Meta) (uuid.UUID, error) {
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM katalog WHERE tenant_id IS NULL AND kuerzel = $1 AND version = $2)`,
			m.Kuerzel, c.Version).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrExists
		}
		if _, err := tx.Exec(ctx, `UPDATE katalog SET aktuell = false WHERE tenant_id IS NULL AND kuerzel = $1`, m.Kuerzel); err != nil {
			return err
		}
		meta, _ := json.Marshal(map[string]string{"lastModified": c.LastModified})
		var oscalUUID any // NULL for non-OSCAL sources (e.g. Kompendium XML)
		if c.UUID != "" {
			oscalUUID = c.UUID
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO katalog (tenant_id, kuerzel, titel, version, typ, quelle, lizenz, oscal_uuid, anzahl_anforderungen, metadata)
			VALUES (NULL, $1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			m.Kuerzel, c.Title, c.Version, m.Typ, m.Quelle, m.Lizenz, oscalUUID, c.Requirements, meta).Scan(&id); err != nil {
			return err
		}
		w := &writer{ctx: ctx, tx: tx, katalog: id}
		for _, g := range c.Groups {
			if err := w.group(g, nil); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

type writer struct {
	ctx     context.Context
	tx      pgx.Tx
	katalog uuid.UUID
	gsort   int
	asort   int
}

func (w *writer) group(g *Group, parent *uuid.UUID) error {
	w.gsort++
	var gid uuid.UUID
	if err := w.tx.QueryRow(w.ctx, `
		INSERT INTO katalog_gruppe (katalog_id, tenant_id, parent_id, kennung, titel, sort)
		VALUES ($1, NULL, $2, $3, $4, $5) RETURNING id`,
		w.katalog, parent, g.Kennung, g.Titel, w.gsort).Scan(&gid); err != nil {
		return fmt.Errorf("group %s: %w", g.Kennung, err)
	}
	for _, sg := range g.Groups {
		if err := w.group(sg, &gid); err != nil {
			return err
		}
	}
	for _, r := range g.Controls {
		if err := w.requirement(r, gid, nil); err != nil {
			return err
		}
	}
	return nil
}

func (w *writer) requirement(r *Requirement, gruppe uuid.UUID, parent *uuid.UUID) error {
	w.asort++
	relevanz, _ := json.Marshal(r.Relevanz)
	params, _ := json.Marshal(r.Params)
	props, _ := json.Marshal(r.Props)
	if bytes.Equal(params, []byte("null")) {
		params = []byte("[]")
	}
	var aid uuid.UUID
	if err := w.tx.QueryRow(w.ctx, `
		INSERT INTO anforderung (katalog_id, tenant_id, gruppe_id, parent_id, kennung, titel, text, erlaeuterung,
		                         modalverb, sicherheitsniveau, aufwand, relevanz, gefaehrdungen,
		                         zielobjekt_kategorien, dokumentation, tags, params, props, sort)
		VALUES ($1, NULL, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		RETURNING id`,
		w.katalog, gruppe, parent, r.Kennung, r.Titel, r.Text, r.Erlaeuterung, r.Modalverb, r.Sicherheitsniveau,
		r.Aufwand, relevanz, nonNil(r.Gefaehrdungen), nonNil(r.ZielobjektKategorien), r.Dokumentation,
		nonNil(r.Tags), params, props, w.asort).Scan(&aid); err != nil {
		return fmt.Errorf("requirement %s: %w", r.Kennung, err)
	}
	for _, c := range r.Children {
		if err := w.requirement(c, gruppe, &aid); err != nil {
			return err
		}
	}
	return nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ImportSystemMappings replaces the system mappings between two catalog Kürzel.
func ImportSystemMappings(ctx context.Context, conn *pgx.Conn, quelle, ziel, herkunft string, maps []Mapping) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM katalog_mapping WHERE tenant_id IS NULL AND quelle_katalog = $1 AND ziel_katalog = $2`,
			quelle, ziel); err != nil {
			return err
		}
		rows := make([][]any, 0, len(maps))
		for _, m := range maps {
			rows = append(rows, []any{quelle, m.QuelleKennung, ziel, m.ZielKennung, m.Beziehung, herkunft})
		}
		c, err := tx.CopyFrom(ctx, pgx.Identifier{"katalog_mapping"},
			[]string{"quelle_katalog", "quelle_kennung", "ziel_katalog", "ziel_kennung", "beziehung", "herkunft"},
			pgx.CopyFromRows(rows))
		n = int(c)
		return err
	})
	return n, err
}

// Bundled catalogs shipped in the binary (see backend/catalogs).
var bundled = []struct {
	file string
	meta Meta
}{
	{"bsi/grundschutz-plus-plus.catalog.json", Meta{
		Kuerzel: "GSPP", Typ: "grundschutz++",
		Quelle: "BSI Stand-der-Technik-Bibliothek (github.com/BSI-Bund/Stand-der-Technik-Bibliothek)",
		Lizenz: "CC BY-SA 4.0, © Bundesamt für Sicherheit in der Informationstechnik",
	}},
	{"eu/nis2.catalog.json", Meta{
		Kuerzel: "NIS2", Typ: "nis2",
		Quelle: "Richtlinie (EU) 2022/2555 (NIS2), Art. 20, 21, 23 – eigenständig zusammengefasst",
		Lizenz: "Zusammenfassung eines EU-Rechtsakts (Wiederverwendung nach Beschluss 2011/833/EU)",
	}},
	{"owasp/aisvs.catalog.json", Meta{
		Kuerzel: "AISVS", Typ: "aisvs",
		Quelle: "OWASP AI Security Verification Standard 1.01 (github.com/OWASP/AISVS)",
		Lizenz: "CC BY-SA 4.0, © OWASP Foundation",
	}},
	{"eu/dora.catalog.json", Meta{
		Kuerzel: "DORA", Typ: "dora",
		Quelle: "Verordnung (EU) 2022/2554 (DORA), Art. 5–19, 24–30 – eigenständig zusammengefasst",
		Lizenz: "Zusammenfassung eines EU-Rechtsakts (Wiederverwendung nach Beschluss 2011/833/EU)",
	}},
}

var bundledMappings = []struct {
	file, quelle, ziel string
}{
	{"bsi/itgs2023-to-gspp.mapping.json", "ITGS2023", "GSPP"},
	{"bsi/iso27001-to-gspp.mapping.json", "ISO27001", "GSPP"},
}

// ImportBundled imports shipped catalogs and mappings if their version is
// not present yet. It is called by "grc migrate" with the owner role.
// bundledLock is the advisory lock key held while importing the shipped
// catalogs ("basalt-k").
const bundledLock int64 = 0x62617361_6c742d6b

func ImportBundled(ctx context.Context, url string, log *slog.Logger) error {
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	// Every replica runs this in its init container: one after the other
	// (released with the session), the later ones find the catalogs current.
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", bundledLock); err != nil {
		return fmt.Errorf("catalog import lock: %w", err)
	}
	for _, b := range bundled {
		f, err := catalogs.FS.Open(b.file)
		if err != nil {
			return err
		}
		c, err := ParseCatalog(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", b.file, err)
		}
		id, err := ImportSystemCatalog(ctx, conn, c, b.meta)
		switch {
		case errors.Is(err, ErrExists):
			log.Info("catalog up to date", "kuerzel", b.meta.Kuerzel, "katalog_version", c.Version)
			continue
		case err != nil:
			return fmt.Errorf("%s: %w", b.file, err)
		}
		log.Info("catalog imported", "kuerzel", b.meta.Kuerzel, "katalog_version", c.Version, "anforderungen", c.Requirements, "id", id)
	}
	for _, m := range bundledMappings {
		f, err := catalogs.FS.Open(m.file)
		if err != nil {
			return err
		}
		title, maps, err := ParseMappings(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", m.file, err)
		}
		n, err := ImportSystemMappings(ctx, conn, m.quelle, m.ziel, title, maps)
		if err != nil {
			return fmt.Errorf("%s: %w", m.file, err)
		}
		log.Info("mappings imported", "quelle", m.quelle, "ziel", m.ziel, "anzahl", n)
	}
	return nil
}

// ImportKompendium imports the IT-Grundschutz-Kompendium (DocBook XML from
// the BSI) and its elementary threats as system catalogs.
func ImportKompendium(ctx context.Context, url string, r io.Reader, log *slog.Logger) error {
	komp, gef, err := ParseKompendium(r)
	if err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	quelle := "BSI IT-Grundschutz-Kompendium (XML-Ausgabe), vom Betreiber importiert"
	lizenz := "© Bundesamt für Sicherheit in der Informationstechnik"
	for _, x := range []struct {
		c *Catalog
		m Meta
	}{
		{komp, Meta{Kuerzel: "ITGS" + komp.Version, Typ: "kompendium", Quelle: quelle, Lizenz: lizenz}},
		{gef, Meta{Kuerzel: "G0-" + gef.Version, Typ: "gefaehrdungen", Quelle: quelle, Lizenz: lizenz}},
	} {
		id, err := ImportSystemCatalog(ctx, conn, x.c, x.m)
		switch {
		case errors.Is(err, ErrExists):
			log.Info("catalog up to date", "kuerzel", x.m.Kuerzel)
		case err != nil:
			return fmt.Errorf("%s: %w", x.m.Kuerzel, err)
		default:
			log.Info("catalog imported", "kuerzel", x.m.Kuerzel, "anforderungen", x.c.Requirements, "id", id)
		}
	}
	return nil
}
