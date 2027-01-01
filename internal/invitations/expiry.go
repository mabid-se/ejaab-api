package invitations

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/settings"
)

// expiredToHide is how many invitations to the same person expire before that person is
// hidden from the sender (DEC-056).
const expiredToHide = 2

// ExpireInvitations is a daily job. It ends invitations that waited too long for an answer.
// Nobody is told. Never log whose.
//
// It is safe to run again: each invitation is one transaction, and one that is not pending
// any more is left alone.
func ExpireInvitations(pool *pgxpool.Pool, now func() time.Time) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		days, err := settings.InvitationExpiryDays(ctx, pool)
		if err != nil {
			return err
		}
		sentBefore := now().Add(-time.Duration(days) * 24 * time.Hour)
		waiting, err := db.New(pool).ListInvitationsToExpire(ctx, pgtype.Timestamptz{Time: sentBefore, Valid: true})
		if err != nil {
			return err
		}
		count := 0
		defer func() { slog.Info("invitations expired", "count", count) }()
		for _, invitation := range waiting {
			expired, err := expire(ctx, pool, invitation)
			if err != nil {
				return err
			}
			if expired {
				count++
			}
		}
		return nil
	}
}

// expire ends one invitation, and hides the recipient from the sender if it was the second.
// It returns false when the invitation was answered since the list was read.
func expire(ctx context.Context, pool *pgxpool.Pool, invitation db.ListInvitationsToExpireRow) (expired bool, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		// Whatever happens between these two people waits for each other, as in Send.
		if err := queries.LockPair(ctx, []pgtype.UUID{invitation.SenderID, invitation.RecipientID}); err != nil {
			return err
		}
		// Without an account: the system does it.
		changed, err := queries.AnswerInvitation(ctx, db.AnswerInvitationParams{ID: invitation.ID, Status: "expired"})
		if err != nil || changed == 0 {
			return err
		}
		expired = true
		count, err := queries.CountExpiredInvitations(ctx, db.CountExpiredInvitationsParams{
			SenderID: invitation.SenderID, RecipientID: invitation.RecipientID,
		})
		if err != nil || count < expiredToHide {
			return err
		}
		return queries.SaveRelationshipEvent(ctx, db.SaveRelationshipEventParams{
			CandidateID: invitation.RecipientID, OtherCandidateID: invitation.SenderID, Kind: "invitations_expired",
		})
	})
	return expired, err
}
