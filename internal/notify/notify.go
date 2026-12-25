// Package notify sends messages to users. For now that is only email.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// BrevoURL is where Brevo accepts emails.
const BrevoURL = "https://api.brevo.com/v3/smtp/email"

// client gives up after 10 seconds, so a silent email service can't keep the
// user waiting.
var client = &http.Client{Timeout: 10 * time.Second}

// Brevo is our email service (DEC-165).
type Brevo struct {
	URL    string // BrevoURL, or a fake server in tests
	APIKey string
	From   string // the sender address
}

// SendLoginCode emails a login code.
//
// Go idea: (b Brevo) makes this a "method": a function that belongs to a type
// and is called as brevo.SendLoginCode(...).
func (b Brevo) SendLoginCode(ctx context.Context, to, code string) error {
	// The code is not in the subject, because phones show it on a locked screen.
	body, err := json.Marshal(map[string]any{
		"sender":  map[string]string{"name": "Ejaab", "email": b.From},
		"to":      []map[string]string{{"email": to}},
		"subject": "Your login code",
		"textContent": "Your login code is " + code + ". It works for 10 minutes.\n\n" +
			"If you did not ask for this code, you can ignore this email. Never share the code with anyone.",
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", b.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("api-key", b.APIKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		// Only Brevo's short reason, e.g. "unauthorized". Its longer message can
		// repeat the user's email address, and errors are logged.
		var reason struct{ Code string }
		json.NewDecoder(res.Body).Decode(&reason)
		return fmt.Errorf("brevo answered %d %q", res.StatusCode, reason.Code)
	}
	return nil
}
