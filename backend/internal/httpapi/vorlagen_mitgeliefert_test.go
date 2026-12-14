package httpapi

import (
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/registry"
)

// Every shipped template parses, names its source and licence, and uses
// only known object and relation types.
func TestMitgelieferteVorlagen(t *testing.T) {
	keys := mitgelieferteSchluessel()
	if len(keys) < 2 {
		t.Fatalf("shipped templates: %v", keys)
	}
	for _, k := range keys {
		a, err := mitgelieferteVorlage(k)
		if err != nil {
			t.Errorf("%s: %v", k, err)
			continue
		}
		if a.Vorlage.Titel == "" || a.Vorlage.Quelle == "" || a.Vorlage.Version == "" {
			t.Errorf("%s: incomplete metadata %+v", k, a.Vorlage)
		}
		if strings.HasPrefix(k, "profil-") && !strings.Contains(a.Vorlage.Hinweis, "CC BY-SA") {
			t.Errorf("%s: licence missing in hint", k)
		}
		ids := map[string]bool{}
		for _, o := range a.Objekte {
			if _, ok := registry.ObjekttypByKey(o.Typ); !ok {
				t.Errorf("%s: unknown type %q (%s)", k, o.Typ, o.Name)
			}
			ids[o.ID] = true
		}
		for _, b := range a.Beziehungen {
			if _, ok := registry.BeziehungstypByKey(b.Typ); !ok || !ids[b.Quelle] || !ids[b.Ziel] {
				t.Errorf("%s: bad relation %+v", k, b)
			}
		}
	}
	if _, err := mitgelieferteVorlage("../vorlagen/beispiel-handwerk"); err == nil {
		t.Error("path in key accepted")
	}
}
