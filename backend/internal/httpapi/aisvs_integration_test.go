package httpapi

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// OWASP AISVS is bundled and applies only to target objects that carry the
// category "KI-System (AISVS)" – no fallback onto other objects or the
// information domain.
func TestAISVS(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var aisvs Katalog
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if k.Kuerzel == "AISVS" {
			aisvs = k
		}
	}
	if aisvs.AnzahlAnforderungen != 213 || aisvs.Typ != "aisvs" || !strings.Contains(aisvs.Lizenz, "CC BY-SA") {
		t.Fatalf("aisvs: %+v", aisvs)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"KI","katalogIds":["`+aisvs.ID.String()+`"]}`)
	v := mustJSON[Verbund](t, code, 201, body)
	if v.Vorgehensweise != "keine" {
		t.Errorf("aisvs alone is not IT-Grundschutz: %s", v.Vorgehensweise)
	}
	vid := v.ID.String()
	mk := func(name, attr string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"`+name+`"`+attr+`}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	ki := mk("Chat-Assistent", `,"attribute":{"kategorien":["KI-System (AISVS)"]}`)
	office := mk("Textverarbeitung", "")
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	m := mustJSON[ModellierungResponse](t, code, 200, body)
	anzahl := map[string]int{}
	for _, z := range m.Ziele {
		k := "verbund"
		if z.ZielobjektID != nil {
			k = z.ZielobjektID.String()
		}
		anzahl[k] = len(z.Eintraege)
	}
	if anzahl[ki] == 0 || anzahl[office] != 0 || anzahl["verbund"] != 0 {
		t.Errorf("modelling: ki=%d office=%d verbund=%d", anzahl[ki], anzahl[office], anzahl["verbund"])
	}
	// Level 3 (elevated) applies only with high protection requirements.
	if anzahl[ki] >= 213 {
		t.Errorf("level-3 requirements modelled without high protection: %d", anzahl[ki])
	}
	t.Logf("KI-System: %d AISVS-Anforderungen (normaler Schutzbedarf)", anzahl[ki])
}
