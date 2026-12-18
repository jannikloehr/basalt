package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jannikloehr/grisma/backend/internal/auth"
	"github.com/jannikloehr/grisma/backend/internal/store/db"
)

// Cockpit is the start page: key figures across all Verbünde of the tenant.

const (
	cockpitMaxVerbuende = 50
	cockpitMaxFaellig   = 15
	cockpitMaxBereiche  = 12
)

type CockpitVerbund struct {
	ID             uuid.UUID      `json:"id"`
	Name           string         `json:"name"`
	Vorgehensweise string         `json:"vorgehensweise"`
	Zielobjekte    int            `json:"zielobjekte"`
	Check          CheckStatistik `json:"check"`
	RisikenOffen   int            `json:"risikenOffen"` // above acceptance, not treated
	Ueberfaellig   int            `json:"ueberfaellig"`
}

type CockpitAnteil struct {
	Key   string         `json:"key"`
	Titel string         `json:"titel"`
	Check CheckStatistik `json:"check"`
}

type CockpitMassnahme struct {
	VerbundID      uuid.UUID  `json:"verbundId"`
	ZielobjektID   *uuid.UUID `json:"zielobjektId"` // nil = the Verbund itself
	AnforderungID  uuid.UUID  `json:"anforderungId"`
	Verbund        string     `json:"verbund"`
	Zielobjekt     string     `json:"zielobjekt"`
	Kennung        string     `json:"kennung"`
	Titel          string     `json:"titel"`
	Status         string     `json:"status"`
	Termin         string     `json:"termin"`
	Verantwortlich string     `json:"verantwortlich"`
	Ueberfaellig   bool       `json:"ueberfaellig"`
}

type CockpitFreigabe struct {
	RisikoID      uuid.UUID `json:"risikoId"`
	VerbundID     uuid.UUID `json:"verbundId"`
	Verbund       string    `json:"verbund"`
	Gefaehrdung   string    `json:"gefaehrdung"`
	Titel         string    `json:"titel"`
	BeantragtVon  string    `json:"beantragtVon"`
	Seit          time.Time `json:"seit"`
	DarfFreigeben bool      `json:"darfFreigeben"` // role and four-eyes principle
}

type CockpitResponse struct {
	Freigaben     []CockpitFreigabe  `json:"freigaben"`
	Verbuende     []CockpitVerbund   `json:"verbuende"`
	Kataloge      []CockpitAnteil    `json:"kataloge"`
	Bereiche      []CockpitAnteil    `json:"bereiche"`
	Faellig       []CockpitMassnahme `json:"faellig"`
	Gesamt        CheckStatistik     `json:"gesamt"`
	RisikenOffen  int                `json:"risikenOffen"`
	Ueberfaellig  int                `json:"ueberfaellig"`
	Abgeschnitten bool               `json:"abgeschnitten"` // more Verbünde than evaluated
}

func addStatus(s *CheckStatistik, status string) {
	s.Gesamt++
	switch status {
	case "ja":
		s.Ja++
	case "teilweise":
		s.Teilweise++
	case "nein":
		s.Nein++
	case "entbehrlich":
		s.Entbehrlich++
	default:
		s.Offen++
	}
}

func (s *Server) getCockpit(w http.ResponseWriter, r *http.Request) {
	var res CockpitResponse
	err := s.tx.InTenant(r.Context(), scope(r), func(q db.Querier) error {
		var err error
		res, err = cockpitBerechnen(r, q, cockpitMaxFaellig)
		return err
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// cockpitBerechnen computes the key figures of the tenant of r (scope and
// principal from its context) inside a tenant transaction. maxFaellig
// limits the list of due measures.
func cockpitBerechnen(r *http.Request, q db.Querier, maxFaellig int) (CockpitResponse, error) {
	sc := scope(r)
	heute := time.Now().Format(time.DateOnly)
	res := CockpitResponse{Freigaben: []CockpitFreigabe{}, Verbuende: []CockpitVerbund{}, Kataloge: []CockpitAnteil{}, Bereiche: []CockpitAnteil{}, Faellig: []CockpitMassnahme{}}
	kataloge := map[string]*CockpitAnteil{}
	bereiche := map[string]*CockpitAnteil{}
	err := func() error {
		p := principal(r)
		fr, err := q.OffeneFreigaben(r.Context(), sc.TenantID)
		if err != nil {
			return err
		}
		for _, f := range fr {
			res.Freigaben = append(res.Freigaben, CockpitFreigabe{RisikoID: f.ID, VerbundID: f.VerbundID, Verbund: f.Verbund,
				Gefaehrdung: f.Gefaehrdung, Titel: f.Titel, BeantragtVon: f.UpdatedBy, Seit: f.UpdatedAt,
				DarfFreigeben: p.HasAnyRole(auth.ApproveRoles...) && f.UpdatedBy != p.Username})
		}
		vs, err := q.ListVerbuende(r.Context(), sc.TenantID)
		if err != nil {
			return err
		}
		if len(vs) > cockpitMaxVerbuende {
			vs, res.Abgeschnitten = vs[:cockpitMaxVerbuende], true
		}
		for _, v := range vs {
			d, err := ladeVerbundDatenIn(r, q, v.ID)
			if err != nil {
				return err
			}
			ra, err := ladeRisikoanalyse(r, q, v.ID)
			if err != nil {
				return err
			}
			cv := CockpitVerbund{ID: v.ID, Name: v.Name, Vorgehensweise: v.Vorgehensweise, Zielobjekte: len(d.Objekte),
				Check: d.Modellierung.Statistik, RisikenOffen: ra.Statistik["offen"]}
			katTitel := map[uuid.UUID]string{}
			for _, k := range d.Modellierung.Kataloge {
				katTitel[k.ID] = k.Titel
			}
			namen := map[string]string{"verbund": v.Name}
			for _, o := range d.Objekte {
				namen[o.ID.String()] = strings.TrimSpace(o.Kuerzel + " " + o.Name)
			}
			for _, z := range d.Modellierung.Ziele {
				zk := "verbund"
				if z.ZielobjektID != nil {
					zk = z.ZielobjektID.String()
				}
				for _, e := range z.Eintraege {
					a := d.Modellierung.Anforderungen[e.AnforderungID]
					kt := katTitel[a.KatalogID]
					if kataloge[kt] == nil {
						kataloge[kt] = &CockpitAnteil{Key: a.KatalogID.String(), Titel: kt}
					}
					addStatus(&kataloge[kt].Check, e.Status)
					if a.Bereich != "" {
						if bereiche[a.Bereich] == nil {
							bereiche[a.Bereich] = &CockpitAnteil{Key: a.Bereich, Titel: a.BereichTitel}
						}
						addStatus(&bereiche[a.Bereich].Check, e.Status)
					}
					u, ok := d.Modellierung.Umsetzung[zk+":"+e.AnforderungID.String()]
					if !ok || u.Termin == nil || *u.Termin == "" || e.Status == "ja" || e.Status == "entbehrlich" {
						continue
					}
					m := CockpitMassnahme{VerbundID: v.ID, ZielobjektID: z.ZielobjektID, AnforderungID: e.AnforderungID, Verbund: v.Name, Zielobjekt: namen[zk], Kennung: a.Kennung, Titel: a.Titel,
						Status: e.Status, Termin: *u.Termin, Verantwortlich: u.Verantwortlich, Ueberfaellig: *u.Termin < heute}
					if m.Ueberfaellig {
						cv.Ueberfaellig++
					}
					res.Faellig = append(res.Faellig, m)
				}
			}
			res.Verbuende = append(res.Verbuende, cv)
			res.RisikenOffen += cv.RisikenOffen
			res.Ueberfaellig += cv.Ueberfaellig
			g := &res.Gesamt
			g.Gesamt += cv.Check.Gesamt
			g.Offen += cv.Check.Offen
			g.Ja += cv.Check.Ja
			g.Teilweise += cv.Check.Teilweise
			g.Nein += cv.Check.Nein
			g.Entbehrlich += cv.Check.Entbehrlich
		}
		return nil
	}()
	if err != nil {
		return res, err
	}
	slices.SortFunc(res.Faellig, func(a, b CockpitMassnahme) int { return strings.Compare(a.Termin, b.Termin) })
	if len(res.Faellig) > maxFaellig {
		res.Faellig = res.Faellig[:maxFaellig]
	}
	for _, k := range kataloge {
		res.Kataloge = append(res.Kataloge, *k)
	}
	slices.SortFunc(res.Kataloge, func(a, b CockpitAnteil) int { return b.Check.Gesamt - a.Check.Gesamt })
	for _, b := range bereiche {
		res.Bereiche = append(res.Bereiche, *b)
	}
	// The largest areas, then alphabetical for a stable radar chart.
	slices.SortFunc(res.Bereiche, func(a, b CockpitAnteil) int { return b.Check.Gesamt - a.Check.Gesamt })
	if len(res.Bereiche) > cockpitMaxBereiche {
		res.Bereiche = res.Bereiche[:cockpitMaxBereiche]
	}
	slices.SortFunc(res.Bereiche, func(a, b CockpitAnteil) int { return strings.Compare(a.Key, b.Key) })
	return res, nil
}
