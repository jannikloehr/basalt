package store_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/storetest"
)

// Data migrations run as the schema owner, which is subject to FORCE ROW
// LEVEL SECURITY. They must not lose existing rows of any tenant.
func TestDatenmigrationen(t *testing.T) {
	ctx := context.Background()
	tdb := storetest.NewBis(t, 21)
	c, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	// Existing data of two tenants, written as superuser (bypasses RLS).
	if _, err := c.Exec(ctx, `
		SELECT set_config('app.actor_sub', 'test', false), set_config('app.actor_name', 'Test', false);
		INSERT INTO mandant_branding (tenant_id, organisation, primaerfarbe, einstufung, logo, logo_mime, created_by)
		VALUES ('acme', 'RECPLAST GmbH', '#0A7E3B', 'VS-NfD', '\x89504e47', 'image/png', 'alice'),
		       ('globex', 'Globex', '#123456', 'Intern', NULL, NULL, 'carol');
		INSERT INTO informationsverbund (tenant_id, name, created_by) VALUES ('acme', 'V', 'alice');
		INSERT INTO risiko (tenant_id, verbund_id, gefaehrdung, behandlung, begruendung, created_by)
		SELECT 'acme', id, 'G 0.1', 'akzeptanz', 'tragbar', 'eve' FROM informationsverbund;
		UPDATE risiko SET updated_by = '';
		INSERT INTO katalog (id, tenant_id, kuerzel, titel, version, typ)
		VALUES ('00000000-0000-0000-0000-000000000027', 'acme', 'ISO', 'ISO 27001', '2022', 'iso27001');
		INSERT INTO informationsverbund (id, tenant_id, name, vorgehensweise, created_by)
		VALUES ('00000000-0000-0000-0000-0000000000aa', 'acme', 'Nur ISO', 'standard', 'alice');
		INSERT INTO verbund_katalog (tenant_id, verbund_id, katalog_id, created_by)
		VALUES ('acme', '00000000-0000-0000-0000-0000000000aa', '00000000-0000-0000-0000-000000000027', 'alice');`); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, tdb.OwnerURL); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var n, logos int
	var org string
	if err := c.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE logo_sha256 <> ''), max(organisation) FILTER (WHERE tenant_id = 'acme')
		FROM branding WHERE standard`).Scan(&n, &logos, &org); err != nil {
		t.Fatal(err)
	}
	if n != 2 || logos != 1 || org != "RECPLAST GmbH" {
		t.Errorf("branding: %d defaults, %d logos, %q", n, logos, org)
	}
	var logo int
	_ = c.QueryRow(ctx, `SELECT count(*) FROM branding_logo`).Scan(&logo)
	var updatedBy string
	_ = c.QueryRow(ctx, `SELECT updated_by FROM risiko`).Scan(&updatedBy)
	if logo != 1 || updatedBy != "eve" {
		t.Errorf("logo rows %d, risiko.updated_by %q", logo, updatedBy)
	}
	// The approach follows the catalogs: ISO only → no BSI approach.
	var vgISO, vgLeer string
	_ = c.QueryRow(ctx, `SELECT max(vorgehensweise) FILTER (WHERE name = 'Nur ISO'), max(vorgehensweise) FILTER (WHERE name = 'V')
		FROM informationsverbund`).Scan(&vgISO, &vgLeer)
	if vgISO != "keine" || vgLeer != "standard" {
		t.Errorf("vorgehensweise: ISO %q, ohne Katalog %q", vgISO, vgLeer)
	}
	var force bool
	for _, tab := range []string{"change_event", "verbund_katalog"} {
		_ = c.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE relname = $1`, tab).Scan(&force)
		if !force {
			t.Errorf("FORCE ROW LEVEL SECURITY not restored on %s", tab)
		}
	}
	// Existing installations count as set up; their tenants are registered.
	var modus, namen string
	if err := c.QueryRow(ctx, `SELECT i.betriebsmodus, string_agg(m.id || '=' || m.name, ',' ORDER BY m.id)
		FROM instanz i, mandant m GROUP BY i.betriebsmodus`).Scan(&modus, &namen); err != nil {
		t.Fatal(err)
	}
	if modus != "dienstleister" || namen != "acme=RECPLAST GmbH,globex=Globex" {
		t.Errorf("instanz %q, mandanten %q", modus, namen)
	}
	_ = c.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE relname = 'informationsverbund'`).Scan(&force)
	if !force {
		t.Error("FORCE ROW LEVEL SECURITY not restored on informationsverbund")
	}
	// FORCE RLS is active again on the new tables.
	_ = c.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE relname = 'branding'`).Scan(&force)
	if !force {
		t.Error("FORCE ROW LEVEL SECURITY not restored on branding")
	}
}

// 00032: per-requirement exclusions "Baustein X nicht relevant: …" of the
// first Baustein feature become one decision per (target, Baustein).
func TestMigrationBausteinAusschluss(t *testing.T) {
	ctx := context.Background()
	tdb := storetest.NewBis(t, 31)
	c, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	const v = "00000000-0000-0000-0000-0000000000b1"
	const z1 = "00000000-0000-0000-0000-0000000000c1"
	const z2 = "00000000-0000-0000-0000-0000000000c2"
	const k = "00000000-0000-0000-0000-0000000000d1"
	if _, err := c.Exec(ctx, `
		SELECT set_config('app.actor_sub', 'test', false), set_config('app.actor_name', 'Test', false);
		INSERT INTO informationsverbund (id, tenant_id, name, created_by) VALUES ('`+v+`', 'acme', 'V', 'alice');
		INSERT INTO zielobjekt (id, tenant_id, verbund_id, typ, name, created_by) VALUES
		  ('`+z1+`', 'acme', '`+v+`', 'anwendung', 'Mail', 'alice'),
		  ('`+z2+`', 'acme', '`+v+`', 'anwendung', 'Web', 'alice');
		INSERT INTO katalog (id, tenant_id, kuerzel, titel, version, typ) VALUES ('`+k+`', 'acme', 'K', 'Kompendium', '2023', 'kompendium');
		INSERT INTO anforderung (katalog_id, tenant_id, kennung, titel, sort)
		SELECT '`+k+`', 'acme', x, x, n FROM unnest(ARRAY['APP.5.3.A1','APP.5.3.A2','APP.3.2.A1','CON.7.A1','CON.7.A2','APP.1.1.A1']) WITH ORDINALITY AS u(x, n);
		INSERT INTO modellierung_ausnahme (tenant_id, verbund_id, zielobjekt_id, anforderung_id, art, begruendung, created_by, created_at)
		SELECT 'acme', '`+v+`', z::uuid, a.id, 'ausgeschlossen', b, 'eve', t::timestamptz
		FROM (VALUES
		  -- two requirements of one Baustein on target 1, different texts: the earliest wins
		  ('`+z1+`', 'APP.5.3.A1', 'Baustein APP.5.3 nicht relevant: kein Mailclient', '2026-01-01'),
		  ('`+z1+`', 'APP.5.3.A2', 'Baustein APP.5.3 nicht relevant: später geändert', '2026-02-01'),
		  -- same Baustein on target 2 stays a separate decision
		  ('`+z2+`', 'APP.5.3.A1', 'Baustein APP.5.3 nicht relevant: auch hier nicht', '2026-01-01'),
		  -- Verbund level (target NULL), multi-line text
		  (NULL, 'CON.7.A1', E'Baustein CON.7 nicht relevant: keine Auslandsreisen\nlaut GF', '2026-01-01'),
		  (NULL, 'CON.7.A2', E'Baustein CON.7 nicht relevant: keine Auslandsreisen\nlaut GF', '2026-01-01'),
		  -- ordinary per-requirement exception: untouched
		  ('`+z1+`', 'APP.3.2.A1', 'Kein Webserver, nur Client', '2026-01-01'),
		  -- similar free text with an invalid Baustein id: untouched, no abort
		  ('`+z2+`', 'APP.1.1.A1', 'Baustein office nicht relevant: Freitext', '2026-01-01')
		) AS r(z, kennung, b, t)
		JOIN anforderung a ON a.kennung = r.kennung AND a.katalog_id = '`+k+`';`); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, tdb.OwnerURL); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	rows, err := c.Query(ctx, `SELECT coalesce(zielobjekt_id::text, '-'), baustein, begruendung, created_by
		FROM baustein_ausschluss ORDER BY baustein, zielobjekt_id NULLS FIRST`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (string, error) {
		var z, b, g, von string
		err := r.Scan(&z, &b, &g, &von)
		return z + "|" + b + "|" + g + "|" + von, err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		z1 + "|APP.5.3|kein Mailclient|eve",
		z2 + "|APP.5.3|auch hier nicht|eve",
		"-|CON.7|keine Auslandsreisen\nlaut GF|eve",
	}
	if len(got) != len(want) {
		t.Fatalf("decisions:\n%q\nwant\n%q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("decision %d: %q, want %q", i, got[i], want[i])
		}
	}
	var rest []string
	r2, _ := c.Query(ctx, `SELECT begruendung FROM modellierung_ausnahme ORDER BY begruendung`)
	rest, _ = pgx.CollectRows(r2, pgx.RowTo[string])
	if len(rest) != 2 || rest[0] != "Baustein office nicht relevant: Freitext" || rest[1] != "Kein Webserver, nur Client" {
		t.Errorf("remaining exceptions: %q", rest)
	}
	var force bool
	for _, tab := range []string{"change_event", "baustein_ausschluss", "modellierung_ausnahme"} {
		_ = c.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE relname = $1`, tab).Scan(&force)
		if !force {
			t.Errorf("FORCE ROW LEVEL SECURITY not restored on %s", tab)
		}
	}
	// The conversion is in the audit trail, attributed to the migration.
	var audit int
	_ = c.QueryRow(ctx, `SELECT count(*) FROM change_event WHERE entity_type = 'baustein_ausschluss' AND actor_sub = 'system:migration'`).Scan(&audit)
	if audit != 3 {
		t.Errorf("audit events for the conversion: %d, want 3", audit)
	}
}
