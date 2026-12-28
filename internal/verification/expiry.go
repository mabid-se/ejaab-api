package verification

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/settings"
)

// CheckDocumentExpiry is a daily job. A verified person whose ID document has expired
// becomes expired, which hides their profile, unless a new document already waits for an
// officer. Some days before that, they are reminded once (DEC-196).
//
// A job can take 4 minutes. This one stops sending after 3, and the rest is sent the next day.
func CheckDocumentExpiry(notifier notify.Service) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		return checkDocumentExpiry(ctx, notifier, 3*time.Minute)
	}
}

// checkDocumentExpiry is safe to run again: each notification is saved just before it is
// sent, so nobody gets it twice. If one can't be sent, that one is lost and the job stops,
// so the others wait for the next try instead of being lost too.
func checkDocumentExpiry(ctx context.Context, notifier notify.Service, timeToSend time.Duration) error {
	start := time.Now()
	days, err := settings.DocumentReminderDays(ctx, notifier.Pool)
	if err != nil {
		return err
	}
	// All at once and before any notification, so a broken Expo can't keep them visible.
	expired, err := expirePeople(ctx, notifier)
	if err != nil {
		return err
	}
	reminded := 0
	defer func() { slog.Info("ID documents checked", "expired", expired, "reminded", reminded) }()

	queries := db.New(notifier.Pool)
	// sendAll notifies one person after the other. take finds the next one.
	sendAll := func(take func() (pgtype.UUID, error)) (sent int, err error) {
		for time.Since(start) < timeToSend {
			account, err := take()
			if errors.Is(err, pgx.ErrNoRows) {
				break // everyone is notified
			}
			if err != nil {
				return sent, err
			}
			if err := notifier.SendNow(account, notify.DocumentExpiry); err != nil {
				return sent, err
			}
			sent++
		}
		return sent, nil
	}
	if _, err := sendAll(func() (pgtype.UUID, error) { return queries.TakeExpiryNotice(ctx) }); err != nil {
		return err
	}
	reminded, err = sendAll(func() (pgtype.UUID, error) { return queries.TakeDocumentReminder(ctx, int32(days)) })
	return err
}

// expirePeople gives everyone whose document has expired their new status, and returns how
// many they are.
func expirePeople(ctx context.Context, notifier notify.Service) (expired int64, err error) {
	err = pgx.BeginFunc(ctx, notifier.Pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		ids, err := queries.LockExpiredCandidates(ctx)
		if err != nil {
			return err
		}
		candidates, err := queries.ExpireCandidates(ctx, ids)
		if err != nil {
			return err
		}
		if ids, err = queries.LockExpiredRepresentatives(ctx); err != nil {
			return err
		}
		representatives, err := queries.ExpireRepresentatives(ctx, ids)
		expired = candidates + representatives
		return err
	})
	return expired, err
}
