package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// TestLast measures the main pages of a Verbund with many target objects.
// Off by default; run with
//
//	GRC_LASTTEST=10000 go test ./internal/httpapi -run TestLast -v
func TestLast(t *testing.T) {
	n := 0
	if _, err := fmt.Sscan(os.Getenv("GRC_LASTTEST"), &n); err != nil || n <= 0 {
		t.Skip("GRC_LASTTEST not set")
	}
	ts, tdb := newDBServer(t)
	ctx := context.Background()
	if err := catalog.ImportBundled(ctx, tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var gspp string
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if k.Kuerzel == "GSPP" {
			gspp = k.ID.String()
		}
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Konzern","katalogIds":["`+gspp+`"]}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()

	// Bulk insert as superuser: typical mix of a large organisation.
	conn, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	start := time.Now()
	if _, err := conn.Exec(ctx, `SELECT set_config('app.tenant_id', 'acme', false), set_config('app.actor_sub', 'lasttest', false),
		set_config('app.actor_name', 'Lasttest', false), set_config('app.username', 'lasttest', false)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `
		INSERT INTO zielobjekt (tenant_id, verbund_id, typ, kuerzel, name, beschreibung, anzahl, verantwortlich, attribute, created_by)
		SELECT 'acme', $1::uuid,
		       (ARRAY['it_system','it_system','it_system','anwendung','anwendung','raum','netz','geschaeftsprozess','geraet','gebaeude'])[1 + i % 10],
		       'Z' || i, 'Objekt ' || i, '', 1, 'IT', '{}'::jsonb, 'last'
		FROM generate_series(1, $2::int) i`, vid, n); err != nil {
		t.Fatal(err)
	}
	t.Logf("insert %d objects: %v", n, time.Since(start).Round(time.Millisecond))

	wer := "alice" // ISB: sees all Verbünde (fast path of the policies)
	messen := func(name, pfad string) {
		t.Helper()
		start := time.Now()
		code, body := do(t, ts, wer, "GET", "/api/v1/verbuende/"+vid+pfad, "")
		d := time.Since(start)
		if code != 200 {
			t.Errorf("%s: %d %.200s", name, code, body)
			return
		}
		t.Logf("%-22s %8v  %7d KB", name, d.Round(time.Millisecond), len(body)/1024)
	}
	messen("Strukturanalyse", "/zielobjekte")
	messen("Schutzbedarf", "/schutzbedarf")
	messen("Modellierung", "/modellierung")
	messen("Methodik-Check", "/methodik")
	messen("Risikoanalyse", "/risikoanalyse")
	// What the UI loads: one target object, counts for the rest.
	messen("Modellierung ?ziel", "/modellierung?ziel=verbund")
	messen("Risikoanalyse ?ziel", "/risikoanalyse?ziel=verbund")
	// Reader: visibility is checked per Verbund (00048).
	wer = "bob"
	messen("Leser: Struktur", "/zielobjekte")
	messen("Leser: Schutzbedarf", "/schutzbedarf")
	messen("Leser: Modell. ?ziel", "/modellierung?ziel=verbund")
	messen("Leser: Risiko ?ziel", "/risikoanalyse?ziel=verbund")
	wer = "alice"
	for _, r := range []string{"check?format=xlsx", "modellierung?format=xlsx", "check?format=docx"} {
		messen("Report "+strings.SplitN(r, "?", 2)[0]+" "+strings.SplitN(r, "=", 2)[1], "/reports/"+r)
	}
	start = time.Now()
	code, _ = do(t, ts, "alice", "GET", "/api/v1/cockpit", "")
	t.Logf("%-22s %8v  (%d)", "Cockpit", time.Since(start).Round(time.Millisecond), code)
}
