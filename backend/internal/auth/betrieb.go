package auth

import (
	"slices"
)

// Deployment models, chosen during the initial setup.
const (
	// Eigenbetrieb: the organisation runs the instance for itself. There is
	// exactly one tenant; every person of the identity provider belongs to
	// it with their realm roles. External consultants get accounts there.
	Eigenbetrieb = "eigenbetrieb"
	// Dienstleister: a consultancy or service provider runs the instance for
	// several clients. Each client is a registered tenant; people belong to
	// it through the groups /tenants/<id> and /tenants/<id>/<role>.
	Dienstleister = "dienstleister"
)

// Betrieb is the deployment state of the instance.
type Betrieb struct {
	Modus string // "" = initial setup pending
	// Mandant is the only tenant (Eigenbetrieb).
	Mandant string
	// Aktiv are the registered, active tenants (Dienstleister).
	Aktiv []string
}

// Resolve applies the deployment model to a verified principal.
//   - Setup pending: no tenant; only the setup and /me are usable.
//   - Eigenbetrieb: the one tenant, with realm roles plus roles of its
//     subgroups (tenant groups are optional).
//   - Dienstleister: the person's tenant groups, restricted to registered,
//     active tenants. Groups of unknown or deactivated tenants grant nothing,
//     so a typo in the identity provider cannot create a tenant.
func (b Betrieb) Resolve(p Principal) (Principal, error) {
	p.Betrieb = b.Modus
	p.TenantID = ""
	p.Roles = []string{}
	switch b.Modus {
	case Eigenbetrieb:
		roles := slices.Clone(p.RealmRoles)
		for _, m := range p.Mandanten {
			if m.ID == b.Mandant {
				for _, r := range m.Roles {
					if !slices.Contains(roles, r) {
						roles = append(roles, r)
					}
				}
			}
		}
		if roles == nil {
			roles = []string{}
		}
		p.Mandanten = []Mandant{{ID: b.Mandant, Roles: roles}}
	case Dienstleister:
		p.Mandanten = slices.DeleteFunc(slices.Clone(p.Mandanten), func(m Mandant) bool {
			return !slices.Contains(b.Aktiv, m.ID)
		})
		if len(p.Mandanten) == 0 && !p.Betreiber {
			return Principal{}, ErrNoTenant
		}
	default:
		p.Mandanten = nil
		return p, nil
	}
	if len(p.Mandanten) == 1 {
		return p.Select(p.Mandanten[0].ID)
	}
	return p, nil
}
