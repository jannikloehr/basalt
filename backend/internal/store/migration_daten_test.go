package store_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/grc-tool/grc-tool/backend/internal/store"
	"github.com/grc-tool/grc-tool/backend/internal/store/storetest"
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
