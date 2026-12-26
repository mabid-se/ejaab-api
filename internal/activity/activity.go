// Package activity records what users and website visitors do, in our own
// database (DEC-119).
package activity

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// The limits stop anybody from filling the database. They were agreed in the spec
// of M1-19. The 24 hours are in activity.sql.
const (
	maxEventsPerRequest = 50
	maxUserEntries      = 2_000  // new usage entries of one user in 24 hours
	maxGuestEntries     = 10_000 // the same, for all guests at one shortened address
)

// event is something that the app or the website says happened.
type event struct{ Name, Detail string }

// These also make sure that no name, email or typed text is saved as a detail.
var (
	detailFormat = regexp.MustCompile(`^[a-z0-9-]{1,50}$`)
	guestFormat  = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
)

// Record answers POST /api/v1/events. An empty accountID means a website visitor.
func Record(pool *pgxpool.Pool, places *Places) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			GuestID string
			Events  []event
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		var guestID pgtype.UUID // stays empty for a user
		if !accountID.Valid {
			if body.GuestID == "" {
				writeLogInAgain(w)
				return
			}
			if !guestFormat.MatchString(body.GuestID) || guestID.Scan(body.GuestID) != nil {
				httpx.WriteFieldError(w, "guestId", "This is not a valid guest ID.")
				return
			}
		}
		if field, problem := checkEvents(body.Events); field != "" {
			httpx.WriteFieldError(w, field, problem)
			return
		}

		err := saveUsage(r.Context(), pool, accountID, guestID, body.Events, places.SourceOf(r))
		if errors.Is(err, pgx.ErrNoRows) { // the account is deleted
			writeLogInAgain(w)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "events not saved", err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// writeLogInAgain is the same answer as auth.WriteLogInAgain. This package can't
// use that one, because auth uses this package.
func writeLogInAgain(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusUnauthorized, "Please log in again.")
}

// checkEvents returns the first wrong field, such as "events[2].detail", and what
// is wrong with it. Both are empty if every event is good. Only usage events are
// accepted: the server records the safety events itself.
func checkEvents(events []event) (field, problem string) {
	if len(events) == 0 || len(events) > maxEventsPerRequest {
		return "events", fmt.Sprintf("Please send 1 to %d events.", maxEventsPerRequest)
	}
	for i, e := range events {
		switch e.Name {
		case "app_opened":
			if e.Detail != "" {
				return fmt.Sprintf("events[%d].detail", i), "This event has no detail."
			}
		case "screen_viewed", "action_done":
			if !detailFormat.MatchString(e.Detail) {
				return fmt.Sprintf("events[%d].detail", i), "Please send 1 to 50 small letters, digits or hyphens."
			}
		default:
			return fmt.Sprintf("events[%d].name", i), "This event is not known."
		}
	}
	return "", ""
}

// RecordLogin saves the safety event of a sign-up or a login, which needs no
// consent. q must be in the transaction that logs the user in, so that the login
// and its event are saved together.
func RecordLogin(ctx context.Context, q *db.Queries, accountID pgtype.UUID, from Source) error {
	return q.CreateLoginEntry(ctx, db.CreateLoginEntryParams{
		ID: accountID, Device: from.Device, Country: from.Country, City: from.City, ShortIp: from.ShortIP,
	})
}

// saveUsage saves the events of a user or a guest, whose other ID is empty. It
// saves nothing if the user has not agreed, and returns pgx.ErrNoRows if the
// account is deleted.
func saveUsage(ctx context.Context, pool *pgxpool.Pool, accountID, guestID pgtype.UUID, events []event, from Source) error {
	// The same order in every request, so that two of them can't each hold an entry
	// that the other one is waiting for.
	slices.SortFunc(events, func(a, b event) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Detail, b.Detail))
	})

	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if accountID.Valid {
			// Bool is false for "no" and also for "not answered yet".
			allowed, err := q.GetAnalyticsConsent(ctx, accountID)
			if err != nil || !allowed.Bool {
				return err
			}
		}
		free, err := freeEntries(ctx, q, accountID, from.ShortIP)
		if err != nil {
			return err
		}
		for _, e := range events {
			detail := textOrEmpty(e.Detail)
			counted, err := q.CountAgain(ctx, db.CountAgainParams{
				AccountID: accountID, GuestID: guestID, Name: e.Name, Detail: detail,
			})
			if err != nil {
				return err
			}
			if counted > 0 || free <= 0 {
				continue
			}
			err = q.CreateUsageEntry(ctx, db.CreateUsageEntryParams{
				AccountID: accountID, GuestID: guestID, Name: e.Name, Detail: detail,
				Device: from.Device, Country: from.Country, City: from.City, ShortIp: from.ShortIP,
			})
			if err != nil {
				return err
			}
			free--
		}
		return nil
	})
}

// freeEntries returns how many new entries the daily limit still allows. It also
// makes other requests with the same limit wait until this transaction ends.
func freeEntries(ctx context.Context, q *db.Queries, accountID pgtype.UUID, shortIP string) (int64, error) {
	if accountID.Valid {
		if err := q.LockActivity(ctx, accountID.String()); err != nil {
			return 0, err
		}
		used, err := q.CountUserEntries(ctx, accountID)
		return maxUserEntries - used, err
	}
	// A visitor can make up a new guest ID at any time, so guests are counted by
	// their address instead.
	if err := q.LockActivity(ctx, shortIP); err != nil {
		return 0, err
	}
	used, err := q.CountGuestEntries(ctx, shortIP)
	return maxGuestEntries - used, err
}
