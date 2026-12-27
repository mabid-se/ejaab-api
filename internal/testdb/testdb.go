// Package testdb connects tests to the local test database, never to Neon.
// Only tests import it, so it is not part of the built server.
package testdb

import (
	"context"
	"crypto/rand"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Address returns the address of the local test database.
func Address(t *testing.T) string {
	t.Helper() // a failure is reported at the line that called this function
	address := os.Getenv("TEST_DATABASE_URL")
	if address == "" {
		t.Fatal("TEST_DATABASE_URL is missing: see .env.example")
	}
	return address
}

// Open prepares database connections. It doesn't connect yet.
func Open(t *testing.T, address string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(address)
	if err != nil {
		t.Fatal("the database address is not valid") // err could show the password
	}
	if !isLocal(cfg) {
		t.Fatal("tests may only use a database on this computer, never Neon")
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// New gives a test its own empty copy of the database: a temporary
// schema (a named group of tables), deleted when the test ends. It is built with
// the real migrations.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, migrations := newSchema(t)
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	return pool
}

// newSchema makes the temporary schema, without tables, and prepares the
// migrations for it.
func newSchema(t *testing.T) (*pgxpool.Pool, *goose.Provider) {
	t.Helper()
	schema := "test_" + rand.Text()
	admin := Open(t, Address(t))
	if _, err := admin.Exec(t.Context(), `CREATE SCHEMA "`+schema+`"`); err != nil {
		t.Fatal(err)
	}
	// This closes the connection until the end of the test. Otherwise many tests
	// together need more connections than Postgres allows.
	admin.Reset()

	cfg := admin.Config() // a copy of the same local address
	cfg.ConnConfig.RuntimeParams["search_path"] = `"` + schema + `"`
	cfg.MaxConns = 4 // many tests share one Postgres, which allows about 100
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	// goose needs Go's standard database type, so this wraps the pool in one.
	standard := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() {
		standard.Close()
		pool.Close()
		// t.Context() is already cancelled here, so this uses a new context.
		if _, err := admin.Exec(context.Background(), `DROP SCHEMA "`+schema+`" CASCADE`); err != nil {
			t.Error(err)
		}
	})

	migrations, err := goose.NewProvider(goose.DialectPostgres, standard, os.DirFS("../../migrations"))
	if err != nil {
		t.Fatal(err)
	}
	return pool, migrations
}

// isLocal says whether every server in the address is this computer.
func isLocal(cfg *pgxpool.Config) bool {
	hosts := []string{cfg.ConnConfig.Host}
	for _, other := range cfg.ConnConfig.Fallbacks {
		hosts = append(hosts, other.Host)
	}
	for _, host := range hosts {
		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			return false
		}
	}
	return true
}
