package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/whatsapp"
)

// downDatabase gives a database that can't be reached: nothing listens on port 1.
func downDatabase(t *testing.T) *pgxpool.Pool {
	pool, err := pgxpool.New(t.Context(), "postgresql://ejaab_owner:dummyPassword123@127.0.0.1:1/ejaab")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Go idea: tests live in files ending in _test.go, next to the code they test.
// Test functions start with "Test" and take *testing.T, which reports failures.
func TestHealthWorksWhenTheDatabaseIsDown(t *testing.T) {
	req := httptest.NewRequest("GET", "/health", nil) // a fake request
	rec := httptest.NewRecorder()                     // records the response

	router := newRouter(downDatabase(t), auth.Service{}, storage.Bucket{}, storage.Bucket{}, storage.Bucket{}, "", nil, whatsapp.Service{}, false)

	// Going through newRouter also proves the URL is connected to the handler.
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if rec.Body.String() != "ok" {
		t.Errorf("expected body %q, got %q", "ok", rec.Body.String())
	}

	// This proves the database really is down, and that the URL is connected.
	ready := httptest.NewRecorder()
	router.ServeHTTP(ready, httptest.NewRequest("GET", "/health/ready", nil))
	if ready.Code != http.StatusServiceUnavailable {
		t.Errorf("expected /health/ready to give 503, got %d", ready.Code)
	}
}

func TestWrongAddressOrMethodGivesTheErrorFormat(t *testing.T) {
	cases := []struct {
		name, method, address string
		status                int
		body                  string
	}{
		{"unknown address", "GET", "/nothing-here", 404, `{"errors":[],"message":"Not found.","statusCode":404}`},
		{"wrong method", "POST", "/health", 405, `{"errors":[],"message":"Method not allowed.","statusCode":405}`},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			newRouter(downDatabase(t), auth.Service{}, storage.Bucket{}, storage.Bucket{}, storage.Bucket{}, "", nil, whatsapp.Service{}, false).ServeHTTP(rec, httptest.NewRequest(c.method, c.address, nil))

			if rec.Code != c.status {
				t.Errorf("expected status %d, got %d", c.status, rec.Code)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != c.body {
				t.Errorf("expected body %s, got %s", c.body, got)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("expected JSON, got %q", got)
			}
		})
	}
}

func TestLoginAddressesAreConnected(t *testing.T) {
	login := auth.Service{Google: auth.NewGoogle(nil), Apple: auth.NewApple(nil)}
	for _, address := range []string{
		"/api/v1/auth/email-code", "/api/v1/auth/email-code/verify", "/api/v1/auth/google", "/api/v1/auth/apple",
		"/api/v1/admin/auth/email-code", "/api/v1/admin/auth/email-code/verify", "/api/v1/admin/auth/authenticator/verify",
	} {
		rec := httptest.NewRecorder()

		newRouter(downDatabase(t), login, storage.Bucket{}, storage.Bucket{}, storage.Bucket{}, "", nil, whatsapp.Service{}, false).ServeHTTP(rec, httptest.NewRequest("POST", address, strings.NewReader("{}")))

		if rec.Code != http.StatusBadRequest {
			t.Errorf("expected %s to refuse an empty request with 400, got %d", address, rec.Code)
		}
	}
}

func TestAddressesWithATokenInTheRequestAreConnected(t *testing.T) {
	for _, address := range []string{
		"/api/v1/auth/refresh", "/api/v1/auth/logout", "/api/v1/admin/auth/logout", "/api/v1/links/view", "/api/v1/links/decline",
	} {
		rec := httptest.NewRecorder()

		newRouter(downDatabase(t), auth.Service{}, storage.Bucket{}, storage.Bucket{}, storage.Bucket{}, "", nil, whatsapp.Service{}, false).ServeHTTP(rec, httptest.NewRequest("POST", address, strings.NewReader("{}")))

		// They reach the database, which is down.
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("expected %s to give 500 while the database is down, got %d", address, rec.Code)
		}
	}
}

func TestTheWhatsAppAddressesRefuseEveryoneWhenNotSetUp(t *testing.T) {
	router := newRouter(downDatabase(t), auth.Service{}, storage.Bucket{}, storage.Bucket{}, storage.Bucket{}, "", nil, whatsapp.Service{}, false)
	for _, method := range []string{"GET", "POST"} {
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1/webhooks/whatsapp", strings.NewReader("{}")))

		if rec.Code != http.StatusForbidden {
			t.Errorf("expected %s to give 403, got %d", method, rec.Code)
		}
	}
}

func TestAccountAddressesAreConnectedAndNeedALogin(t *testing.T) {
	router := newRouter(downDatabase(t), auth.Service{}, storage.Bucket{}, storage.Bucket{}, storage.Bucket{}, "", nil, whatsapp.Service{}, false)
	for _, c := range []struct{ method, address string }{
		{"GET", "/api/v1/account"},
		{"PUT", "/api/v1/account/type"},
		{"PUT", "/api/v1/account/country"},
		{"PUT", "/api/v1/account/candidate"},
		{"PUT", "/api/v1/account/analytics-consent"},
		{"PUT", "/api/v1/representative"},
		{"POST", "/api/v1/representative/candidate"},
		{"PATCH", "/api/v1/representative/candidate"},
		{"DELETE", "/api/v1/representative/candidate"},
		{"POST", "/api/v1/representative/consent-link"},
		{"POST", "/api/v1/links/accept"},
		{"POST", "/api/v1/search"},
		{"PUT", "/api/v1/push-token"},
		{"GET", "/api/v1/profile/representatives"},
		{"POST", "/api/v1/profile/representatives"},
		{"POST", "/api/v1/profile/representatives/22222222-2222-4222-8222-222222222222/confirm"},
		{"DELETE", "/api/v1/profile/representatives/22222222-2222-4222-8222-222222222222"},
		{"GET", "/api/v1/profile/history"},
		{"PATCH", "/api/v1/profile/representatives/22222222-2222-4222-8222-222222222222"},
		{"GET", "/api/v1/identity"},
		{"PUT", "/api/v1/identity/document"},
		{"PUT", "/api/v1/identity/images/selfie"},
		{"POST", "/api/v1/events"},
		{"GET", "/api/v1/option-lists/profession"},
		{"GET", "/api/v1/profile"},
		{"PUT", "/api/v1/profile/basics"},
		{"PUT", "/api/v1/profile/education-and-work"},
		{"PUT", "/api/v1/profile/languages-and-height"},
		{"PUT", "/api/v1/profile/texts"},
		{"PUT", "/api/v1/profile/religion"},
		{"PUT", "/api/v1/profile/marital-status-and-children"},
		{"PUT", "/api/v1/profile/family-and-relocation"},
		{"PUT", "/api/v1/profile/career-and-lifestyle"},
		{"GET", "/api/v1/profile/preferences"},
		{"PUT", "/api/v1/profile/preferences/age"},
		{"DELETE", "/api/v1/profile/preferences/age"},
		{"GET", "/api/v1/profile/privacy"},
		{"PUT", "/api/v1/profile/privacy/invitations"},
		{"PUT", "/api/v1/profile/privacy/photos"},
		{"PUT", "/api/v1/profile/privacy/fields"},
		{"PUT", "/api/v1/profile/privacy/name"},
		{"PUT", "/api/v1/profile/privacy/visibility"},
		{"PUT", "/api/v1/profile/found-match"},
		{"PUT", "/api/v1/profile/phone"},
		{"DELETE", "/api/v1/profile/phone"},
		{"POST", "/api/v1/profile/phone/verification"},
		{"GET", "/api/v1/profile/photos"},
		{"POST", "/api/v1/profile/photos"},
		{"PUT", "/api/v1/profile/photos/order"},
		{"DELETE", "/api/v1/profile/photos/22222222-2222-4222-8222-222222222222"},
		{"PUT", "/api/v1/profile/photos/22222222-2222-4222-8222-222222222222/visibility"},
	} {
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, httptest.NewRequest(c.method, c.address, strings.NewReader("{}")))

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("expected %s %s without a token to give 401, got %d", c.method, c.address, rec.Code)
		}
	}
}

func TestTheSwaggerPageShowsTheContractWhenSwitchedOn(t *testing.T) {
	router := newRouter(downDatabase(t), auth.Service{}, storage.Bucket{}, storage.Bucket{}, storage.Bucket{}, "", nil, whatsapp.Service{}, true)

	page := httptest.NewRecorder()
	router.ServeHTTP(page, httptest.NewRequest("GET", "/api/docs", nil))
	if page.Code != http.StatusOK || !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") {
		t.Errorf("expected an HTML page, got %d %q", page.Code, page.Header().Get("Content-Type"))
	}
	if !strings.Contains(page.Body.String(), `"/api/docs/openapi.yaml"`) {
		t.Error("the page doesn't load the contract")
	}

	want, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	contract := httptest.NewRecorder()
	router.ServeHTTP(contract, httptest.NewRequest("GET", "/api/docs/openapi.yaml", nil))
	if contract.Code != http.StatusOK || contract.Body.String() != string(want) {
		t.Errorf("expected exactly openapi.yaml, got %d and %d bytes", contract.Code, contract.Body.Len())
	}
}

func TestTheSwaggerPageDoesNotExistWhenSwitchedOff(t *testing.T) {
	router := newRouter(downDatabase(t), auth.Service{}, storage.Bucket{}, storage.Bucket{}, storage.Bucket{}, "", nil, whatsapp.Service{}, false)
	for _, address := range []string{"/api/docs", "/api/docs/openapi.yaml"} {
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, httptest.NewRequest("GET", address, nil))

		const notFound = `{"errors":[],"message":"Not found.","statusCode":404}`
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusNotFound || got != notFound {
			t.Errorf("expected the normal 404 for %s, got %d %s", address, rec.Code, got)
		}
	}
}
