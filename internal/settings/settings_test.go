package settings

import (
	"context"
	"crypto/rand"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/mabid-se/ejaab-api/internal/testdb"
)

// newDatabase gives a test its own empty copy of the database: a temporary
// schema (a named group of tables), deleted when the test ends. It then runs
// the real migrations up, down and up again.
func newDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	schema := "test_" + rand.Text()
	admin := testdb.Open(t, testdb.Address(t))
	if _, err := admin.Exec(t.Context(), `CREATE SCHEMA "`+schema+`"`); err != nil {
		t.Fatal(err)
	}

	cfg := admin.Config() // a copy of the same local address
	cfg.ConnConfig.RuntimeParams["search_path"] = `"` + schema + `"`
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
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.DownTo(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestOnlyPakistanIsOpenInANewDatabase(t *testing.T) {
	got, err := OpenMarkets(t.Context(), newDatabase(t))

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"PK"}; !slices.Equal(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}

// setOpenMarkets does what the owner does: change the value in the database.
func setOpenMarkets(t *testing.T, pool *pgxpool.Pool, value string) {
	t.Helper()
	_, err := pool.Exec(t.Context(), "UPDATE settings SET value = $1 WHERE key = 'open_markets'", value)
	if err != nil {
		t.Fatal(err)
	}
}

func TestAChangedValueIsUsedWithoutARestart(t *testing.T) {
	pool := newDatabase(t)
	if _, err := OpenMarkets(t.Context(), pool); err != nil {
		t.Fatal(err)
	}

	setOpenMarkets(t, pool, "PK,GB")
	got, err := OpenMarkets(t.Context(), pool)

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"PK", "GB"}; !slices.Equal(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}

// expectError checks for an error that names the setting, and no countries.
func expectError(t *testing.T, got []string, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "open_markets") {
		t.Errorf("expected an error that names open_markets, got %v", err)
	}
	if got != nil {
		t.Errorf("expected no countries, got %v", got)
	}
}

func TestAMissingSettingIsAnError(t *testing.T) {
	pool := newDatabase(t)
	if _, err := pool.Exec(t.Context(), "DELETE FROM settings WHERE key = 'open_markets'"); err != nil {
		t.Fatal(err)
	}

	got, err := OpenMarkets(t.Context(), pool)

	expectError(t, got, err)
}

func TestADatabaseThatIsDownIsAnError(t *testing.T) {
	// Nothing listens on port 1.
	pool := testdb.Open(t, "postgresql://ejaab_owner:dummyPassword123@127.0.0.1:1/ejaab?sslmode=disable")

	got, err := OpenMarkets(t.Context(), pool)

	expectError(t, got, err)
}

func TestABadlyWrittenValueIsAnError(t *testing.T) {
	pool := newDatabase(t)
	for _, value := range []string{"", "Pakistan", "pk", "PK,,GB"} {
		t.Run(value, func(t *testing.T) {
			setOpenMarkets(t, pool, value)

			got, err := OpenMarkets(t.Context(), pool)

			expectError(t, got, err)
		})
	}
}
