package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// ExpoURL is where Expo accepts notifications.
const ExpoURL = "https://exp.host/--/api/v2/push/send"

// Notification is one kind of notification. Its fields can't be set outside this
// package, so every text comes from the list below. A locked screen shows the text to
// anyone, so it never has a name or a detail (DEC-152).
type Notification struct {
	kind string // the app opens the right screen with it. It is in openapi.yaml
	text string
}

// Every notification that we send.
var (
	ProfileChanged        = Notification{"profile_changed", "There is an update to your profile."}
	RepresentativeWaiting = Notification{"representative_waiting", "Someone is waiting for your confirmation."}
	AccessChanged         = Notification{"access_changed", "Your access to a profile has changed."}
	ReviewUpdated         = Notification{"review_updated", "There is news about your Ejaab review."}
	ConsentReminder       = Notification{"consent_reminder", "A profile you manage is still waiting for the candidate."}
	DocumentExpiry        = Notification{"document_expiry", "Please check your ID document in Ejaab."}
	InvitationReceived    = Notification{"invitation_received", "You have a new invitation."}
	InvitationAccepted    = Notification{"invitation_accepted", "An invitation was accepted."}
	InvitationReminder    = Notification{"invitation_reminder", "An invitation is waiting for your answer."}
)

// Service sends notifications to users.
type Service struct {
	Pool    *pgxpool.Pool
	Email   Resend // for users without a phone
	ExpoURL string // ExpoURL, or a fake server in tests
}

// Send notifies one user: on their phones, or by email if they have none. Call it after
// the transaction is saved. It returns at once and the rest happens in the background,
// so a slow or broken Expo can't stop what the user was doing. It is tried once.
func (s Service) Send(accountID pgtype.UUID, n Notification) {
	// Go idea: "go" starts a function that runs at the same time as the rest, called a
	// "goroutine". The caller doesn't wait for it.
	go func() {
		if err := s.SendNow(accountID, n); err != nil {
			slog.Error("notification not sent", "type", n.kind, "error", err)
		}
	}()
}

// SendNow does the same as Send, but waits until it is done. It is for scheduled jobs,
// which send many notifications one after the other.
func (s Service) SendNow(accountID pgtype.UUID, n Notification) error {
	// Not the context of the caller: a request or job that ends must not stop it halfway.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	queries := db.New(s.Pool)
	phones, err := queries.ListPushTokens(ctx, accountID)
	if err != nil {
		return err
	}
	if len(phones) > 0 {
		gone, err := s.push(ctx, phones, n)
		if err != nil || gone < len(phones) {
			return err
		}
		// Expo knew none of the phones, so the user has no phone after all.
	}
	email, err := queries.GetAccountEmail(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) { // the account is deleted
		return nil
	}
	if err != nil {
		return err
	}
	// The subject doesn't say what it is about, because others may see a locked screen.
	return s.Email.send(ctx, email, "You have a message on Ejaab", n.text)
}

// push sends the notification to every phone. It forgets the phones that Expo no longer
// knows, for example because the app was removed, and returns how many those were.
func (s Service) push(ctx context.Context, phones []string, n Notification) (gone int, err error) {
	var messages []map[string]any
	for _, phone := range phones {
		messages = append(messages, map[string]any{
			"to": phone, "body": n.text, "data": map[string]string{"type": n.kind},
		})
	}
	res, err := postJSON(ctx, s.ExpoURL, "", messages)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()

	// Expo also sends messages, but they can repeat a push token, and errors are
	// logged. So only its short codes are read.
	var answer struct {
		Data []struct { // one for each phone, in the same order
			Status  string
			Details struct{ Error string }
		}
		Errors []struct{ Code string } // when the whole request is refused
	}
	err = json.NewDecoder(res.Body).Decode(&answer)
	if res.StatusCode >= 300 || len(answer.Errors) > 0 {
		code := ""
		if len(answer.Errors) > 0 {
			code = answer.Errors[0].Code
		}
		return 0, fmt.Errorf("expo answered %d %q", res.StatusCode, code)
	}
	if err != nil {
		return 0, err
	}
	if len(answer.Data) != len(phones) {
		return 0, fmt.Errorf("expo gave %d answers for %d phones", len(answer.Data), len(phones))
	}
	for i, ticket := range answer.Data {
		if ticket.Status == "ok" {
			continue
		}
		slog.Warn("notification refused by Expo", "type", n.kind, "code", ticket.Details.Error)
		if ticket.Details.Error == "DeviceNotRegistered" {
			if err := db.New(s.Pool).DeletePushToken(ctx, phones[i]); err != nil {
				return 0, err
			}
			gone++
		}
	}
	return gone, nil
}
