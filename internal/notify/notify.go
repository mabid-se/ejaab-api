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

// ResendURL is where Resend accepts emails.
const ResendURL = "https://api.resend.com/emails"

// client gives up after 10 seconds, so a silent email service can't keep the
// user waiting.
var client = &http.Client{Timeout: 10 * time.Second}

// Resend is our email service.
type Resend struct {
	URL    string // ResendURL, or a fake server in tests
	APIKey string
	From   string // the sender address
}

// SendLoginCode emails a login code.
//
// Go idea: (r Resend) makes this a "method": a function that belongs to a type
// and is called as resend.SendLoginCode(...).
func (r Resend) SendLoginCode(ctx context.Context, to, code string) error {
	// The code is not in the subject, because phones show it on a locked screen.
	return r.send(ctx, to, "Your login code",
		"Your login code is "+code+". It works for 10 minutes.\n\n"+
			"If you did not ask for this code, you can ignore this email. Never share the code with anyone.")
}

// SendConsentLink emails a candidate the link to the profile that a representative
// made for them.
func (r Resend) SendConsentLink(ctx context.Context, to, representative, link string) error {
	// The subject doesn't say what it is about, because others may see a locked screen.
	return r.send(ctx, to, "You have a message on Ejaab",
		representative+" made a profile for you on Ejaab, the Muslim matrimonial app. "+
			"Only the two of you can see it until you agree.\n\n"+
			"Open this link on your phone to agree or refuse:\n"+link+"\n\n"+
			"The link works for 14 days. Don't share it with anyone. "+
			"If you don't know this person, open the link and refuse.")
}

// send emails one person.
func (r Resend) send(ctx context.Context, to, subject, text string) error {
	body, err := json.Marshal(map[string]any{
		"from": "Ejaab <" + r.From + ">", "to": []string{to}, "subject": subject, "text": text,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", r.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		// Only Resend's short reason, e.g. "daily_quota_exceeded". Its longer message can
		// repeat the user's email address, and errors are logged.
		var reason struct{ Name string }
		json.NewDecoder(res.Body).Decode(&reason)
		return fmt.Errorf("resend answered %d %q", res.StatusCode, reason.Name)
	}
	return nil
}
