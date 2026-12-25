package httpx

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// captureLog sends the log to a buffer, so a test can read it.
func captureLog(t *testing.T) *bytes.Buffer {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) }) // runs when the test ends
	return &logs
}

func TestCrashingHandlerGivesAGeneralErrorAndTheServerKeepsRunning(t *testing.T) {
	logs := captureLog(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /crash", func(w http.ResponseWriter, r *http.Request) {
		panic("secret internal detail")
	})
	mux.HandleFunc("GET /fine", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("fine"))
	})
	// A real server on a free port, to prove that it survives the crash.
	server := httptest.NewServer(Wrap(mux))
	defer server.Close() // Go idea: defer runs this when the function ends.

	res, err := http.Get(server.URL + "/crash")
	if err != nil {
		t.Fatalf("expected a response, got %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != 500 {
		t.Errorf("expected status 500, got %d", res.StatusCode)
	}
	var body struct {
		StatusCode int
		Message    string
		Errors     []any
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("expected JSON, got %v", err)
	}
	if body.StatusCode != 500 || body.Message != "Something went wrong. Please try again." || body.Errors == nil || len(body.Errors) != 0 {
		t.Errorf("wrong error body: %+v", body)
	}
	if !strings.Contains(logs.String(), "secret internal detail") {
		t.Error("the cause should be in the log")
	}

	after, err := http.Get(server.URL + "/fine")
	if err != nil {
		t.Fatalf("the server stopped: %v", err)
	}
	after.Body.Close()
	if after.StatusCode != 200 {
		t.Errorf("expected status 200 after the crash, got %d", after.StatusCode)
	}
}

func TestLogHasOneSafeLinePerRequest(t *testing.T) {
	logs := captureLog(t)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /profiles/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})

	// The first address exists and the second does not. Neither may be logged.
	for _, address := range []string{"/profiles/hafsa@example.com?email=hafsa@example.com", "/nothing/hafsa@example.com"} {
		logs.Reset()
		req := httptest.NewRequest("POST", address, strings.NewReader("private message"))
		req.Header.Set("Authorization", "Bearer fake-token")

		Wrap(mux).ServeHTTP(httptest.NewRecorder(), req)

		line := logs.String()
		if strings.Count(line, "\n") != 1 {
			t.Errorf("expected one log line, got %q", line)
		}
		wanted := []string{"method=POST", "route=/profiles/{id}", "status=201", "duration="}
		if strings.HasPrefix(address, "/nothing") {
			wanted = []string{"method=POST", "route=unknown", "status=404", "duration="}
		}
		for _, want := range wanted {
			if !strings.Contains(line, want) {
				t.Errorf("expected %q in the log, got %q", want, line)
			}
		}
		for _, private := range []string{"hafsa", "fake-token", "private message"} {
			if strings.Contains(line, private) {
				t.Errorf("%q must not be in the log: %q", private, line)
			}
		}
	}
}
