// Package notify sends messages to users, by email and on their phones.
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

// client gives up after 10 seconds, so a silent service can't keep the user
// waiting.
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

// SendJobAlert tells an admin that a scheduled job keeps failing. It never has the error,
// because that can hold personal data.
func (r Resend) SendJobAlert(ctx context.Context, to, job string) error {
	return r.send(ctx, to, "A scheduled job keeps failing",
		"The scheduled job \""+job+"\" failed three times in a row. "+
			"The cause is in the server log.\n\n"+
			"The server tries it again at its next normal time. "+
			"You get this email at most once a day until it works.")
}

// send emails one person.
func (r Resend) send(ctx context.Context, to, subject, text string) error {
	res, err := postJSON(ctx, r.URL, r.APIKey, map[string]any{
		"from": "Ejaab <" + r.From + ">", "to": []string{to}, "subject": subject, "text": text,
	})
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

// postJSON sends body to another service. Without a key, the request has no login. The
// caller must close the body of the response.
func postJSON(ctx context.Context, url, key string, body any) (*http.Response, error) {
	text, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(text))
	if err != nil {
		return nil, err
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Content-Type", "application/json")
	return client.Do(req)
}
