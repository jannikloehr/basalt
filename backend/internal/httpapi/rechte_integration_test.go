package httpapi

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/store/storetest"
)

// The runtime role may only read (and partly add to) tables that protect
// the audit trail; default privileges must not widen that (00004, 00044).
func TestRechteNurLesen(t *testing.T) {
	ctx := context.Background()
	tdb := storetest.New(t)
	admin, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	erlaubt := map[string][]string{
		"change_event":         {"SELECT", "INSERT"},
		"audit_kopf":           {"SELECT"},
		"audit_checkpoint":     {"SELECT"},
		"audit_zeitstempel":    {"SELECT"},
		"verbund_weitergabe":   {"SELECT", "INSERT"},
		"verbund_stand":        {"SELECT", "INSERT"},
		"verbund_stand_inhalt": {"SELECT", "INSERT"},
		"nachweis_datei":       {"SELECT", "INSERT", "DELETE"},
		"vorfall":              {"SELECT", "INSERT", "UPDATE"},
		"vorfall_meldung":      {"SELECT", "INSERT"},
		"api_token":            {"SELECT"}, // INSERT and UPDATE of single columns only
		"api_token_pruefsumme": {"INSERT"},
		"webhook_zustellung":   {"SELECT", "INSERT", "UPDATE"},
		"keycloak_konto":       {"SELECT", "INSERT"},
	}
	for tabelle, ok := range erlaubt {
		for _, recht := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE"} {
			var hat bool
			if err := admin.QueryRow(ctx, `SELECT has_table_privilege('grc_runtime', $1, $2)`, tabelle, recht).Scan(&hat); err != nil {
				t.Fatal(err)
			}
			soll := false
			for _, x := range ok {
				soll = soll || x == recht
			}
			if hat != soll {
				t.Errorf("grc_runtime %s auf %s: %v, erwartet %v", recht, tabelle, hat, soll)
			}
		}
	}
}

// Verbund policies must not call a function per row (00048): SQL functions
// with a sub-select are never inlined, which made every read of a large
// Verbund slow for people without access to all Verbünde. They must stay
// RESTRICTIVE: a permissive one would be ORed with tenant isolation.
func TestRLSOhneFunktionJeZeile(t *testing.T) {
	ctx := context.Background()
	tdb := storetest.New(t)
	admin, err := pgx.Connect(ctx, tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	rows, err := admin.Query(ctx, `SELECT tablename, policyname, permissive,
		coalesce(qual, '') || ' ' || coalesce(with_check, '') FROM pg_policies WHERE schemaname = 'public'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var tab, pol, art, ausdruck string
		if err := rows.Scan(&tab, &pol, &art, &ausdruck); err != nil {
			t.Fatal(err)
		}
		if regexp.MustCompile(`verbund_(sichtbar|schreibbar|regelwerk)\(`).MatchString(ausdruck) {
			t.Errorf("%s.%s calls a function per row; write the sub-select into the policy (see 00048)", tab, pol)
		}
		if strings.HasPrefix(pol, "verbund_") || strings.HasPrefix(pol, "regelwerk_") {
			n++
			if art != "RESTRICTIVE" {
				t.Errorf("%s.%s is %s", tab, pol, art)
			}
			// Write policies must check the right to edit, not just to see
			// (easy to lose when writing the sub-select by hand).
			schreibend := regexp.MustCompile(`_(aendern|einfuegen|loeschen)$`).MatchString(pol)
			// Passing on needs read access only; a Stand's content belongs to a
			// Stand, whose creation already checks the right to edit.
			nurSehen := (tab == "verbund_weitergabe" || tab == "verbund_stand_inhalt") && pol == "verbund_einfuegen"
			if schreibend && !nurSehen && !strings.Contains(ausdruck, "verbund_zugriff(") && !strings.Contains(ausdruck, "NOT true") {
				t.Errorf("%s.%s does not check the right to edit", tab, pol)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n < 80 {
		t.Errorf("only %d Verbund policies found", n)
	}
}
