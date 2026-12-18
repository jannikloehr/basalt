package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jannikloehr/grisma/backend/internal/catalog"
)

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func mcpSession(t *testing.T, ts *httptest.Server, token string) (*mcp.ClientSession, error) {
	t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	return c.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: ts.URL + "/api/v1/mcp",
		HTTPClient: &http.Client{Transport: bearer{token}}, MaxRetries: -1}, nil)
}

func mcpCall[T any](t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (T, *mcp.CallToolResult) {
	t.Helper()
	var out T
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if !res.IsError {
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("%s: %v %s", name, err, b)
		}
	}
	return out, res
}

func TestMCP(t *testing.T) {
	ts, tdb := newDBServer(t)
	if err := catalog.ImportBundled(context.Background(), tdb.OwnerURL, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	code, body := do(t, ts, "alice", "POST", "/api/v1/verbuende", `{"name":"KI-Plattform"}`)
	vid := mustJSON[Verbund](t, code, 201, body).ID.String()
	code, body = do(t, ts, "alice", "POST", "/api/v1/verbuende/"+vid+"/zielobjekte", `{"typ":"anwendung","name":"Chat"}`)
	app := mustJSON[Zielobjekt](t, code, 201, body).ID.String()
	do(t, ts, "alice", "PUT", "/api/v1/zielobjekte/"+app+"/schutzbedarf", `{"grundwert":"vertraulichkeit","methode":"manuell","wert":3,"begruendung":"x"}`)
	do(t, ts, "carol", "POST", "/api/v1/verbuende", `{"name":"Fremd"}`)
	code, body = do(t, ts, "alice", "GET", "/api/v1/kataloge", "")
	for _, k := range mustJSON[struct{ Kataloge []Katalog }](t, code, 200, body).Kataloge {
		if k.Kuerzel == "GSPP" {
			if c, b := do(t, ts, "alice", "PUT", "/api/v1/verbuende/"+vid+"/kataloge", `{"katalogIds":["`+k.ID.String()+`"]}`); c != 204 {
				t.Fatalf("kataloge: %d %s", c, b)
			}
		}
	}

	cs, err := mcpSession(t, ts, "bob") // reader
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil || len(tools.Tools) != 8 {
		t.Fatalf("tools: %v %v", tools, err)
	}
	for _, tool := range tools.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s not marked read-only", tool.Name)
		}
	}
	vs, _ := mcpCall[[]mcpVerbund](t, cs, "verbuende_auflisten", nil)
	if len(vs) != 1 || vs[0].Name != "KI-Plattform" {
		t.Fatalf("verbuende: %+v", vs)
	}
	zs, _ := mcpCall[[]mcpZielobjekt](t, cs, "zielobjekte_auflisten", map[string]any{"verbund_id": vid})
	if len(zs) != 1 || zs[0].Schutzbedarf["vertraulichkeit"] != 3 {
		t.Errorf("zielobjekte: %+v", zs)
	}
	ue, _ := mcpCall[mcpUebersicht](t, cs, "verbund_uebersicht", map[string]any{"verbund_id": vid})
	if ue.Zielobjekte["anwendung"] != 1 || len(ue.Kataloge) == 0 || ue.Check.Gesamt == 0 {
		t.Errorf("uebersicht: %+v", ue)
	}
	ck, _ := mcpCall[mcpCheckOut](t, cs, "grundschutz_check", map[string]any{"verbund_id": vid, "status": "offen"})
	if ck.Treffer == 0 || len(ck.Zeilen) == 0 || ck.Zeilen[0].Kennung == "" {
		t.Errorf("check: %+v", ck.Treffer)
	}
	as, _ := mcpCall[[]mcpAnforderung](t, cs, "anforderungen_suchen", map[string]any{"suche": "Risikomanagement"})
	if len(as) == 0 {
		t.Error("search found nothing")
	}
	if _, res := mcpCall[[]mcpAnforderung](t, cs, "anforderungen_suchen", map[string]any{"suche": "x"}); !res.IsError {
		t.Error("too short search accepted")
	}
	if ks, _ := mcpCall[[]Katalog](t, cs, "kataloge_auflisten", nil); len(ks) < 3 {
		t.Errorf("kataloge: %d", len(ks))
	}
	if _, res := mcpCall[mcpRisikenOut](t, cs, "risiken_auflisten", map[string]any{"verbund_id": vid}); res.IsError {
		t.Errorf("risiken: %+v", res.Content)
	}
	if _, res := mcpCall[MethodikResponse](t, cs, "methodik_check", map[string]any{"verbund_id": vid}); res.IsError {
		t.Errorf("methodik: %+v", res.Content)
	}

	// Another tenant's Verbund is invisible; invalid ids are tool errors.
	carol, err := mcpSession(t, ts, "carol")
	if err != nil {
		t.Fatal(err)
	}
	defer carol.Close()
	if _, res := mcpCall[mcpUebersicht](t, carol, "verbund_uebersicht", map[string]any{"verbund_id": vid}); !res.IsError {
		t.Error("cross-tenant read via MCP")
	}
	if _, res := mcpCall[mcpUebersicht](t, cs, "verbund_uebersicht", map[string]any{"verbund_id": "x"}); !res.IsError {
		t.Error("invalid id accepted")
	}
	// Without a token there is no MCP.
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/mcp", strings.NewReader(`{}`))
	if res, err := http.DefaultClient.Do(req); err != nil || res.StatusCode != 401 {
		t.Errorf("anonymous: %v %v", res, err)
	}
}
