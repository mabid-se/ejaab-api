package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Go idea: tests live in files ending in _test.go, next to the code they test.
// Test functions start with "Test" and take *testing.T, which reports failures.
func TestHealth(t *testing.T) {
	req := httptest.NewRequest("GET", "/health", nil) // a fake request
	rec := httptest.NewRecorder()                     // records the response

	// Going through newRouter also proves the URL is connected to the handler.
	newRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if rec.Body.String() != "ok" {
		t.Errorf("expected body %q, got %q", "ok", rec.Body.String())
	}
}
