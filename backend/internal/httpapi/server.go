// Package httpapi implements the REST API described in api/openapi.yaml.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/keycloak"
	basaltmail "github.com/jannikloehr/basalt/backend/internal/mail"
	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/store/db"
	"github.com/jannikloehr/basalt/backend/internal/zeitstempel"
)

// TxRunner runs fn in a tenant- and actor-scoped transaction (implemented by store.Store).
type TxRunner interface {
	InTenant(ctx context.Context, sc store.Scope, fn func(q db.Querier) error) error
}

// scope derives the transaction scope from the authenticated request.
func scope(r *http.Request) store.Scope {
	p, _ := auth.FromContext(r.Context())
	name := p.Name
	if name == "" {
		name = p.Username
	}
	return store.Scope{
		TenantID:      p.TenantID,
		ActorSub:      p.Subject,
		ActorName:     name,
		RequestID:     middleware.GetReqID(r.Context()),
		Username:      p.Username,
		AlleVerbuende: p.HasAnyRole(auth.AlleVerbuendeRoles...),
	}
}

// portfolioJeMinute limits portfolio requests per person and minute.
const portfolioJeMinute = 20

type Pinger interface {
	Ping(ctx context.Context) error
}

type Server struct {
	tx       TxRunner
	inst     InstanzRunner // nil: no deployment model (tests)
	betriebC betriebCache
	db       Pinger
	verifier auth.Verifier
	log      *slog.Logger
	// Options may be set before calling Routes.
	Options Options
	// PDF renders PDF reports (nil = PDF not available).
	PDF *report.Gotenberg
	// Metrics records request metrics (nil = off); served on its own
	// listener, see Metrics.Handler.
	Metrics *Metrics
	// Mail sends notifications (nil = e-mail off).
	Mail *basaltmail.Postausgang

	erwaehnungMu      sync.Mutex
	webhookOnce       sync.Once
	webhookHTTP       *http.Client
	erwaehnungZuletzt map[string]time.Time // throttle of mention mails
}

// Options configure transport-level protections.
type Options struct {
	// Tracing creates an OpenTelemetry span per request (see internal/telemetry).
	Tracing bool
	// TrustedProxies may set X-Forwarded-For; everyone else's header is ignored.
	TrustedProxies []netip.Prefix
	// RateLimit is the number of API requests per minute per client IP (0 = off).
	RateLimit int
	// RequestTimeout bounds handler execution (default 30s).
	RequestTimeout time.Duration
	// MFAPflicht rejects changing requests of administrators and ISB whose
	// session was not authenticated with a second factor (amr claim).
	MFAPflicht bool
	// MCPAus disables the read-only MCP endpoint /api/v1/mcp.
	MCPAus bool
	// TenantGroupPrefix of the identity provider (default "/tenants/"):
	// groups that follow the IdP may not point into another tenant.
	TenantGroupPrefix string
	// EinrichtungsCode protects the initial setup ("" = no code needed).
	EinrichtungsCode string
	// KeycloakRealm names the realm in generated kcadm scripts.
	KeycloakRealm string
	// Keycloak creates the groups of new tenants (nil = script only).
	Keycloak *keycloak.Provisioner
	// AppURL is the public address of the web app, for links in e-mails.
	AppURL string
	// WebhookIntern allows webhook receivers in the own network (loopback,
	// private addresses) and plain http. Link-local addresses (cloud
	// metadata) stay blocked.
	WebhookIntern bool
	// Zeitstempel is the RFC 3161 time stamp authority for the audit chain
	// (nil = off); its roots also check stored time stamps.
	Zeitstempel *zeitstempel.Client
}

func New(tx TxRunner, pinger Pinger, v auth.Verifier, log *slog.Logger) *Server {
	return &Server{tx: tx, db: pinger, verifier: v, log: log}
}

// MitBetrieb enables the deployment model: initial setup, tenant register
// and the resolution of tenants per request.
func (s *Server) MitBetrieb(inst InstanzRunner) *Server {
	s.inst = inst
	return s
}

func (s *Server) Routes() http.Handler {
	timeout := s.Options.RequestTimeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	r := chi.NewRouter()
	if s.Options.Tracing {
		// Outermost, so the request log below sees the span (trace_id).
		r.Use(otelhttp.NewMiddleware("http.server"))
	}
	r.Use(
		middleware.RequestID,
		trustedRealIP(s.Options.TrustedProxies),
		securityHeaders,
		s.logRequests,
		s.metrik,
		middleware.Recoverer,
		// Overload protection: queue at most 400 requests, reject the rest with 503.
		middleware.ThrottleBacklog(200, 400, 10*time.Second),
		middleware.Timeout(timeout),
	)
	if s.Options.RateLimit > 0 {
		r.Use(httprate.Limit(s.Options.RateLimit, time.Minute,
			httprate.WithKeyFuncs(httprate.KeyByIP),
			httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
				s.log.Warn("security", "event", "rate_limited", "remote", r.RemoteAddr, "path", redigierterPfad(r.URL.Path))
				writeProblem(w, http.StatusTooManyRequests, "too many requests")
			})))
	}

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/readyz", s.ready)

	r.Route("/api/v1", func(r chi.Router) {
		// Compress JSON and text answers (cockpit, modelling and portfolio
		// are several hundred KB); binary downloads (PDF, XLSX, DOCX) are
		// already compressed and left alone.
		r.Use(middleware.Compress(5, "application/json", "application/problem+json", "text/csv", "text/calendar", "text/plain", "application/xml"))
		// Token check for everything except the subscribed calendar: calendar
		// apps send no sign-in token, the secret address authenticates
		// (kalender_abo.go).
		mitToken := auth.Middleware(s.verifier, s.resolveBetrieb, s.log, writeProblem)
		r.Use(func(next http.Handler) http.Handler {
			// API tokens of integrations (api_token.go), otherwise the
			// sign-in token.
			geprueft := s.mitApiToken(next, mitToken(next))
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, kalenderAboPfad) && r.Method == http.MethodGet {
					next.ServeHTTP(w, r)
					return
				}
				geprueft.ServeHTTP(w, r)
			})
		})
		// Per subscription address, so one calendar app cannot exhaust the
		// limit of others behind the same proxy.
		r.With(httprate.Limit(60, time.Minute, httprate.WithKeyFuncs(httprate.KeyByIP, httprate.KeyByEndpoint))).
			Get("/kalender/{datei}", s.getKalenderFeed)
		r.Get("/me", s.me)
		if s.inst != nil {
			r.Get("/einrichtung", s.getEinrichtung)
			r.With(s.requireBetreiber).Post("/einrichtung", s.postEinrichtung)
			r.Route("/plattform", func(r chi.Router) {
				r.Use(s.requireBetreiber, s.requireEingerichtet)
				r.Put("/betrieb", s.putBetrieb)
				r.Get("/mandanten", s.listMandantRegister)
				r.Post("/mandanten", s.createMandant)
				r.Put("/mandanten/{id}", s.updateMandant)
				r.Get("/mandanten/{id}/keycloak.sh", s.keycloakSkript)
				r.Post("/mandanten/{id}/keycloak", s.keycloakGruppen)
				r.Get("/identity-provider", s.getIdentityProvider)
				r.With(s.requireZweiterFaktor).Post("/identity-provider", s.postIdentityProvider)
				r.With(s.requireZweiterFaktor).Put("/identity-provider/{alias}/aktiv", s.putIdentityProviderAktiv)
				r.With(s.requireZweiterFaktor).Delete("/identity-provider/{alias}", s.deleteIdentityProvider)
				r.With(s.requireZweiterFaktor).Post("/identity-provider/{alias}/zuordnungen", s.postIdPZuordnung)
				r.With(s.requireZweiterFaktor).Delete("/identity-provider/{alias}/zuordnungen/{mid}", s.deleteIdPZuordnung)
			})
		}
		r.Get("/mandanten", s.listMandanten)
		// The portfolio computes the cockpit of every tenant of the person:
		// limited per person, independent of the general IP limit.
		r.Group(func(r chi.Router) {
			r.Use(httprate.Limit(portfolioJeMinute, time.Minute,
				httprate.WithKeyFuncs(func(r *http.Request) (string, error) { return principal(r).Subject, nil }),
				httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
					s.log.Warn("security", "event", "rate_limited", "scope", "portfolio", "sub", principal(r).Subject)
					writeProblem(w, http.StatusTooManyRequests, "Zu viele Portfolio-Abfragen – bitte kurz warten")
				})))
			r.Get("/portfolio", s.getPortfolio)
			r.Get("/portfolio/kalender.ics", s.getPortfolioKalender)
			r.Get("/portfolio/report", s.getPortfolioReport)
		})
		r.With(s.requireRole(auth.ReadRoles...)).Get("/gruppen", s.listGruppen)
		r.With(s.requireRole(auth.DeleteRoles...)).Post("/gruppen", s.createGruppe)
		r.With(s.requireRole(auth.DeleteRoles...)).Put("/gruppen/{id}", s.updateGruppe)
		r.With(s.requireRole(auth.DeleteRoles...)).Delete("/gruppen/{id}", s.deleteGruppe)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/gruppen/{id}/mitglieder", s.listGruppenMitglieder)
		r.With(s.requireRole(auth.DeleteRoles...)).Put("/gruppen/{id}/mitglieder", s.putGruppenMitglieder)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/me/einstellungen", s.getEinstellungen)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/me/mail", s.getMailStatus)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/me/kalender-abo", s.getKalenderAbo)
		r.With(s.requireRole(auth.ReadRoles...)).Post("/me/kalender-abo", s.postKalenderAbo)
		r.With(s.requireRole(auth.ReadRoles...)).Delete("/me/kalender-abo", s.deleteKalenderAbo)
		r.With(s.requireRole(auth.ReadRoles...), httprate.LimitByIP(5, time.Minute)).Post("/me/testmail", s.postTestmail)
		r.With(s.requireRole(auth.ReadRoles...)).Put("/me/einstellungen", s.putEinstellungen)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/cockpit", s.getCockpit)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/benutzer", s.listBenutzer)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/aufgaben", s.meineAufgaben)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/nachweise/{id}/datei", s.downloadNachweis)
		r.With(s.requireRole(auth.WriteRoles...)).Delete("/nachweise/{id}", s.deleteNachweis)
		r.With(s.requireRole(auth.ApproveRoles...)).Post("/risiken/{id}/freigabe", s.putRisikoFreigabe)
		r.With(s.requireRole(auth.DeleteRoles...)).Get("/api-token", s.listApiToken)
		r.With(s.requireRole(auth.DeleteRoles...)).Post("/api-token", s.createApiToken)
		r.With(s.requireRole(auth.DeleteRoles...)).Delete("/api-token/{id}", s.deleteApiToken)
		r.With(s.requireRole(auth.DeleteRoles...)).Get("/webhooks", s.listWebhooks)
		r.With(s.requireRole(auth.DeleteRoles...)).Get("/webhooks/typen", s.getWebhookTypen)
		r.With(s.requireRole(auth.DeleteRoles...)).Post("/webhooks", s.createWebhook)
		r.With(s.requireRole(auth.DeleteRoles...)).Put("/webhooks/{id}", s.updateWebhook)
		r.With(s.requireRole(auth.DeleteRoles...)).Delete("/webhooks/{id}", s.deleteWebhook)
		r.With(s.requireRole(auth.DeleteRoles...), httprate.LimitByIP(10, time.Minute)).Post("/webhooks/{id}/test", s.testWebhook)
		if !s.Options.MCPAus {
			r.With(s.requireLeseRolle(auth.ReadRoles...)).Handle("/mcp", s.mcpHandler())
		}
		r.Route("/verbuende", func(r chi.Router) {
			r.With(s.requireRole(auth.ReadRoles...)).Get("/", s.listVerbuende)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/", s.createVerbund)
			// New Verbund from a Verbund of any tenant of the person (Musterverbund).
			r.With(s.requireRole(auth.WriteRoles...)).Post("/aus-vorlage", s.postAusVorlage)
			r.With(s.requireRole(auth.WriteRoles...)).Get("/vorlagen", s.getVorlagenQuellen)
			r.With(s.requireRole(auth.ManageRoles...), s.requireVollzugriff).Put("/{id}/vorlage", s.putVerbundVorlage)
			r.With(s.requireRole(auth.WriteRoles...)).Get("/{id}/vorlage-aktualisierung", s.vorlageAktualisierung)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/vorlage-aktualisierung", s.vorlageAktualisierung)
			r.With(s.requireRole(auth.ManageRoles...), s.requireVollzugriff).Delete("/{id}/vorlage", s.deleteVerbundVorlage)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}", s.getVerbund)
			r.With(s.requireRole(auth.WriteRoles...)).Put("/{id}", s.updateVerbund)
			r.With(s.requireRole(auth.DeleteRoles...)).Delete("/{id}", s.deleteVerbund)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/history", s.verbundHistory)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/restore", s.restoreVerbund)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/uebersicht", s.verbundUebersicht)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/zielobjekte", s.listZielobjekte)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/zielobjekte", s.createZielobjekt)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/beziehungen", s.listBeziehungen)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/beziehungen", s.createBeziehung)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/schutzbedarf", s.getSchutzbedarf)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/modellierung", s.getModellierung)
			// Assessments of a replaced catalogue as proposals for the new one.
			r.With(s.requireRole(auth.ReadRoles...), s.requireVollzugriff).Get("/{id}/stand-uebernehmen", s.getStandQuellen)
			r.With(s.requireRole(auth.WriteRoles...), s.requireVollzugriff).Post("/{id}/stand-uebernehmen", s.postStandUebernehmen)
			r.With(s.requireRole(auth.WriteRoles...)).Put("/{id}/kataloge", s.putVerbundKataloge)
			r.With(s.requireRole(auth.ReadRoles...)).With(s.requireRegelwerk("grundschutz")).Get("/{id}/risikoanalyse", s.getRisikoanalyse)
			r.With(s.requireRole(auth.ReadRoles...)).With(s.requireRegelwerk("grundschutz")).Get("/{id}/methodik", s.getMethodik)
			r.With(s.requireRole(auth.ReadRoles...)).With(s.requireVollzugriff).Get("/{id}/export", s.getExport)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/netzplan", s.getNetzplan)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/import/struktur", s.importStruktur)
			r.With(s.requireRole(auth.ReadRoles...)).With(s.requireRegelwerk("iso27001")).Get("/{id}/soa", s.getSoa)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/inhalt", s.getVerbundInhalt)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/katalog-updates", s.getKatalogUpdates)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/zugriff", s.getVerbundZugriff)
			r.With(s.requireRole(auth.DeleteRoles...)).Put("/{id}/zugriff", s.putVerbundZugriff)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/kommentare", s.listKommentare)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/kommentare/offen", s.listOffeneKommentare)
			r.With(s.requireRole(KommentarRoles...)).Post("/{id}/kommentare", s.createKommentar)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/katalog-updates", s.postKatalogUpdate)
			r.With(s.requireRole(auth.WriteRoles...)).Put("/{id}/branding", s.putVerbundBranding)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/audit-vorhaben", s.listAuditVorhaben)
			r.With(s.requireRole(auth.AuditPlanRoles...)).Post("/{id}/audit-vorhaben", s.createAuditVorhaben)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/feststellungen", s.listFeststellungen)
			// Stände: the whole Verbund, so full access to it (all Regelwerke).
			r.With(s.requireRole(auth.ReadRoles...)).With(s.requireVollzugriff).Get("/{id}/staende", s.listStaende)
			r.With(s.requireRole(append(slices.Clone(auth.WriteRoles), auth.RoleAuditor)...)).With(s.requireVollzugriff).Post("/{id}/staende", s.createStand)
			r.With(s.requireRole(auth.ReadRoles...)).With(s.requireVollzugriff).Get("/{id}/staende/vergleich", s.getStandVergleich)
			r.With(s.requireRole(auth.ReadRoles...)).With(s.requireVollzugriff).Get("/{id}/staende/vergleich/report", s.getStandVergleichReport)
			r.With(s.requireRole(auth.ReadRoles...)).With(s.requireVollzugriff).Get("/{id}/staende/{sid}/archiv", s.getStandArchiv)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/nachweise", s.listNachweise)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/nachweise", s.uploadNachweis)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/module", s.getModule)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/reports", s.listReports)
			r.With(s.requireRole(auth.ReadRoles...)).With(s.requireRegelwerk("tisax")).Get("/{id}/tisax", s.getTisax)
			r.With(s.requireRole(auth.WriteRoles...)).With(s.requireRegelwerk("tisax")).Put("/{id}/tisax/label", s.putTisaxLabel)
			r.With(s.requireRole(auth.WriteRoles...)).With(s.requireRegelwerk("tisax")).Delete("/{id}/tisax/label", s.deleteTisaxLabel)
			r.With(s.requireRole(auth.WriteRoles...)).With(s.requireRegelwerk("tisax")).Put("/{id}/tisax/{aid}", s.putTisax)
			r.With(s.requireRole(auth.ReadRoles...)).With(s.requireRegelwerk("bcm")).Get("/{id}/bcm", s.getBcm)
			r.With(s.requireRole(auth.WriteRoles...)).With(s.requireRegelwerk("bcm")).Put("/{id}/bia/{zid}", s.putBia)
			r.With(s.requireRole(auth.WriteRoles...)).With(s.requireRegelwerk("bcm")).Put("/{id}/bcm-ressourcen/{zid}", s.putBcmRessource)
			r.With(s.requireRole(auth.WriteRoles...)).With(s.requireRegelwerk("iso27001")).Put("/{id}/soa/{control}", s.putSoa)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/netzplan.{format}", s.getNetzplanExport)
			r.With(s.requireRole(auth.WriteRoles...)).Put("/{id}/netzplan/layout", s.putNetzplanLayout)
			r.With(s.requireRole(auth.WriteRoles...)).Delete("/{id}/netzplan/layout", s.deleteNetzplanLayout)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/abhaengigkeiten.svg", s.getAbhaengigkeitenSVG)
			r.With(s.requireRole(auth.WriteRoles...)).With(s.requireRegelwerk("grundschutz")).Put("/{id}/risiken", s.putRisiko)
			r.With(s.requireRole(auth.WriteRoles...)).With(s.requireRegelwerk("grundschutz")).Put("/{id}/risikoobjekte/{zid}", s.putRisikoObjekt)
			r.With(s.requireRole(auth.WriteRoles...)).With(s.requireRegelwerk("grundschutz")).Delete("/{id}/risikoobjekte/{zid}", s.deleteRisikoObjekt)
			r.With(s.requireRole(auth.WriteRoles...)).Put("/{id}/umsetzung", s.putUmsetzung)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/umsetzung/bulk", s.bulkUmsetzung)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/umsetzung/zuweisen", s.zuweisenUmsetzung)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/ausnahmen", s.createAusnahme)
			r.With(s.requireRole(auth.WriteRoles...)).Post("/{id}/bausteine/ausschluss", s.postBausteinAusschluss)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/{id}/reports/{typ}", s.getReport)
		})
		r.With(s.requireRole(auth.ReadRoles...)).Get("/reports", s.listReports)
		r.With(s.requireRole(auth.ManageRoles...)).Post("/import/vna", s.importVNA)
		r.With(s.requireRole(auth.ManageRoles...)).Post("/import/basalt", s.importArchiv)
		r.With(s.requireRole(auth.ManageRoles...)).Post("/import/veo", s.importVeo)
		r.With(s.requireRole(auth.ManageRoles...)).Post("/import/oscal-ssp", s.importOscalSSP)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/branding", s.getBranding)
		r.With(s.requireRole(auth.ManageRoles...)).Put("/branding", s.putBranding)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/audit-vorhaben/{id}", s.getAuditVorhaben)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/audit-vorhaben/{id}/checkliste", s.getAuditCheckliste)
		r.With(s.requireRole(auth.AuditPlanRoles...)).Put("/audit-vorhaben/{id}", s.updateAuditVorhaben)
		r.With(s.requireRole(auth.DeleteRoles...)).Delete("/audit-vorhaben/{id}", s.deleteAuditVorhaben)
		r.With(s.requireRole(auth.AuditPlanRoles...)).Post("/audit-vorhaben/{id}/pruefpunkte", s.addPruefpunkte)
		r.With(s.requireRole(append(slices.Clone(auth.WriteRoles), auth.RoleAuditor)...)).Put("/audit-pruefpunkte/{id}", s.updatePruefpunkt)
		r.With(s.requireRole(append(slices.Clone(auth.WriteRoles), auth.RoleAuditor)...)).Put("/audit-pruefpunkte/{id}/verfolgung", s.updateVerfolgung)
		r.With(s.requireRole(auth.AuditPlanRoles...)).Delete("/audit-pruefpunkte/{id}", s.deletePruefpunkt)
		r.With(s.requireRole(KommentarRoles...)).Post("/kommentare/{id}/erledigt", s.setKommentarErledigt)
		r.With(s.requireRole(KommentarRoles...)).Delete("/kommentare/{id}", s.deleteKommentar)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/rueckfragen", s.getRueckfragen)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/brandings", s.listBrandings)
		r.With(s.requireRole(auth.ManageRoles...)).Post("/brandings", s.createBranding)
		r.With(s.requireRole(auth.ManageRoles...)).Post("/brandings/aus-mandant", s.postBrandingAusMandant)
		r.With(s.requireRole(auth.ManageRoles...)).Put("/brandings/{id}", s.updateBranding)
		r.With(s.requireRole(auth.ManageRoles...)).Delete("/brandings/{id}", s.deleteBranding)
		r.With(s.requireRole(auth.ManageRoles...)).Post("/brandings/{id}/standard", s.setStandardBranding)
		r.With(s.requireRole(auth.WriteRoles...)).Delete("/ausnahmen/{id}", s.deleteAusnahme)
		r.Route("/zielobjekte/{id}", func(r chi.Router) {
			r.With(s.requireRole(auth.ReadRoles...)).Get("/", s.getZielobjekt)
			r.With(s.requireRole(auth.WriteRoles...)).Put("/", s.updateZielobjekt)
			r.With(s.requireRole(auth.WriteRoles...)).Delete("/", s.deleteZielobjekt)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/history", s.entityHistory(entityZielobjekt))
			r.With(s.requireRole(auth.WriteRoles...)).Post("/restore", s.restoreZielobjekt)
			r.With(s.requireRole(auth.WriteRoles...)).Put("/schutzbedarf", s.putSchutzbedarf)
		})
		r.Route("/beziehungen/{id}", func(r chi.Router) {
			r.With(s.requireRole(auth.WriteRoles...)).Delete("/", s.deleteBeziehung)
			r.With(s.requireRole(auth.WriteRoles...)).Put("/", s.putBeziehung)
			r.With(s.requireRole(auth.ReadRoles...)).Get("/history", s.entityHistory(entityBeziehung))
			r.With(s.requireRole(auth.WriteRoles...)).Post("/restore", s.restoreBeziehung)
		})
		r.With(s.requireRole(auth.ReadRoles...)).Get("/objekttypen", s.objekttypen)
		r.Route("/kataloge", func(r chi.Router) {
			r.Use(s.requireRole(auth.ReadRoles...))
			r.Get("/", s.listKataloge)
			r.Get("/vorlage", s.getKatalogVorlage)
			r.With(s.requireRole(auth.ManageRoles...)).Post("/import", s.importKatalog)
			r.With(s.requireRole(auth.ManageRoles...)).Get("/bibliothek", s.getBibliothek)
			r.With(s.requireRole(auth.ManageRoles...)).Post("/aus-mandant", s.postKatalogAusMandant)
			r.Get("/{id}", s.getKatalog)
			r.Get("/{id}/verwendung", s.getKatalogVerwendung)
			r.Get("/{id}/export", s.exportKatalog)
			r.With(s.requireRole(auth.DeleteRoles...)).Delete("/{id}", s.deleteKatalog)
			r.Get("/{id}/anforderungen", s.listAnforderungen)
		})
		r.With(s.requireRole(auth.ReadRoles...)).Get("/anforderungen/{id}", s.getAnforderung)
		r.With(s.requireRole(auth.DeleteRoles...)).Delete("/risiken/{id}", s.deleteRisiko)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/risikomatrix", s.getRisikoMatrix)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/gefaehrdungen", s.listGefaehrdungen)
		r.With(s.requireRole(auth.ReadRoles...)).Get("/nis2", s.getNis2)
		// Security incidents (NIS2 Art. 23 / § 32 BSIG). Everyone may record
		// one; the list shows the audit side all, others their own.
		r.Route("/vorfaelle", func(r chi.Router) {
			r.Use(s.requireRole(auth.ReadRoles...))
			r.Get("/", s.listVorfaelle)
			r.Post("/", s.createVorfall)
			r.Get("/fristen", s.getVorfallFristen)
			r.Get("/{id}", s.getVorfall)
			r.Put("/{id}", s.updateVorfall)
			r.Get("/{id}/meldetext", s.getVorfallMeldetext)
			r.Get("/{id}/bericht", s.getVorfallBericht)
			r.With(s.requireRole(vorfallVerwalter...)).Put("/{id}/erheblichkeit", s.putErheblichkeit)
			r.With(s.requireRole(vorfallVerwalter...)).Post("/{id}/meldungen", s.postVorfallMeldung)
			r.Post("/{id}/bezuege", s.postVorfallBezug)
			r.Delete("/{id}/bezuege/{bid}", s.deleteVorfallBezug)
		})
		r.With(s.requireRole(auth.DeleteRoles...)).Put("/nis2", s.putNis2)
		r.With(s.requireRole(auth.DeleteRoles...)).Put("/risikomatrix", s.putRisikoMatrix)
		// Personen & Rechte and access reviews: read by ISB, administration and
		// auditors; reviews are conducted by ISB and administration.
		r.With(s.requireRole(auth.AuditRoles...)).Get("/personen", s.getPersonen)
		r.Route("/benutzerverwaltung", func(r chi.Router) {
			r.Use(s.requireRole(auth.DeleteRoles...), s.requireZweiterFaktor, httprate.LimitByIP(60, time.Minute))
			r.Get("/", s.getBenutzerverwaltung)
			r.Post("/personen", s.postPerson)
			r.Put("/personen/{username}/rolle", s.putPersonRolle)
			r.Delete("/personen/{username}", s.deletePerson)
			r.Post("/personen/{username}/kennwort", s.postPersonKennwort)
			r.Post("/personen/{username}/zweiter-faktor", s.postPersonZweiterFaktor)
			r.Put("/personen/{username}/aktiv", s.putPersonAktiv)
		})
		r.Route("/access-reviews", func(r chi.Router) {
			r.Use(s.requireRole(auth.AuditRoles...))
			r.Get("/", s.listAccessReviews)
			r.Get("/{rid}", s.getAccessReview)
			r.Get("/{rid}/export.csv", s.exportAccessReview)
			r.With(s.requireRole(reviewRollen...)).Post("/", s.createAccessReview)
			r.With(s.requireRole(reviewRollen...)).Put("/{rid}/eintraege/{eid}", s.entscheideAccessReview)
			r.With(s.requireRole(reviewRollen...)).Post("/{rid}/abschliessen", s.abschliessenAccessReview)
		})
		r.Route("/audit", func(r chi.Router) {
			r.Use(s.requireRole(auth.AuditRoles...))
			r.Get("/", s.listAudit)
			r.Get("/verify", s.verifyAudit)
			r.Get("/anker", s.getAuditAnker)
			r.Get("/zeitstempel", s.listAuditZeitstempel)
			r.Get("/zeitstempel/{id}/stempel.tsr", s.getAuditZeitstempelAntwort)
			r.Get("/zeitstempel/{id}/daten.txt", s.getAuditZeitstempelDaten)
		})
	})
	return r
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.db.Ping(ctx); err != nil {
		writeProblem(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	s.merkeBenutzer(r, p)
	writeJSON(w, http.StatusOK, p)
}

func principal(r *http.Request) auth.Principal {
	p, _ := auth.FromContext(r.Context())
	return p
}

// requireRole enforces role-based access and logs denials as security events.
// requireLeseRolle checks the role only. For endpoints that use POST for
// reading (MCP); the MFA requirement for changes does not apply. A writing
// MCP tool must check p.HasMFA() itself.
func (s *Server) requireLeseRolle(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := auth.FromContext(r.Context())
			if ok && p.TenantID == "" {
				s.keinMandant(w, p)
				return
			}
			if !ok || !p.HasAnyRole(roles...) {
				s.log.Warn("security", "event", "authz_denied", "sub", p.Subject, "tenant", p.TenantID,
					"method", r.Method, "path", r.URL.Path, "request_id", middleware.GetReqID(r.Context()))
				writeProblem(w, http.StatusForbidden, "insufficient role")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) requireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := auth.FromContext(r.Context())
			if ok && p.TenantID == "" {
				s.keinMandant(w, p)
				return
			}
			if ok && s.Options.MFAPflicht && r.Method != http.MethodGet && r.Method != http.MethodHead &&
				p.HasAnyRole(auth.MFARoles...) && !p.HasMFA() {
				s.log.Warn("security", "event", "mfa_required", "sub", p.Subject, "tenant", p.TenantID,
					"method", r.Method, "path", r.URL.Path, "request_id", middleware.GetReqID(r.Context()))
				writeProblemTyp(w, http.StatusForbidden, problemMFA, textMFA)
				return
			}
			if !ok || !p.HasAnyRole(roles...) {
				s.log.Warn("security", "event", "authz_denied", "sub", p.Subject, "tenant", p.TenantID,
					"method", r.Method, "path", r.URL.Path, "request_id", middleware.GetReqID(r.Context()))
				writeProblem(w, http.StatusForbidden, "insufficient role")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// keinMandant answers requests that need a tenant but have none selected.
func (s *Server) keinMandant(w http.ResponseWriter, p auth.Principal) {
	switch {
	case s.inst != nil && p.Betrieb == "":
		writeProblem(w, http.StatusConflict, "Ersteinrichtung ausstehend")
	case len(p.Mandanten) == 0:
		writeProblem(w, http.StatusForbidden, "Kein Mandant zugeordnet")
	default:
		writeProblem(w, http.StatusBadRequest, "Mehrere Mandanten: Mandant im Header X-Mandant wählen")
	}
}

func (s *Server) metrik(next http.Handler) http.Handler {
	if s.Metrics == nil {
		return next
	}
	return s.Metrics.Middleware(next)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		attrs := []any{"method", r.Method, "path", redigierterPfad(r.URL.Path), "status", ww.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", middleware.GetReqID(r.Context())}
		if span := trace.SpanFromContext(r.Context()); span.SpanContext().IsValid() {
			// Span name by route pattern, not by path: IDs would make every
			// request a span name of its own.
			if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
				span.SetName(r.Method + " " + rc.RoutePattern())
			}
			attrs = append(attrs, "trace_id", span.SpanContext().TraceID().String())
		}
		s.log.Info("http", attrs...)
	})
}

func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	// Row level security rejected a write: the caller may read the
	// Verbund but not edit it (or the row belongs to a Verbund they lack).
	if pgCode(err) == "42501" {
		s.log.Warn("security", "event", "rls_denied", "err", err, "request_id", middleware.GetReqID(r.Context()))
		writeProblem(w, http.StatusForbidden, "Keine Schreibrechte für diesen Informationsverbund")
		return
	}
	s.log.Error("internal error", "err", err, "request_id", middleware.GetReqID(r.Context()))
	writeProblem(w, http.StatusInternalServerError, "internal error")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeProblem writes an RFC 9457 problem details response.
func writeProblem(w http.ResponseWriter, status int, detail string) {
	writeProblemTyp(w, status, "about:blank", detail)
}

func writeProblemTyp(w http.ResponseWriter, status int, typ, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":   typ,
		"title":  http.StatusText(status),
		"status": status,
		"detail": detail,
	})
}

// problemMFA marks the refusal for want of a second factor: the web app
// offers to sign in again (the session may predate setting up TOTP).
const problemMFA = "urn:basalt:problem:mfa-erforderlich"

const textMFA = "Für Änderungen mit dieser Rolle ist eine Anmeldung mit zweitem Faktor erforderlich"

// decodeJSON decodes a size-limited JSON body and rejects unknown fields.
func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		// No parser internals in responses; name the field where the
		// decoder knows it.
		var typ *json.UnmarshalTypeError
		switch {
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			return errors.New("invalid JSON body: " + strings.TrimPrefix(err.Error(), "json: "))
		case errors.As(err, &typ) && typ.Field != "":
			return errors.New("invalid JSON body: field " + strconv.Quote(typ.Field) + " has the wrong type")
		case strings.Contains(err.Error(), "invalid UUID"):
			return errors.New("invalid JSON body: invalid id")
		}
		return errors.New("invalid JSON body")
	}
	if dec.More() {
		return errors.New("invalid JSON body: trailing data")
	}
	return nil
}

// changeReason reads an optional justification for deletions. It travels in
// a header (percent-encoded UTF-8), not in the URL, so it does not end up in
// proxy access logs.
func changeReason(r *http.Request) string {
	v := r.Header.Get("X-Change-Reason")
	if dec, err := url.QueryUnescape(v); err == nil {
		v = dec
	}
	return truncate(v, maxReasonLen)
}

// securityHeaders applies to every API response. In Kubernetes the ingress
// routes /api directly here, so nginx headers of the web image do not apply.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		next.ServeHTTP(w, r)
	})
}

// trustedRealIP sets RemoteAddr from X-Forwarded-For / X-Real-IP only when the
// direct peer is a trusted proxy. chi's RealIP trusts every client, which lets
// attackers spoof their logged IP and evade rate limits.
func trustedRealIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if peer, err := netip.ParseAddrPort(r.RemoteAddr); err == nil && len(trusted) > 0 {
				isTrusted := false
				for _, p := range trusted {
					if p.Contains(peer.Addr().Unmap()) {
						isTrusted = true
						break
					}
				}
				if isTrusted {
					// Rightmost address not belonging to a trusted proxy is the client.
					hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
					for i := len(hops) - 1; i >= 0; i-- {
						a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
						if err != nil {
							break
						}
						inTrusted := false
						for _, p := range trusted {
							if p.Contains(a.Unmap()) {
								inTrusted = true
								break
							}
						}
						if !inTrusted {
							r.RemoteAddr = netip.AddrPortFrom(a, 0).String()
							break
						}
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
