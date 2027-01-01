package invitations

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/settings"
)

// timeToRemind is less than the 4 minutes that a job can take. Whoever is left is reminded
// the next day.
const timeToRemind = 3 * time.Minute

// RemindRecipients is a daily job. It reminds people who have not answered an invitation,
// twice for each invitation but at most once a day (DEC-066). Never log who.
//
// It is safe to run again: each reminder is saved just before it is sent, so nobody gets it
// twice. If one can't be sent, that one is lost and the job stops, so the others wait for the
// next try instead of being lost too.
func RemindRecipients(notifier notify.Service, now func() time.Time) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		start := time.Now()
		first, err := settings.InvitationReminderDays(ctx, notifier.Pool)
		if err != nil {
			return err
		}
		second, err := settings.InvitationSecondReminderDays(ctx, notifier.Pool)
		if err != nil {
			return err
		}
		today := now()
		timestamp := func(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }
		// Invitations that were sent before this moment are due for the second reminder.
		secondBefore := timestamp(today.Add(-time.Duration(second) * 24 * time.Hour))

		queries := db.New(notifier.Pool)
		people, err := queries.ListPeopleToRemind(ctx, db.ListPeopleToRemindParams{
			FirstBefore:  timestamp(today.Add(-time.Duration(first) * 24 * time.Hour)),
			SecondBefore: secondBefore,
			DayStart:     timestamp(matching.DayStartInPakistan(today)),
		})
		if err != nil {
			return err
		}
		sent := 0
		defer func() { slog.Info("invitation reminders sent", "count", sent) }()
		for _, person := range people {
			if time.Since(start) > timeToRemind {
				break
			}
			saved, err := queries.SaveReminders(ctx, db.SaveRemindersParams{
				Now: timestamp(today), SecondBefore: secondBefore, Ids: person.InvitationIds,
			})
			if err != nil {
				return err
			}
			if saved == 0 { // answered since the list was read
				continue
			}
			if err := notifier.SendNow(person.AccountID, notify.InvitationReminder); err != nil {
				return err
			}
			sent++
		}
		return nil
	}
}
