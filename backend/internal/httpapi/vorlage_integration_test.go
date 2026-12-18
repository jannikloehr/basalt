package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

// A consultant builds a client's Verbund from a Verbund of another tenant.
// Only the methodical frame crosses tenants; the source client's state
// (implementation, risks, persons, protection needs, free text) stays.
func TestVerbundAusVorlage(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	ids := map[string]string{}
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		ids[k.Kuerzel] = k.ID.String()
	}

	// Own catalog of acme (exists only there).
	csv := "Baustein;Baustein-Titel;Kennung;Titel;Text;Modalverb;Niveau;Zielobjekte;Gefährdungen\n" +
		"LOG.1;Lagerlogistik;LOG.1.A1;Scanner;Text;MUSS;basis;;G 0.18\n"
	code, kat, kraw := uploadKatalog(t, ts, "alice", "log.csv", []byte(csv), false, map[string]string{"titel": "Logistik-Bausteine", "version": "1"})
	if code != 200 {
		t.Fatalf("katalog: %s", kraw)
	}
	ids["LOG"] = kat.Katalog.ID.String()

	// Source at acme, maintained by alice.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende",
		`{"name":"Muster Logistik","beschreibung":"Kunde Acme intern","katalogIds":["`+ids["GSPP"]+`"],"vorgehensweise":"standard"}`)
	src := mustJSON[Verbund](t, code, 201, body).ID.String()
	mk := func(typ, name string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+src+"/zielobjekte",
			`{"typ":"`+typ+`","name":"`+name+`","beschreibung":"Acme Rechenzentrum Köln","verantwortlich":"Alice Acme","attribute":{}}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp := mk("geschaeftsprozess", "Versand")
	app := mk("anwendung", "Lagerverwaltung")
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+src+"/beziehungen", `{"quelleId":"`+gp+`","zielId":"`+app+`","typ":"nutzt","beschreibung":"VPN zu Acme"}`)
	do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+gp+"/schutzbedarf", `{"grundwert":"vertraulichkeit","methode":"manuell","wert":3,"begruendung":"Acme-Kundendaten"}`)
	m := mustJSON[ModellierungResponse](t, 200, 200, func() []byte {
		_, b := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+src+"/modellierung", "")
		return b
	}())
	var anf string
	for id := range m.Anforderungen {
		anf = id.String()
		break
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+src+"/umsetzung",
		`{"zielobjektId":null,"anforderungId":"`+anf+`","status":"ja","beschreibung":"bei Acme umgesetzt","verantwortlich":"Bob","termin":null,"begruendung":"","geprueftAm":null,"version":0}`); c != 200 {
		t.Fatalf("umsetzung: %d %s", c, b)
	}
	do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+src+"/risiken", `{"zielobjektId":"`+app+`","gefaehrdung":"G 0.18","haeufigkeit":3,"auswirkung":3,"behandlung":"reduktion","massnahmen":"Acme-Firewall"}`)
	export := func(token, mandant, id string) Archiv {
		t.Helper()
		code, b := doMandant(t, ts, token, mandant, "GET", "/api/v1/verbuende/"+id+"/export?format=basalt", "")
		var a Archiv
		if code != 200 || json.Unmarshal(b, &a) != nil {
			t.Fatalf("export %s: %d %.200s", id, code, b)
		}
		return a
	}
	vorher := export("alice", "", src)
	if len(vorher.Umsetzung) == 0 || len(vorher.Risiken) != 1 || len(vorher.Schutzbedarf) == 0 {
		t.Fatalf("source data incomplete: %d umsetzung, %d risiken", len(vorher.Umsetzung), len(vorher.Risiken))
	}

	if c, b := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+src+"/ausnahmen",
		`{"zielobjektId":null,"anforderungId":"`+anf+`","art":"ausgeschlossen","begruendung":"Acme reist nicht ins Ausland"}`); c != 201 {
		t.Fatalf("ausnahme: %d %s", c, b)
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+src+"/kataloge", `{"katalogIds":["`+ids["GSPP"]+`","`+ids["LOG"]+`"]}`); c != 204 {
		t.Fatalf("kataloge: %d %s", c, b)
	}

	// kai (consultant at acme, ISB at globex) sees the source in the list.
	code, body = doMandant(t, ts, "kai", "globex", "GET", "/api/v1/verbuende/vorlagen", "")
	qs := mustJSON[VorlagenAntwort](t, code, 200, body)
	if !strings.Contains(string(body), "Muster Logistik") || len(qs.Mitgeliefert) == 0 {
		t.Fatalf("vorlagen: %+v", qs)
	}

	// Default copy: frame only.
	req := func(name string, extra string) string {
		return `{"quelleMandant":"acme","quelleVerbundId":"` + src + `","name":"` + name + `"` + extra + `}`
	}
	// An editor (reader at acme) without a managing role cannot create catalogs in the target.
	code, body = doMandant(t, ts, "ed", "globex", "POST", "/api/v1/verbuende/aus-vorlage", req("Ed Kopie", ""))
	if code != 422 || !strings.Contains(string(body), "Logistik-Bausteine") {
		t.Errorf("editor creates catalogs: %d %s", code, body)
	}

	code, body = doMandant(t, ts, "kai", "globex", "POST", "/api/v1/verbuende/aus-vorlage", req("Globex ISMS", ""))
	res := mustJSON[ArchivImportErgebnis](t, code, 201, body)
	neu := export("kai", "globex", res.VerbundID.String())
	if neu.Verbund.Name != "Globex ISMS" || neu.Verbund.Beschreibung != "" || neu.Verbund.Vorgehensweise != "standard" ||
		len(neu.Objekte) != 2 || len(neu.Beziehungen) != 1 || len(neu.Kataloge) != 2 {
		t.Fatalf("copy: %+v", neu.Verbund)
	}
	if len(neu.Umsetzung) != 0 || len(neu.Risiken) != 0 || len(neu.RisikoObjekte) != 0 || len(neu.Schutzbedarf) != 0 {
		t.Errorf("client state copied: %d umsetzung, %d risiken, %d schutzbedarf", len(neu.Umsetzung), len(neu.Risiken), len(neu.Schutzbedarf))
	}
	raw, _ := json.Marshal(neu)
	if len(neu.Ausnahmen) != 1 || neu.Ausnahmen[0].Begruendung != begruendungAusVorlage {
		t.Errorf("exception: %+v", neu.Ausnahmen)
	}
	for _, leak := range []string{"Acme", "acme", "Alice", "Bob"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("%q leaked into the copy: %.400s", leak, raw)
		}
	}
	// The copy is only in globex.
	if c, _ := doMandant(t, ts, "kai", "acme", "GET", "/api/v1/verbuende/"+res.VerbundID.String(), ""); c != 404 {
		t.Errorf("copy visible in acme: %d", c)
	}

	// Opt-in: protection needs and details; persons never.
	code, body = doMandant(t, ts, "kai", "globex", "POST", "/api/v1/verbuende/aus-vorlage", req("Globex mit Details", `,"schutzbedarf":true,"details":true`))
	res2 := mustJSON[ArchivImportErgebnis](t, code, 201, body)
	mit := export("kai", "globex", res2.VerbundID.String())
	if len(mit.Schutzbedarf) == 0 || mit.Objekte[0].Beschreibung == "" || mit.Objekte[0].Verantwortlich != "" || len(mit.Umsetzung) != 0 ||
		len(mit.Ausnahmen) != 1 || mit.Ausnahmen[0].Begruendung != "Acme reist nicht ins Ausland" {
		t.Errorf("opt-in copy: %+v", mit.Objekte)
	}

	// Dry run creates nothing.
	code, body = doMandant(t, ts, "kai", "globex", "POST", "/api/v1/verbuende/aus-vorlage", req("Probe", `,"probelauf":true`))
	if p := mustJSON[ArchivImportErgebnis](t, code, 200, body); p.VerbundID != nil || p.Zaehler["objekte"] != 2 {
		t.Errorf("dry run: %+v", p)
	}
	if _, b := doMandant(t, ts, "kai", "globex", "GET", "/api/v1/verbuende", ""); strings.Contains(string(b), "Probe") {
		t.Error("dry run created a Verbund")
	}

	// The audit trail of the copy does not name the source client.
	_, hist := doMandant(t, ts, "kai", "globex", "GET", "/api/v1/verbuende/"+res.VerbundID.String()+"/history", "")
	if strings.Contains(string(hist), "acme") || strings.Contains(string(hist), "Muster Logistik") {
		t.Errorf("history names the source: %.300s", hist)
	}

	// The source tenant records the use as template and the export
	// (change log), without naming the target tenant.
	c, err := pgx.Connect(context.Background(), tdb.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(context.Background())
	var vorlagen, exporte, fremd int
	if err := c.QueryRow(context.Background(), `SELECT count(*) FILTER (WHERE art = 'vorlage'), count(*) FILTER (WHERE art = 'export'),
		count(*) FILTER (WHERE anderer_mandant) FROM verbund_weitergabe WHERE tenant_id = 'acme' AND verbund_id = $1`, src).Scan(&vorlagen, &exporte, &fremd); err != nil {
		t.Fatal(err)
	}
	if vorlagen != 2 || fremd != 2 || exporte < 1 {
		t.Errorf("weitergaben: %d vorlage (%d fremd), %d export", vorlagen, fremd, exporte)
	}
	var audit int
	_ = c.QueryRow(context.Background(), `SELECT count(*) FROM change_event WHERE tenant_id = 'acme' AND entity_type = 'verbund_weitergabe'
		AND after->>'art' = 'vorlage' AND reason = 'Verbund als Vorlage verwendet' AND after::text NOT LIKE '%globex%'`).Scan(&audit)
	if audit != 2 {
		t.Errorf("change log entries for the template use: %d", audit)
	}

	// Source unchanged.
	nachher := export("alice", "", src)
	if len(nachher.Umsetzung) != len(vorher.Umsetzung) || len(nachher.Objekte) != 2 || nachher.Verbund.Name != "Muster Logistik" {
		t.Error("source changed")
	}

	// Refusals.
	if c, _ := do(t, ts, "carol", "POST", "/api/v1/verbuende/aus-vorlage", req("X", "")); c != 403 {
		t.Errorf("carol (not in acme) copies from acme: %d", c)
	}
	if c, _ := do(t, ts, "bob", "POST", "/api/v1/verbuende/aus-vorlage", `{"quelleMandant":"acme","quelleVerbundId":"`+src+`","name":"X"}`); c != 403 {
		t.Errorf("reader creates a Verbund: %d", c)
	}
	if c, _ := do(t, ts, "uta", "POST", "/api/v1/verbuende/aus-vorlage", `{"quelleMandant":"acme","quelleVerbundId":"`+src+`","name":"X"}`); c != 403 {
		t.Errorf("auditor creates a Verbund: %d", c)
	}
	// A copy starts restricted: eve may only read "Intern", her copy must
	// not open it to the tenant (bob reads every open Verbund).
	do(t, ts, "eve", "GET", "/api/v1/me", "")
	do(t, ts, "bob", "GET", "/api/v1/me", "")
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Intern","zugriffBeschraenkt":true}`)
	intern := mustJSON[Verbund](t, code, 201, body).ID.String()
	do(t, ts, "alice", "POST", "/api/v1/verbuende/"+intern+"/zielobjekte", `{"typ":"anwendung","name":"Geheimprojekt X","attribute":{}}`)
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+intern+"/zugriff", `{"beschraenkt":true,"personen":[{"username":"eve","zugriff":"lesen"}]}`); c != 200 {
		t.Fatalf("zugriff: %d %s", c, b)
	}
	code, body = do(t, ts, "eve", "POST", "/api/v1/verbuende/aus-vorlage", `{"quelleMandant":"acme","quelleVerbundId":"`+intern+`","name":"Eves Kopie"}`)
	ek := mustJSON[ArchivImportErgebnis](t, code, 201, body).VerbundID.String()
	if c, _ := do(t, ts, "bob", "GET", "/api/v1/verbuende/"+ek+"/zielobjekte", ""); c != 404 {
		t.Errorf("reader sees the copy of a restricted Verbund: %d", c)
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/verbuende/"+ek, "")
	if v := mustJSON[Verbund](t, code, 200, body); v.MeinZugriff != "bearbeiten" {
		t.Errorf("creator access: %q", v.MeinZugriff)
	}

	// A Verbund the person cannot see behaves as if it did not exist.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Geheim","zugriffBeschraenkt":true}`)
	geheim := mustJSON[Verbund](t, code, 201, body).ID.String()
	if c, _ := doMandant(t, ts, "kai", "globex", "POST", "/api/v1/verbuende/aus-vorlage",
		`{"quelleMandant":"acme","quelleVerbundId":"`+geheim+`","name":"X"}`); c != 404 {
		t.Errorf("hidden source: %d", c)
	}
	if _, b := doMandant(t, ts, "kai", "globex", "GET", "/api/v1/verbuende/vorlagen", ""); strings.Contains(string(b), "Geheim") {
		t.Error("hidden Verbund listed as template")
	}
	// Access limited to some frameworks: no complete copy.
	do(t, ts, "eve", "GET", "/api/v1/me", "") // known person (signed in once)
	code, body = do(t, ts, "alice", "POST", "/api/v1/gruppen", `{"name":"NIS2-Team"}`)
	gr := mustJSON[Gruppe](t, code, 201, body)
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/gruppen/"+gr.ID.String()+"/mitglieder", `{"usernames":["eve"]}`); c != 200 {
		t.Fatalf("mitglieder: %d %s", c, b)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende",
		`{"name":"Teilweise","zugriffBeschraenkt":true,"katalogIds":["`+ids["GSPP"]+`","`+ids["NIS2"]+`"]}`)
	teil := mustJSON[Verbund](t, code, 201, body).ID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+teil+"/zugriff",
		`{"beschraenkt":true,"gruppen":[{"gruppeId":"`+gr.ID.String()+`","zugriff":"bearbeiten","regelwerke":["nis2"]}]}`); c != 200 {
		t.Fatalf("zugriff: %d %s", c, b)
	}
	if c, _ := do(t, ts, "eve", "GET", "/api/v1/verbuende/"+teil, ""); c != 200 {
		t.Fatalf("eve does not see the limited Verbund: %d", c)
	}
	if c, _ := do(t, ts, "eve", "POST", "/api/v1/verbuende/aus-vorlage",
		`{"quelleMandant":"acme","quelleVerbundId":"`+teil+`","name":"X"}`); c != 403 {
		t.Errorf("framework-limited copy: %d", c)
	}
	if c, _ := do(t, ts, "alice", "POST", "/api/v1/verbuende/aus-vorlage", `{"quelleMandant":"acme","name":"X"}`); c != 400 {
		t.Errorf("missing source: %d", c)
	}

	// Mark as template (managing role), the copy names it as its basis.
	if c, _ := do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+src+"/vorlage", `{"titel":"X"}`); c != 403 {
		t.Errorf("editor marks template: %d", c)
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+src+"/vorlage",
		`{"titel":"Profil Spedition","herausgeber":"Beratung Muster","version":"2.1","quelle":"intern","branche":"Logistik"}`); c != 200 {
		t.Fatalf("vorlage: %d %s", c, b)
	}
	code, body = doMandant(t, ts, "kai", "globex", "GET", "/api/v1/verbuende/vorlagen", "")
	qs = mustJSON[VorlagenAntwort](t, code, 200, body)
	for _, m := range qs.Mandanten {
		if m.Mandant == "acme" && (m.Verbuende[0].Vorlage == nil || m.Verbuende[0].Vorlage.Titel != "Profil Spedition" || m.Verbuende[0].Vorlage.Branche != "Logistik") {
			t.Errorf("marked template not first: %+v", m.Verbuende[0])
		}
	}
	code, body = doMandant(t, ts, "kai", "globex", "POST", "/api/v1/verbuende/aus-vorlage", req("Globex aus Profil", ""))
	ausProfil := mustJSON[ArchivImportErgebnis](t, code, 201, body)
	code, body = doMandant(t, ts, "kai", "globex", "GET", "/api/v1/verbuende/"+ausProfil.VerbundID.String(), "")
	// From another tenant: neutral, no free text of the other client.
	if v := mustJSON[Verbund](t, code, 200, body); v.Herkunft == nil || v.Herkunft.Titel != "Verbund aus einem anderen Mandanten" ||
		v.Herkunft.Herausgeber != "" || v.Herkunft.Art != "anderer_mandant" || v.Vorlage != nil {
		t.Errorf("herkunft: %+v vorlage %+v", v.Herkunft, v.Vorlage)
	}
	// Export and re-import keep the template marking.
	_, arch := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+src+"/export?format=basalt", "")
	if c, res, raw := uploadArchiv(t, ts, "alice", arch, false); c != 200 || !res.Vorlage {
		t.Errorf("re-import template: %d %s", c, raw)
	}
	if c, _ := do(t, ts, "alice", "DELETE", "/api/v1/verbuende/"+src+"/vorlage", ""); c != 204 {
		t.Errorf("unmark: %d", c)
	}

	// Shipped template.
	code, body = do(t, ts, "eve", "POST", "/api/v1/verbuende/aus-vorlage", `{"mitgeliefert":"`+qs.Mitgeliefert[0].Schluessel+`","name":"Tischlerei Holz"}`)
	geliefert := mustJSON[ArchivImportErgebnis](t, code, 201, body)
	if geliefert.Zaehler["objekte"] != 8 || geliefert.Zaehler["schutzbedarf"] != 3 {
		t.Errorf("shipped template: %+v", geliefert.Zaehler)
	}
	code, body = do(t, ts, "eve", "GET", "/api/v1/verbuende/"+geliefert.VerbundID.String(), "")
	if v := mustJSON[Verbund](t, code, 200, body); v.Herkunft == nil || v.Herkunft.Art != "mitgeliefert" || v.MeinZugriff != "bearbeiten" {
		t.Errorf("shipped template herkunft: %+v zugriff %q", v.Herkunft, v.MeinZugriff)
	}
	// The dialog sends the unused source fields as empty strings.
	if c, b := do(t, ts, "eve", "POST", "/api/v1/verbuende/aus-vorlage", `{"mitgeliefert":"`+qs.Mitgeliefert[0].Schluessel+`","quelleMandant":"","quelleVerbundId":"","name":"Tischlerei Probe","schutzbedarf":false,"details":false,"probelauf":true}`); c != 200 {
		t.Errorf("shipped template with empty source fields: %d %s", c, b)
	}
	if c, _ := do(t, ts, "eve", "POST", "/api/v1/verbuende/aus-vorlage", `{"mitgeliefert":"../../etc/passwd","name":"X"}`); c != 404 {
		t.Errorf("path traversal: %d", c)
	}

	// The approach follows the catalogs also in a copy: NIS2 only → "keine".
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Nur NIS2","katalogIds":["`+ids["NIS2"]+`"]}`)
	nis := mustJSON[Verbund](t, code, 201, body)
	if nis.Vorgehensweise != "keine" {
		t.Fatalf("source approach: %q", nis.Vorgehensweise)
	}
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/aus-vorlage", `{"quelleMandant":"acme","quelleVerbundId":"`+nis.ID.String()+`","name":"NIS2 Kopie"}`)
	kopie := mustJSON[ArchivImportErgebnis](t, code, 201, body)
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+kopie.VerbundID.String(), "")
	if v := mustJSON[Verbund](t, code, 200, body); v.Vorgehensweise != "keine" {
		t.Errorf("copy approach: %q, want keine", v.Vorgehensweise)
	}
}
