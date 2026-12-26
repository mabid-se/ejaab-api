package health

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/testdb"
)

func getReady(pool *pgxpool.Pool) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	Ready(pool)(rec, httptest.NewRequest("GET", "/health/ready", nil))
	return rec
}

func TestReadyWhenTheDatabaseWorks(t *testing.T) {
	pool := testdb.Open(t, testdb.Address(t))
	// Connect first. While the other tests keep Postgres busy, connecting alone can
	// take longer than the 3 seconds that Ready waits.
	if err := pool.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}

	rec := getReady(pool)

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
			pool := testdb.Open(t, "postgresql://ejaab_owner:dummyPassword123@"+host+"/ejaab?sslmode=disable")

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
