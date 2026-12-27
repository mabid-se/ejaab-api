package accounts

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/settings"
)

// RemindRepresentatives is a daily job. It tells a representative that the candidate has
// not finished the consent step, some days after the link was made (DEC-048).
//
// It is safe to run again: each reminder is saved just before it is sent, so nobody gets
// a second one. If one can't be sent, that one is lost and the job stops, so the others
// wait for the next try instead of being lost too.
func RemindRepresentatives(notifier notify.Service) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		days, err := settings.ConsentReminderDays(ctx, notifier.Pool)
		if err != nil {
			return err
		}
		sent := 0
		defer func() { slog.Info("consent reminders sent", "count", sent) }()
		for {
			representative, err := db.New(notifier.Pool).TakeConsentReminder(ctx, int32(days))
			if errors.Is(err, pgx.ErrNoRows) {
				return nil // everyone is reminded
			}
			if err != nil {
				return err
			}
			if err := notifier.SendNow(representative, notify.ConsentReminder); err != nil {
				return err
			}
			sent++
		}
	}
}
