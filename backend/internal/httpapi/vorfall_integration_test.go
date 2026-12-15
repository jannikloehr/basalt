package httpapi

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// Security incidents: everyone records, the audit side sees all; the
// reporting periods only for a NIS2 entity and a significant incident;
// significance and sent reports by ISB/administration; sent reports and
// incidents are not deleted; restricted Verbünde stay hidden.
func TestVorfaelle(t *testing.T) {
	ctx := context.Background()
	ts, tdb := newDBServer(t)
	do(t, ts, "eve", "GET", "/api/v1/me", "")
	do(t, ts, "alice", "GET", "/api/v1/me", "")

	// A reader notices an incident: he may record it and sees it.
	entdeckt := time.Now().Add(-40 * time.Hour).UTC().Format(time.RFC3339)
	code, body := do(t, ts, "bob", "POST", "/api/v1/vorfaelle",
		`{"titel":"Verschlüsselte Dateien auf dem Fileserver","kategorie":"schadsoftware","grundwerte":["verfuegbarkeit"],"entdecktAm":"`+entdeckt+`","personenbezogen":true}`)
	v := mustJSON[VorfallDTO](t, code, 201, body)
	pfad := "/api/v1/vorfaelle/" + v.ID.String()
	liste := func(user string) []VorfallDTO {
		t.Helper()
		code, body := do(t, ts, user, "GET", "/api/v1/vorfaelle", "")
		return mustJSON[[]VorfallDTO](t, code, 200, body)
	}
	if len(liste("bob")) != 1 || len(liste("alice")) != 1 || len(liste("uta")) != 1 || len(liste("eve")) != 0 {
		t.Errorf("Sichtbarkeit: bob %d alice %d uta %d eve %d", len(liste("bob")), len(liste("alice")), len(liste("uta")), len(liste("eve")))
	}
	if c, _ := do(t, ts, "eve", "GET", pfad, ""); c != 404 {
		t.Errorf("eve sieht fremden Vorfall: %d", c)
	}
	if c, _ := do(t, ts, "carol", "GET", pfad, ""); c != 404 {
		t.Errorf("anderer Mandant: %d", c)
	}
	// Personal data: GDPR period (72 h from discovery) even without NIS2.
	if len(v.Fristen) != 1 || v.Fristen[0].Art != "dsgvo" || v.Nis2 {
		t.Errorf("Fristen ohne NIS2: %+v", v.Fristen)
	}

	// Significance: ISB/administration only, with reasons.
	erh := func(user, json string) (int, VorfallDTO) {
		t.Helper()
		code, body := do(t, ts, user, "PUT", pfad+"/erheblichkeit", strings.Replace(json, "}", fmt.Sprintf(`,"version":%d}`, v.Version), 1))
		if code == 200 {
			v = mustJSON[VorfallDTO](t, code, 200, body)
		}
		return code, v
	}
	kenntnis := time.Now().Add(-30 * time.Hour).UTC().Format(time.RFC3339)
	if c, _ := erh("eve", `{"erheblich":true,"begruendung":"x","kenntnisAm":"`+kenntnis+`"}`); c != 403 {
		t.Errorf("Bearbeitung entscheidet Erheblichkeit: %d", c)
	}
	if c, _ := erh("alice", `{"erheblich":true,"begruendung":""}`); c != 422 {
		t.Errorf("ohne Begründung: %d", c)
	}
	if c, x := erh("alice", `{"erheblich":true,"begruendung":"Produktion steht seit Stunden","kenntnisAm":"`+kenntnis+`"}`); c != 200 || x.Erheblich == nil || !*x.Erheblich {
		t.Fatalf("Erheblichkeit: %d %+v", c, x)
	}
	// Significant, but no NIS2 entity recorded: still only the GDPR period.
	if len(v.Fristen) != 1 {
		t.Errorf("ohne NIS2-Betroffenheit: %+v", v.Fristen)
	}
	// The organisation is a wichtige Einrichtung: the periods run.
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/nis2", `{"angaben":{"sektor":"ikt_dienste","beschaeftigte":120,"umsatzMio":20,"bilanzMio":15},"version":0}`); c != 200 {
		t.Fatalf("nis2: %d %s", c, b)
	}
	code, body = do(t, ts, "alice", "GET", pfad, "")
	v = mustJSON[VorfallDTO](t, code, 200, body)
	frist := func(art string) VorfallFrist {
		for _, f := range v.Fristen {
			if f.Art == art {
				return f
			}
		}
		t.Fatalf("keine Frist %s: %+v", art, v.Fristen)
		return VorfallFrist{}
	}
	if f := frist("fruehe_erstmeldung"); f.Status != "ueberfaellig" || !f.Faellig.Equal(v.KenntnisAm.Add(24*time.Hour)) {
		t.Errorf("frühe Erstmeldung: %+v", f)
	}
	if f := frist("meldung"); f.Status != "offen" {
		t.Errorf("Meldung: %+v", f)
	}
	if f := frist("abschlussmeldung"); f.Status != "spaeter" {
		t.Errorf("Abschluss: %+v", f)
	}

	// Draft text for the portal, then the report is recorded as sent.
	code, body = do(t, ts, "alice", "GET", pfad+"/meldetext?art=meldung", "")
	if s := string(body); code != 200 || !strings.Contains(s, "Erste Bewertung") || !strings.Contains(s, "Verschlüsselte Dateien") {
		t.Errorf("Meldetext: %d %s", code, s)
	}
	if c, _ := do(t, ts, "eve", "POST", pfad+"/meldungen", `{"art":"meldung"}`); c != 403 {
		t.Errorf("Bearbeitung meldet: %d", c)
	}
	code, body = do(t, ts, "alice", "POST", pfad+"/meldungen", `{"art":"fruehe_erstmeldung","empfaenger":"BSI Meldeportal","aktenzeichen":"BSI-2026-0815","inhalt":"Frühe Erstmeldung …"}`)
	v = mustJSON[VorfallDTO](t, code, 201, body)
	if f := frist("fruehe_erstmeldung"); f.Status != "erledigt" || f.Erfuellt == nil {
		t.Errorf("nach Meldung: %+v", f)
	}
	code, body = do(t, ts, "alice", "POST", pfad+"/meldungen", `{"art":"meldung"}`)
	v = mustJSON[VorfallDTO](t, code, 201, body)
	if f := frist("abschlussmeldung"); f.Faellig == nil || !f.Faellig.Equal(monatsfrist(v.Meldungen[1].UebermitteltAm)) {
		t.Errorf("Abschlussfrist ab Meldung: %+v", f)
	}

	// The authority has the case: significance and the reported moment of
	// awareness stay.
	if c, _ := erh("alice", `{"erheblich":false,"begruendung":"doch nicht"}`); c != 409 {
		t.Errorf("Erheblichkeit nach Meldung zurückgenommen: %d", c)
	}
	if c, _ := erh("alice", `{"erheblich":true,"begruendung":"x","kenntnisAm":"`+time.Now().Add(-2*time.Hour).UTC().Format(time.RFC3339)+`"}`); c != 409 {
		t.Errorf("Kenntnis nach Meldung verschoben: %d", c)
	}
	// Open periods: banner and portfolio.
	code, body = do(t, ts, "alice", "GET", "/api/v1/vorfaelle/fristen", "")
	if s := string(body); code != 200 || !strings.Contains(s, `"art":"abschlussmeldung"`) || !strings.Contains(s, `"art":"dsgvo"`) {
		t.Errorf("offene Fristen: %s", s)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/portfolio", "")
	if s := string(body); code != 200 || !strings.Contains(s, `"typ":"meldung"`) {
		t.Errorf("Portfolio ohne Meldefristen: %.300s", s)
	}

	// Editing: ISB/administration or the person in charge.
	put := func(user string, zustaendig string) int {
		c, _ := do(t, ts, user, "PUT", pfad, fmt.Sprintf(`{"titel":%q,"kategorie":"schadsoftware","grundwerte":["verfuegbarkeit"],"personenbezogen":true,"status":"in_bearbeitung","zustaendig":%q,"version":%d}`,
			v.Titel, zustaendig, v.Version))
		if c == 200 {
			code, body := do(t, ts, "alice", "GET", pfad, "")
			v = mustJSON[VorfallDTO](t, code, 200, body)
		}
		return c
	}
	if c := put("eve", ""); c != 404 {
		t.Errorf("eve bearbeitet unsichtbaren Vorfall: %d", c)
	}
	if c := put("alice", "eve"); c != 200 {
		t.Fatalf("zuständig setzen: %d", c)
	}
	if c := put("eve", "eve"); c != 200 || len(liste("eve")) != 1 {
		t.Errorf("zuständige Person: %d", c)
	}

	// A restricted Verbund linked to the incident stays hidden from eve.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Vertraulich"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff", `{"beschraenkt":true,"personen":[{"username":"alice","zugriff":"bearbeiten"}]}`); c != 200 {
		t.Fatalf("zugriff: %d %s", c, b)
	}
	if c, b := do(t, ts, "alice", "POST", pfad+"/bezuege", `{"verbundId":"`+vid+`"}`); c != 200 || !strings.Contains(string(b), "Vertraulich") {
		t.Fatalf("Bezug: %d %s", c, b)
	}
	if _, b := do(t, ts, "eve", "GET", pfad, ""); strings.Contains(string(b), "Vertraulich") {
		t.Errorf("eingeschränkter Verbund sichtbar: %s", b)
	}
	if c, _ := do(t, ts, "eve", "POST", pfad+"/bezuege", `{"verbundId":"`+vid+`"}`); c == 200 {
		t.Errorf("eve verknüpft eingeschränkten Verbund")
	}

	// Sent reports and incidents are not deleted or changed.
	app, err := pgx.Connect(ctx, tdb.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close(ctx)
	for _, sql := range []string{`UPDATE vorfall_meldung SET aktenzeichen = 'x'`, `DELETE FROM vorfall_meldung`, `DELETE FROM vorfall`} {
		if _, err := app.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%s: %v", sql, err)
		}
	}

	// Report in all formats; English without German leftovers.
	var mu sync.Mutex
	fehlt := map[string]bool{}
	reportFehlt = func(s string, struktur bool) {
		if struktur && strings.ContainsFunc(s, unicode.IsLetter) && !kennungText.MatchString(s) {
			mu.Lock()
			fehlt[s] = true
			mu.Unlock()
		}
	}
	defer func() { reportFehlt = nil }()
	for _, f := range []string{"docx", "xlsx", "csv"} {
		if c, _ := do(t, ts, "alice", "GET", pfad+"/bericht?format="+f+"&sprache=en", ""); c != 200 {
			t.Errorf("Bericht %s: %d", f, c)
		}
	}
	var offen []string
	for s := range fehlt {
		offen = append(offen, s)
	}
	slices.Sort(offen)
	for _, s := range offen {
		t.Errorf("nicht übersetzt: %q", s)
	}
}
