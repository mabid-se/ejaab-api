package health

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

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

// openPool prepares database connections. It doesn't connect yet.
func openPool(t *testing.T, address string) *pgxpool.Pool {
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

func getReady(pool *pgxpool.Pool) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	Ready(pool)(rec, httptest.NewRequest("GET", "/health/ready", nil))
	return rec
}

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

func TestReadyWhenTheDatabaseWorks(t *testing.T) {
	address := os.Getenv("TEST_DATABASE_URL")
	if address == "" {
		t.Fatal("TEST_DATABASE_URL is missing: see .env.example")
	}

	rec := getReady(openPool(t, address))

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ready"}` {
		t.Errorf("wrong body: %s", got)
	}
}

func TestNotReadyWhenTheDatabaseIsDown(t *testing.T) {
	// The hardest kind of "down": it accepts the connection and never answers.
	silent, err := net.Listen("tcp", "127.0.0.1:0") // port 0 means any free port
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()

	for name, host := range map[string]string{
		"refuses the connection": "127.0.0.1:1", // nothing listens on port 1
		"never answers":          silent.Addr().String(),
	} {
		t.Run(name, func(t *testing.T) {
			pool := openPool(t, "postgresql://ejaab_owner:dummyPassword123@"+host+"/ejaab?sslmode=disable")

			start := time.Now()
			rec := getReady(pool)

			if took := time.Since(start); took >= 5*time.Second {
				t.Errorf("expected an answer within 5 seconds, took %s", took)
			}
			if rec.Code != http.StatusServiceUnavailable {
				t.Errorf("expected status 503, got %d", rec.Code)
			}
			// The whole body is compared, so no database detail can slip in.
			want := `{"errors":[],"message":"Service unavailable. Please try again.","statusCode":503}`
			if got := strings.TrimSpace(rec.Body.String()); got != want {
				t.Errorf("expected body %s, got %s", want, got)
			}
		})
	}
}
