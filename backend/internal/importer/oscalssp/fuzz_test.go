package oscalssp

import "testing"

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"system-security-plan":{"metadata":{"title":"System Security Plan – V"},"system-characteristics":{"system-name":"V"},"system-implementation":{"components":[{"uuid":"c1","type":"this-system","title":"V"},{"uuid":"c2","type":"software","title":"A1 App","props":[{"name":"kuerzel","value":"A1"},{"name":"anzahl","value":"3"},{"name":"schutzbedarf-vertraulichkeit","value":"hoch"}]}]},"control-implementation":{"implemented-requirements":[{"control-id":"GC.1.1","by-components":[{"component-uuid":"c2","implementation-status":{"state":"partial"}}]}]}}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Parse(data)
		if err == nil && (p == nil || len(p.Verbuende) != 1) {
			t.Fatal("plan without exactly one Verbund")
		}
	})
}
