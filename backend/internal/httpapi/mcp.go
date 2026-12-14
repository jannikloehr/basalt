package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// MCP (Model Context Protocol) endpoint at /api/v1/mcp: AI clients read the
// ISMS data of the caller's tenant through tools. It sits behind the same
// OIDC authentication, role check (read roles) and row-level security as the
// REST API; a server is created per request and bound to the caller, so a
// tool can never see another tenant. All tools are read-only.

const mcpMaxZeilen = 500

type mcpVerbundIn struct {
	VerbundID string `json:"verbund_id" jsonschema:"ID (UUID) des Informationsverbunds, siehe verbuende_auflisten"`
}

func (in mcpVerbundIn) id() (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(in.VerbundID))
	if err != nil {
		return uuid.Nil, errors.New("verbund_id ist keine gültige UUID")
	}
	return id, nil
}

type mcpVerbund struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Vorgehensweise string `json:"vorgehensweise"`
	Beschreibung   string `json:"beschreibung,omitempty"`
}

type mcpUebersicht struct {
	Verbund         mcpVerbund     `json:"verbund"`
	Zielobjekte     map[string]int `json:"zielobjekte_je_typ"`
	Beziehungen     int            `json:"beziehungen"`
	Kataloge        []string       `json:"kataloge"`
	Check           CheckStatistik `json:"grundschutz_check"`
	NichtModelliert int            `json:"bausteine_nicht_modelliert"`
	Module          Module         `json:"module"`
}

type mcpZielobjekteIn struct {
	mcpVerbundIn
	Typ string `json:"typ,omitempty" jsonschema:"optional: nur Zielobjekte dieses Typs, z. B. anwendung, it_system, geschaeftsprozess"`
}

type mcpZielobjekt struct {
	ID           string         `json:"id"`
	Typ          string         `json:"typ"`
	Kuerzel      string         `json:"kuerzel,omitempty"`
	Name         string         `json:"name"`
	Schutzbedarf map[string]int `json:"schutzbedarf,omitempty"` // 1 normal … 4 sehr hoch (effektiv)
}

type mcpCheckIn struct {
	mcpVerbundIn
	Status       string `json:"status,omitempty" jsonschema:"optional: offen, ja (umgesetzt), teilweise, nein, entbehrlich"`
	ZielobjektID string `json:"zielobjekt_id,omitempty" jsonschema:"optional: nur dieses Zielobjekt; 'verbund' für übergreifende Anforderungen"`
	Suche        string `json:"suche,omitempty" jsonschema:"optional: Teil von Kennung oder Titel"`
}

type mcpCheckZeile struct {
	Zielobjekt   string `json:"zielobjekt"`
	Kennung      string `json:"kennung"`
	Titel        string `json:"titel"`
	Modalverb    string `json:"modalverb"`
	Status       string `json:"status"`
	Beschreibung string `json:"beschreibung,omitempty"`
	Termin       string `json:"termin,omitempty"`
}

type mcpCheckOut struct {
	Treffer       int             `json:"treffer"`
	Abgeschnitten bool            `json:"abgeschnitten"`
	Zeilen        []mcpCheckZeile `json:"zeilen"`
}

type mcpRisiko struct {
	Zielobjekt  string `json:"zielobjekt"`
	Gefaehrdung string `json:"gefaehrdung"`
	Titel       string `json:"titel"`
	Kategorie   int    `json:"risikokategorie"` // 0 = nicht bewertet
	Behandlung  string `json:"behandlung"`
	Massnahmen  string `json:"massnahmen,omitempty"`
}

type mcpRisikenOut struct {
	ObjekteMitRisikoanalyse int         `json:"objekte_mit_risikoanalyse"`
	Risiken                 []mcpRisiko `json:"risiken"`
}

type mcpSucheIn struct {
	Suche   string `json:"suche" jsonschema:"Suchbegriff (Kennung oder Volltext, deutsch)"`
	Katalog string `json:"katalog,omitempty" jsonschema:"optional: Kürzel des Katalogs, z. B. GSPP, NIS2, DORA; ohne Angabe alle aktuellen Kataloge"`
}

type mcpAnforderung struct {
	Katalog   string `json:"katalog"`
	Kennung   string `json:"kennung"`
	Titel     string `json:"titel"`
	Modalverb string `json:"modalverb"`
}

func (s *Server) mcpHandler() http.Handler {
	return mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return s.mcpServer(r)
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, Logger: s.log, MaxRequestBodyBytes: 1 << 20})
}

// mcpServer builds the tool set bound to the authenticated request.
func (s *Server) mcpServer(r *http.Request) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "basalt", Title: "Basalt ISMS", Version: "1"}, &mcp.ServerOptions{
		Instructions: "Basalt ist ein ISMS nach BSI IT-Grundschutz (200-2/200-3/200-4). Die Werkzeuge lesen die Daten des " +
			"angemeldeten Mandanten: Informationsverbünde, Zielobjekte mit Schutzbedarf, IT-Grundschutz-Check, Risiken, " +
			"Methodik-Check und Kataloge. Beginne mit verbuende_auflisten. Alle Werkzeuge sind nur lesend.",
	})
	sc := scope(r)
	p, _ := auth.FromContext(r.Context())
	lesen := func(name string, fn func(q db.Querier) error) error {
		s.log.Info("security", "event", "mcp_tool", "tool", name, "sub", sc.ActorSub, "tenant", sc.TenantID)
		err := s.tx.InTenant(r.Context(), sc, fn)
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, errNichtGefunden) {
			return errors.New("nicht gefunden (oder kein Zugriff)")
		}
		if err != nil {
			s.log.Error("mcp tool failed", "tool", name, "err", err)
			return errors.New("interner Fehler")
		}
		return nil
	}
	nurLesen := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)}

	mcp.AddTool(srv, &mcp.Tool{Name: "verbuende_auflisten", Description: "Listet die Informationsverbünde des Mandanten.", Annotations: nurLesen},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, []mcpVerbund, error) {
			out := []mcpVerbund{}
			err := lesen("verbuende_auflisten", func(q db.Querier) error {
				vs, err := q.ListVerbuende(ctx, p.TenantID)
				for _, v := range vs {
					out = append(out, mcpVerbund{ID: v.ID.String(), Name: v.Name, Vorgehensweise: v.Vorgehensweise, Beschreibung: v.Beschreibung})
				}
				return err
			})
			return nil, out, err
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "verbund_uebersicht", Description: "Kennzahlen eines Informationsverbunds: Zielobjekte je Typ, Beziehungen, Kataloge, Stand des IT-Grundschutz-Checks.", Annotations: nurLesen},
		func(ctx context.Context, _ *mcp.CallToolRequest, in mcpVerbundIn) (*mcp.CallToolResult, mcpUebersicht, error) {
			var out mcpUebersicht
			vid, err := in.id()
			if err != nil {
				return nil, out, err
			}
			err = lesen("verbund_uebersicht", func(q db.Querier) error {
				d, err := ladeVerbundDatenIn(r, q, vid)
				if err != nil {
					return err
				}
				out.Verbund = mcpVerbund{ID: d.Verbund.ID.String(), Name: d.Verbund.Name, Vorgehensweise: d.Verbund.Vorgehensweise, Beschreibung: d.Verbund.Beschreibung}
				out.Zielobjekte = map[string]int{}
				for _, o := range d.Objekte {
					out.Zielobjekte[o.Typ]++
				}
				out.Beziehungen = len(d.Beziehungen)
				for _, k := range d.Modellierung.Kataloge {
					out.Kataloge = append(out.Kataloge, k.Titel)
				}
				out.Check = d.Modellierung.Statistik
				out.NichtModelliert = len(d.Modellierung.NichtModelliert)
				out.Module, err = ladeModule(r, q, vid)
				return err
			})
			return nil, out, err
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "zielobjekte_auflisten", Description: "Zielobjekte eines Informationsverbunds mit effektivem Schutzbedarf (1 normal, 2 normal, 3 hoch, 4 sehr hoch) je Grundwert.", Annotations: nurLesen},
		func(ctx context.Context, _ *mcp.CallToolRequest, in mcpZielobjekteIn) (*mcp.CallToolResult, []mcpZielobjekt, error) {
			out := []mcpZielobjekt{}
			vid, err := in.id()
			if err != nil {
				return nil, out, err
			}
			err = lesen("zielobjekte_auflisten", func(q db.Querier) error {
				d, err := ladeVerbundDatenIn(r, q, vid)
				if err != nil {
					return err
				}
				sb := map[uuid.UUID]SchutzbedarfObjekt{}
				for _, x := range d.Schutzbedarf {
					sb[x.ZielobjektID] = x
				}
				for _, o := range d.Objekte {
					if in.Typ != "" && o.Typ != in.Typ {
						continue
					}
					z := mcpZielobjekt{ID: o.ID.String(), Typ: o.Typ, Kuerzel: o.Kuerzel, Name: o.Name, Schutzbedarf: map[string]int{}}
					for gw, w := range sb[o.ID].Werte {
						if w.Effektiv != nil {
							z.Schutzbedarf[gw] = *w.Effektiv
						}
					}
					out = append(out, z)
				}
				return nil
			})
			return nil, out, err
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "grundschutz_check", Description: "Umsetzungsstand der modellierten Anforderungen (IT-Grundschutz-Check), filterbar nach Status, Zielobjekt und Suchbegriff. Höchstens 500 Zeilen.", Annotations: nurLesen},
		func(ctx context.Context, _ *mcp.CallToolRequest, in mcpCheckIn) (*mcp.CallToolResult, mcpCheckOut, error) {
			out := mcpCheckOut{Zeilen: []mcpCheckZeile{}}
			vid, err := in.id()
			if err != nil {
				return nil, out, err
			}
			suche := strings.ToLower(strings.TrimSpace(in.Suche))
			err = lesen("grundschutz_check", func(q db.Querier) error {
				d, err := ladeVerbundDatenIn(r, q, vid)
				if err != nil {
					return err
				}
				namen := map[string]string{"verbund": "Informationsverbund (übergreifend)"}
				for _, o := range d.Objekte {
					namen[o.ID.String()] = strings.TrimSpace(o.Kuerzel + " " + o.Name)
				}
				for _, z := range d.Modellierung.Ziele {
					zk := "verbund"
					if z.ZielobjektID != nil {
						zk = z.ZielobjektID.String()
					}
					if in.ZielobjektID != "" && in.ZielobjektID != zk {
						continue
					}
					for _, e := range z.Eintraege {
						if in.Status != "" && e.Status != in.Status {
							continue
						}
						a := d.Modellierung.Anforderungen[e.AnforderungID]
						if suche != "" && !strings.Contains(strings.ToLower(a.Kennung+" "+a.Titel), suche) {
							continue
						}
						out.Treffer++
						if len(out.Zeilen) >= mcpMaxZeilen {
							out.Abgeschnitten = true
							continue
						}
						zeile := mcpCheckZeile{Zielobjekt: namen[zk], Kennung: a.Kennung, Titel: a.Titel, Modalverb: a.Modalverb, Status: e.Status}
						if u, ok := d.Modellierung.Umsetzung[zk+":"+e.AnforderungID.String()]; ok {
							zeile.Beschreibung = u.Beschreibung
							if u.Termin != nil {
								zeile.Termin = *u.Termin
							}
						}
						out.Zeilen = append(out.Zeilen, zeile)
					}
				}
				return nil
			})
			return nil, out, err
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "risiken_auflisten", Description: "Risikoanalyse nach BSI-Standard 200-3: bewertete Risiken mit Kategorie und Behandlung.", Annotations: nurLesen},
		func(ctx context.Context, _ *mcp.CallToolRequest, in mcpVerbundIn) (*mcp.CallToolResult, mcpRisikenOut, error) {
			out := mcpRisikenOut{Risiken: []mcpRisiko{}}
			vid, err := in.id()
			if err != nil {
				return nil, out, err
			}
			err = lesen("risiken_auflisten", func(q db.Querier) error {
				d, err := ladeVerbundDatenIn(r, q, vid)
				if err != nil {
					return err
				}
				namen := map[uuid.UUID]string{}
				for _, o := range d.Objekte {
					namen[o.ID] = o.Name
				}
				ra, err := ladeRisikoanalyse(r, q, vid)
				if err != nil {
					return err
				}
				for _, o := range ra.Objekte {
					if o.Erforderlich {
						out.ObjekteMitRisikoanalyse++
					}
					name := "Informationsverbund"
					if o.ZielobjektID != nil {
						name = namen[*o.ZielobjektID]
					}
					for _, g := range o.Gefaehrdungen {
						if g.Risiko == nil {
							continue
						}
						out.Risiken = append(out.Risiken, mcpRisiko{Zielobjekt: name, Gefaehrdung: g.Kennung, Titel: g.Titel,
							Kategorie: g.Risiko.Kategorie, Behandlung: g.Risiko.Behandlung, Massnahmen: g.Risiko.Massnahmen})
					}
				}
				return nil
			})
			return nil, out, err
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "methodik_check", Description: "Prüft die Vorgehensweise nach BSI 200-2/200-3 auf Lücken (Ampel und Fundstellen je Schritt).", Annotations: nurLesen},
		// Out is any: the response contains UUIDs, which the schema inference
		// would describe as byte arrays.
		func(ctx context.Context, _ *mcp.CallToolRequest, in mcpVerbundIn) (*mcp.CallToolResult, any, error) {
			vid, err := in.id()
			if err != nil {
				return nil, nil, err
			}
			var res *MethodikResponse
			err = lesen("methodik_check", func(q db.Querier) error {
				d, err := ladeVerbundDatenIn(r, q, vid)
				if err != nil {
					return err
				}
				ra, err := ladeRisikoanalyse(r, q, vid)
				if err != nil {
					return err
				}
				b := &reportBuilder{d: d, objekte: map[uuid.UUID]db.Zielobjekt{}, ra: ra}
				for _, o := range d.Objekte {
					b.objekte[o.ID] = o
				}
				res = b.methodik()
				return nil
			})
			if err != nil {
				return nil, nil, err
			}
			return nil, res, nil
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "anforderungen_suchen", Description: "Sucht Anforderungen in den aktuellen Katalogen (Grundschutz++, NIS2, DORA, eigene Kataloge). Höchstens 100 Treffer.", Annotations: nurLesen},
		func(ctx context.Context, _ *mcp.CallToolRequest, in mcpSucheIn) (*mcp.CallToolResult, []mcpAnforderung, error) {
			out := []mcpAnforderung{}
			suche := strings.TrimSpace(in.Suche)
			if len([]rune(suche)) < 2 || len(suche) > 200 {
				return nil, out, errors.New("suche muss 2 bis 200 Zeichen lang sein")
			}
			err := lesen("anforderungen_suchen", func(q db.Querier) error {
				ks, err := q.ListKataloge(ctx)
				if err != nil {
					return err
				}
				for _, k := range ks {
					if !k.Aktuell || k.Typ == "gefaehrdungen" || (in.Katalog != "" && !strings.EqualFold(k.Kuerzel, in.Katalog)) {
						continue
					}
					rows, err := q.ListAnforderungen(ctx, db.ListAnforderungenParams{KatalogID: k.ID, Suche: pgtype.Text{String: suche, Valid: true}})
					if err != nil {
						return err
					}
					for _, a := range rows {
						if len(out) >= 100 {
							return nil
						}
						out = append(out, mcpAnforderung{Katalog: k.Kuerzel, Kennung: a.Kennung, Titel: a.Titel, Modalverb: a.Modalverb})
					}
				}
				return nil
			})
			return nil, out, err
		})

	mcp.AddTool(srv, &mcp.Tool{Name: "kataloge_auflisten", Description: "Verfügbare Kataloge (System und eigene) mit Kürzel, Version und Zahl der Anforderungen.", Annotations: nurLesen},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			out := []Katalog{}
			err := lesen("kataloge_auflisten", func(q db.Querier) error {
				ks, err := q.ListKataloge(ctx)
				for _, k := range ks {
					if k.Aktuell {
						out = append(out, toKatalog(k))
					}
				}
				return err
			})
			slices.SortFunc(out, func(a, b Katalog) int { return strings.Compare(a.Kuerzel, b.Kuerzel) })
			if err != nil {
				return nil, nil, err
			}
			return nil, out, nil
		})
	return srv
}

var errNichtGefunden = fmt.Errorf("not found")

func ptr[T any](v T) *T { return &v }
