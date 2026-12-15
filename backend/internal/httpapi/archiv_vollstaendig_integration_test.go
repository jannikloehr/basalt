package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/catalog"
)

// A restricted Verbund stays restricted after export and import: the copy
// is visible to the importing person only, grants are not carried.
func TestArchivEingeschraenkt(t *testing.T) {
	ts, _ := newDBServer(t)
	do(t, ts, "eve", "GET", "/api/v1/me", "") // eve known in the tenant
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Vertraulich"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/zugriff", `{"beschraenkt":true,"personen":[{"username":"eve","zugriff":"bearbeiten"}]}`); c != 200 {
		t.Fatalf("zugriff: %d %s", c, b)
	}
	code, raw := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/export", "")
	a := mustJSON[Archiv](t, code, 200, raw)
	if !a.Verbund.ZugriffBeschraenkt || len(a.Hinweise) == 0 {
		t.Fatalf("restriction not in archive: %+v %v", a.Verbund, a.Hinweise)
	}
	c, res, s := uploadArchiv(t, ts, "alice", raw, false)
	if c != 200 || res.VerbundID == nil {
		t.Fatalf("import: %d %s", c, s)
	}
	neu := res.VerbundID.String()
	if c, _ := do(t, ts, "eve", "GET", "/api/v1/verbuende/"+neu, ""); c != 404 {
		t.Errorf("grant carried over or copy open to the tenant: eve gets %d", c)
	}
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+neu, "")
	if v := mustJSON[Verbund](t, code, 200, body); !v.ZugriffBeschraenkt {
		t.Errorf("imported copy not restricted")
	}
}

// BCM, SoA, TISAX and the network plan layout travel with the archive
// (version 2); version-1 archives stay importable; invalid content from a
// hand-made archive is refused like in the application.
func TestArchivModule(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, k, kraw := uploadKatalog(t, ts, "alice", "isa.xlsx", isaTestdatei(t), false, map[string]string{"typ": "tisax", "titel": "ISA Test"})
	if code != 200 {
		t.Fatalf("isa: %d %s", code, kraw)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Module"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	var gspp string
	for _, x := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if x.Kuerzel == "GSPP" {
			gspp = x.ID.String()
		}
	}
	if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/kataloge", `{"katalogIds":["`+gspp+`","`+k.Katalog.ID.String()+`"]}`); c != 204 {
		t.Fatalf("kataloge: %d %s", c, b)
	}
	mk := func(typ, name string) string {
		code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"`+typ+`","name":"`+name+`"}`)
		return mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	}
	gp, srv := mk("geschaeftsprozess", "Auftragsannahme"), mk("it_system", "Server")
	pruefe := func(c int, b []byte, was string) {
		t.Helper()
		if c != 200 {
			t.Fatalf("%s: %d %s", was, c, b)
		}
	}
	c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bia/"+gp, `{"schaden":{"finanziell":[1,4,4]},"rto":12,"rpo":4,"notbetrieb":"Telefon","version":0}`)
	pruefe(c, b, "bia")
	c, b = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/bcm-ressourcen/"+srv, `{"waz":48,"rpoIst":24,"version":0}`)
	pruefe(c, b, "ressource")
	c, b = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/soa/7.4", `{"anwendbar":false,"begruendung":"Cloud","version":0}`)
	pruefe(c, b, "soa")
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/tisax", "")
	aid := mustJSON[TisaxResponse](t, code, 200, body).Kontrollen[0].AnforderungID.String()
	c, b = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/tisax/"+aid, `{"reifegrad":2,"bemerkung":"Entwurf","version":0}`)
	pruefe(c, b, "tisax")
	c, b = do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/netzplan/layout", `{"positionen":{"`+srv+`":{"x":321,"y":45}},"version":0}`)
	pruefe(c, b, "netzplan")

	code, raw := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/export", "")
	a := mustJSON[Archiv](t, code, 200, raw)
	if a.Version != 2 || len(a.Bia) != 1 || len(a.BcmRessourcen) != 1 || len(a.Soa) != 1 || len(a.Tisax) != 1 || len(a.Netzplan) != 1 {
		t.Fatalf("export: v%d bia=%d res=%d soa=%d tisax=%d netz=%d", a.Version, len(a.Bia), len(a.BcmRessourcen), len(a.Soa), len(a.Tisax), len(a.Netzplan))
	}
	c2, res, s := uploadArchiv(t, ts, "alice", raw, false)
	if c2 != 200 || res.Zaehler["bia"] != 1 || res.Zaehler["bcmRessourcen"] != 1 || res.Zaehler["soa"] != 1 || res.Zaehler["tisax"] != 1 || res.Zaehler["netzplan"] != 1 {
		t.Fatalf("import: %d %s", c2, s)
	}
	code, raw2 := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+res.VerbundID.String()+"/export", "")
	a2 := mustJSON[Archiv](t, code, 200, raw2)
	name := func(a Archiv, id string) string {
		for _, o := range a.Objekte {
			if o.ID == id {
				return o.Name
			}
		}
		return "?"
	}
	if name(a2, a2.Bia[0].Zielobjekt) != "Auftragsannahme" || *a2.Bia[0].Rto != 12 || a2.Bia[0].Schaden["finanziell"][1] != 4 || a2.Bia[0].Notbetrieb != "Telefon" {
		t.Errorf("bia: %+v", a2.Bia[0])
	}
	if name(a2, a2.BcmRessourcen[0].Zielobjekt) != "Server" || *a2.BcmRessourcen[0].Waz != 48 {
		t.Errorf("ressource: %+v", a2.BcmRessourcen[0])
	}
	if a2.Soa[0].Control != "7.4" || a2.Soa[0].Anwendbar || a2.Soa[0].Begruendung != "Cloud" {
		t.Errorf("soa: %+v", a2.Soa[0])
	}
	if a2.Tisax[0].Anforderung != a.Tisax[0].Anforderung || *a2.Tisax[0].Reifegrad != 2 {
		t.Errorf("tisax: %+v", a2.Tisax[0])
	}
	for id, p := range a2.Netzplan {
		if name(a2, id) != "Server" || p.X != 321 {
			t.Errorf("netzplan: %s %+v", id, p)
		}
	}

	// Version 1 (older instance, stored Stände) is still accepted.
	v1 := bytes.Replace(raw, []byte(`"version": 2`), []byte(`"version": 1`), 1)
	if c, _, s := uploadArchiv(t, ts, "alice", v1, true); c != 200 {
		t.Errorf("version 1: %d %s", c, s)
	}
	if c, _, _ := uploadArchiv(t, ts, "alice", bytes.Replace(raw, []byte(`"version": 2`), []byte(`"version": 3`), 1), true); c != 422 {
		t.Errorf("future version accepted: %d", c)
	}
	// A hand-made BIA with RTO above the tolerable outage is refused.
	kaputt := bytes.Replace(raw, []byte(`"rto": 12`), []byte(`"rto": 9999`), 1)
	if c, _, s := uploadArchiv(t, ts, "alice", kaputt, true); c != 422 {
		t.Errorf("invalid BIA accepted: %d %s", c, s)
	}
}

// Audits travel with checklist and follow-up of findings; assignments do
// not (other instance, other people); a hand-made archive cannot fake a
// four-eyes effectiveness check.
func TestArchivAudits(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	do(t, ts, "eve", "GET", "/api/v1/me", "")
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/audit-vorhaben", `{"titel":"Internes Audit","art":"intern","auditor":"Frau Prüf","auswahl":{"modus":"alle"}}`)
	audit := mustJSON[AuditDTO](t, code, 201, body)
	code, body = do(t, ts, "alice", "GET", "/api/v1/audit-vorhaben/"+audit.ID.String(), "")
	detail := mustJSON[AuditDetail](t, code, 200, body)
	p := detail.Pruefpunkte[0]
	pp := "/api/v1/audit-pruefpunkte/" + p.ID.String()
	version := p.Version
	schritt := func(token, pfad, json string) {
		t.Helper()
		c, b := do(t, ts, token, "PUT", pfad, strings.Replace(json, "}", fmt.Sprintf(`,"version":%d}`, version), 1))
		version = mustJSON[PruefpunktDTO](t, c, 200, b).Version
	}
	schritt("uta", pp, `{"ergebnis":"nebenabweichung","feststellung":"Schulung fehlt","massnahme":"Schulung nachholen","termin":"2026-01-31"}`)
	schritt("alice", pp+"/verfolgung", `{"zugewiesenAn":"eve","verfolgung":"offen"}`)
	schritt("eve", pp+"/verfolgung", `{"zugewiesenAn":"eve","verfolgung":"umgesetzt","ursache":"Kein Plan","umsetzungVermerk":"Schulung am 10.01."}`)
	schritt("uta", pp+"/verfolgung", `{"zugewiesenAn":"eve","verfolgung":"geschlossen","ursache":"Kein Plan","umsetzungVermerk":"Schulung am 10.01.","wirksamkeit":"Stichprobe belegt"}`)

	code, raw := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/export", "")
	a := mustJSON[Archiv](t, code, 200, raw)
	if len(a.Audits) != 1 || len(a.Audits[0].Pruefpunkte) != len(detail.Pruefpunkte) {
		t.Fatalf("audits: %+v", a.Audits)
	}
	c, res, s := uploadArchiv(t, ts, "alice", raw, false)
	if c != 200 || res.Zaehler["audits"] != 1 || res.Zaehler["pruefpunkte"] != len(detail.Pruefpunkte) || !strings.Contains(strings.Join(res.Warnungen, "|"), "Zuweisung") {
		t.Fatalf("import: %d %s", c, s)
	}
	code, raw2 := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+res.VerbundID.String()+"/export", "")
	a2 := mustJSON[Archiv](t, code, 200, raw2)
	au := a2.Audits[0]
	if au.Titel != "Internes Audit" || au.Auditor != "Frau Prüf" || au.Status != a.Audits[0].Status {
		t.Errorf("audit: %+v", au)
	}
	var f *ArchivPruefpunkt
	for i := range au.Pruefpunkte {
		if au.Pruefpunkte[i].Ergebnis == "nebenabweichung" {
			f = &au.Pruefpunkte[i]
		}
	}
	if f == nil || f.Verfolgung != "geschlossen" || f.UmgesetztVon != "eve" || f.GeprueftVon != "uta" || !strings.HasPrefix(f.Wirksamkeit, "Stichprobe belegt [Übernommen aus Basalt-Archiv am ") ||
		f.GeprueftAm == nil || f.ZugewiesenAn != "" || *f.Termin != "2026-01-31" {
		t.Errorf("finding: %+v", f)
	}
	// A consultant imports the checklist without results and findings.
	c, res, s = uploadArchiv(t, ts, "ben", raw, false)
	if c != 200 || !strings.Contains(strings.Join(res.Warnungen, "|"), "Prüfergebnis") {
		t.Fatalf("consultant import: %d %s", c, s)
	}
	code, raw3 := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+res.VerbundID.String()+"/export", "")
	for _, p := range mustJSON[Archiv](t, code, 200, raw3).Audits[0].Pruefpunkte {
		if p.Ergebnis != "offen" || p.Verfolgung != "offen" || p.GeprueftVon != "" {
			t.Errorf("result imported by a consultant: %+v", p)
		}
	}
	// The same person cannot have implemented and checked the effectiveness.
	gefaelscht := bytes.Replace(raw, []byte(`"geprueftVon": "uta"`), []byte(`"geprueftVon": "eve"`), 1)
	if bytes.Equal(gefaelscht, raw) {
		t.Fatal("test archive without geprueftVon")
	}
	if c, _, s := uploadArchiv(t, ts, "alice", gefaelscht, true); c != 422 || !strings.Contains(s, "Prüfpunkt") {
		t.Errorf("faked four-eyes check accepted: %d %s", c, s)
	}
}

// The approval of an accepted risk travels with its date; one that breaks
// the four-eyes principle is not taken over.
func TestArchivRisikoFreigabe(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Risiken"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, raw := do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+vid+"/risiken", `{"gefaehrdung":"G 0.1","haeufigkeit":2,"auswirkung":2,"behandlung":"akzeptanz","begruendung":"Restrisiko tragbar"}`)
	r := mustJSON[RisikoDTO](t, code, 200, raw)
	code, raw = do(t, ts, "alice", "POST", "/api/v1/risiken/"+r.ID.String()+"/freigabe", `{"entscheidung":"erteilt","kommentar":"einverstanden","version":`+itoa(int(r.Version))+`}`)
	frei := mustJSON[RisikoDTO](t, code, 200, raw)

	code, raw = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/export", "")
	a := mustJSON[Archiv](t, code, 200, raw)
	if x := a.Risiken[0]; x.Freigabe != "erteilt" || x.FreigabeVon != "alice" || x.GeaendertVon != "eve" {
		t.Fatalf("export: %+v", x)
	}
	c, res, s := uploadArchiv(t, ts, "alice", raw, false)
	if c != 200 || res.Zaehler["freigaben"] != 1 {
		t.Fatalf("import: %d %s", c, s)
	}
	code, raw2 := do(t, ts, "alice", "GET", "/api/v1/verbuende/"+res.VerbundID.String()+"/risikoanalyse", "")
	var neu *RisikoDTO
	for _, o := range mustJSON[RisikoanalyseResponse](t, code, 200, raw2).Objekte {
		for _, g := range o.Gefaehrdungen {
			if g.Risiko != nil {
				neu = g.Risiko
			}
		}
	}
	if neu == nil || neu.Freigabe != "erteilt" || neu.FreigabeVon != "alice" || neu.FreigabeAm == nil || !neu.FreigabeAm.Equal(*frei.FreigabeAm) || !strings.HasPrefix(neu.FreigabeKommentar, "einverstanden [Übernommen aus Basalt-Archiv am ") {
		t.Errorf("approval after import: %+v", neu)
	}
	// A consultant may import but not approve: the approval stays out.
	if c, res, s := uploadArchiv(t, ts, "ben", raw, true); c != 200 || res.Zaehler["freigaben"] != 0 || !strings.Contains(strings.Join(res.Warnungen, "|"), "Risikofreigabe") {
		t.Errorf("consultant import of an approval: %d %s", c, s)
	}
	// A rejection needs a comment, as in the application.
	ohne := bytes.Replace(bytes.Replace(raw, []byte(`"freigabe": "erteilt"`), []byte(`"freigabe": "abgelehnt"`), 1), []byte(`"freigabeKommentar": "einverstanden"`), []byte(`"freigabeKommentar": ""`), 1)
	if c, res, _ := uploadArchiv(t, ts, "alice", ohne, true); c != 200 || res.Zaehler["freigaben"] != 0 {
		t.Errorf("rejection without comment taken over: %d %+v", c, res.Zaehler)
	}
	// Approved by the person who last changed it: not taken over.
	selbst := bytes.Replace(raw, []byte(`"freigabeVon": "alice"`), []byte(`"freigabeVon": "eve"`), 1)
	if c, res, s := uploadArchiv(t, ts, "alice", selbst, true); c != 200 || res.Zaehler["freigaben"] != 0 || !strings.Contains(strings.Join(res.Warnungen, "|"), "Vier-Augen") {
		t.Errorf("self-approval: %d %s", c, s)
	}
}

// Comments travel with author name, date and thread, without usernames and
// mentions (no tasks for other people); a Stand does not keep them.
func TestArchivKommentare(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"uta", "eve"} {
		do(t, ts, u, "GET", "/api/v1/me", "")
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"Werk"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/modellierung", "")
	aid := mustJSON[ModellierungResponse](t, code, 200, body).Ziele[0].Eintraege[0].AnforderungID.String()
	base := "/api/v1/verbuende/" + vid + "/kommentare"
	code, body = do(t, ts, "uta", "POST", base, `{"objekt":"umsetzung","anforderungId":"`+aid+`","text":"@eve Wo liegt der Nachweis?"}`)
	k := mustJSON[KommentarDTO](t, code, 201, body)
	code, body = do(t, ts, "eve", "POST", base, `{"antwortAuf":"`+k.ID.String()+`","text":"Im Ordner Richtlinien."}`)
	mustJSON[KommentarDTO](t, code, 201, body)
	if c, _ := do(t, ts, "uta", "POST", "/api/v1/kommentare/"+k.ID.String()+"/erledigt", `{"erledigt":true}`); c != 200 {
		t.Fatalf("erledigt: %d", c)
	}
	code, raw := do(t, ts, "eve", "PUT", "/api/v1/verbuende/"+vid+"/risiken", `{"gefaehrdung":"G 0.1","haeufigkeit":2,"auswirkung":2,"behandlung":"offen"}`)
	r := mustJSON[RisikoDTO](t, code, 200, raw)
	code, body = do(t, ts, "alice", "POST", base, `{"objekt":"risiko","risikoId":"`+r.ID.String()+`","text":"@uta Bitte bewerten"}`)
	mustJSON[KommentarDTO](t, code, 201, body)

	code, raw = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/export", "")
	if a := mustJSON[Archiv](t, code, 200, raw); len(a.Kommentare) != 3 {
		t.Fatalf("export: %+v", a.Kommentare)
	}
	c, res, s := uploadArchiv(t, ts, "alice", raw, false)
	if c != 200 || res.Zaehler["kommentare"] != 3 {
		t.Fatalf("import: %d %s", c, s)
	}
	// Hand-made comments: a target missing for its kind, an unknown kind and
	// a reply to a reply are skipped, the import still succeeds.
	var ar Archiv
	_ = json.Unmarshal(raw, &ar)
	erst := ar.Kommentare[0].Erstellt
	antwortID := ""
	for _, k := range ar.Kommentare {
		if k.AntwortAuf != "" {
			antwortID = k.ID
		}
	}
	ar.Kommentare = append(ar.Kommentare,
		ArchivKommentar{ID: "x1", Objekt: "zielobjekt", Text: "ohne Ziel", Erstellt: erst},
		ArchivKommentar{ID: "x2", Objekt: "geheim", Text: "unbekannt", Erstellt: erst},
		ArchivKommentar{ID: "x3", Objekt: "verbund", AntwortAuf: antwortID, Text: "Antwort auf Antwort", Erstellt: erst},
		ArchivKommentar{ID: "x4", Objekt: "verbund", Text: "gültig", Erstellt: erst})
	kaputt, _ := json.Marshal(ar)
	if c, r2, s := uploadArchiv(t, ts, "alice", kaputt, false); c != 200 || r2.Zaehler["kommentare"] != 4 {
		t.Errorf("hand-made comments: %d %s", c, s)
	}
	neu := "/api/v1/verbuende/" + res.VerbundID.String() + "/kommentare"
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+res.VerbundID.String()+"/modellierung", "")
	aid2 := mustJSON[ModellierungResponse](t, code, 200, body).Ziele[0].Eintraege[0].AnforderungID.String()
	code, body = do(t, ts, "alice", "GET", neu+"?objekt=umsetzung&anforderung="+aid2, "")
	l := mustJSON[[]KommentarDTO](t, code, 200, body)
	if len(l) != 2 || l[0].AutorName != "Uta Auditorin" || !l[0].Erledigt || !l[0].CreatedAt.Equal(k.CreatedAt) || len(l[0].Erwaehnt) != 0 || l[0].Autor != "" ||
		l[1].AntwortAuf == nil || *l[1].AntwortAuf != l[0].ID {
		t.Errorf("thread after import: %+v", l)
	}
	// No task for uta from the imported mention.
	code, body = do(t, ts, "uta", "GET", "/api/v1/rueckfragen", "")
	for _, rf := range mustJSON[[]Rueckfrage](t, code, 200, body) {
		if rf.VerbundID.String() == res.VerbundID.String() {
			t.Errorf("imported mention creates a task: %+v", rf)
		}
	}
	// A Stand records the state, not the discussion.
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/staende", `{"titel":"Stand"}`)
	st := mustJSON[StandDTO](t, code, 201, body)
	code, body = do(t, ts, "alice", "GET", "/api/v1/verbuende/"+vid+"/staende/"+st.ID.String()+"/archiv", "")
	if a := mustJSON[Archiv](t, code, 200, body); len(a.Kommentare) != 0 {
		t.Errorf("Stand with comments: %d", len(a.Kommentare))
	}
}
