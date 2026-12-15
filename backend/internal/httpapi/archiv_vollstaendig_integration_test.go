package httpapi

import (
	"testing"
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
