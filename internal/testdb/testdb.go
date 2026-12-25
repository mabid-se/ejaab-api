// Package testdb connects tests to the local test database, never to Neon.
// Only tests import it, so it is not part of the built server.
package testdb

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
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
