package auth

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// The web client has fullScopeAllowed=false: a role missing from its scope
// mappings never reaches the token, and people with that role see nothing.
func TestRealmScopeMappings(t *testing.T) {
	data, err := os.ReadFile("../../../deploy/keycloak/grc-realm.json")
	if err != nil {
		t.Skip("realm export not found:", err)
	}
	var realm struct {
		ScopeMappings []struct {
			Client string   `json:"client"`
			Roles  []string `json:"roles"`
		} `json:"scopeMappings"`
	}
	if err := json.Unmarshal(data, &realm); err != nil {
		t.Fatal(err)
	}
	var web []string
	for _, m := range realm.ScopeMappings {
		if m.Client == "grc-web" {
			web = m.Roles
		}
	}
	for _, r := range append([]string{RoleAdmin}, ReadRoles...) {
		if !slices.Contains(web, r) {
			t.Errorf("role %q is not in the scope mappings of grc-web", r)
		}
	}
}
