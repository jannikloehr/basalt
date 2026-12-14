package httpapi

import (
	"context"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/grc-tool/grc-tool/backend/internal/auth"
	"github.com/grc-tool/grc-tool/backend/internal/keycloak"
	"github.com/grc-tool/grc-tool/backend/internal/store/db"
)

// Personen & Rechte: who may do what in the selected tenant, and where each
// right comes from (Keycloak or Basalt) – the basis of the access review.
//
//	Keycloak (identity provider)          Basalt (this database)
//	  realm role isb ─────────┐            app group "NIS2-Team" ──┐
//	  /tenants/acme/editor ───┼─► role     Verbund access list ────┼─► Verbünde
//	  IdP group /teams/… ─────┘            (person or group)        ┘
//
// With the Keycloak service account the accounts are read live (including
// accounts that never signed in); without it the roles are those of each
// person's last sign-in.

type PersonenAntwort struct {
	Quelle   string    `json:"quelle"` // keycloak | anmeldung
	Stand    time.Time `json:"stand"`
	Betrieb  string    `json:"betrieb"`
	Personen []Person  `json:"personen"`
	// OffeneVerbuende: not restricted – everyone of the tenant sees them
	// according to their role.
	OffeneVerbuende []string `json:"offeneVerbuende"`
	Hinweise        []string `json:"hinweise"`
}

type Person struct {
	Username      string        `json:"username"`
	Name          string        `json:"name"`
	ZuletztAktiv  *time.Time    `json:"zuletztAktiv,omitempty"`
	NieAngemeldet bool          `json:"nieAngemeldet"`
	KontoAktiv    *bool         `json:"kontoAktiv,omitempty"` // Keycloak only
	Rechte        []PersonRecht `json:"rechte"`
	Hinweise      []string      `json:"hinweise"`
}

type PersonRecht struct {
	Art        string `json:"art"`        // rolle | gruppe | verbund
	Gegenstand string `json:"gegenstand"` // "ISB", "Gruppe NIS2-Team", "Verbund Werk 1"
	Detail     string `json:"detail"`     // "bearbeiten · NIS2"
	Herkunft   string `json:"herkunft"`   // where it is granted
	Verwaltung string `json:"verwaltung"` // keycloak | basalt
	Schluessel string `json:"schluessel"` // stable key (access review)
}

var rollenName = map[string]string{
	auth.RoleAdmin: "Administration", auth.RoleISB: "ISB", auth.RoleEditor: "Bearbeitung",
	auth.RoleBerater: "Beratung", auth.RoleAuditor: "Auditor", auth.RoleReader: "Lesen",
}

const inaktivNach = 90 * 24 * time.Hour

func (s *Server) getPersonen(w http.ResponseWriter, r *http.Request) {
	res, err := s.personenErmitteln(r)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) personenErmitteln(r *http.Request) (*PersonenAntwort, error) {
	ctx := r.Context()
	p := principal(r)
	sc := scope(r)
	res := &PersonenAntwort{Quelle: "anmeldung", Stand: time.Now().UTC(), Betrieb: p.Betrieb, OffeneVerbuende: []string{}, Hinweise: []string{}}
	personen := map[string]*Person{}
	person := func(u, name string) *Person {
		x := personen[u]
		if x == nil {
			x = &Person{Username: u, Name: name, NieAngemeldet: true, Rechte: []PersonRecht{}, Hinweise: []string{}}
			personen[u] = x
		}
		if x.Name == "" {
			x.Name = name
		}
		return x
	}
	recht := func(u string, pr PersonRecht) {
		x := person(u, "")
		for _, v := range x.Rechte {
			if v.Schluessel == pr.Schluessel {
				return
			}
		}
		x.Rechte = append(x.Rechte, pr)
	}

	// Live accounts from Keycloak, if configured.
	var live bool
	if kc := s.Options.Keycloak; kc != nil {
		if err := s.personenAusKeycloak(ctx, kc, p, res, person, recht); err != nil {
			s.log.Warn("personen: keycloak not readable, falling back to sign-ins", "err", err, "tenant", p.TenantID)
			res.Hinweise = append(res.Hinweise, "Keycloak war nicht erreichbar; angezeigt wird der Stand der letzten Anmeldung.")
			for k := range personen {
				delete(personen, k)
			}
		} else {
			live = true
			res.Quelle = "keycloak"
		}
	}

	err := s.tx.InTenant(ctx, sc, func(q db.Querier) error {
		bs, err := q.ListBenutzer(ctx, sc.TenantID)
		if err != nil {
			return err
		}
		for _, b := range bs {
			x := person(b.Username, b.Name)
			t := b.ZuletztAktiv
			x.ZuletztAktiv, x.NieAngemeldet = &t, false
			if live {
				continue
			}
			for _, rl := range b.Rollen {
				if n, ok := rollenName[rl]; ok {
					recht(b.Username, PersonRecht{Art: "rolle", Gegenstand: n, Herkunft: "Keycloak (Stand letzte Anmeldung " + t.Format("02.01.2006") + ")",
						Verwaltung: "keycloak", Schluessel: "rolle:" + rl})
				}
			}
		}

		gs, err := q.ListGruppen(ctx, sc.TenantID)
		if err != nil {
			return err
		}
		gruppenName := map[uuid.UUID]string{}
		gruppenMitglieder := map[uuid.UUID][]string{}
		for _, g := range gs {
			gruppenName[g.ID] = g.Name
			ms, err := q.ListGruppenMitglieder(ctx, db.ListGruppenMitgliederParams{TenantID: sc.TenantID, GruppeID: g.ID})
			if err != nil {
				return err
			}
			for _, m := range ms {
				gruppenMitglieder[g.ID] = append(gruppenMitglieder[g.ID], m.Username)
				pr := PersonRecht{Art: "gruppe", Gegenstand: "Gruppe " + g.Name, Herkunft: "Basalt: Mitglied von Hand eingetragen",
					Verwaltung: "basalt", Schluessel: "gruppe:" + g.ID.String()}
				if m.Quelle == "idp" {
					pr.Herkunft, pr.Verwaltung = "Identity Provider: "+g.IdpGruppe, "keycloak"
				}
				person(m.Username, m.Name)
				recht(m.Username, pr)
			}
		}

		vs, err := q.ListVerbuende(ctx, sc.TenantID)
		if err != nil {
			return err
		}
		for _, v := range vs {
			if !v.ZugriffBeschraenkt {
				res.OffeneVerbuende = append(res.OffeneVerbuende, v.Name)
				continue
			}
			bs, err := q.ListVerbundBerechtigungen(ctx, db.ListVerbundBerechtigungenParams{TenantID: sc.TenantID, VerbundID: v.ID})
			if err != nil {
				return err
			}
			for _, b := range bs {
				if abgelaufen(b.GueltigBis) {
					continue // grants nothing any more
				}
				person(b.Username, b.Name)
				recht(b.Username, PersonRecht{Art: "verbund", Gegenstand: "Verbund " + v.Name, Detail: zugriffText(b.Zugriff, b.Regelwerke) + bisText(b.GueltigBis),
					Herkunft: "Basalt: Zugriff des Verbunds", Verwaltung: "basalt", Schluessel: "verbund:" + v.ID.String()})
			}
			gbs, err := q.ListVerbundGruppenBerechtigungen(ctx, db.ListVerbundGruppenBerechtigungenParams{TenantID: sc.TenantID, VerbundID: v.ID})
			if err != nil {
				return err
			}
			for _, g := range gbs {
				if abgelaufen(g.GueltigBis) {
					continue
				}
				for _, u := range gruppenMitglieder[g.GruppeID] {
					recht(u, PersonRecht{Art: "verbund", Gegenstand: "Verbund " + v.Name, Detail: zugriffText(g.Zugriff, g.Regelwerke) + bisText(g.GueltigBis),
						Herkunft: "über Gruppe " + gruppenName[g.GruppeID], Verwaltung: "basalt",
						Schluessel: "verbund:" + v.ID.String() + ":gruppe:" + g.GruppeID.String()})
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	for _, x := range personen {
		if x.NieAngemeldet && live {
			x.Hinweise = append(x.Hinweise, "nie angemeldet")
		}
		if x.ZuletztAktiv != nil && time.Since(*x.ZuletztAktiv) > inaktivNach {
			x.Hinweise = append(x.Hinweise, "seit über 90 Tagen nicht angemeldet")
		}
		if x.KontoAktiv != nil && !*x.KontoAktiv {
			x.Hinweise = append(x.Hinweise, "Konto in Keycloak deaktiviert")
		}
		sort.Slice(x.Rechte, func(i, j int) bool {
			a, b := x.Rechte[i], x.Rechte[j]
			if a.Art != b.Art {
				return rechtRang[a.Art] < rechtRang[b.Art]
			}
			return a.Gegenstand < b.Gegenstand
		})
		res.Personen = append(res.Personen, *x)
	}
	slices.SortFunc(res.Personen, func(a, b Person) int {
		return strings.Compare(strings.ToLower(cmpOr(a.Name, a.Username)), strings.ToLower(cmpOr(b.Name, b.Username)))
	})
	if res.Personen == nil {
		res.Personen = []Person{}
	}
	if !live {
		res.Hinweise = append(res.Hinweise, "Ohne Keycloak-Anbindung zeigt Basalt nur Personen, die sich schon angemeldet haben, mit den Rollen ihrer letzten Anmeldung. Konten, die nie angemeldet waren, fehlen.")
	}
	return res, nil
}

var rechtRang = map[string]int{"rolle": 0, "gruppe": 1, "verbund": 2}

func zugriffText(zugriff string, regelwerke []string) string {
	if len(regelwerke) == 0 {
		return zugriff
	}
	return zugriff + " · " + strings.Join(regelwerke, ", ")
}

// personenAusKeycloak reads the tenant's accounts and roles live.
func (s *Server) personenAusKeycloak(ctx context.Context, kc *keycloak.Provisioner, p auth.Principal, res *PersonenAntwort,
	person func(u, name string) *Person, recht func(u string, pr PersonRecht)) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	prefix := cmpOr(s.Options.TenantGroupPrefix, "/tenants/")
	mitglieder, err := kc.Mitglieder(ctx, prefix, p.TenantID)
	if err != nil {
		return err
	}
	realm, err := kc.RealmRollen(ctx, keycloak.Rollen)
	if err != nil {
		return err
	}
	basis := strings.TrimRight(prefix, "/") + "/" + p.TenantID
	imMandant := map[string]bool{}
	aktiv := func(k keycloak.Konto) {
		x := person(k.Username, k.Name)
		a := k.Aktiv
		x.KontoAktiv = &a
		imMandant[k.Username] = true
	}
	for pfad, ks := range mitglieder {
		rolle := strings.TrimPrefix(strings.TrimPrefix(pfad, basis), "/")
		for _, k := range ks {
			aktiv(k)
			if n, ok := rollenName[rolle]; ok {
				recht(k.Username, PersonRecht{Art: "rolle", Gegenstand: n, Herkunft: "Keycloak: Gruppe " + pfad,
					Verwaltung: "keycloak", Schluessel: "rolle:" + rolle + ":gruppe"})
			}
		}
	}
	eigenbetrieb := p.Betrieb == auth.Eigenbetrieb
	for rolle, ks := range realm {
		for _, k := range ks {
			// Dienstleister: realm roles count only for members of the tenant.
			if !eigenbetrieb && !imMandant[k.Username] {
				continue
			}
			aktiv(k)
			herkunft := "Keycloak: Realm-Rolle " + rolle
			if k.Ueber != "" {
				herkunft += " über Gruppe " + k.Ueber
			}
			if !eigenbetrieb {
				herkunft += " (gilt in allen Mandanten der Person)"
				x := person(k.Username, k.Name)
				if !slices.Contains(x.Hinweise, "Realm-Rolle im Dienstleister-Betrieb") {
					x.Hinweise = append(x.Hinweise, "Realm-Rolle im Dienstleister-Betrieb")
				}
			}
			schluessel := "rolle:" + rolle + ":realm"
			if k.Ueber != "" {
				schluessel = "rolle:" + rolle + ":realmgruppe:" + k.Ueber
			}
			recht(k.Username, PersonRecht{Art: "rolle", Gegenstand: rollenName[rolle], Herkunft: herkunft,
				Verwaltung: "keycloak", Schluessel: schluessel})
		}
	}
	return nil
}

func bisText(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return ", bis " + d.Time.Format("02.01.2006")
}
