// Package store wraps database access. Every tenant-scoped operation runs in a
// transaction that sets app.tenant_id, which PostgreSQL row-level security
// policies use to isolate tenants.
package store

import (
	"context"
	"embed"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/grc-tool/grc-tool/backend/internal/store/db"
	"github.com/grc-tool/grc-tool/backend/migrations"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// InTenant runs fn in a transaction scoped to tenantID.
func (s *Store) InTenant(ctx context.Context, tenantID string, fn func(q db.Querier) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID); err != nil {
			return fmt.Errorf("set tenant: %w", err)
		}
		return fn(db.New(tx))
	})
}

// Migrate applies all pending migrations.
func Migrate(ctx context.Context, url string) error {
	return migrateFS(ctx, url, migrations.FS)
}

func migrateFS(ctx context.Context, url string, fsys embed.FS) error {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return err
	}
	sqlDB := stdlib.OpenDB(*cfg)
	defer sqlDB.Close()
	goose.SetBaseFS(fsys)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.UpContext(ctx, sqlDB, ".")
}
