package testdb

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTestsRefuseADatabaseOnAnotherComputer(t *testing.T) {
	for address, want := range map[string]bool{
		"postgresql://u:p@localhost:5432/ejaab_test":                 true,
		"postgresql://u:p@ep-example.neon.tech/ejaab":                false,
		"postgresql://u:p@localhost:5432,ep-example.neon.tech/ejaab": false,
	} {
		cfg, err := pgxpool.ParseConfig(address)
		if err != nil {
			t.Fatal(err)
		}
		if got := isLocal(cfg); got != want {
			t.Errorf("isLocal(%s): expected %v, got %v", address, want, got)
		}
	}
}

// Only this test checks that every migration can be undone. If every test did it,
// Postgres would get so busy that other tests fail.
func TestMigrationsRunUpDownAndUpAgain(t *testing.T) {
	_, migrations := newSchema(t)
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.DownTo(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
}
