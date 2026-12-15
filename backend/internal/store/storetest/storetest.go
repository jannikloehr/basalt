// Package storetest provisions throwaway PostgreSQL databases for integration tests.
//
// Set GRC_TEST_ADMIN_URL to a superuser connection string, e.g.
// postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable
// (the docker-compose Postgres works). Tests are skipped when it is unset.
package storetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/jannikloehr/basalt/backend/internal/store"
)

const (
	ownerRole = "grc_test_owner" // schema owner, runs migrations
	appRole   = "grc_test_app"   // runtime login role, member of grc_runtime
)

// DB is a fresh, migrated database with the production role layout.
type DB struct {
	// AppURL connects as the least-privilege runtime role.
	AppURL string
	// OwnerURL connects as the schema owner (migration role).
	OwnerURL string
	// AdminURL connects to the same database as superuser (for tampering tests).
	AdminURL string
}

func New(t *testing.T) DB {
	t.Helper()
	return NewBis(t, 0)
}

// NewBis migrates only up to version (0 = all), for tests of data
// migrations: insert old rows, then run store.Migrate.
func NewBis(t *testing.T, version int64) DB {
	t.Helper()
	return NewVorbereitet(t, version, nil)
}

// NewVorbereitet runs vorbereiten as superuser in the fresh database before
// migrating, e.g. to give the schema public another owner (as on Azure
// Database for PostgreSQL, where it belongs to azure_pg_admin).
func NewVorbereitet(t *testing.T, version int64, vorbereiten func(ctx context.Context, admin *pgx.Conn) error) DB {
	t.Helper()
	adminURL := os.Getenv("GRC_TEST_ADMIN_URL")
	if adminURL == "" {
		t.Skip("GRC_TEST_ADMIN_URL not set; skipping database integration test")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	defer admin.Close(ctx)

	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	name := "grc_test_" + hex.EncodeToString(buf)

	if _, err := admin.Exec(ctx, `DO $$ BEGIN
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'grc_runtime') THEN
			CREATE ROLE grc_runtime NOLOGIN;
		END IF;
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '`+ownerRole+`') THEN
			CREATE ROLE `+ownerRole+` LOGIN PASSWORD '`+ownerRole+`' NOSUPERUSER NOBYPASSRLS;
		END IF;
		IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '`+appRole+`') THEN
			CREATE ROLE `+appRole+` LOGIN PASSWORD '`+appRole+`' NOSUPERUSER NOBYPASSRLS;
		END IF;
		GRANT grc_runtime TO `+appRole+`; END $$`); err != nil {
		t.Fatalf("create roles: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name+" OWNER "+ownerRole); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		c, err := pgx.Connect(context.Background(), adminURL)
		if err != nil {
			return
		}
		defer c.Close(context.Background())
		_, _ = c.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	adminDB := u.String()
	u.User = url.UserPassword(ownerRole, ownerRole)
	ownerDB := u.String()
	u.User = url.UserPassword(appRole, appRole)
	appDB := u.String()

	if vorbereiten != nil {
		c, err := pgx.Connect(ctx, adminDB)
		if err != nil {
			t.Fatal(err)
		}
		err = vorbereiten(ctx, c)
		c.Close(ctx)
		if err != nil {
			t.Fatalf("prepare: %v", err)
		}
	}
	if err := store.MigrateTo(ctx, ownerDB, version); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return DB{AppURL: appDB, OwnerURL: ownerDB, AdminURL: adminDB}
}
