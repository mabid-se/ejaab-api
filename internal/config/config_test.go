package config

import (
	"strings"
	"testing"
)

func TestServerDoesNotStartWithoutAUsableDatabaseURL(t *testing.T) {
	// Go idea: a "table test" runs the same check on a list of cases.
	cases := map[string]string{
		"missing":        "",
		"bad port":       "postgresql://ejaab_owner:dummyPassword123@localhost:notaport/ejaab",
		"not an address": "dummyPassword123 is not an address",
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", value) // put back when the test ends

			_, err := Load()

			if err == nil {
				t.Fatal("expected an error, got none")
			}
			if !strings.Contains(err.Error(), "DATABASE_URL") {
				t.Errorf("the message should name DATABASE_URL, got %q", err)
			}
			for _, secret := range []string{"dummyPassword123", "ejaab_owner", "notaport"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("the message shows part of the value: %q", err)
				}
			}
		})
	}
}

func TestGoodDatabaseURLIsAccepted(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgresql://ejaab_owner:dummyPassword123@localhost:5432/ejaab")
	t.Setenv("PORT", "")

	cfg, err := Load()

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.Database.ConnConfig.Database != "ejaab" {
		t.Errorf("expected database ejaab, got %q", cfg.Database.ConnConfig.Database)
	}
	if cfg.Port != "8080" {
		t.Errorf("expected the default port 8080, got %q", cfg.Port)
	}
}
