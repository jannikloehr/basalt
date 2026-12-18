package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

func TestKatalogeGrundschutzPlusPlus(t *testing.T) {
	ts, tdb := newDBServer(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := catalog.ImportBundled(ctx, tdb.OwnerURL, log); err != nil {
		t.Fatalf("import: %v", err)
	}
	// Idempotent: a second run must not duplicate anything.
	if err := catalog.ImportBundled(ctx, tdb.OwnerURL, log); err != nil {
		t.Fatalf("re-import: %v", err)
	}

	type listResp struct {
		Kataloge []Katalog `json:"kataloge"`
		Mappings []struct {
			QuelleKatalog string `json:"quelleKatalog"`
			Anzahl        int32  `json:"anzahl"`
		} `json:"mappings"`
	}
	code, body := do(t, ts, "bob", "GET", "/api/v1/kataloge", "")
	list := mustJSON[listResp](t, code, 200, body)
	if len(list.Kataloge) != 4 || list.Kataloge[0].Kuerzel != "AISVS" || list.Kataloge[0].AnzahlAnforderungen != 213 ||
		list.Kataloge[1].Kuerzel != "DORA" || list.Kataloge[1].AnzahlAnforderungen != 26 ||
		list.Kataloge[2].Kuerzel != "GSPP" || !list.Kataloge[2].System || list.Kataloge[2].AnzahlAnforderungen < 900 ||
		list.Kataloge[3].Kuerzel != "NIS2" || list.Kataloge[3].AnzahlAnforderungen != 20 {
		t.Fatalf("kataloge: %+v", list.Kataloge)
	}
	kid := list.Kataloge[2].ID.String()
	// Every tenant sees system catalogs.
	if code, body := do(t, ts, "carol", "GET", "/api/v1/kataloge", ""); code != 200 || !strings.Contains(string(body), kid) {
		t.Errorf("other tenant cannot see system catalog: %d", code)
	}

	type detail struct {
		Gruppen []struct {
			ID      string `json:"id"`
			Kennung string `json:"kennung"`
			Anzahl  int32  `json:"anzahl"`
		} `json:"gruppen"`
		ZielobjektKategorien []string `json:"zielobjektKategorien"`
	}
	code, body = do(t, ts, "bob", "GET", "/api/v1/kataloge/"+kid, "")
	d := mustJSON[detail](t, code, 200, body)
	if len(d.Gruppen) < 100 || !slices.Contains(d.ZielobjektKategorien, "IT-Systeme") {
		t.Fatalf("detail: %d groups, kategorien %v", len(d.Gruppen), d.ZielobjektKategorien)
	}
	var arch string
	for _, g := range d.Gruppen {
		if g.Kennung == "ARCH" {
			arch = g.ID
		}
	}
	get := func(qs string) []AnforderungKurz {
		t.Helper()
		code, body := do(t, ts, "bob", "GET", "/api/v1/kataloge/"+kid+"/anforderungen?"+qs, "")
		return mustJSON[[]AnforderungKurz](t, code, 200, body)
	}
	all := get("")
	archOnly := get("gruppe=" + arch) // includes subgroups ARCH.1 … ARCH.9
	muss := get("modalverb=MUSS")
	search := get("q=" + url.QueryEscape("Passwort"))
	kennung := get("q=ARCH.2.1")
	if len(all) < 900 || len(archOnly) == 0 || len(archOnly) >= len(all) || len(muss) == 0 || len(muss) >= len(all) {
		t.Errorf("filters: all=%d arch=%d muss=%d", len(all), len(archOnly), len(muss))
	}
	for _, a := range archOnly {
		if !strings.HasPrefix(a.Kennung, "ARCH.") {
			t.Errorf("group filter leaked %s", a.Kennung)
			break
		}
	}
	if len(search) == 0 || len(kennung) == 0 || kennung[0].Kennung != "ARCH.2.1" {
		t.Errorf("search: %d hits for Passwort, kennung %v", len(search), kennung)
	}

	// Detail incl. mappings from Kompendium 2023 / ISO 27001.
	var withMapping *Anforderung
	for _, a := range all[:200] {
		code, body := do(t, ts, "bob", "GET", "/api/v1/anforderungen/"+a.ID.String(), "")
		full := mustJSON[Anforderung](t, code, 200, body)
		if len(full.Mappings) > 0 {
			withMapping = &full
			break
		}
	}
	if withMapping == nil || withMapping.Text == "" || withMapping.KatalogKuerzel != "GSPP" {
		t.Fatalf("no requirement with mappings found among the first 200")
	}

	// The runtime role cannot alter or delete system catalogs (RLS).
	app, err := pgx.Connect(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close(ctx)
	tag, err := app.Exec(ctx, `UPDATE anforderung SET titel = 'manipuliert'`)
	if err != nil || tag.RowsAffected() != 0 {
		t.Errorf("runtime role modified system requirements: %v %v", err, tag)
	}
	tag, err = app.Exec(ctx, `DELETE FROM katalog`)
	if err != nil || tag.RowsAffected() != 0 {
		t.Errorf("runtime role deleted system catalogs: %v %v", err, tag)
	}
	if _, err := app.Exec(ctx, `INSERT INTO katalog (tenant_id, kuerzel, titel, version, typ) VALUES (NULL, 'X', 'X', '1', 'eigen')`); err == nil {
		t.Error("runtime role created a system catalog")
	}
}
