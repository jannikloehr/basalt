package httpapi

import "testing"

func TestNis2(t *testing.T) {
	ts, _ := newDBServer(t)
	code, body := do(t, ts, "bob", "GET", "/api/v1/nis2", "")
	if d := mustJSON[Nis2DTO](t, code, 200, body); d.Ergebnis != nil || len(d.Sektoren) < 15 {
		t.Fatalf("leer: %+v", d)
	}
	code, body = do(t, ts, "alice", "PUT", "/api/v1/nis2", `{"angaben":{"sektor":"ikt_dienste","beschaeftigte":120,"umsatzMio":20,"bilanzMio":15},"notiz":"Managed Services","version":0}`)
	if d := mustJSON[Nis2DTO](t, code, 200, body); d.Ergebnis == nil || d.Ergebnis.Kategorie != "wichtig" || d.Version != 1 {
		t.Fatalf("put: %+v", d)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/nis2", `{"angaben":{"sektor":"energie","beschaeftigte":1},"version":0}`); c != 409 {
		t.Errorf("stale version: %d", c)
	}
	if c, _ := do(t, ts, "alice", "PUT", "/api/v1/nis2", `{"angaben":{"sektor":"mond","beschaeftigte":1},"version":1}`); c != 422 {
		t.Errorf("invalid sector: %d", c)
	}
	if c, _ := do(t, ts, "bob", "PUT", "/api/v1/nis2", `{"angaben":{"sektor":"energie"},"version":1}`); c != 403 {
		t.Errorf("reader: %d", c)
	}
	code, body = do(t, ts, "carol", "GET", "/api/v1/nis2", "")
	if d := mustJSON[Nis2DTO](t, code, 200, body); d.Ergebnis != nil {
		t.Error("leaked to other tenant")
	}
}
