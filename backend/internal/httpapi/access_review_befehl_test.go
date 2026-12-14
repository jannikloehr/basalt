package httpapi

import (
	"strings"
	"testing"

	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

func TestEntzugBefehlRealmGruppe(t *testing.T) {
	s := &Server{}
	e := db.AccessReviewEintrag{Username: "gina",
		Herkunft:   "Keycloak: Realm-Rolle auditor über Gruppe /teams/revision (gilt in allen Mandanten der Person)",
		Schluessel: "gina|rolle:auditor:realmgruppe:/teams/revision"}
	b := s.entzugBefehl(e)
	if !strings.Contains(b, "group-by-path'/teams/revision' ") && !strings.Contains(b, "group-by-path/teams/revision ") {
		t.Errorf("group path: %s", b)
	}
	if strings.Contains(b, "gilt in allen") {
		t.Errorf("note leaked into command: %s", b)
	}
}
