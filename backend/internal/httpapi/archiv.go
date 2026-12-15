package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/catalog"
	"github.com/jannikloehr/basalt/backend/internal/registry"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
)

// Basalt-Archiv: a lossless JSON export of one Informationsverbund for backup,
// migration between instances and re-import. Requirements are referenced by
// catalog Kürzel and Kennung, so archives stay valid across instances; own
// catalogs are embedded completely.

const (
	archivFormat = "basalt-archiv"
	// Version 2 adds BCM, SoA, TISAX and the network plan layout; version-1
	// archives (and stored Stände) stay importable. An older instance refuses
	// version 2 instead of silently dropping what it does not know.
	archivVersion = 2
	maxArchiv     = 64 << 20
)

type Archiv struct {
	Format       string               `json:"format"`
	Version      int                  `json:"version"`
	Erstellt     time.Time            `json:"erstellt"`
	ErstelltVon  string               `json:"erstelltVon"`
	Anwendung    string               `json:"anwendung"`
	Verbund      ArchivVerbund        `json:"verbund"`
	Kataloge     []ArchivKatalog      `json:"kataloge"`
	Objekte      []ArchivObjekt       `json:"objekte"`
	Beziehungen  []ArchivBeziehung    `json:"beziehungen"`
	Schutzbedarf []ArchivSchutzbedarf `json:"schutzbedarf"`
	Ausnahmen    []ArchivAusnahme     `json:"ausnahmen"`
	// Bausteine decided as not relevant (200-2 Kap. 8.3); older archives
	// have none.
	BausteinAusschluesse []ArchivBausteinAusschluss `json:"bausteinAusschluesse,omitempty"`
	Umsetzung            []ArchivUmsetzung          `json:"umsetzung"`
	Risiken              []ArchivRisiko             `json:"risiken"`
	RisikoObjekte        []ArchivRisikoObjekt       `json:"risikoObjekte"`
	Bia                  []ArchivBia                `json:"bia,omitempty"`
	BcmRessourcen        []ArchivBcmRessource       `json:"bcmRessourcen,omitempty"`
	Soa                  []ArchivSoa                `json:"soa,omitempty"`
	Tisax                []ArchivTisax              `json:"tisax,omitempty"`
	TisaxLabel           *tisaxLabelInput           `json:"tisaxLabel,omitempty"`
	Audits               []ArchivAudit              `json:"audits,omitempty"`
	Kommentare           []ArchivKommentar          `json:"kommentare,omitempty"`
	// Netzplan: saved layout, positions by archive object id.
	Netzplan     map[string]NetzPosition `json:"netzplan,omitempty"`
	Risikomatrix *RisikoMatrixDTO        `json:"risikomatrix,omitempty"` // informative, not imported
	// Evidence files; only in a full export, never in templates.
	Nachweise []ArchivNachweis `json:"nachweise,omitempty"`
	// Hinweise of the export, e.g. evidence left out because of the size limit.
	Hinweise []string `json:"hinweise,omitempty"`
	anfRef   map[uuid.UUID]AnfRef
	// Vorlage: the Verbund is a template (e.g. from an IT-Grundschutz-Profil).
	Vorlage *VorlageMeta `json:"vorlage,omitempty"`
}

// VorlageMeta describes a template and where it comes from.
type VorlageMeta struct {
	Titel       string `json:"titel"`
	Herausgeber string `json:"herausgeber,omitempty"`
	Version     string `json:"version,omitempty"`
	Quelle      string `json:"quelle,omitempty"` // URL or citation
	Hinweis     string `json:"hinweis,omitempty"`
	Branche     string `json:"branche,omitempty"` // e.g. Handwerk, Logistik
}

func (m *VorlageMeta) normalisieren() error {
	m.Titel = truncateRunes(strings.TrimSpace(m.Titel), 200)
	m.Herausgeber = truncateRunes(strings.TrimSpace(m.Herausgeber), 200)
	m.Version = truncateRunes(strings.TrimSpace(m.Version), 60)
	m.Quelle = truncateRunes(strings.TrimSpace(m.Quelle), 500)
	m.Hinweis = truncateRunes(strings.TrimSpace(m.Hinweis), 2000)
	m.Branche = truncateRunes(strings.TrimSpace(m.Branche), 100)
	if m.Titel == "" {
		return errors.New("Titel der Vorlage fehlt")
	}
	return nil
}

type ArchivVerbund struct {
	Name           string `json:"name"`
	Beschreibung   string `json:"beschreibung"`
	Vorgehensweise string `json:"vorgehensweise"`
	// ZugriffBeschraenkt: the Verbund was visible to selected people only.
	// An import then starts restricted to the importing person; the
	// grants themselves are not carried (names may mean other people in
	// another instance or tenant).
	ZugriffBeschraenkt bool `json:"zugriffBeschraenkt,omitempty"`
}

// ArchivNachweis is an evidence file (content base64 in JSON). Without
// content (size limit of the archive) only the metadata travels.
type ArchivNachweis struct {
	Zielobjekt   string    `json:"zielobjekt,omitempty"` // empty = Verbund
	Anforderung  AnfRef    `json:"anforderung"`
	Dateiname    string    `json:"dateiname"`
	Beschreibung string    `json:"beschreibung,omitempty"`
	SHA256       string    `json:"sha256"`
	ErstelltVon  string    `json:"erstelltVon,omitempty"`
	ErstelltAm   time.Time `json:"erstelltAm"`
	Inhalt       []byte    `json:"inhalt,omitempty"`
}

// maxNachweiseImArchiv keeps a full export importable (base64 adds a third,
// the archive limit is maxArchiv).
const maxNachweiseImArchiv = 40 << 20

type AnfRef struct {
	Katalog string `json:"katalog"` // Kürzel
	Kennung string `json:"kennung"`
}

type ArchivKatalog struct {
	Kuerzel string `json:"kuerzel"`
	Version string `json:"version"`
	Titel   string `json:"titel"`
	Typ     string `json:"typ"`
	System  bool   `json:"system"`
	// Own catalogs only: complete content.
	Quelle        string              `json:"quelle,omitempty"`
	Gruppen       []ArchivGruppe      `json:"gruppen,omitempty"`
	Anforderungen []ArchivAnforderung `json:"anforderungen,omitempty"`
}

type ArchivGruppe struct {
	Kennung string `json:"kennung"`
	Titel   string `json:"titel"`
	Parent  string `json:"parent,omitempty"`
}

type ArchivAnforderung struct {
	Kennung              string          `json:"kennung"`
	Gruppe               string          `json:"gruppe,omitempty"`
	Parent               string          `json:"parent,omitempty"`
	Titel                string          `json:"titel"`
	Text                 string          `json:"text"`
	Erlaeuterung         string          `json:"erlaeuterung,omitempty"`
	Modalverb            string          `json:"modalverb"`
	Sicherheitsniveau    string          `json:"sicherheitsniveau"`
	Aufwand              *int            `json:"aufwand,omitempty"`
	Relevanz             json.RawMessage `json:"relevanz,omitempty"`
	Gefaehrdungen        []string        `json:"gefaehrdungen,omitempty"`
	ZielobjektKategorien []string        `json:"zielobjektKategorien,omitempty"`
	Dokumentation        string          `json:"dokumentation,omitempty"`
	Tags                 []string        `json:"tags,omitempty"`
	Params               json.RawMessage `json:"params,omitempty"`
	Props                json.RawMessage `json:"props,omitempty"`
}

type ArchivObjekt struct {
	ID             string          `json:"id"` // archive-local reference
	Typ            string          `json:"typ"`
	Kuerzel        string          `json:"kuerzel"`
	Name           string          `json:"name"`
	Beschreibung   string          `json:"beschreibung"`
	Anzahl         int32           `json:"anzahl"`
	Verantwortlich string          `json:"verantwortlich"`
	Attribute      json.RawMessage `json:"attribute"`
	ExternalID     string          `json:"externalId,omitempty"`
}

type ArchivBeziehung struct {
	Quelle       string          `json:"quelle"`
	Ziel         string          `json:"ziel"`
	Typ          string          `json:"typ"`
	Beschreibung string          `json:"beschreibung,omitempty"`
	Attribute    json.RawMessage `json:"attribute,omitempty"`
}

type ArchivSchutzbedarf struct {
	Zielobjekt  string `json:"zielobjekt"`
	Grundwert   string `json:"grundwert"`
	Methode     string `json:"methode"`
	Wert        *int   `json:"wert"`
	Begruendung string `json:"begruendung"`
}

type ArchivBausteinAusschluss struct {
	Zielobjekt  string `json:"zielobjekt,omitempty"` // empty = Verbund
	Baustein    string `json:"baustein"`
	Begruendung string `json:"begruendung"`
}

type ArchivAusnahme struct {
	Zielobjekt  string `json:"zielobjekt,omitempty"` // empty = Verbund
	Anforderung AnfRef `json:"anforderung"`
	Art         string `json:"art"`
	Begruendung string `json:"begruendung"`
}

type ArchivUmsetzung struct {
	Zielobjekt     string  `json:"zielobjekt,omitempty"`
	Anforderung    AnfRef  `json:"anforderung"`
	Status         string  `json:"status"`
	Beschreibung   string  `json:"beschreibung,omitempty"`
	Verantwortlich string  `json:"verantwortlich,omitempty"`
	Termin         *string `json:"termin,omitempty"`
	Begruendung    string  `json:"begruendung,omitempty"`
	GeprueftAm     *string `json:"geprueftAm,omitempty"`
}

type ArchivRisiko struct {
	ID              string   `json:"id,omitempty"` // archive-local reference (comments)
	Zielobjekt      string   `json:"zielobjekt,omitempty"`
	Gefaehrdung     string   `json:"gefaehrdung"`
	Titel           string   `json:"titel,omitempty"`
	Beschreibung    string   `json:"beschreibung,omitempty"`
	Grundwerte      []string `json:"grundwerte,omitempty"`
	Haeufigkeit     *int     `json:"haeufigkeit,omitempty"`
	Auswirkung      *int     `json:"auswirkung,omitempty"`
	Behandlung      string   `json:"behandlung"`
	Massnahmen      string   `json:"massnahmen,omitempty"`
	Anforderungen   []AnfRef `json:"anforderungen,omitempty"`
	HaeufigkeitRest *int     `json:"haeufigkeitRest,omitempty"`
	AuswirkungRest  *int     `json:"auswirkungRest,omitempty"`
	Begruendung     string   `json:"begruendung,omitempty"`
	Verantwortlich  string   `json:"verantwortlich,omitempty"`
	Termin          *string  `json:"termin,omitempty"`
	// Approval of an accepted risk (BSI 200-3) with the person who last
	// changed it: the importer checks the four-eyes principle again.
	GeaendertVon      string     `json:"geaendertVon,omitempty"`
	Freigabe          string     `json:"freigabe,omitempty"`
	FreigabeVon       string     `json:"freigabeVon,omitempty"`
	FreigabeAm        *time.Time `json:"freigabeAm,omitempty"`
	FreigabeKommentar string     `json:"freigabeKommentar,omitempty"`
}

type ArchivRisikoObjekt struct {
	Zielobjekt   string `json:"zielobjekt"`
	Erforderlich bool   `json:"erforderlich"`
	Begruendung  string `json:"begruendung"`
}

// ArchivBia is the business impact analysis of a process (BSI 200-4).
type ArchivBia struct {
	Zielobjekt  string           `json:"zielobjekt"`
	Schaden     map[string][]int `json:"schaden,omitempty"`
	MtaManuell  *int             `json:"mtaManuell,omitempty"`
	Rto         *int             `json:"rto,omitempty"`
	Rpo         *int             `json:"rpo,omitempty"`
	Notbetrieb  string           `json:"notbetrieb,omitempty"`
	Begruendung string           `json:"begruendung,omitempty"`
}

type ArchivBcmRessource struct {
	Zielobjekt string `json:"zielobjekt"`
	Waz        *int   `json:"waz,omitempty"`
	Rpo        *int   `json:"rpo,omitempty"`
	Bemerkung  string `json:"bemerkung,omitempty"`
}

// ArchivSoa is an entry of the ISO 27001 statement of applicability.
type ArchivSoa struct {
	Control     string   `json:"control"`
	Anwendbar   bool     `json:"anwendbar"`
	Gruende     []string `json:"gruende,omitempty"`
	Begruendung string   `json:"begruendung,omitempty"`
	Status      string   `json:"status,omitempty"`
	Bemerkung   string   `json:"bemerkung,omitempty"`
}

// ArchivTisax is the maturity of a VDA ISA control.
type ArchivTisax struct {
	Anforderung AnfRef `json:"anforderung"`
	Reifegrad   *int   `json:"reifegrad,omitempty"`
	Bemerkung   string `json:"bemerkung,omitempty"`
}

// ArchivAudit is an audit with its checklist and the follow-up of findings.
// Names (auditor, implemented/checked by) are historical text; task
// assignments are not carried (another instance has other people).
type ArchivAudit struct {
	Titel       string             `json:"titel"`
	Art         string             `json:"art"`
	Katalog     string             `json:"katalog,omitempty"` // Kürzel
	Beginn      *string            `json:"beginn,omitempty"`
	Ende        *string            `json:"ende,omitempty"`
	Auditor     string             `json:"auditor,omitempty"`
	Umfang      string             `json:"umfang,omitempty"`
	Status      string             `json:"status"`
	Pruefpunkte []ArchivPruefpunkt `json:"pruefpunkte,omitempty"`
}

type ArchivPruefpunkt struct {
	ID               string     `json:"id,omitempty"`         // archive-local reference (comments)
	Zielobjekt       string     `json:"zielobjekt,omitempty"` // empty = Verbund
	Anforderung      AnfRef     `json:"anforderung"`
	Stichprobe       bool       `json:"stichprobe,omitempty"`
	Ergebnis         string     `json:"ergebnis"`
	Feststellung     string     `json:"feststellung,omitempty"`
	Massnahme        string     `json:"massnahme,omitempty"`
	Verantwortlich   string     `json:"verantwortlich,omitempty"`
	Termin           *string    `json:"termin,omitempty"`
	Verfolgung       string     `json:"verfolgung,omitempty"`
	Ursache          string     `json:"ursache,omitempty"`
	UmsetzungVermerk string     `json:"umsetzungVermerk,omitempty"`
	UmgesetztVon     string     `json:"umgesetztVon,omitempty"`
	UmgesetztAm      *time.Time `json:"umgesetztAm,omitempty"`
	Wirksamkeit      string     `json:"wirksamkeit,omitempty"`
	GeprueftVon      string     `json:"geprueftVon,omitempty"`
	GeprueftAm       *time.Time `json:"geprueftAm,omitempty"`
	// ZugewiesenAn is exported for information and not imported.
	ZugewiesenAn string `json:"zugewiesenAn,omitempty"`
}

// ArchivKommentar is a comment or reply with the author's name; usernames
// and mentions are not carried.
type ArchivKommentar struct {
	ID          string     `json:"id"`
	Objekt      string     `json:"objekt"`
	Zielobjekt  string     `json:"zielobjekt,omitempty"`
	Anforderung *AnfRef    `json:"anforderung,omitempty"`
	Risiko      string     `json:"risiko,omitempty"`
	Pruefpunkt  string     `json:"pruefpunkt,omitempty"`
	AntwortAuf  string     `json:"antwortAuf,omitempty"`
	Text        string     `json:"text"`
	Autor       string     `json:"autor,omitempty"`
	Erstellt    time.Time  `json:"erstellt"`
	Erledigt    bool       `json:"erledigt,omitempty"`
	ErledigtVon string     `json:"erledigtVon,omitempty"`
	ErledigtAm  *time.Time `json:"erledigtAm,omitempty"`
}

// --- Export ------------------------------------------------------------------

func uuidStr(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return uuid.UUID(u.Bytes).String()
}

func exportArchiv(r *http.Request, q db.Querier, vid uuid.UUID) (*Archiv, error) {
	ctx := r.Context()
	sc := scope(r)
	v, err := q.GetVerbund(ctx, db.GetVerbundParams{TenantID: sc.TenantID, ID: vid})
	if err != nil {
		return nil, err
	}
	a := &Archiv{Format: archivFormat, Version: archivVersion, Erstellt: time.Now().UTC(), ErstelltVon: sc.ActorName, Anwendung: "Basalt",
		Verbund:  ArchivVerbund{Name: v.Name, Beschreibung: v.Beschreibung, Vorgehensweise: v.Vorgehensweise, ZugriffBeschraenkt: v.ZugriffBeschraenkt},
		Kataloge: []ArchivKatalog{}, Objekte: []ArchivObjekt{}, Beziehungen: []ArchivBeziehung{}, Schutzbedarf: []ArchivSchutzbedarf{},
		Ausnahmen: []ArchivAusnahme{}, Umsetzung: []ArchivUmsetzung{}, Risiken: []ArchivRisiko{}, RisikoObjekte: []ArchivRisikoObjekt{}}
	if v.ZugriffBeschraenkt {
		a.Hinweise = append(a.Hinweise, "Der Informationsverbund ist eingeschränkt. Nach dem Import sieht ihn zunächst nur die importierende Person (und wer alle Verbünde sieht); Zugriffe bitte unter „Zugriff“ neu vergeben.")
	}
	if vl, err := q.GetVerbundVorlage(ctx, db.GetVerbundVorlageParams{TenantID: sc.TenantID, VerbundID: vid}); err == nil {
		a.Vorlage = &VorlageMeta{Titel: vl.Titel, Herausgeber: vl.Herausgeber, Version: vl.ProfilVersion, Quelle: vl.Quelle, Hinweis: vl.Hinweis, Branche: vl.Branche}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	// The catalogues the Check works with, including the default catalogue
	// of a Verbund without its own selection: otherwise its implementation
	// would be missing from the archive.
	ks, err := alleVerbundKataloge(r, q, sc.TenantID, vid)
	if err != nil {
		return nil, err
	}
	kuerzel := map[uuid.UUID]string{}
	var eigene []uuid.UUID
	for _, k := range ks {
		kuerzel[k.ID] = k.Kuerzel
		ak := ArchivKatalog{Kuerzel: k.Kuerzel, Version: k.Version, Titel: k.Titel, Typ: k.Typ, System: !k.TenantID.Valid}
		if k.TenantID.Valid {
			eigene = append(eigene, k.ID)
			ak.Quelle = k.Quelle
		}
		a.Kataloge = append(a.Kataloge, ak)
	}
	// Requirements referenced anywhere (incl. risk measures) by id.
	anf, err := q.ListAnforderungenVoll(ctx, katalogIDs(ks))
	if err != nil {
		return nil, err
	}
	ref := map[uuid.UUID]AnfRef{}
	a.anfRef = ref
	kennungVon := map[uuid.UUID]string{}
	for _, x := range anf {
		ref[x.ID] = AnfRef{Katalog: kuerzel[x.KatalogID], Kennung: x.Kennung}
		kennungVon[x.ID] = x.Kennung
	}
	if len(eigene) > 0 {
		gs, err := q.ListGruppenFuerKataloge(ctx, eigene)
		if err != nil {
			return nil, err
		}
		gKennung := map[uuid.UUID]string{}
		for _, g := range gs {
			gKennung[g.ID] = g.Kennung
		}
		for i, ak := range a.Kataloge {
			if ak.System {
				continue
			}
			var kid uuid.UUID
			for id, k := range kuerzel {
				if k == ak.Kuerzel && slices.Contains(eigene, id) {
					kid = id
				}
			}
			slices.SortStableFunc(gs, func(x, y db.KatalogGruppe) int { return int(x.Sort - y.Sort) })
			for _, g := range gs {
				if g.KatalogID == kid {
					a.Kataloge[i].Gruppen = append(a.Kataloge[i].Gruppen, ArchivGruppe{Kennung: g.Kennung, Titel: g.Titel, Parent: gKennung[uuid.UUID(g.ParentID.Bytes)]})
				}
			}
			for _, x := range anf {
				if x.KatalogID != kid {
					continue
				}
				aa := ArchivAnforderung{Kennung: x.Kennung, Gruppe: gKennung[uuid.UUID(x.GruppeID.Bytes)], Titel: x.Titel, Text: x.Text,
					Erlaeuterung: x.Erlaeuterung, Modalverb: x.Modalverb, Sicherheitsniveau: x.Sicherheitsniveau, Aufwand: int2(x.Aufwand),
					Relevanz: x.Relevanz, Gefaehrdungen: x.Gefaehrdungen, ZielobjektKategorien: x.ZielobjektKategorien,
					Dokumentation: x.Dokumentation, Tags: x.Tags, Params: x.Params, Props: x.Props}
				if x.ParentID.Valid {
					aa.Parent = kennungVon[uuid.UUID(x.ParentID.Bytes)]
				}
				a.Kataloge[i].Anforderungen = append(a.Kataloge[i].Anforderungen, aa)
			}
		}
	}

	objs, err := q.ListZielobjekte(ctx, db.ListZielobjekteParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, err
	}
	for _, o := range objs {
		a.Objekte = append(a.Objekte, ArchivObjekt{ID: o.ID.String(), Typ: o.Typ, Kuerzel: o.Kuerzel, Name: o.Name, Beschreibung: o.Beschreibung,
			Anzahl: o.Anzahl, Verantwortlich: o.Verantwortlich, Attribute: o.Attribute, ExternalID: o.ExternalID.String})
	}
	bz, err := q.ListBeziehungen(ctx, db.ListBeziehungenParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, err
	}
	for _, b := range bz {
		a.Beziehungen = append(a.Beziehungen, ArchivBeziehung{Quelle: b.QuelleID.String(), Ziel: b.ZielID.String(), Typ: b.Typ, Beschreibung: b.Beschreibung, Attribute: b.Attribute})
	}
	sbs, err := q.ListSchutzbedarf(ctx, db.ListSchutzbedarfParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, err
	}
	for _, x := range sbs {
		a.Schutzbedarf = append(a.Schutzbedarf, ArchivSchutzbedarf{Zielobjekt: x.ZielobjektID.String(), Grundwert: x.Grundwert, Methode: x.Methode, Wert: int2(x.Wert), Begruendung: x.Begruendung})
	}
	aus, err := q.ListAusnahmen(ctx, db.ListAusnahmenParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, err
	}
	for _, x := range aus {
		if r, ok := ref[x.AnforderungID]; ok {
			a.Ausnahmen = append(a.Ausnahmen, ArchivAusnahme{Zielobjekt: uuidStr(x.ZielobjektID), Anforderung: r, Art: x.Art, Begruendung: x.Begruendung})
		}
	}
	bas, err := q.ListBausteinAusschluesse(ctx, db.ListBausteinAusschluesseParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, err
	}
	for _, x := range bas {
		a.BausteinAusschluesse = append(a.BausteinAusschluesse, ArchivBausteinAusschluss{Zielobjekt: uuidStr(x.ZielobjektID), Baustein: x.Baustein, Begruendung: x.Begruendung})
	}
	ums, err := q.ListUmsetzung(ctx, db.ListUmsetzungParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, err
	}
	for _, x := range ums {
		if r, ok := ref[x.AnforderungID]; ok {
			a.Umsetzung = append(a.Umsetzung, ArchivUmsetzung{Zielobjekt: uuidStr(x.ZielobjektID), Anforderung: r, Status: x.Status, Beschreibung: x.Beschreibung,
				Verantwortlich: x.Verantwortlich, Termin: dateStr(x.Termin), Begruendung: x.Begruendung, GeprueftAm: dateStr(x.GeprueftAm)})
		}
	}
	rs, err := q.ListRisiken(ctx, db.ListRisikenParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, err
	}
	for _, x := range rs {
		ar := ArchivRisiko{ID: x.ID.String(), Zielobjekt: uuidStr(x.ZielobjektID), Gefaehrdung: x.Gefaehrdung, Titel: x.Titel, Beschreibung: x.Beschreibung, Grundwerte: x.Grundwerte,
			Haeufigkeit: int2(x.Haeufigkeit), Auswirkung: int2(x.Auswirkung), Behandlung: x.Behandlung, Massnahmen: x.Massnahmen,
			HaeufigkeitRest: int2(x.HaeufigkeitRest), AuswirkungRest: int2(x.AuswirkungRest), Begruendung: x.Begruendung,
			Verantwortlich: x.Verantwortlich, Termin: dateStr(x.Termin), GeaendertVon: x.UpdatedBy, Freigabe: x.Freigabe,
			FreigabeVon: x.FreigabeVon, FreigabeAm: zeitPtr(x.FreigabeAm), FreigabeKommentar: x.FreigabeKommentar}
		for _, id := range x.AnforderungIds {
			if r, ok := ref[id]; ok {
				ar.Anforderungen = append(ar.Anforderungen, r)
			}
		}
		a.Risiken = append(a.Risiken, ar)
	}
	ros, err := q.ListRisikoObjekte(ctx, db.ListRisikoObjekteParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return nil, err
	}
	for _, x := range ros {
		a.RisikoObjekte = append(a.RisikoObjekte, ArchivRisikoObjekt{Zielobjekt: x.ZielobjektID.String(), Erforderlich: x.Erforderlich, Begruendung: x.Begruendung})
	}
	m, err := ladeMatrix(r, q, sc.TenantID)
	if err != nil {
		return nil, err
	}
	a.Risikomatrix = &m
	if err := exportModule(r, q, vid, a, ref, kuerzel); err != nil {
		return nil, err
	}
	return a, nil
}

// exportModule adds BCM, SoA, TISAX and the network plan layout.
func exportModule(r *http.Request, q db.Querier, vid uuid.UUID, a *Archiv, ref map[uuid.UUID]AnfRef, kuerzel map[uuid.UUID]string) error {
	ctx := r.Context()
	t := scope(r).TenantID
	bias, err := q.ListBia(ctx, db.ListBiaParams{TenantID: t, VerbundID: vid})
	if err != nil {
		return err
	}
	for _, x := range bias {
		ab := ArchivBia{Zielobjekt: x.ZielobjektID.String(), MtaManuell: i4(x.MtaStunden), Rto: i4(x.RtoStunden), Rpo: i4(x.RpoStunden),
			Notbetrieb: x.Notbetrieb, Begruendung: x.Begruendung}
		if err := json.Unmarshal(x.Schaden, &ab.Schaden); err != nil {
			return err
		}
		a.Bia = append(a.Bia, ab)
	}
	res, err := q.ListBcmRessourcen(ctx, db.ListBcmRessourcenParams{TenantID: t, VerbundID: vid})
	if err != nil {
		return err
	}
	for _, x := range res {
		a.BcmRessourcen = append(a.BcmRessourcen, ArchivBcmRessource{Zielobjekt: x.ZielobjektID.String(), Waz: i4(x.WazStunden), Rpo: i4(x.RpoStunden), Bemerkung: x.Bemerkung})
	}
	soa, err := q.ListSoa(ctx, db.ListSoaParams{TenantID: t, VerbundID: vid})
	if err != nil {
		return err
	}
	for _, x := range soa {
		a.Soa = append(a.Soa, ArchivSoa{Control: x.Control, Anwendbar: x.Anwendbar, Gruende: x.Gruende, Begruendung: x.Begruendung, Status: x.Status.String, Bemerkung: x.Bemerkung})
	}
	tx, err := q.ListTisax(ctx, db.ListTisaxParams{TenantID: t, VerbundID: vid})
	if err != nil {
		return err
	}
	for _, x := range tx {
		if ar, ok := ref[x.AnforderungID]; ok {
			a.Tisax = append(a.Tisax, ArchivTisax{Anforderung: ar, Reifegrad: int2(x.Reifegrad), Bemerkung: x.Bemerkung})
		}
	}
	if l, err := q.GetTisaxLabel(ctx, db.GetTisaxLabelParams{TenantID: t, VerbundID: vid}); err == nil {
		a.TisaxLabel = &tisaxLabelInput{ScopeID: l.ScopeID, AssessmentLevel: l.AssessmentLevel, Ziele: l.Ziele,
			AssessmentAm: dateStr(l.AssessmentAm), GueltigBis: dateStr(l.GueltigBis), Bemerkung: l.Bemerkung}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	audits, err := q.ListAuditVorhaben(ctx, db.ListAuditVorhabenParams{TenantID: t, VerbundID: vid})
	if err != nil {
		return err
	}
	ohne := 0
	for _, x := range audits {
		aa := ArchivAudit{Titel: x.Titel, Art: x.Art, Beginn: dateStr(x.Beginn), Ende: dateStr(x.Ende), Auditor: x.Auditor, Umfang: x.Umfang, Status: x.Status}
		if x.KatalogID.Valid {
			aa.Katalog = kuerzel[uuid.UUID(x.KatalogID.Bytes)]
		}
		pps, err := q.ListAuditPruefpunkte(ctx, db.ListAuditPruefpunkteParams{TenantID: t, AuditID: x.ID})
		if err != nil {
			return err
		}
		for _, p := range pps {
			ar, ok := ref[p.AnforderungID]
			if !ok {
				ohne++
				continue
			}
			aa.Pruefpunkte = append(aa.Pruefpunkte, ArchivPruefpunkt{ID: p.ID.String(), Zielobjekt: uuidStr(p.ZielobjektID), Anforderung: ar, Stichprobe: p.Stichprobe,
				Ergebnis: p.Ergebnis, Feststellung: p.Feststellung, Massnahme: p.Massnahme, Verantwortlich: p.Verantwortlich, Termin: dateStr(p.Termin),
				Verfolgung: p.Verfolgung, Ursache: p.Ursache, UmsetzungVermerk: p.UmsetzungVermerk, UmgesetztVon: p.UmgesetztVon,
				UmgesetztAm: zeitPtr(p.UmgesetztAm), Wirksamkeit: p.Wirksamkeit, GeprueftVon: p.GeprueftVon, GeprueftAm: zeitPtr(p.GeprueftAm),
				ZugewiesenAn: p.ZugewiesenAn})
		}
		a.Audits = append(a.Audits, aa)
	}
	if ohne > 0 {
		a.Hinweise = append(a.Hinweise, fmt.Sprintf("%d Prüfpunkt(e) zu Anforderungen aus Katalogen, die dem Verbund nicht zugeordnet sind, fehlen im Archiv.", ohne))
	}
	ks, err := q.ListKommentareVerbund(ctx, db.ListKommentareVerbundParams{TenantID: t, VerbundID: vid})
	if err != nil {
		return err
	}
	for _, x := range ks {
		k := ArchivKommentar{ID: x.ID.String(), Objekt: x.Objekt, Zielobjekt: uuidStr(x.ZielobjektID), Risiko: uuidStr(x.RisikoID),
			Pruefpunkt: uuidStr(x.PruefpunktID), AntwortAuf: uuidStr(x.AntwortAuf), Text: x.Text, Autor: x.AutorName, Erstellt: x.CreatedAt,
			Erledigt: x.Erledigt, ErledigtVon: x.ErledigtVon, ErledigtAm: zeitPtr(x.ErledigtAm)}
		if x.AnforderungID.Valid {
			ar, ok := ref[uuid.UUID(x.AnforderungID.Bytes)]
			if !ok {
				continue
			}
			k.Anforderung = &ar
		}
		a.Kommentare = append(a.Kommentare, k)
	}
	l, err := q.GetNetzplanLayout(ctx, db.GetNetzplanLayoutParams{TenantID: t, VerbundID: vid})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(l.Positionen, &a.Netzplan); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) getExport(w http.ResponseWriter, r *http.Request) {
	vid, ok := pathID(w, r)
	if !ok {
		return
	}
	format := r.URL.Query().Get("format")
	sc := scope(r)
	sc.Reason = "Export des Informationsverbunds"
	var body []byte
	var name, ctype string
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		a, err := exportArchiv(r, q, vid)
		if err != nil {
			return err
		}
		// The whole Verbund leaves the tool: record it (change log).
		if err := q.CreateVerbundWeitergabe(r.Context(), db.CreateVerbundWeitergabeParams{TenantID: sc.TenantID, VerbundID: vid,
			VerbundName: truncateRunes(a.Verbund.Name, 200), Art: "export", Umfang: cmpOr(format, "basalt"), CreatedBy: sc.Username}); err != nil {
			return err
		}
		datum := a.Erstellt.Format("2006-01-02")
		switch format {
		case "", "basalt":
			if err := nachweiseExportieren(r, q, vid, a); err != nil {
				return err
			}
			body, err = json.MarshalIndent(a, "", "  ")
			name, ctype = fmt.Sprintf("%s - Basalt-Archiv - %s.json", a.Verbund.Name, datum), "application/json"
		case "vna":
			body, _, err = vnaExport(r, q, vid, a)
			name, ctype = fmt.Sprintf("%s - verinice - %s.vna", a.Verbund.Name, datum), "application/zip"
		case "oscal-ssp":
			d, err := ladeVerbundDatenIn(r, q, vid)
			if err != nil {
				return err
			}
			body, err = oscalSSP(a, d)
			name, ctype = fmt.Sprintf("%s - OSCAL SSP - %s.json", a.Verbund.Name, datum), "application/json"
		case "oscal-poam":
			d, err := ladeVerbundDatenIn(r, q, vid)
			if err != nil {
				return err
			}
			ra, err := ladeRisikoanalyse(r, q, vid)
			if err != nil {
				return err
			}
			body, err = oscalPOAM(a, d, ra)
			name, ctype = fmt.Sprintf("%s - OSCAL POAM - %s.json", a.Verbund.Name, datum), "application/json"
		default:
			return errUnbekanntesFormat
		}
		return err
	})
	switch {
	case errors.Is(err, errUnbekanntesFormat):
		writeProblem(w, http.StatusBadRequest, "format must be basalt, vna, oscal-ssp or oscal-poam")
		return
	case errors.Is(err, pgx.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "informationsverbund not found")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	s.log.Info("security", "event", "verbund_export", "sub", sc.ActorSub, "tenant", sc.TenantID, "verbund", vid, "format", cmpOr(format, "basalt"),
		"bytes", len(body), "request_id", middleware.GetReqID(r.Context()))
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", asciiName(name), url.PathEscape(name)))
	_, _ = w.Write(body)
}

var errUnbekanntesFormat = errors.New("unknown format")

// nachweiseExportieren adds the evidence files of the Verbund to a full
// export. Beyond maxNachweiseImArchiv only the metadata is included, so the
// archive stays importable; the export says so in Hinweise.
func nachweiseExportieren(r *http.Request, q db.Querier, vid uuid.UUID, a *Archiv) error {
	sc := scope(r)
	rows, err := q.ListNachweiseMitInhalt(r.Context(), db.ListNachweiseMitInhaltParams{TenantID: sc.TenantID, VerbundID: vid})
	if err != nil {
		return err
	}
	summe, ohne := 0, 0
	for _, n := range rows {
		ar, ok := a.anfRef[n.AnforderungID]
		if !ok {
			continue
		}
		x := ArchivNachweis{Zielobjekt: uuidStr(n.ZielobjektID), Anforderung: ar, Dateiname: n.Dateiname, Beschreibung: n.Beschreibung,
			SHA256: n.Sha256, ErstelltVon: n.CreatedBy, ErstelltAm: n.CreatedAt}
		if summe+len(n.Inhalt) <= maxNachweiseImArchiv {
			x.Inhalt = n.Inhalt
			summe += len(n.Inhalt)
		} else {
			ohne++
		}
		a.Nachweise = append(a.Nachweise, x)
	}
	if ohne > 0 {
		a.Hinweise = append(a.Hinweise, fmt.Sprintf("%d Nachweis(e) ohne Dateiinhalt: Die Dateien zusammen überschreiten %d MB. Diese Nachweise einzeln herunterladen.", ohne, maxNachweiseImArchiv>>20))
	}
	return nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// --- Import ------------------------------------------------------------------

type ArchivImportErgebnis struct {
	Probelauf     bool           `json:"probelauf"`
	VerbundID     *uuid.UUID     `json:"verbundId,omitempty"`
	Name          string         `json:"name"`
	Zaehler       map[string]int `json:"zaehler"`
	Kataloge      []string       `json:"kataloge"` // how catalogs were resolved
	Warnungen     []string       `json:"warnungen"`
	Uebersprungen int            `json:"uebersprungen"`
	Vorlage       bool           `json:"vorlage,omitempty"` // archive was a template: marked as such
}

// importArchiv handles POST /import/basalt?probelauf=true|false (multipart "datei").
func (s *Server) importArchiv(w http.ResponseWriter, r *http.Request) {
	probelauf := r.URL.Query().Get("probelauf") != "false"
	r.Body = http.MaxBytesReader(w, r.Body, maxArchiv+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeProblem(w, http.StatusBadRequest, "upload must be multipart/form-data with field 'datei' (max. 64 MB)")
		return
	}
	defer r.MultipartForm.RemoveAll()
	f, hdr, err := r.FormFile("datei")
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "missing file field 'datei'")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxArchiv+1))
	if err != nil || len(data) > maxArchiv {
		writeProblem(w, http.StatusRequestEntityTooLarge, "file too large (max. 64 MB)")
		return
	}
	var a Archiv
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&a); err != nil || a.Format != archivFormat {
		writeProblem(w, http.StatusUnprocessableEntity, "kein Basalt-Archiv")
		return
	}
	if a.Version < 1 || a.Version > archivVersion {
		writeProblem(w, http.StatusUnprocessableEntity, fmt.Sprintf("Archivversion %d wird nicht unterstützt", a.Version))
		return
	}
	if len(a.Objekte) > 100000 || len(a.Beziehungen) > 500000 || len(a.Umsetzung) > 2000000 ||
		len(a.Bia) > 100000 || len(a.BcmRessourcen) > 100000 || len(a.Soa) > 1000 || len(a.Tisax) > 10000 || len(a.Netzplan) > 20000 || len(a.Audits) > 1000 || pruefpunkteGesamt(a) > 200000 || len(a.Kommentare) > 200000 ||
		len(a.Nachweise) > 20000 || len(a.Risiken) > 200000 || len(a.Schutzbedarf) > 400000 || len(a.Ausnahmen) > 500000 ||
		len(a.BausteinAusschluesse) > 200000 || len(a.RisikoObjekte) > 100000 || len(a.Kataloge) > 200 {
		writeProblem(w, http.StatusUnprocessableEntity, "Archiv zu groß")
		return
	}
	sc := scope(r)
	sc.Reason = truncate("Import Basalt-Archiv ("+hdr.Filename+")", maxReasonLen)
	res, err := s.archivEinspielen(r, sc, &a, probelauf, einspielOptionen{})
	if !s.archivFehlerMelden(w, r, err) {
		return
	}
	s.log.Info("security", "event", "import_basalt", "sub", sc.ActorSub, "tenant", sc.TenantID, "probelauf", probelauf,
		"datei", hdr.Filename, "bytes", len(data), "request_id", middleware.GetReqID(r.Context()))
	writeJSON(w, http.StatusOK, res)
}

// archivEinspielen creates a new Verbund from an archive in the tenant of sc
// (one transaction; rolled back for a dry run).
func (s *Server) archivEinspielen(r *http.Request, sc store.Scope, a *Archiv, probelauf bool, opt einspielOptionen) (ArchivImportErgebnis, error) {
	res := ArchivImportErgebnis{Probelauf: probelauf, Name: a.Verbund.Name, Zaehler: map[string]int{}, Kataloge: []string{}, Warnungen: []string{}}
	errRollback := errors.New("dry run")
	err := s.tx.InTenant(r.Context(), sc, func(q db.Querier) error {
		im := &archivImporter{r: r, q: q, sc: sc, user: sc.Username, a: a, res: &res, opt: opt}
		if err := im.run(); err != nil {
			return err
		}
		if probelauf {
			res.VerbundID = nil
			return errRollback
		}
		return nil
	})
	if errors.Is(err, errRollback) {
		err = nil
	}
	return res, err
}

// archivFehlerMelden answers import errors; false when an answer was written.
func (s *Server) archivFehlerMelden(w http.ResponseWriter, r *http.Request, err error) bool {
	return s.einspielFehlerMelden(w, r, err, "Archiv")
}

// einspielFehlerMelden names the source ("Archiv", "Vorlage") in the answer.
func (s *Server) einspielFehlerMelden(w http.ResponseWriter, r *http.Request, err error, quelle string) bool {
	var verr archivFehler
	switch {
	case err == nil:
		return true
	case errors.As(err, &verr):
		writeProblem(w, http.StatusUnprocessableEntity, verr.Error())
	case pgCode(err) == pgCheckViolation || pgCode(err) == pgUniqueViolation || pgCode(err) == pgForeignKeyViolation:
		writeProblem(w, http.StatusUnprocessableEntity, quelle+" enthält ungültige oder widersprüchliche Daten")
	default:
		s.internalError(w, r, err)
	}
	return false
}

// einspielOptionen limit what an import may do beyond creating the Verbund.
type einspielOptionen struct {
	// Beschraenkt creates the Verbund visible only to the creator (and the
	// roles that see every Verbund) – for copies of possibly restricted data.
	Beschraenkt bool
	// KeineKataloge refuses archives whose own catalogs do not exist in the
	// tenant yet (creating catalogs needs a managing role).
	KeineKataloge bool
	// Herkunft records the template the Verbund is built from.
	Herkunft *Herkunft
}

// Herkunft of a Verbund: the template it was built from.
type Herkunft struct {
	Art         string `json:"art"` // mitgeliefert | mandant | anderer_mandant
	Titel       string `json:"titel"`
	Herausgeber string `json:"herausgeber,omitempty"`
	Version     string `json:"version,omitempty"`
	Quelle      string `json:"quelle,omitempty"`
	// QuelleVerbund: the template Verbund in the same tenant (not shown).
	QuelleVerbund uuid.UUID `json:"-"`
	QuelleMandant string    `json:"-"` // only for art anderer_mandant
}

type archivFehler struct{ msg string }

func (e archivFehler) Error() string { return e.msg }

type archivImporter struct {
	r    *http.Request
	q    db.Querier
	sc   store.Scope
	user string
	a    *Archiv
	res  *ArchivImportErgebnis
	opt  einspielOptionen
	vid  uuid.UUID
	obj  map[string]uuid.UUID
	anf  map[AnfRef]uuid.UUID
	typ  map[string]string
	// katalogID: catalogs of the new Verbund by Kürzel.
	katalogID map[string]uuid.UUID
	// risiko, pruefpunkt: new ids by archive reference (comments).
	risiko, pruefpunkt map[string]uuid.UUID
	freigabenOhneRecht int
}

func (im *archivImporter) warn(format string, args ...any) {
	if len(im.res.Warnungen) < 200 {
		im.res.Warnungen = append(im.res.Warnungen, fmt.Sprintf(format, args...))
	}
}

func (im *archivImporter) zid(ref string) (pgtype.UUID, bool) {
	if ref == "" {
		return pgtype.UUID{}, true
	}
	id, ok := im.obj[ref]
	return pgtype.UUID{Bytes: id, Valid: ok}, ok
}

func (im *archivImporter) run() error {
	ctx := im.r.Context()
	a := im.a
	name := truncateRunes(strings.TrimSpace(a.Verbund.Name), 200)
	if name == "" {
		return archivFehler{"Archiv ohne Namen des Informationsverbunds"}
	}
	vg := a.Verbund.Vorgehensweise
	if vg != "basis" && vg != "standard" && vg != "kern" {
		vg = "standard"
	}
	v, err := im.q.CreateVerbund(ctx, db.CreateVerbundParams{TenantID: im.sc.TenantID, Name: name, Beschreibung: truncateRunes(a.Verbund.Beschreibung, 10000), Vorgehensweise: vg, CreatedBy: im.user})
	if err != nil {
		return err
	}
	im.vid = v.ID
	im.res.VerbundID = &v.ID
	if im.opt.Beschraenkt || a.Verbund.ZugriffBeschraenkt {
		if err := beschraenkeNeuenVerbund(im.r, im.q, im.sc.TenantID, v.ID); err != nil {
			return err
		}
	}
	if err := im.kataloge(); err != nil {
		return err
	}
	if err := vorgehensweiseAngleichen(im.r, im.q, im.sc.TenantID, v.ID); err != nil {
		return err
	}
	if vl := a.Vorlage; vl != nil {
		if err := vl.normalisieren(); err != nil {
			return archivFehler{err.Error()}
		}
		if _, err := im.q.UpsertVerbundVorlage(im.r.Context(), db.UpsertVerbundVorlageParams{TenantID: im.sc.TenantID, VerbundID: v.ID,
			Titel: vl.Titel, Herausgeber: vl.Herausgeber, ProfilVersion: vl.Version, Quelle: vl.Quelle, Hinweis: vl.Hinweis, Branche: vl.Branche, CreatedBy: im.user}); err != nil {
			return err
		}
		im.res.Vorlage = true
	}
	if h := im.opt.Herkunft; h != nil {
		p := db.CreateVerbundHerkunftParams{TenantID: im.sc.TenantID, VerbundID: v.ID, Art: h.Art, Titel: h.Titel,
			Herausgeber: h.Herausgeber, ProfilVersion: h.Version, Quelle: h.Quelle,
			QuelleVerbundID: pgtype.UUID{Bytes: h.QuelleVerbund, Valid: h.QuelleVerbund != uuid.Nil}, CreatedBy: im.user}
		fremd := h.Art == "anderer_mandant"
		if fremd {
			// Details of the other client stay out of the change log.
			p.ProfilVersion, p.QuelleVerbundID = "", pgtype.UUID{}
		}
		if err := im.q.CreateVerbundHerkunft(im.r.Context(), p); err != nil {
			return err
		}
		if fremd && h.QuelleMandant != "" && h.QuelleVerbund != uuid.Nil {
			if err := im.q.CreateVerbundHerkunftFremd(im.r.Context(), db.CreateVerbundHerkunftFremdParams{TenantID: im.sc.TenantID,
				VerbundID: v.ID, QuelleMandant: h.QuelleMandant, QuelleVerbundID: h.QuelleVerbund, ProfilVersion: h.Version}); err != nil {
				return err
			}
		}
	}

	im.obj, im.typ = map[string]uuid.UUID{}, map[string]string{}
	im.risiko, im.pruefpunkt = map[string]uuid.UUID{}, map[string]uuid.UUID{}
	for _, o := range a.Objekte {
		if _, ok := registry.ObjekttypByKey(o.Typ); !ok || strings.TrimSpace(o.Name) == "" || o.ID == "" {
			im.warn("Zielobjekt %q (Typ %s) übersprungen", o.Name, o.Typ)
			im.res.Uebersprungen++
			continue
		}
		attr := o.Attribute
		if len(attr) == 0 || !json.Valid(attr) {
			attr = json.RawMessage("{}")
		}
		z, err := im.q.CreateZielobjektImport(ctx, db.CreateZielobjektImportParams{
			TenantID: im.sc.TenantID, VerbundID: v.ID, Typ: o.Typ, Kuerzel: truncateRunes(o.Kuerzel, 30), Name: truncateRunes(o.Name, 200),
			Beschreibung: truncateRunes(o.Beschreibung, 10000), Anzahl: max(1, o.Anzahl), Verantwortlich: truncateRunes(o.Verantwortlich, 200),
			Attribute: attr, ExternalID: pgtype.Text{String: o.ExternalID, Valid: o.ExternalID != ""}, CreatedBy: im.user,
		})
		if err != nil {
			return err
		}
		im.obj[o.ID] = z.ID
		im.typ[o.ID] = o.Typ
		im.res.Zaehler["objekte"]++
	}
	vererbung := registry.VererbungTypen()
	for _, b := range a.Beziehungen {
		qid, ok1 := im.obj[b.Quelle]
		zid, ok2 := im.obj[b.Ziel]
		bt, ok3 := registry.BeziehungstypByKey(b.Typ)
		if !ok1 || !ok2 || !ok3 || !bt.Allowed(im.typ[b.Quelle], im.typ[b.Ziel]) {
			im.res.Uebersprungen++
			continue
		}
		if bt.Vererbung {
			cyc, err := im.q.WouldCreateCycle(ctx, db.WouldCreateCycleParams{QuelleID: qid, ZielID: zid, TenantID: im.sc.TenantID, Typen: vererbung})
			if err != nil {
				return err
			}
			if cyc {
				im.warn("Beziehung würde einen Zyklus bilden und wurde übersprungen")
				im.res.Uebersprungen++
				continue
			}
		}
		attr := b.Attribute
		if len(attr) == 0 || !json.Valid(attr) {
			attr = json.RawMessage("{}")
		}
		if _, err := im.q.CreateBeziehung(ctx, db.CreateBeziehungParams{TenantID: im.sc.TenantID, VerbundID: v.ID, QuelleID: qid, ZielID: zid, Typ: bt.Key,
			Beschreibung: truncateRunes(b.Beschreibung, 4000), Attribute: attr, CreatedBy: im.user}); err != nil {
			return err
		}
		im.res.Zaehler["beziehungen"]++
	}
	for _, x := range a.Schutzbedarf {
		zid, ok := im.obj[x.Zielobjekt]
		if !ok {
			im.res.Uebersprungen++
			continue
		}
		w := pgtype.Int2{}
		if x.Wert != nil {
			w = pgtype.Int2{Int16: int16(*x.Wert), Valid: true}
		}
		if _, err := im.q.UpsertSchutzbedarf(ctx, db.UpsertSchutzbedarfParams{TenantID: im.sc.TenantID, Grundwert: x.Grundwert, Methode: x.Methode, Wert: w,
			Begruendung: truncateRunes(x.Begruendung, 4000), CreatedBy: im.user, ZielobjektID: zid}); err != nil {
			return err
		}
		im.res.Zaehler["schutzbedarf"]++
	}
	for _, x := range a.Ausnahmen {
		zid, ok1 := im.zid(x.Zielobjekt)
		aid, ok2 := im.anf[x.Anforderung]
		if !ok1 || !ok2 {
			im.res.Uebersprungen++
			continue
		}
		if _, err := im.q.CreateAusnahme(ctx, db.CreateAusnahmeParams{TenantID: im.sc.TenantID, VerbundID: v.ID, ZielobjektID: zid, AnforderungID: aid,
			Art: x.Art, Begruendung: truncateRunes(x.Begruendung, 4000), CreatedBy: im.user}); err != nil {
			return err
		}
		im.res.Zaehler["ausnahmen"]++
	}
	for _, x := range a.BausteinAusschluesse {
		zid, ok := im.zid(x.Zielobjekt)
		if !ok || !reBausteinKennung.MatchString(x.Baustein) || strings.TrimSpace(x.Begruendung) == "" {
			im.res.Uebersprungen++
			continue
		}
		if _, err := im.q.CreateBausteinAusschluss(ctx, db.CreateBausteinAusschlussParams{TenantID: im.sc.TenantID, VerbundID: v.ID, ZielobjektID: zid,
			Baustein: x.Baustein, Begruendung: truncateRunes(x.Begruendung, 4000), CreatedBy: im.user}); err != nil {
			return err
		}
		im.res.Zaehler["bausteinAusschluesse"]++
	}
	for _, x := range a.Umsetzung {
		zid, ok1 := im.zid(x.Zielobjekt)
		aid, ok2 := im.anf[x.Anforderung]
		if !ok1 || !ok2 {
			im.res.Uebersprungen++
			continue
		}
		termin, e1 := parseDate(x.Termin)
		gepr, e2 := parseDate(x.GeprueftAm)
		if e1 != nil || e2 != nil {
			return archivFehler{"ungültiges Datum in der Umsetzung"}
		}
		if _, err := im.q.InsertUmsetzung(ctx, db.InsertUmsetzungParams{TenantID: im.sc.TenantID, VerbundID: v.ID, ZielobjektID: zid, AnforderungID: aid,
			Status: x.Status, Beschreibung: truncateRunes(x.Beschreibung, 10000), Verantwortlich: truncateRunes(x.Verantwortlich, 200), Termin: termin,
			Begruendung: truncateRunes(x.Begruendung, 4000), GeprueftAm: gepr, CreatedBy: im.user}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		im.res.Zaehler["umsetzung"]++
	}
	for _, x := range a.Nachweise {
		zid, ok1 := im.zid(x.Zielobjekt)
		aid, ok2 := im.anf[x.Anforderung]
		if !ok1 || !ok2 {
			im.res.Uebersprungen++
			continue
		}
		name := sichererDateiname(x.Dateiname)
		if len(x.Inhalt) == 0 {
			im.warn("Nachweis %s ohne Dateiinhalt im Archiv – nicht übernommen", name)
			continue
		}
		sum := sha256.Sum256(x.Inhalt)
		mime, erlaubt := erlaubterTyp(name, x.Inhalt)
		if len(x.Inhalt) > maxNachweis || !erlaubt || hex.EncodeToString(sum[:]) != x.SHA256 {
			im.warn("Nachweis %s nicht übernommen: Prüfsumme, Größe oder Dateityp stimmt nicht", name)
			continue
		}
		row, err := im.q.InsertNachweis(ctx, db.InsertNachweisParams{TenantID: im.sc.TenantID, VerbundID: v.ID, ZielobjektID: zid,
			AnforderungID: aid, Dateiname: name, Mime: mime, Groesse: int32(len(x.Inhalt)), Sha256: x.SHA256,
			Beschreibung: truncateRunes(x.Beschreibung, 2000), CreatedBy: im.user})
		if err != nil {
			return err
		}
		if err := im.q.InsertNachweisDatei(ctx, db.InsertNachweisDateiParams{NachweisID: row.ID, TenantID: im.sc.TenantID, Inhalt: x.Inhalt}); err != nil {
			return err
		}
		im.res.Zaehler["nachweise"]++
	}
	for _, x := range a.Risiken {
		zid, ok := im.zid(x.Zielobjekt)
		if !ok {
			im.res.Uebersprungen++
			continue
		}
		in := risikoInput{Gefaehrdung: x.Gefaehrdung, Titel: x.Titel, Beschreibung: x.Beschreibung, Grundwerte: x.Grundwerte, Haeufigkeit: x.Haeufigkeit,
			Auswirkung: x.Auswirkung, Behandlung: x.Behandlung, Massnahmen: x.Massnahmen, HaeufigkeitRest: x.HaeufigkeitRest,
			AuswirkungRest: x.AuswirkungRest, Begruendung: x.Begruendung, Verantwortlich: x.Verantwortlich, Termin: x.Termin}
		for _, ar := range x.Anforderungen {
			if id, ok := im.anf[ar]; ok {
				in.AnforderungIDs = append(in.AnforderungIDs, id)
			}
		}
		if msg := in.validate(); msg != "" {
			return archivFehler{"Risiko " + x.Gefaehrdung + ": " + msg}
		}
		h, _ := stufe(in.Haeufigkeit)
		au, _ := stufe(in.Auswirkung)
		hr, _ := stufe(in.HaeufigkeitRest)
		ar, _ := stufe(in.AuswirkungRest)
		termin, _ := parseDate(in.Termin)
		neu, err := im.q.InsertRisiko(ctx, db.InsertRisikoParams{TenantID: im.sc.TenantID, VerbundID: v.ID, ZielobjektID: zid, Gefaehrdung: in.Gefaehrdung,
			Titel: in.Titel, Beschreibung: in.Beschreibung, Grundwerte: in.Grundwerte, Haeufigkeit: h, Auswirkung: au, Behandlung: in.Behandlung,
			Massnahmen: in.Massnahmen, AnforderungIds: in.AnforderungIDs, HaeufigkeitRest: hr, AuswirkungRest: ar, Begruendung: in.Begruendung,
			Verantwortlich: in.Verantwortlich, Termin: termin, CreatedBy: im.user})
		if err != nil {
			return err
		}
		im.res.Zaehler["risiken"]++
		if x.ID != "" {
			im.risiko[x.ID] = neu.ID
		}
		if err := im.freigabe(neu.ID, x); err != nil {
			return err
		}
	}
	for _, x := range a.RisikoObjekte {
		zid, ok := im.obj[x.Zielobjekt]
		if !ok || strings.TrimSpace(x.Begruendung) == "" {
			im.res.Uebersprungen++
			continue
		}
		if _, err := im.q.UpsertRisikoObjekt(ctx, db.UpsertRisikoObjektParams{TenantID: im.sc.TenantID, VerbundID: v.ID, ZielobjektID: zid,
			Erforderlich: x.Erforderlich, Begruendung: truncateRunes(x.Begruendung, 4000), CreatedBy: im.user}); err != nil {
			return err
		}
	}
	if err := im.module(); err != nil {
		return err
	}
	if im.res.Uebersprungen > 0 {
		im.warn("%d Einträge konnten nicht zugeordnet werden und wurden übersprungen", im.res.Uebersprungen)
	}
	return nil
}

// module imports BCM, SoA, TISAX and the network plan layout, checked like
// the input in the application.
func (im *archivImporter) module() error {
	ctx := im.r.Context()
	a, t := im.a, im.sc.TenantID
	for _, x := range a.Bia {
		zid, ok := im.obj[x.Zielobjekt]
		if !ok {
			im.res.Uebersprungen++
			continue
		}
		if msg := biaFehler(x.Schaden, x.MtaManuell, x.Rto, x.Rpo, x.Notbetrieb, x.Begruendung); msg != "" {
			return archivFehler{"Business-Impact-Analyse: " + msg}
		}
		schaden, _ := json.Marshal(x.Schaden)
		if x.Schaden == nil {
			schaden = []byte("{}")
		}
		if _, err := im.q.InsertBia(ctx, db.InsertBiaParams{TenantID: t, VerbundID: im.vid, ZielobjektID: zid, Schaden: schaden,
			MtaStunden: toI4(x.MtaManuell), RtoStunden: toI4(x.Rto), RpoStunden: toI4(x.Rpo), Notbetrieb: x.Notbetrieb, Begruendung: x.Begruendung, CreatedBy: im.user}); err != nil {
			return err
		}
		im.res.Zaehler["bia"]++
	}
	for _, x := range a.BcmRessourcen {
		zid, ok := im.obj[x.Zielobjekt]
		if !ok {
			im.res.Uebersprungen++
			continue
		}
		if !stunden(x.Waz) || !stunden(x.Rpo) || utf8.RuneCountInString(x.Bemerkung) > 4000 {
			return archivFehler{"BCM-Ressource: Stundenangaben 0–100000, Bemerkung höchstens 4000 Zeichen"}
		}
		if _, err := im.q.InsertBcmRessource(ctx, db.InsertBcmRessourceParams{TenantID: t, VerbundID: im.vid, ZielobjektID: zid,
			WazStunden: toI4(x.Waz), RpoStunden: toI4(x.Rpo), Bemerkung: x.Bemerkung, CreatedBy: im.user}); err != nil {
			return err
		}
		im.res.Zaehler["bcmRessourcen"]++
	}
	controls := soaControls()
	for _, x := range a.Soa {
		if !slices.Contains(controls, x.Control) {
			im.res.Uebersprungen++
			continue
		}
		if !x.Anwendbar && strings.TrimSpace(x.Begruendung) == "" {
			return archivFehler{"Anwendbarkeitserklärung " + x.Control + ": Ausschluss ohne Begründung"}
		}
		if _, err := im.q.InsertSoa(ctx, db.InsertSoaParams{TenantID: t, VerbundID: im.vid, Control: x.Control, Anwendbar: x.Anwendbar,
			Gruende: nonNilStr(x.Gruende), Begruendung: x.Begruendung, Status: pgtype.Text{String: x.Status, Valid: x.Status != ""},
			Bemerkung: x.Bemerkung, CreatedBy: im.user}); err != nil {
			return err
		}
		im.res.Zaehler["soa"]++
	}
	for _, x := range a.Tisax {
		aid, ok := im.anf[x.Anforderung]
		if !ok {
			im.res.Uebersprungen++
			continue
		}
		rg := pgtype.Int2{}
		if x.Reifegrad != nil {
			if *x.Reifegrad < 0 || *x.Reifegrad > 5 {
				return archivFehler{"TISAX: Reifegrad 0–5"}
			}
			rg = pgtype.Int2{Int16: int16(*x.Reifegrad), Valid: true}
		}
		if _, err := im.q.InsertTisax(ctx, db.InsertTisaxParams{TenantID: t, VerbundID: im.vid, AnforderungID: aid, Reifegrad: rg,
			Bemerkung: x.Bemerkung, CreatedBy: im.user}); err != nil {
			return err
		}
		im.res.Zaehler["tisax"]++
	}
	if l := a.TisaxLabel; l != nil {
		am, bis, msg := l.pruefen()
		if msg != "" {
			return archivFehler{"TISAX-Label: " + msg}
		}
		if _, err := im.q.InsertTisaxLabel(ctx, db.InsertTisaxLabelParams{TenantID: t, VerbundID: im.vid, ScopeID: l.ScopeID,
			AssessmentLevel: l.AssessmentLevel, Ziele: l.Ziele, AssessmentAm: am, GueltigBis: bis, Bemerkung: l.Bemerkung, CreatedBy: im.user}); err != nil {
			return err
		}
		im.res.Zaehler["tisaxLabel"] = 1
	}
	if err := im.audits(); err != nil {
		return err
	}
	if err := im.kommentare(); err != nil {
		return err
	}
	if len(a.Netzplan) > 0 {
		// Positions belong to objects: new ids, unknown ones dropped.
		pos := map[string]NetzPosition{}
		if len(a.Netzplan) > 20000 {
			return archivFehler{"Netzplan: zu viele Positionen"}
		}
		for ref, p := range a.Netzplan {
			if !p.gueltig() {
				return archivFehler{"Netzplan: ungültige Position"}
			}
			if id, ok := im.obj[ref]; ok {
				pos[id.String()] = p
			}
		}
		raw, _ := json.Marshal(pos)
		if _, err := im.q.InsertNetzplanLayout(ctx, db.InsertNetzplanLayoutParams{TenantID: t, VerbundID: im.vid, Positionen: raw, CreatedBy: im.user}); err != nil {
			return err
		}
		im.res.Zaehler["netzplan"] = len(pos)
	}
	return nil
}

// freigabe takes over the approval of an accepted risk as recorded – only
// if it is complete and given by someone other than the person who last
// changed the risk (four-eyes principle, as in the application).
func (im *archivImporter) freigabe(id uuid.UUID, x ArchivRisiko) error {
	if x.Freigabe == "" {
		return nil
	}
	// Only who may approve in the application takes approvals over: the
	// names in an archive prove nothing about who actually approved.
	if !principal(im.r).HasAnyRole(auth.ApproveRoles...) {
		im.freigabenOhneRecht++
		return nil
	}
	if (x.Freigabe != "erteilt" && x.Freigabe != "abgelehnt") || x.Behandlung != "akzeptanz" || x.FreigabeVon == "" || x.FreigabeAm == nil ||
		x.GeaendertVon == "" || x.FreigabeVon == x.GeaendertVon || utf8.RuneCountInString(x.FreigabeKommentar) > 2000 ||
		(x.Freigabe == "abgelehnt" && strings.TrimSpace(x.FreigabeKommentar) == "") {
		im.warn("Freigabe des Risikos %s nicht übernommen: unvollständig oder nicht im Vier-Augen-Prinzip", truncateRunes(x.Gefaehrdung, 80))
		return nil
	}
	if err := im.q.RisikoFreigabeArchiv(im.r.Context(), db.RisikoFreigabeArchivParams{TenantID: im.sc.TenantID, ID: id, UpdatedBy: truncateRunes(x.GeaendertVon, 200),
		Freigabe: x.Freigabe, FreigabeVon: truncateRunes(x.FreigabeVon, 200), FreigabeAm: zeitTs(x.FreigabeAm),
		FreigabeKommentar: im.herkunftsVermerk(x.FreigabeKommentar, 2000)}); err != nil {
		return err
	}
	im.res.Zaehler["freigaben"]++
	return nil
}

// audits imports audits with their checklists. The table constraints check
// the findings (text for deviations; effectiveness checked by a person other
// than the implementer). Assignments are not taken over: in another
// instance the username may be someone else, and it would create tasks and
// mails for them.
func (im *archivImporter) audits() error {
	ctx := im.r.Context()
	zuweisungen, ohneErgebnis := 0, 0
	// Results and the follow-up of findings come over only for people who
	// record them in the application (audit side); otherwise the checklist
	// alone.
	ergebnisse := principal(im.r).HasAnyRole(auth.AuditResultRoles...)
	for _, x := range im.a.Audits {
		beginn, e1 := parseDate(x.Beginn)
		ende, e2 := parseDate(x.Ende)
		if e1 != nil || e2 != nil {
			return archivFehler{"ungültiges Datum im Audit „" + truncateRunes(x.Titel, 80) + "“"}
		}
		kat := pgtype.UUID{}
		if id, ok := im.katalogID[x.Katalog]; ok && x.Katalog != "" {
			kat = pgtype.UUID{Bytes: id, Valid: true}
		}
		av, err := im.q.CreateAuditVorhaben(ctx, db.CreateAuditVorhabenParams{TenantID: im.sc.TenantID, VerbundID: im.vid, Titel: truncateRunes(x.Titel, 200),
			Art: x.Art, KatalogID: kat, Beginn: beginn, Ende: ende, Auditor: truncateRunes(x.Auditor, 200), Umfang: truncateRunes(x.Umfang, 4000),
			Status: x.Status, CreatedBy: im.user})
		if err != nil {
			return err
		}
		im.res.Zaehler["audits"]++
		for _, p := range x.Pruefpunkte {
			zid, ok1 := im.zid(p.Zielobjekt)
			aid, ok2 := im.anf[p.Anforderung]
			if !ok1 || !ok2 {
				im.res.Uebersprungen++
				continue
			}
			termin, err := parseDate(p.Termin)
			if err != nil {
				return archivFehler{"ungültiges Datum in einem Prüfpunkt"}
			}
			if p.ZugewiesenAn != "" {
				zuweisungen++
			}
			if !ergebnisse && (cmpOr(p.Ergebnis, "offen") != "offen" || cmpOr(p.Verfolgung, "offen") != "offen" || p.Feststellung != "" || p.Wirksamkeit != "") {
				ohneErgebnis++
				p = ArchivPruefpunkt{ID: p.ID, Zielobjekt: p.Zielobjekt, Anforderung: p.Anforderung, Stichprobe: p.Stichprobe}
			}
			// A recorded effectiveness check says where it comes from: the
			// names are those of the archive, not of this instance.
			wirksamkeit := p.Wirksamkeit
			if p.GeprueftVon != "" && wirksamkeit != "" {
				wirksamkeit = im.herkunftsVermerk(wirksamkeit, 4000)
			}
			pid, err := im.q.InsertAuditPruefpunktArchiv(ctx, db.InsertAuditPruefpunktArchivParams{TenantID: im.sc.TenantID, AuditID: av.ID, VerbundID: im.vid,
				ZielobjektID: zid, AnforderungID: aid, Stichprobe: p.Stichprobe, Ergebnis: cmpOr(p.Ergebnis, "offen"), Feststellung: p.Feststellung,
				Massnahme: p.Massnahme, Verantwortlich: p.Verantwortlich, Termin: termin, Verfolgung: cmpOr(p.Verfolgung, "offen"), Ursache: p.Ursache,
				UmsetzungVermerk: p.UmsetzungVermerk, UmgesetztVon: truncateRunes(p.UmgesetztVon, 200), UmgesetztAm: zeitTs(p.UmgesetztAm), Wirksamkeit: wirksamkeit,
				GeprueftVon: truncateRunes(p.GeprueftVon, 200), GeprueftAm: zeitTs(p.GeprueftAm), UpdatedBy: im.user})
			if err != nil {
				if c := pgCode(err); c == pgCheckViolation || c == pgUniqueViolation {
					return archivFehler{"Audit „" + truncateRunes(x.Titel, 80) + "“: Prüfpunkt " + p.Anforderung.Kennung + " ist unvollständig oder widersprüchlich (z. B. Abweichung ohne Text oder Wirksamkeit von derselben Person geprüft, die umgesetzt hat)"}
				}
				return err
			}
			im.res.Zaehler["pruefpunkte"]++
			if p.ID != "" {
				im.pruefpunkt[p.ID] = pid
			}
		}
	}
	if zuweisungen > 0 {
		im.warn("%d Zuweisung(en) von Feststellungen nicht übernommen: bitte unter „Feststellungen“ neu zuweisen", zuweisungen)
	}
	if ohneErgebnis > 0 {
		im.warn("%d Prüfergebnis(se) und Feststellungen nicht übernommen: Ergebnisse übernehmen nur ISB, Administration oder Auditoren", ohneErgebnis)
	}
	if im.freigabenOhneRecht > 0 {
		im.warn("%d Risikofreigabe(n) nicht übernommen: Freigaben übernehmen nur ISB oder Administration", im.freigabenOhneRecht)
	}
	return nil
}

// kommentare imports comments after the objects they refer to. Everything
// is checked here, not by the table constraints: an error there would abort
// the whole import transaction. A reply belongs to its root comment: it
// takes the root's object, and replies to replies are skipped.
func (im *archivImporter) kommentare() error {
	ctx := im.r.Context()
	wurzeln := map[string]db.InsertKommentarArchivParams{} // archive id → params of the imported root
	neu := map[string]uuid.UUID{}
	ref := func(m map[string]uuid.UUID, r string) (pgtype.UUID, bool) {
		if r == "" {
			return pgtype.UUID{}, true
		}
		id, ok := m[r]
		return pgtype.UUID{Bytes: id, Valid: ok}, ok
	}
	for _, x := range im.a.Kommentare {
		text := strings.TrimSpace(x.Text)
		if text == "" || utf8.RuneCountInString(text) > 4000 || x.Erstellt.IsZero() {
			im.res.Uebersprungen++
			continue
		}
		par := db.InsertKommentarArchivParams{TenantID: im.sc.TenantID, VerbundID: im.vid, Text: text,
			AutorName: truncateRunes(x.Autor, 200), CreatedAt: x.Erstellt}
		if x.AntwortAuf != "" {
			root, ok := wurzeln[x.AntwortAuf]
			if !ok {
				im.res.Uebersprungen++
				continue
			}
			par.Objekt, par.ZielobjektID, par.AnforderungID, par.RisikoID, par.PruefpunktID =
				root.Objekt, root.ZielobjektID, root.AnforderungID, root.RisikoID, root.PruefpunktID
			par.AntwortAuf = pgtype.UUID{Bytes: neu[x.AntwortAuf], Valid: true}
		} else {
			zid, ok1 := im.zid(x.Zielobjekt)
			rid, ok2 := ref(im.risiko, x.Risiko)
			pid, ok3 := ref(im.pruefpunkt, x.Pruefpunkt)
			aid, ok4 := pgtype.UUID{}, true
			if x.Anforderung != nil {
				id, ok := im.anf[*x.Anforderung]
				aid, ok4 = pgtype.UUID{Bytes: id, Valid: ok}, ok
			}
			// The target the kind of comment needs (as the table requires).
			ziel := map[string]bool{"verbund": true, "umsetzung": aid.Valid, "zielobjekt": zid.Valid, "risiko": rid.Valid, "pruefpunkt": pid.Valid}
			if !ok1 || !ok2 || !ok3 || !ok4 || !ziel[x.Objekt] {
				im.res.Uebersprungen++
				continue
			}
			par.Objekt, par.ZielobjektID, par.AnforderungID, par.RisikoID, par.PruefpunktID = x.Objekt, zid, aid, rid, pid
			if x.Erledigt {
				par.Erledigt, par.ErledigtVon, par.ErledigtAm = true, truncateRunes(x.ErledigtVon, 200), zeitTs(x.ErledigtAm)
			}
		}
		id, err := im.q.InsertKommentarArchiv(ctx, par)
		if err != nil {
			return err
		}
		neu[x.ID] = id
		if x.AntwortAuf == "" {
			wurzeln[x.ID] = par
		}
		im.res.Zaehler["kommentare"]++
	}
	return nil
}

func pruefpunkteGesamt(a Archiv) int {
	n := 0
	for _, x := range a.Audits {
		n += len(x.Pruefpunkte)
	}
	return n
}

// herkunftsVermerk appends where an approval or check was taken over from:
// the names in an archive are not those of this instance's users.
func (im *archivImporter) herkunftsVermerk(text string, max int) string {
	v := fmt.Sprintf(" [Übernommen aus Basalt-Archiv am %s durch %s]", time.Now().Format("02.01.2006"), cmpOr(im.sc.ActorName, im.user))
	return truncateRunes(strings.TrimSpace(text), max-utf8.RuneCountInString(v)) + v
}

func zeitTs(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

// kataloge resolves the catalogs: system catalogs by Kürzel (current
// version), own catalogs by Kürzel and version or – if missing – created
// from the archive content.
func (im *archivImporter) kataloge() error {
	ctx := im.r.Context()
	alle, err := im.q.ListKataloge(ctx)
	if err != nil {
		return err
	}
	im.anf = map[AnfRef]uuid.UUID{}
	im.katalogID = map[string]uuid.UUID{}
	tenant := pgtype.Text{String: im.sc.TenantID, Valid: true}
	for _, ak := range im.a.Kataloge {
		var treffer *db.Katalog
		for i, k := range alle {
			if k.Kuerzel != ak.Kuerzel || k.TenantID.Valid == ak.System {
				continue
			}
			if ak.System && k.Aktuell || !ak.System && k.Version == ak.Version {
				treffer = &alle[i]
				break
			}
		}
		switch {
		case treffer != nil:
			if treffer.Version != ak.Version && ak.Version != "" {
				im.warn("Katalog %s: Archiv verwendet Version %s, zugeordnet wird die aktuelle Version %s", ak.Kuerzel, ak.Version, treffer.Version)
			}
			im.res.Kataloge = append(im.res.Kataloge, treffer.Titel+" (vorhanden)")
		case ak.System:
			im.warn("Systemkatalog %s (%s) ist in dieser Instanz nicht vorhanden – zugehörige Einträge werden übersprungen", ak.Kuerzel, ak.Titel)
			continue
		default:
			if len(ak.Anforderungen) == 0 {
				im.warn("Eigener Katalog %s ohne Inhalt übersprungen", ak.Kuerzel)
				continue
			}
			if im.opt.KeineKataloge {
				return archivFehler{"Eigener Katalog „" + ak.Titel + "“ (" + ak.Kuerzel + ") fehlt in diesem Mandanten. Kataloge anlegen dürfen nur ISB, Beratung und Administration."}
			}
			k, err := im.katalogAnlegen(ak, tenant)
			if err != nil {
				return err
			}
			treffer = &k
			im.res.Kataloge = append(im.res.Kataloge, k.Titel+" (neu angelegt)")
		}
		im.katalogID[ak.Kuerzel] = treffer.ID
		if err := im.q.AddVerbundKatalog(ctx, db.AddVerbundKatalogParams{TenantID: im.sc.TenantID, VerbundID: im.vid, KatalogID: treffer.ID, CreatedBy: im.user}); err != nil {
			return err
		}
		rows, err := im.q.ListModellierungsAnforderungen(ctx, []uuid.UUID{treffer.ID})
		if err != nil {
			return err
		}
		for _, x := range rows {
			im.anf[AnfRef{Katalog: ak.Kuerzel, Kennung: x.Kennung}] = x.ID
		}
	}
	return nil
}

func (im *archivImporter) katalogAnlegen(ak ArchivKatalog, tenant pgtype.Text) (db.Katalog, error) {
	if ak.Typ == "gefaehrdungen" {
		return db.Katalog{}, archivFehler{"ungültiger eigener Katalog " + ak.Kuerzel}
	}
	return katalogSchreiben(im.r.Context(), im.q, im.sc.TenantID, ak, tenant, "Basalt-Archiv")
}

// katalogSchreiben creates an own catalog with groups and requirements
// (also a threat list, typ gefaehrdungen) from its archive form.
func katalogSchreiben(ctx context.Context, q db.Querier, mandant string, ak ArchivKatalog, tenant pgtype.Text, herkunft string) (db.Katalog, error) {
	if catalog.Kuerzel(ak.Kuerzel) != strings.ToUpper(ak.Kuerzel) || !reKatalogTyp.MatchString(ak.Typ) || ak.Typ == "" || slices.Contains([]string{"grundschutz++", "kompendium"}, ak.Typ) {
		return db.Katalog{}, archivFehler{"ungültiger eigener Katalog " + ak.Kuerzel}
	}
	im := &archivImporter{q: q}
	meta, _ := json.Marshal(map[string]string{"herkunft": herkunft})
	k, err := im.q.CreateEigenerKatalog(ctx, db.CreateEigenerKatalogParams{TenantID: tenant, Kuerzel: ak.Kuerzel, Titel: truncateRunes(cmpOr(ak.Titel, ak.Kuerzel), 200),
		Version: truncateRunes(cmpOr(ak.Version, "1"), 60), Typ: ak.Typ, Quelle: truncateRunes(cmpOr(ak.Quelle, herkunft), 300), Metadata: meta})
	if err != nil {
		return db.Katalog{}, err
	}
	gid := map[string]uuid.UUID{}
	for i, g := range ak.Gruppen {
		var parent pgtype.UUID
		if p, ok := gid[g.Parent]; ok {
			parent = pgtype.UUID{Bytes: p, Valid: true}
		}
		id, err := im.q.CreateEigeneGruppe(ctx, db.CreateEigeneGruppeParams{KatalogID: k.ID, TenantID: tenant, ParentID: parent,
			Kennung: truncateRunes(g.Kennung, 100), Titel: truncateRunes(g.Titel, 300), Sort: int32(i + 1)})
		if err != nil {
			return db.Katalog{}, err
		}
		gid[g.Kennung] = id
	}
	aid := map[string]uuid.UUID{}
	for i, x := range ak.Anforderungen {
		var gruppe, parent pgtype.UUID
		if g, ok := gid[x.Gruppe]; ok {
			gruppe = pgtype.UUID{Bytes: g, Valid: true}
		}
		if p, ok := aid[x.Parent]; ok {
			parent = pgtype.UUID{Bytes: p, Valid: true}
		}
		id, err := im.q.CreateEigeneAnforderung(ctx, db.CreateEigeneAnforderungParams{KatalogID: k.ID, TenantID: tenant, GruppeID: gruppe, ParentID: parent,
			Kennung: truncateRunes(x.Kennung, 100), Titel: truncateRunes(cmpOr(x.Titel, x.Kennung), 500), Text: truncateRunes(x.Text, 20000),
			Erlaeuterung: truncateRunes(x.Erlaeuterung, 20000), Modalverb: x.Modalverb, Sicherheitsniveau: x.Sicherheitsniveau, Aufwand: aufwand(x.Aufwand),
			Relevanz: jsonOr(x.Relevanz, "{}"), Gefaehrdungen: nonNilStr(x.Gefaehrdungen), ZielobjektKategorien: nonNilStr(x.ZielobjektKategorien),
			Dokumentation: truncateRunes(x.Dokumentation, 4000), Tags: nonNilStr(x.Tags), Params: jsonOr(x.Params, "[]"), Props: jsonOr(x.Props, "{}"),
			Sort: int32(i + 1)})
		if err != nil {
			return db.Katalog{}, err
		}
		aid[x.Kennung] = id
	}
	if err := im.q.SetKatalogAnzahl(ctx, db.SetKatalogAnzahlParams{ID: k.ID, TenantID: mandant}); err != nil {
		return db.Katalog{}, err
	}
	return k, nil
}
