package notify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoginCodeIsSentThroughResend(t *testing.T) {
	var got struct {
		From, Subject, Text string
		To                  []string
	}
	var key, method string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, method = r.Header.Get("Authorization"), r.Method
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("expected JSON, got %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	resend := Resend{URL: server.URL, APIKey: "fake-key", From: "login@example.com"}
	err := resend.SendLoginCode(t.Context(), "hafsa@example.com", "012345")

	if err != nil {
		t.Fatal(err)
	}
	if method != "POST" || key != "Bearer fake-key" || got.From != "Ejaab <login@example.com>" {
		t.Errorf("wrong request: method %q, key %q, sender %q", method, key, got.From)
	}
	if len(got.To) != 1 || got.To[0] != "hafsa@example.com" {
		t.Errorf("wrong receiver: %v", got.To)
	}
	if !strings.Contains(got.Text, "012345") {
		t.Errorf("the code is missing from the email: %q", got.Text)
	}
	// A phone shows the subject on its locked screen.
	if got.Subject == "" || strings.Contains(got.Subject, "012345") {
		t.Errorf("expected a subject without the code, got %q", got.Subject)
	}
}

func TestTheConsentLinkIsSentThroughResend(t *testing.T) {
	var got struct {
		Subject, Text string
		To            []string
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("expected JSON, got %v", err)
		}
	}))
	defer server.Close()

	err := Resend{URL: server.URL}.SendConsentLink(t.Context(), "ali@example.com", "Farhan Ahmed", "https://ejaab.app/link/abc")

	if err != nil {
		t.Fatal(err)
	}
	if len(got.To) != 1 || got.To[0] != "ali@example.com" {
		t.Errorf("wrong receiver: %v", got.To)
	}
	for _, part := range []string{"Farhan Ahmed", "https://ejaab.app/link/abc", "14 days"} {
		if !strings.Contains(got.Text, part) {
			t.Errorf("%q is missing from the email: %q", part, got.Text)
		}
	}
	// Others may see the subject on a locked screen.
	if got.Subject == "" || strings.Contains(got.Subject, "Farhan") || strings.Contains(got.Subject, "profile") {
		t.Errorf("expected a subject that gives nothing away, got %q", got.Subject)
	}
}

func TestARefusedEmailIsAnErrorWithoutPersonalData(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"statusCode":401,"name":"validation_error","message":"hafsa@example.com was refused"}`))
	}))
	defer server.Close()

	err := Resend{URL: server.URL, APIKey: "fake-key"}.SendLoginCode(t.Context(), "hafsa@example.com", "012345")

	if err == nil || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "validation_error") {
		t.Fatalf("expected an error with Resend's status and reason, got %v", err)
	}
	for _, private := range []string{"hafsa", "012345", "fake-key"} {
		if strings.Contains(err.Error(), private) {
			t.Errorf("%q must not be in the error: %v", private, err)
		}
	}
}

func TestAnUnreachableEmailServiceIsAnError(t *testing.T) {
	// Nothing listens on port 1.
	if err := (Resend{URL: "http://127.0.0.1:1"}).SendLoginCode(t.Context(), "hafsa@example.com", "012345"); err == nil {
		t.Error("expected an error, got none")
	}
}
