// Command grc is the grc-tool server binary.
//
//	grc serve        run the HTTP API
//	grc migrate      apply database migrations as schema owner and exit
//	grc vna-inspect  print a structural summary of a verinice archive
//	grc import-kompendium <file>  import the BSI IT-Grundschutz-Kompendium XML
//	grc import-krt <file>         import the BSI Kreuzreferenztabellen (Excel)
//	grc audit-archiv <mandant> <JJJJ-MM-TT> <datei> [--ausfuehren]
//	                              archive and remove audit events before a date
package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jannikloehr/basalt/backend/internal/telemetry"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // GRC_ZEITZONE works without zoneinfo in the image

	"github.com/jannikloehr/basalt/backend/internal/auth"
	"github.com/jannikloehr/basalt/backend/internal/catalog"
	"github.com/jannikloehr/basalt/backend/internal/config"
	"github.com/jannikloehr/basalt/backend/internal/httpapi"
	"github.com/jannikloehr/basalt/backend/internal/importer/vna"
	"github.com/jannikloehr/basalt/backend/internal/keycloak"
	"github.com/jannikloehr/basalt/backend/internal/mail"
	"github.com/jannikloehr/basalt/backend/internal/report"
	"github.com/jannikloehr/basalt/backend/internal/store"
	"github.com/jannikloehr/basalt/backend/internal/zeitstempel"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	host, _ := os.Hostname()
	// Base fields on every log line (attributable security logs, OWASP ASVS V7).
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With(
		"service", "grc-api", "version", version, "instance", envOr("POD_NAME", host))
	// One "today" for Go and the database (deadlines, time-limited access).
	zone := envOr("GRC_ZEITZONE", "Europe/Berlin")
	if loc, err := time.LoadLocation(zone); err == nil {
		time.Local = loc
	} else {
		log.Error("GRC_ZEITZONE invalid, using UTC", "zone", zone, "err", err)
		time.Local = time.UTC
	}
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch cmd {
	case "serve":
		err = serve(ctx, log)
	case "migrate":
		err = migrate(ctx, log)
	case "vna-inspect":
		err = vnaInspect(os.Args[2:])
	case "import-kompendium":
		err = importKompendium(ctx, os.Args[2:], log)
	case "import-krt":
		err = importKRT(ctx, os.Args[2:], log)
	case "audit-archiv":
		err = auditArchiv(ctx, os.Args[2:], log)
	case "mandant-offboarding":
		err = mandantOffboarding(ctx, os.Args[2:], log)
	default:
		err = fmt.Errorf("unknown command %q (want serve|migrate|vna-inspect|import-kompendium|import-krt|audit-archiv|mandant-offboarding)", cmd)
	}
	if err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// vnaInspect prints a structural summary of a verinice archive (no content values).
func vnaInspect(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: grc vna-inspect <file.vna>")
	}
	a, closer, err := vna.Open(args[0], vna.DefaultLimits)
	if err != nil {
		return err
	}
	defer closer.Close()
	a.Stats().Print(os.Stdout)
	decoded, failures := a.DecodeCheck()
	fmt.Printf("\nDecode check: %d coded values decoded, %d attribute(s) with failures\n", decoded, len(failures))
	for name, n := range failures {
		fmt.Printf("  %6d  %s\n", n, name)
	}
	return nil
}

// importKompendium imports the IT-Grundschutz-Kompendium XML (downloaded
// from the BSI by the operator) as system catalog. Needs the owner role.
func importKompendium(ctx context.Context, args []string, log *slog.Logger) error {
	if len(args) != 1 {
		return errors.New("usage: grc import-kompendium <XML_Kompendium_YYYY.xml>")
	}
	cfg, err := config.LoadDB()
	if err != nil {
		return err
	}
	url := cfg.MigrateDatabaseURL
	if url == "" {
		url = cfg.DatabaseURL
	}
	f, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	return catalog.ImportKompendium(ctx, url, f, log)
}

func auditArchiv(ctx context.Context, args []string, log *slog.Logger) error {
	if len(args) < 3 || len(args) > 4 || (len(args) == 4 && args[3] != "--ausfuehren") {
		return errors.New("usage: grc audit-archiv <mandant> <JJJJ-MM-TT> <archivdatei.jsonl> [--ausfuehren]")
	}
	stichtag, err := time.Parse(time.DateOnly, args[1])
	if err != nil {
		return fmt.Errorf("Stichtag: %w", err)
	}
	cfg, err := config.LoadDB()
	if err != nil {
		return err
	}
	url := cfg.MigrateDatabaseURL
	if url == "" {
		return errors.New("audit-archiv needs GRC_MIGRATE_DATABASE_URL (schema owner)")
	}
	f, err := os.OpenFile(args[2], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	von := os.Getenv("USER")
	res, err := store.ArchiviereAudit(ctx, url, args[0], stichtag, f, "grc audit-archiv ("+von+")", len(args) == 4)
	if cerr := f.Sync(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	log.Info("security", "event", "audit_archiv", "tenant", res.Mandant, "stichtag", args[1], "bis_id", res.BisID,
		"archiviert", res.Archiviert, "verbleibend", res.Verbleibend, "sha256", res.SHA256, "ausgefuehrt", res.Ausgefuehrt, "datei", args[2])
	if !res.Ausgefuehrt {
		log.Info("Probelauf: Archiv geschrieben, nichts gelöscht. Mit --ausfuehren wird archiviert und gelöscht.")
	}
	return nil
}

func importKRT(ctx context.Context, args []string, log *slog.Logger) error {
	if len(args) != 1 {
		return errors.New("usage: grc import-krt <krtYYYY_Excel.xlsx>")
	}
	cfg, err := config.LoadDB()
	if err != nil {
		return err
	}
	url := cfg.MigrateDatabaseURL
	if url == "" {
		url = cfg.DatabaseURL
	}
	f, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	return catalog.ImportKRT(ctx, url, f, log)
}

func migrate(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.LoadDB()
	if err != nil {
		return err
	}
	url := cfg.MigrateDatabaseURL
	if url == "" {
		url = cfg.DatabaseURL
	}
	if !cfg.DBAllowInsecure {
		if err := store.CheckTLS(url); err != nil {
			return err
		}
	}
	if err := store.Migrate(ctx, url); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	log.Info("migrations applied")
	// Shipped catalogs (Grundschutz++, mappings) are imported as system data.
	return catalog.ImportBundled(ctx, url, log)
}

func serve(ctx context.Context, log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.DBAllowInsecure {
		log.Warn("security", "event", "relaxed_config", "setting", "GRC_DB_ALLOW_INSECURE", "detail", "database TLS not enforced")
	} else {
		for _, u := range []string{cfg.DatabaseURL, cfg.MigrateDatabaseURL} {
			if u == "" {
				continue
			}
			if err := store.CheckTLS(u); err != nil {
				return err
			}
		}
	}
	if cfg.OIDCAllowInsecureJWKS {
		log.Warn("security", "event", "relaxed_config", "setting", "GRC_OIDC_ALLOW_INSECURE_JWKS")
	}
	if cfg.MigrateDatabaseURL != "" {
		// Convenience for development; in Kubernetes an init container runs "grc migrate".
		if err := store.Migrate(ctx, cfg.MigrateDatabaseURL); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
		if err := catalog.ImportBundled(ctx, cfg.MigrateDatabaseURL, log); err != nil {
			return fmt.Errorf("import catalogs: %w", err)
		}
	}

	st, err := store.New(ctx, cfg.DatabaseURL, store.PoolOptions{
		MaxConns: cfg.DBMaxConns, StatementTimeout: cfg.DBStatementTimeout, Zeitzone: time.Local.String(),
	})
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.CheckRuntimeRole(ctx); err != nil {
		if !cfg.DBAllowPrivilegedRole {
			return err
		}
		log.Warn("security", "event", "relaxed_config", "setting", "GRC_DB_ALLOW_PRIVILEGED_ROLE", "detail", err.Error())
	}

	verifier := auth.NewOIDCVerifier(cfg.OIDCIssuer, cfg.OIDCJWKSURL, cfg.OIDCAudience, auth.Policy{
		TenantPrefix: cfg.TenantGroupPrefix,
		AllowedAZP:   cfg.OIDCAllowedAZP,
		MaxAge:       12 * time.Hour, // upper bound even if Keycloak lifespans are misconfigured
	})
	api := httpapi.New(st, st, verifier, log)
	// External anchoring of the audit chain: report the heads to the log/SIEM.
	anker := time.Hour
	if v := os.Getenv("GRC_AUDIT_ANCHOR_INTERVAL"); v != "" {
		if anker, err = time.ParseDuration(v); err != nil {
			return fmt.Errorf("GRC_AUDIT_ANCHOR_INTERVAL: %w", err)
		}
	}
	go httpapi.AuditAnkern(ctx, st, log, anker)
	// RFC 3161 time stamps of the chain heads (optional, GRC_TSA_URL).
	var tsa *zeitstempel.Client
	if u := os.Getenv("GRC_TSA_URL"); u != "" {
		if tsa, err = zeitstempel.New(u, os.Getenv("GRC_TSA_CA")); err != nil {
			return err
		}
		tsa.Benutzer, tsa.Passwort = os.Getenv("GRC_TSA_USER"), os.Getenv("GRC_TSA_PASSWORD")
		intervall := 24 * time.Hour
		if v := os.Getenv("GRC_TSA_INTERVAL"); v != "" {
			if intervall, err = time.ParseDuration(v); err != nil || intervall < time.Minute {
				return fmt.Errorf("GRC_TSA_INTERVAL: mindestens 1m (%v)", err)
			}
		}
		go httpapi.AuditZeitstempeln(ctx, st, tsa, log, intervall)
	}
	api.Options = httpapi.Options{TenantGroupPrefix: cfg.TenantGroupPrefix, TrustedProxies: cfg.TrustedProxies, RateLimit: cfg.RateLimit,
		MFAPflicht: os.Getenv("GRC_MFA_PFLICHT") == "true", MCPAus: os.Getenv("GRC_MCP") == "aus", Zeitstempel: tsa}
	api.Options.KeycloakRealm = cfg.KeycloakRealm
	// Webhooks: receivers in the own network only when allowed.
	api.Options.WebhookIntern = os.Getenv("GRC_WEBHOOK_INTERN") == "an"
	webhookIntervall := 30 * time.Second
	if v := os.Getenv("GRC_WEBHOOK_INTERVALL"); v != "" {
		if webhookIntervall, err = time.ParseDuration(v); err != nil || webhookIntervall < 5*time.Second {
			return fmt.Errorf("GRC_WEBHOOK_INTERVALL: mindestens 5s (%v)", err)
		}
	}
	go api.Webhooks(ctx, webhookIntervall)
	if cfg.KeycloakAdminURL != "" {
		if cfg.KeycloakClientID == "" || cfg.KeycloakClientSecret == "" {
			return errors.New("GRC_KEYCLOAK_ADMIN_URL needs GRC_KEYCLOAK_CLIENT_ID and GRC_KEYCLOAK_CLIENT_SECRET")
		}
		if !strings.HasPrefix(cfg.KeycloakAdminURL, "https://") {
			if !cfg.OIDCAllowInsecureJWKS {
				return errors.New("GRC_KEYCLOAK_ADMIN_URL must use https (or GRC_OIDC_ALLOW_INSECURE_JWKS for in-cluster http)")
			}
			log.Warn("security", "event", "relaxed_config", "setting", "GRC_KEYCLOAK_ADMIN_URL", "detail", "http")
		}
		api.Options.Keycloak = &keycloak.Provisioner{BaseURL: cfg.KeycloakAdminURL, Realm: cfg.KeycloakRealm,
			ClientID: cfg.KeycloakClientID, ClientSecret: cfg.KeycloakClientSecret}
		log.Info("Keycloak groups of new tenants are created automatically", "realm", cfg.KeycloakRealm)
	}
	api.MitBetrieb(st)
	if err := ersteinrichtung(ctx, api, log); err != nil {
		return err
	}
	if api.Options.MFAPflicht {
		log.Info("MFA enforced for changes by grc-admin and isb (amr claim)")
	}
	if u := os.Getenv("GRC_GOTENBERG_URL"); u != "" {
		api.PDF = &report.Gotenberg{URL: u}
	}
	api.Options.AppURL = strings.TrimRight(os.Getenv("GRC_APP_URL"), "/")
	// Traces via OTLP when OTEL_EXPORTER_OTLP_ENDPOINT is set.
	stopTracing, err := telemetry.Start(ctx, version)
	if err != nil {
		return fmt.Errorf("tracing: %w", err)
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = stopTracing(c)
	}()
	if api.Options.Tracing = telemetry.Aktiv(); api.Options.Tracing {
		log.Info("tracing enabled", "endpoint", cmp.Or(os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"), os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")))
	}
	mailBeenden := func() {}
	if host := os.Getenv("GRC_SMTP_HOST"); host != "" {
		port := 587
		if v := os.Getenv("GRC_SMTP_PORT"); v != "" {
			if port, err = strconv.Atoi(v); err != nil {
				return fmt.Errorf("GRC_SMTP_PORT: %w", err)
			}
		}
		passwort := os.Getenv("GRC_SMTP_PASSWORD")
		if f := os.Getenv("GRC_SMTP_PASSWORD_FILE"); f != "" {
			b, err := os.ReadFile(f)
			if err != nil {
				return fmt.Errorf("GRC_SMTP_PASSWORD_FILE: %w", err)
			}
			passwort = strings.TrimSpace(string(b))
		}
		smtpSender, err := mail.NewSMTP(mail.Config{Host: host, Port: port, User: os.Getenv("GRC_SMTP_USER"), Password: passwort,
			Absender: os.Getenv("GRC_SMTP_FROM"), TLS: os.Getenv("GRC_SMTP_TLS")})
		if err != nil {
			return err
		}
		if os.Getenv("GRC_SMTP_TLS") == "none" {
			log.Warn("security", "event", "relaxed_config", "setting", "GRC_SMTP_TLS", "detail", "mail without TLS")
		}
		api.Mail = mail.NewPostausgang(smtpSender, log)
		// Own context: the worker stops only after the HTTP server has
		// finished its requests, so mails they queue are still delivered.
		mailCtx, mailStop := context.WithCancel(context.Background())
		mailFertig := api.Mail.Starten(mailCtx)
		mailBeenden = func() {
			mailStop()
			select {
			case <-mailFertig:
			case <-time.After(15 * time.Second):
				log.Warn("mail queue not fully delivered at shutdown")
			}
		}
		intervall := time.Hour
		if v := os.Getenv("GRC_ERINNERUNG_INTERVALL"); v != "" {
			if intervall, err = time.ParseDuration(v); err != nil {
				return fmt.Errorf("GRC_ERINNERUNG_INTERVALL: %w", err)
			}
		}
		go api.Erinnerungen(ctx, intervall)
		log.Info("e-mail notifications enabled", "smtp", host, "tls", cmp.Or(os.Getenv("GRC_SMTP_TLS"), "starttls"))
		if api.Options.AppURL == "" {
			log.Warn("GRC_APP_URL not set: e-mails contain no links")
		}
	}

	// Metrics on a separate listener (GRC_METRICS_ADDR, off when empty):
	// never reachable through the ingress or the web proxy.
	var metricsSrv *http.Server
	if addr := os.Getenv("GRC_METRICS_ADDR"); addr != "" {
		api.Metrics = httpapi.NewMetrics()
		api.Metrics.Pool = func() httpapi.PoolStat {
			p := st.PoolStat()
			return httpapi.PoolStat{Acquired: p.AcquiredConns(), Idle: p.IdleConns(), Total: p.TotalConns(), Max: p.MaxConns(),
				AcquireCount: p.AcquireCount(), EmptyAcquire: p.EmptyAcquireCount(), AcquireDuration: p.AcquireDuration()}
		}
		mux := http.NewServeMux()
		mux.Handle("GET /metrics", api.Metrics.Handler())
		metricsSrv = &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
		go func() {
			log.Info("metrics listening", "addr", addr)
			if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("metrics listener", "err", err)
			}
		}()
	}

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           api.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.ListenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if metricsSrv != nil {
		defer metricsSrv.Shutdown(shutdownCtx) //nolint:errcheck // best effort
	}
	err = srv.Shutdown(shutdownCtx)
	mailBeenden()
	return err
}

// ersteinrichtung prepares the initial setup. With GRC_BETRIEBSMODUS the
// deployment model is set from the configuration (GitOps, no dialog).
// Otherwise the operator chooses it in the web app and confirms with the
// setup code: GRC_EINRICHTUNGSCODE (deployment secret, needed with several
// replicas) or a one-time code written to the log.
func ersteinrichtung(ctx context.Context, api *httpapi.Server, log *slog.Logger) error {
	if modus := os.Getenv("GRC_BETRIEBSMODUS"); modus != "" {
		e := httpapi.EinrichtungRequest{Betrieb: modus, Organisation: os.Getenv("GRC_ORGANISATION")}
		if id := os.Getenv("GRC_MANDANT"); id != "" {
			name := os.Getenv("GRC_MANDANT_NAME")
			if name == "" {
				name = e.Organisation
			}
			e.Mandant = &httpapi.MandantRequest{ID: id, Name: name}
		}
		err := api.Einrichten(ctx, store.Scope{ActorSub: "system:konfiguration", ActorName: "Konfiguration", Username: "system"}, e)
		switch {
		case err == nil:
			log.Warn("security", "event", "einrichtung_abgeschlossen", "betrieb", modus, "quelle", "GRC_BETRIEBSMODUS")
		case errors.Is(err, httpapi.ErrEingerichtet):
		default:
			return fmt.Errorf("GRC_BETRIEBSMODUS: %w", err)
		}
	}
	eingerichtet, err := api.Eingerichtet(ctx)
	if err != nil || eingerichtet {
		return err
	}
	code := os.Getenv("GRC_EINRICHTUNGSCODE")
	if code == "" {
		b := make([]byte, 15)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		code = base32.StdEncoding.EncodeToString(b)
		log.Warn("Ersteinrichtung ausstehend: in der Web-App mit der Realm-Rolle grc-admin anmelden und diesen Code eingeben",
			"event", "einrichtung_code", "code", code)
	}
	api.Options.EinrichtungsCode = code
	return nil
}

// mandantOffboarding exports and deletes all data of a tenant. The target
// directory receives daten.jsonl, audit.jsonl and loeschprotokoll.json.
func mandantOffboarding(ctx context.Context, args []string, log *slog.Logger) error {
	if len(args) < 2 || len(args) > 3 || (len(args) == 3 && args[2] != "--ausfuehren") {
		return errors.New("usage: grc mandant-offboarding <mandant> <zielverzeichnis> [--ausfuehren]")
	}
	cfg, err := config.LoadDB()
	if err != nil {
		return err
	}
	if cfg.MigrateDatabaseURL == "" {
		return errors.New("mandant-offboarding needs GRC_MIGRATE_DATABASE_URL (schema owner)")
	}
	dir := args[1]
	if err := os.Mkdir(dir, 0o700); err != nil {
		return fmt.Errorf("Zielverzeichnis muss neu sein: %w", err)
	}
	open := func(name string) (*os.File, error) {
		return os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	}
	daten, err := open("daten.jsonl")
	if err != nil {
		return err
	}
	defer daten.Close()
	audit, err := open("audit.jsonl")
	if err != nil {
		return err
	}
	defer audit.Close()
	res, err := store.Offboarding(ctx, cfg.MigrateDatabaseURL, args[0], "grc mandant-offboarding ("+os.Getenv("USER")+")", daten, audit, len(args) == 3)
	if err != nil {
		return err
	}
	for _, f := range []*os.File{daten, audit} {
		if err := f.Sync(); err != nil {
			return err
		}
	}
	prot, err := open("loeschprotokoll.json")
	if err != nil {
		return err
	}
	enc := json.NewEncoder(prot)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		prot.Close()
		return err
	}
	if err := prot.Sync(); err != nil {
		prot.Close()
		return err
	}
	if err := prot.Close(); err != nil {
		return err
	}
	log.Info("security", "event", "mandant_offboarding", "tenant", res.Mandant, "ausgefuehrt", res.Ausgefuehrt,
		"audit_ereignisse", res.AuditEreignis, "daten_sha256", res.DatenSHA256, "audit_sha256", res.AuditSHA256, "verzeichnis", dir)
	if !res.Ausgefuehrt {
		log.Info("Probelauf: Export und Protokoll geschrieben, nichts gelöscht. Mit --ausfuehren wird gelöscht.")
	}
	return nil
}
