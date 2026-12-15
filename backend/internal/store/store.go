// Package store wraps database access. Every tenant-scoped operation runs in a
// transaction that sets app.tenant_id, which PostgreSQL row-level security
// policies use to isolate tenants.
package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/jannikloehr/basalt/backend/internal/store/db"
	"github.com/jannikloehr/basalt/backend/migrations"
)

type Store struct {
	pool *pgxpool.Pool
}

// PoolOptions bound resource usage per instance.
type PoolOptions struct {
	MaxConns         int32
	StatementTimeout time.Duration // server-side limit for every statement (0 = none)
	// Zeitzone of the session (current_date for deadlines and time-limited
	// access); default Europe/Berlin.
	Zeitzone string
}

func New(ctx context.Context, url string, opts ...PoolOptions) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if len(opts) > 0 {
		if opts[0].MaxConns > 0 {
			cfg.MaxConns = opts[0].MaxConns
		}
		if t := opts[0].StatementTimeout; t > 0 {
			cfg.ConnConfig.RuntimeParams["statement_timeout"] = fmt.Sprint(t.Milliseconds())
		}
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = "grc-api"
	zone := "Europe/Berlin"
	if len(opts) > 0 && opts[0].Zeitzone != "" {
		zone = opts[0].Zeitzone
	}
	// The configured zone wins over a timezone in the URL (any spelling):
	// Go and the database must agree on "today".
	for k := range cfg.ConnConfig.RuntimeParams {
		if strings.EqualFold(k, "timezone") {
			delete(cfg.ConnConfig.RuntimeParams, k)
		}
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = zone
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Scope identifies who acts in which tenant. It is applied to every
// transaction: the tenant drives row-level security, the actor fields are
// recorded by the audit trigger (changes without an actor are rejected).
type Scope struct {
	TenantID  string
	ActorSub  string
	ActorName string
	RequestID string
	Reason    string // optional justification, stored with each change event
	Restore   bool   // marks changes in this transaction as "restore"
	// Username and AlleVerbuende drive the access per Verbund (row level
	// security): restricted Verbünde are visible to listed people only,
	// unless AlleVerbuende (ISB, administration, auditors).
	Username      string
	AlleVerbuende bool
}

// InTenant runs fn in a transaction bound to scope.
func (s *Store) InTenant(ctx context.Context, sc Scope, fn func(q db.Querier) error) error {
	if sc.TenantID == "" {
		return fmt.Errorf("store: empty tenant")
	}
	alle := ""
	if sc.AlleVerbuende {
		alle = "on"
	}
	action := ""
	if sc.Restore {
		action = "restore"
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true),
		                              set_config('app.actor_sub', $2, true),
		                              set_config('app.actor_name', $3, true),
		                              set_config('app.request_id', $4, true),
		                              set_config('app.change_reason', $5, true),
		                              set_config('app.change_action', $6, true),
		                              set_config('app.username', $7, true),
		                              set_config('app.verbund_alle', $8, true)`,
			sc.TenantID, sc.ActorSub, sc.ActorName, sc.RequestID, sc.Reason, action, sc.Username, alle)
		if err != nil {
			return fmt.Errorf("set scope: %w", err)
		}
		return fn(db.New(tx))
	})
}

// Instanzweit runs fn in a transaction without tenant: for the instance-wide
// tables (deployment model, tenant register). Tenant tables stay invisible
// because app.tenant_id is empty.
func (s *Store) Instanzweit(ctx context.Context, sc Scope, fn func(q db.Querier) error) error {
	if sc.ActorSub == "" {
		return fmt.Errorf("store: empty actor")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', '', true),
		                              set_config('app.actor_sub', $1, true),
		                              set_config('app.actor_name', $2, true),
		                              set_config('app.request_id', $3, true)`,
			sc.ActorSub, sc.ActorName, sc.RequestID)
		if err != nil {
			return fmt.Errorf("set scope: %w", err)
		}
		return fn(db.New(tx))
	})
}

// migrationLock is the advisory lock key held while migrating ("basalt-m").
const migrationLock int64 = 0x62617361_6c742d6d

// Migrate applies all pending migrations.
func Migrate(ctx context.Context, url string) error {
	return migrateFS(ctx, url, migrations.FS)
}

// MigrateTo applies the migrations up to and including version (tests of
// data migrations with existing rows).
func MigrateTo(ctx context.Context, url string, version int64) error {
	return migrateFSTo(ctx, url, migrations.FS, version)
}

func migrateFS(ctx context.Context, url string, fsys embed.FS) error {
	return migrateFSTo(ctx, url, fsys, 0)
}

func migrateFSTo(ctx context.Context, url string, fsys embed.FS, version int64) error {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return err
	}
	sqlDB := stdlib.OpenDB(*cfg)
	defer sqlDB.Close()
	// Several API pods start at the same time (init container per replica):
	// a session-level advisory lock serializes the migration runs, the
	// later ones then find nothing left to do.
	lockConn, err := sqlDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer lockConn.Close()
	if _, err := lockConn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLock); err != nil {
		return fmt.Errorf("store: migration lock: %w", err)
	}
	defer lockConn.ExecContext(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", migrationLock) //nolint:errcheck // released with the session anyway
	goose.SetBaseFS(fsys)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	if version > 0 {
		return goose.UpToContext(ctx, sqlDB, ".", version)
	}
	return goose.UpContext(ctx, sqlDB, ".")
}

// ErrPrivilegedRole is returned when the application connects with a role
// that could bypass tenant isolation or rewrite the audit trail.
var ErrPrivilegedRole = errors.New("store: the runtime database role is too privileged")

// CheckRuntimeRole verifies least privilege: the runtime role
// must not be superuser, must not bypass RLS, must not create roles or
// objects in schema public and must not own (or be member of the owner of) any application table.
func (s *Store) CheckRuntimeRole(ctx context.Context) error {
	var super, bypass, createRole, createSchema bool
	var owned int
	err := s.pool.QueryRow(ctx, `
		SELECT r.rolsuper, r.rolbypassrls, r.rolcreaterole,
		       has_schema_privilege(current_user, 'public', 'CREATE'),
		       (SELECT count(*) FROM pg_tables t
		         WHERE t.schemaname = 'public'
		           AND pg_has_role(current_user, t.tableowner, 'USAGE'))::int
		FROM pg_roles r WHERE r.rolname = current_user`).Scan(&super, &bypass, &createRole, &createSchema, &owned)
	if err != nil {
		return fmt.Errorf("store: check role: %w", err)
	}
	var problems []string
	if super {
		problems = append(problems, "superuser")
	}
	if bypass {
		problems = append(problems, "BYPASSRLS")
	}
	if createRole {
		problems = append(problems, "CREATEROLE")
	}
	if createSchema {
		// E.g. Azure Database for PostgreSQL: schema public belongs to
		// azure_pg_admin and grants CREATE to everyone (docs/aks.md).
		problems = append(problems, "may create objects in schema public (REVOKE CREATE ON SCHEMA public FROM PUBLIC as its owner)")
	}
	if owned > 0 {
		problems = append(problems, fmt.Sprintf("owns %d tables (use a separate migration role)", owned))
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", ErrPrivilegedRole, strings.Join(problems, ", "))
	}
	return nil
}

// CheckTLS rejects connection strings that do not enforce TLS to a remote
// database. Local sockets and localhost are exempt.
func CheckTLS(url string) error {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return err
	}
	host := cfg.Host
	if strings.HasPrefix(host, "/") || host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return nil
	}
	if cfg.TLSConfig == nil {
		return errors.New("store: database connection without TLS; use sslmode=verify-full (or set GRC_DB_ALLOW_INSECURE=true for local development)")
	}
	// pgx falls back to plaintext for sslmode=prefer/allow.
	for _, fb := range cfg.Fallbacks {
		if fb.TLSConfig == nil {
			return errors.New("store: sslmode allows plaintext fallback; use sslmode=verify-full")
		}
	}
	return nil
}

// AuditKoepfe returns the head of the audit chain of every tenant (for the
// external anchoring; the table holds no tenant data besides hashes).
func (s *Store) AuditKoepfe(ctx context.Context) ([]db.AuditKopf, error) {
	return db.New(s.pool).ListAuditKoepfe(ctx)
}

// PoolStat reports the connection pool state for the metrics endpoint.
func (s *Store) PoolStat() *pgxpool.Stat { return s.pool.Stat() }

// OffenerKopf is a chain head without a time stamp yet.
type OffenerKopf struct {
	TenantID string
	LetzteID int64
	Hash     []byte
	Anzahl   int64
}

// AuditZeitstempelOffen lists the chain heads that moved since their last
// time stamp (SECURITY DEFINER function; sqlc cannot type its columns).
func (s *Store) AuditZeitstempelOffen(ctx context.Context) ([]OffenerKopf, error) {
	rows, err := s.pool.Query(ctx, "SELECT tenant_id, letzte_id, hash, anzahl FROM audit_zeitstempel_offen()")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[OffenerKopf])
}

// AuditZeitstempelSpeichern stores a time stamp (0: nothing stored).
func (s *Store) AuditZeitstempelSpeichern(ctx context.Context, p db.AuditZeitstempelSpeichernParams) (int64, error) {
	return db.New(s.pool).AuditZeitstempelSpeichern(ctx, p)
}

// MitSperre runs fn while holding the advisory lock key, unless another
// replica holds it; then it returns false without running fn.
func (s *Store) MitSperre(ctx context.Context, key int64, fn func() error) (bool, error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Release()
	var ok bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&ok); err != nil || !ok {
		return false, err
	}
	defer func() {
		// Background context: release the lock even if ctx was cancelled.
		_, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", key)
	}()
	return true, fn()
}
