package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/keycloak"
)

// Person management of a tenant (Personen → Benutzer verwalten): create
// accounts in Keycloak, give and change the role in this tenant, remove
// people from it, reset password and second factor, block accounts.
//
// Rights: Administration and ISB of the tenant (with second factor).
// Only Administration gives the role Administration. Nobody changes their
// own account here. What affects an account as a whole (password, second
// factor, blocking) is allowed only for people who belong to this tenant
// alone – a consultant working for several clients is not reset by one of
// them; the operator (realm role grc-admin) may always.
//
// Roles: single-tenant operation (Eigenbetrieb) uses realm roles, the
// service-provider model the role groups /tenants/<id>/<role>.

type BenutzerverwaltungStatus struct {
	Verfuegbar bool `json:"verfuegbar"`
	// Mail: Keycloak can e-mail invitations (SMTP set up in the realm).
	Mail bool `json:"mail"`
	// IchBetreiber: I operate the instance (realm role grc-admin) and may
	// change operator accounts and people of several tenants.
	IchBetreiber bool               `json:"ichBetreiber"`
	Betrieb      string             `json:"betrieb"`
	Rollen       []string           `json:"rollen"` // roles I may assign
	Personen     []VerwaltetePerson `json:"personen"`
	Hinweis      string             `json:"hinweis,omitempty"`
}

type VerwaltetePerson struct {
	Username string   `json:"username"`
	Name     string   `json:"name"`
	Email    string   `json:"email,omitempty"`
	Rollen   []string `json:"rollen"` // in this tenant
	Aktiv    bool     `json:"aktiv"`
	// Foederiert: identity providers the account comes from (password and
	// second factor are managed there).
	Foederiert    []string `json:"foederiert"`
	ZweiterFaktor bool     `json:"zweiterFaktor"`
	WartetAuf     []string `json:"wartetAuf"` // required actions, e.g. UPDATE_PASSWORD
	// NurHier: member of this tenant only (account-wide actions allowed).
	NurHier   bool `json:"nurHier"`
	Betreiber bool `json:"betreiber"`
	Ich       bool `json:"ich"`
}

const maxVerwaltetePersonen = 300

var (
	reBenutzername = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{1,99}$`)
	reMail         = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

	errSelbst         = errors.New("Das eigene Konto änderst du hier nicht")
	errRolleVerboten  = errors.New("Die Rolle Administration vergibt nur die Administration")
	errAndereKonten   = errors.New("Die Person gehört auch zu anderen Mandanten – Kennwort, zweiten Faktor und Sperre ändert dort nur der Betrieb")
	errFoederiert     = errors.New("Das Konto kommt von einem Identity Provider; Kennwort und zweiten Faktor verwaltet ihr dort")
	errSchonMitglied  = errors.New("Die Person gehört schon zu diesem Mandanten – ändere ihre Rolle")
	errKeinMitglied   = errors.New("Die Person gehört nicht zu diesem Mandanten")
	errBetreiberKonto = errors.New("Konten des Betriebs (Realm-Rolle grc-admin) ändert nur der Betrieb")
)

// zuweisbareRollen: the tenant roles this person may give.
func zuweisbareRollen(p auth.Principal) []string {
	out := []string{}
	for _, r := range []string{auth.RoleAdmin, auth.RoleISB, auth.RoleBerater, auth.RoleEditor, auth.RoleAuditor, auth.RoleReader} {
		if r == auth.RoleAdmin && !p.HasAnyRole(auth.RoleAdmin) {
			continue
		}
		// In single-tenant operation Administration is the realm role
		// grc-admin and with it the operator of the instance.
		if r == auth.RoleAdmin && p.Betrieb == auth.Eigenbetrieb && !p.Betreiber {
			continue
		}
		out = append(out, r)
	}
	return out
}

var mandantenRollen = []string{auth.RoleAdmin, auth.RoleISB, auth.RoleEditor, auth.RoleBerater, auth.RoleAuditor, auth.RoleReader}

// rollenHier: roles of an account in this tenant, whether it belongs to
// other tenants as well, and whether it is the operator.
func (s *Server) rollenHier(p auth.Principal, x *keycloak.Person) (rollen []string, nurHier, betreiber bool) {
	rollen = []string{}
	prefix := s.Options.TenantGroupPrefix
	eigen := prefix + p.TenantID
	betreiber = slices.Contains(x.Rollen, auth.RoleAdmin)
	nurHier = true
	for _, r := range x.Rollen {
		if !slices.Contains(mandantenRollen, r) {
			continue
		}
		if p.Betrieb == auth.Eigenbetrieb {
			rollen = append(rollen, r)
		} else {
			nurHier = false // a realm role applies in every tenant
		}
	}
	for _, g := range x.Gruppen {
		rest, ok := strings.CutPrefix(g, prefix)
		if !ok {
			continue
		}
		id, sub, _ := strings.Cut(rest, "/")
		if prefix+id != eigen {
			nurHier = false
			continue
		}
		if sub != "" && slices.Contains(mandantenRollen, sub) && !slices.Contains(rollen, sub) {
			rollen = append(rollen, sub)
		}
	}
	return rollen, nurHier, betreiber
}

func (s *Server) mitgliedHier(p auth.Principal, x *keycloak.Person) bool {
	rollen, _, _ := s.rollenHier(p, x)
	if len(rollen) > 0 {
		return true
	}
	return p.Betrieb != auth.Eigenbetrieb && slices.Contains(x.Gruppen, s.Options.TenantGroupPrefix+p.TenantID)
}

func (s *Server) verwaltetePerson(p auth.Principal, x *keycloak.Person) VerwaltetePerson {
	rollen, nurHier, betreiber := s.rollenHier(p, x)
	name := strings.TrimSpace(x.Vorname + " " + x.Nachname)
	return VerwaltetePerson{Username: x.Username, Name: name, Email: x.Email, Rollen: rollen, Aktiv: x.Aktiv,
		Foederiert: x.Foederiert, ZweiterFaktor: slices.Contains(x.Faktoren, "otp") || slices.ContainsFunc(x.Faktoren, func(f string) bool { return strings.HasPrefix(f, "webauthn") }),
		WartetAuf: x.Aktionen, NurHier: nurHier, Betreiber: betreiber, Ich: strings.EqualFold(x.Username, p.Username)}
}

// getBenutzerverwaltung lists the people of the tenant with what can be
// done with them.
func (s *Server) getBenutzerverwaltung(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	kc := s.Options.Keycloak
	out := BenutzerverwaltungStatus{Betrieb: p.Betrieb, Rollen: zuweisbareRollen(p), Personen: []VerwaltetePerson{}, IchBetreiber: p.Betreiber}
	if kc == nil {
		out.Hinweis = "Basalt hat keinen Zugang zur Keycloak-Verwaltung (Helm: betrieb.keycloakProvisioning). Personen legt der Betrieb dann in Keycloak an."
		writeJSON(w, http.StatusOK, out)
		return
	}
	out.Verfuegbar, out.Mail = true, kc.MailVerfuegbar(r.Context())
	namen := map[string]bool{}
	if p.Betrieb == auth.Eigenbetrieb {
		m, err := kc.RealmRollen(r.Context(), mandantenRollen)
		if err != nil {
			s.keycloakFehler(w, r, err)
			return
		}
		for _, ks := range m {
			for _, k := range ks {
				namen[k.Username] = true
			}
		}
	} else {
		m, err := kc.Mitglieder(r.Context(), s.Options.TenantGroupPrefix, p.TenantID)
		if err != nil {
			s.keycloakFehler(w, r, err)
			return
		}
		for _, ks := range m {
			for _, k := range ks {
				namen[k.Username] = true
			}
		}
	}
	liste := make([]string, 0, len(namen))
	for n := range namen {
		liste = append(liste, n)
	}
	slices.Sort(liste)
	if len(liste) > maxVerwaltetePersonen {
		out.Hinweis = "Mehr Personen, als hier angezeigt werden – die Liste ist gekürzt."
		liste = liste[:maxVerwaltetePersonen]
	}
	for _, n := range liste {
		x, err := kc.Finden(r.Context(), n)
		if errors.Is(err, keycloak.ErrNichtGefunden) {
			continue
		}
		if err != nil {
			s.keycloakFehler(w, r, err)
			return
		}
		out.Personen = append(out.Personen, s.verwaltetePerson(p, x))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) keycloakFehler(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("keycloak admin api", "err", err, "request_id", middleware.GetReqID(r.Context()))
	writeProblem(w, http.StatusBadGateway, "Keycloak ist nicht erreichbar oder lehnt die Anfrage ab – bitte später erneut versuchen")
}

// rolleSetzen makes rolle the only role of the account in this tenant
// ("" removes it from the tenant).
func (s *Server) rolleSetzen(r *http.Request, p auth.Principal, x *keycloak.Person, rolle string) error {
	kc := s.Options.Keycloak
	ctx := r.Context()
	if p.Betrieb == auth.Eigenbetrieb {
		for _, alt := range x.Rollen {
			if slices.Contains(mandantenRollen, alt) && alt != rolle {
				if err := kc.RealmRolle(ctx, x.ID, alt, false); err != nil {
					return err
				}
			}
		}
		if rolle != "" && !slices.Contains(x.Rollen, rolle) {
			if err := kc.RealmRolle(ctx, x.ID, rolle, true); err != nil {
				return err
			}
		}
		return kc.Abmelden(ctx, x.ID)
	}
	eigen := s.Options.TenantGroupPrefix + p.TenantID
	if rolle != "" {
		// The groups may not exist yet (tenant created before automatic
		// provisioning); creating them is idempotent.
		if _, err := kc.MandantGruppen(ctx, s.Options.TenantGroupPrefix, p.TenantID); err != nil {
			return err
		}
		if err := kc.GruppeBeitreten(ctx, x.ID, eigen+"/"+rolle); err != nil {
			return err
		}
	}
	for _, g := range x.Gruppen {
		if (g == eigen || strings.HasPrefix(g, eigen+"/")) && g != eigen+"/"+rolle {
			if err := kc.GruppeVerlassen(ctx, x.ID, g); err != nil {
				return err
			}
		}
	}
	return kc.Abmelden(ctx, x.ID)
}

// darfAendern checks the rules for changing another person's account.
func darfAendern(p auth.Principal, v VerwaltetePerson, kontoweit bool) error {
	switch {
	case v.Ich:
		return errSelbst
	case v.Betreiber && !p.Betreiber:
		return errBetreiberKonto
	case slices.Contains(v.Rollen, auth.RoleAdmin) && !p.HasAnyRole(auth.RoleAdmin):
		return errRolleVerboten
	case kontoweit && !v.NurHier && !p.Betreiber:
		return errAndereKonten
	}
	return nil
}

type NeuePersonInput struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Vorname  string `json:"vorname"`
	Nachname string `json:"nachname"`
	Rolle    string `json:"rolle"`
	// Einladen: e-mail an invitation instead of showing a start password
	// (only when Keycloak can send mail).
	Einladen bool `json:"einladen"`
}

type NeuePersonErgebnis struct {
	Person VerwaltetePerson `json:"person"`
	// Neu: the account was created; otherwise an existing account (e.g. a
	// consultant of another tenant) was added to this tenant.
	Neu bool `json:"neu"`
	// Startkennwort: shown once; the person changes it at the first sign-in.
	Startkennwort string `json:"startkennwort,omitempty"`
	Eingeladen    bool   `json:"eingeladen"`
}

// postPerson creates an account (or adds an existing one) with a role in
// this tenant.
func (s *Server) postPerson(w http.ResponseWriter, r *http.Request) {
	kc := s.Options.Keycloak
	if kc == nil {
		writeProblem(w, http.StatusConflict, "Keine Verbindung zur Keycloak-Verwaltung eingerichtet")
		return
	}
	var in NeuePersonInput
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	p := principal(r)
	in.Username, in.Email = strings.TrimSpace(in.Username), strings.TrimSpace(in.Email)
	in.Vorname, in.Nachname = strings.TrimSpace(in.Vorname), strings.TrimSpace(in.Nachname)
	switch {
	case !slices.Contains(zuweisbareRollen(p), in.Rolle):
		writeProblem(w, http.StatusForbidden, errRolleVerboten.Error())
		return
	case in.Username == "" && in.Email == "":
		writeProblem(w, http.StatusUnprocessableEntity, "Benutzername oder E-Mail angeben")
		return
	case in.Username != "" && (!reBenutzername.MatchString(in.Username) || strings.HasPrefix(in.Username, "#")):
		writeProblem(w, http.StatusUnprocessableEntity, "Benutzername: 2–100 Zeichen aus Buchstaben, Ziffern und . _ @ -")
		return
	case in.Email != "" && (!reMail.MatchString(in.Email) || len(in.Email) > 200):
		writeProblem(w, http.StatusUnprocessableEntity, "Ungültige E-Mail-Adresse")
		return
	case utf8.RuneCountInString(in.Vorname) > 100 || utf8.RuneCountInString(in.Nachname) > 100:
		writeProblem(w, http.StatusUnprocessableEntity, "Name zu lang")
		return
	}
	ctx := r.Context()
	// An existing account (exact user name or e-mail) is added, not
	// duplicated: consultants work for several clients.
	var x *keycloak.Person
	var err error
	for _, wer := range []string{in.Username, in.Email} {
		if wer == "" {
			continue
		}
		if x, err = kc.Finden(ctx, wer); err == nil || !errors.Is(err, keycloak.ErrNichtGefunden) {
			break
		}
	}
	if err != nil && !errors.Is(err, keycloak.ErrNichtGefunden) {
		s.keycloakFehler(w, r, err)
		return
	}
	out := NeuePersonErgebnis{}
	if x != nil {
		v := s.verwaltetePerson(p, x)
		if s.mitgliedHier(p, x) {
			writeProblem(w, http.StatusConflict, errSchonMitglied.Error())
			return
		}
		if err := darfAendern(p, v, false); err != nil {
			writeProblem(w, http.StatusForbidden, err.Error())
			return
		}
	} else {
		if in.Username == "" {
			in.Username = strings.ToLower(in.Email)
		}
		if in.Email == "" || in.Vorname == "" || in.Nachname == "" {
			writeProblem(w, http.StatusUnprocessableEntity, "Für ein neues Konto: Benutzername, E-Mail, Vor- und Nachname")
			return
		}
		aktionen := []string{}
		if slices.Contains(auth.MFARoles, in.Rolle) {
			aktionen = append(aktionen, "CONFIGURE_TOTP")
		}
		id, err := kc.Anlegen(ctx, keycloak.NeuePerson{Username: in.Username, Email: in.Email, Vorname: in.Vorname, Nachname: in.Nachname, Aktionen: aktionen})
		if errors.Is(err, keycloak.ErrVorhanden) {
			writeProblem(w, http.StatusConflict, "Ein Konto mit diesem Benutzernamen oder dieser E-Mail gibt es schon")
			return
		}
		if err != nil {
			s.keycloakFehler(w, r, err)
			return
		}
		out.Neu = true
		if in.Einladen && kc.MailVerfuegbar(ctx) {
			if err := kc.Einladen(ctx, id, "grc-web", strings.TrimRight(s.Options.AppURL, "/")+"/", append([]string{"UPDATE_PASSWORD"}, aktionen...), 7*24*3600); err != nil {
				s.keycloakFehler(w, r, err)
				return
			}
			out.Eingeladen = true
		} else {
			pw, err := keycloak.Startkennwort()
			if err == nil {
				err = kc.Kennwort(ctx, id, pw, true)
			}
			if err != nil {
				s.keycloakFehler(w, r, err)
				return
			}
			out.Startkennwort = pw
		}
		if x, err = kc.PersonMitID(ctx, id); err != nil {
			s.keycloakFehler(w, r, err)
			return
		}
	}
	if err := s.rolleSetzen(r, p, x, in.Rolle); err != nil {
		s.keycloakFehler(w, r, err)
		return
	}
	if x, err = kc.PersonMitID(ctx, x.ID); err != nil {
		s.keycloakFehler(w, r, err)
		return
	}
	out.Person = s.verwaltetePerson(p, x)
	s.log.Info("security", "event", "person_hinzugefuegt", "sub", p.Subject, "tenant", p.TenantID, "person", x.Username,
		"rolle", in.Rolle, "neu", out.Neu, "eingeladen", out.Eingeladen, "request_id", middleware.GetReqID(ctx))
	writeJSON(w, http.StatusCreated, out)
}

// verwaltetePersonLaden loads the person of the path and checks the rules.
func (s *Server) verwaltetePersonLaden(w http.ResponseWriter, r *http.Request, kontoweit bool) (*keycloak.Person, VerwaltetePerson, bool) {
	kc := s.Options.Keycloak
	if kc == nil {
		writeProblem(w, http.StatusConflict, "Keine Verbindung zur Keycloak-Verwaltung eingerichtet")
		return nil, VerwaltetePerson{}, false
	}
	p := principal(r)
	// chi hands over the parameter as in the raw path ("%40" for "@").
	wer, err := url.PathUnescape(chi.URLParam(r, "username"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, errKeinMitglied.Error())
		return nil, VerwaltetePerson{}, false
	}
	x, err := kc.Finden(r.Context(), wer)
	if errors.Is(err, keycloak.ErrNichtGefunden) {
		writeProblem(w, http.StatusNotFound, errKeinMitglied.Error())
		return nil, VerwaltetePerson{}, false
	}
	if err != nil {
		s.keycloakFehler(w, r, err)
		return nil, VerwaltetePerson{}, false
	}
	// Only people of this tenant are visible here (no probing of others).
	if !s.mitgliedHier(p, x) {
		writeProblem(w, http.StatusNotFound, errKeinMitglied.Error())
		return nil, VerwaltetePerson{}, false
	}
	v := s.verwaltetePerson(p, x)
	if err := darfAendern(p, v, kontoweit); err != nil {
		writeProblem(w, http.StatusForbidden, err.Error())
		return nil, VerwaltetePerson{}, false
	}
	if kontoweit && len(v.Foederiert) > 0 && r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:] != "aktiv" {
		writeProblem(w, http.StatusConflict, errFoederiert.Error())
		return nil, VerwaltetePerson{}, false
	}
	return x, v, true
}

func (s *Server) sicherheitsereignis(r *http.Request, event, person string, kv ...any) {
	p := principal(r)
	args := append([]any{"event", event, "sub", p.Subject, "tenant", p.TenantID, "person", person}, kv...)
	args = append(args, "request_id", middleware.GetReqID(r.Context()))
	s.log.Info("security", args...)
}

// putPersonRolle changes the role of a person in this tenant.
func (s *Server) putPersonRolle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rolle string `json:"rolle"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	p := principal(r)
	if !slices.Contains(zuweisbareRollen(p), in.Rolle) {
		writeProblem(w, http.StatusForbidden, errRolleVerboten.Error())
		return
	}
	x, _, ok := s.verwaltetePersonLaden(w, r, false)
	if !ok {
		return
	}
	if err := s.rolleSetzen(r, p, x, in.Rolle); err != nil {
		s.keycloakFehler(w, r, err)
		return
	}
	s.sicherheitsereignis(r, "person_rolle", x.Username, "rolle", in.Rolle)
	s.personAntwort(w, r, x.ID)
}

func (s *Server) personAntwort(w http.ResponseWriter, r *http.Request, id string) {
	x, err := s.Options.Keycloak.PersonMitID(r.Context(), id)
	if err != nil {
		s.keycloakFehler(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.verwaltetePerson(principal(r), x))
}

// deletePerson removes a person from this tenant (the account stays).
func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request) {
	x, _, ok := s.verwaltetePersonLaden(w, r, false)
	if !ok {
		return
	}
	if err := s.rolleSetzen(r, principal(r), x, ""); err != nil {
		s.keycloakFehler(w, r, err)
		return
	}
	s.sicherheitsereignis(r, "person_entfernt", x.Username)
	w.WriteHeader(http.StatusNoContent)
}

// postPersonKennwort sets a new start password (shown once).
func (s *Server) postPersonKennwort(w http.ResponseWriter, r *http.Request) {
	x, _, ok := s.verwaltetePersonLaden(w, r, true)
	if !ok {
		return
	}
	pw, err := keycloak.Startkennwort()
	if err == nil {
		err = s.Options.Keycloak.Kennwort(r.Context(), x.ID, pw, true)
	}
	if err == nil {
		err = s.Options.Keycloak.Abmelden(r.Context(), x.ID)
	}
	if err != nil {
		s.keycloakFehler(w, r, err)
		return
	}
	s.sicherheitsereignis(r, "person_kennwort_zurueckgesetzt", x.Username)
	writeJSON(w, http.StatusOK, map[string]string{"startkennwort": pw})
}

// postPersonZweiterFaktor removes the second factor; the person sets up a
// new one at the next sign-in.
func (s *Server) postPersonZweiterFaktor(w http.ResponseWriter, r *http.Request) {
	x, _, ok := s.verwaltetePersonLaden(w, r, true)
	if !ok {
		return
	}
	if err := s.Options.Keycloak.ZweiterFaktorZuruecksetzen(r.Context(), x.ID); err != nil {
		s.keycloakFehler(w, r, err)
		return
	}
	s.sicherheitsereignis(r, "person_zweiter_faktor_zurueckgesetzt", x.Username)
	s.personAntwort(w, r, x.ID)
}

// putPersonAktiv blocks or unblocks an account.
func (s *Server) putPersonAktiv(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Aktiv bool `json:"aktiv"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	x, _, ok := s.verwaltetePersonLaden(w, r, true)
	if !ok {
		return
	}
	if err := s.Options.Keycloak.Aktiv(r.Context(), x.ID, in.Aktiv); err != nil {
		s.keycloakFehler(w, r, err)
		return
	}
	s.sicherheitsereignis(r, map[bool]string{true: "person_entsperrt", false: "person_gesperrt"}[in.Aktiv], x.Username)
	s.personAntwort(w, r, x.ID)
}
