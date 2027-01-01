package matching

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// CannotInvite says why an invitation can't be sent, in the words that the sender reads.
type CannotInvite string

func (c CannotInvite) Error() string { return string(c) }

// A candidate can invite the same person twice in 30 days. The second try is for a mistake or
// a change of mind, and more would be pressure.
const (
	invitesToOnePerson     = 2
	invitesToOnePersonDays = 30
)

// CheckInvitation says whether one candidate may invite another now, and returns the account
// to notify. The error is ErrNotAvailable, a CannotInvite, or a real failure. Never log it.
func CheckInvitation(ctx context.Context, queries *db.Queries, senderID, recipientID pgtype.UUID) (recipientAccount pgtype.UUID, err error) {
	people, err := listDiscoverable(ctx, queries, []pgtype.UUID{senderID, recipientID})
	if err != nil {
		return recipientAccount, err
	}
	find := func(id pgtype.UUID) int {
		return slices.IndexFunc(people, func(one matchable) bool { return one.ID == id })
	}
	sender, recipient := find(senderID), find(recipientID)
	if sender < 0 {
		return recipientAccount, CannotInvite("Your profile must be live before you can send invitations.")
	}
	viewable, err := queries.IsViewable(ctx, db.IsViewableParams{ViewerID: senderID, CandidateID: recipientID})
	if err != nil {
		return recipientAccount, err
	}
	if recipient < 0 || !viewable {
		return recipientAccount, ErrNotAvailable
	}
	pending, err := queries.GetPendingInvitation(ctx, db.GetPendingInvitationParams{OneID: senderID, OtherID: recipientID})
	switch {
	case errors.Is(err, pgx.ErrNoRows): // nothing is pending
	case err != nil:
		return recipientAccount, err
	case pending.SenderID == senderID:
		return recipientAccount, CannotInvite("You have already invited this person.")
	default:
		return recipientAccount, CannotInvite("This person has already invited you.")
	}
	connected, err := queries.IsConnected(ctx, db.IsConnectedParams{OneID: senderID, OtherID: recipientID})
	if err != nil {
		return recipientAccount, err
	}
	if connected {
		return recipientAccount, CannotInvite("You are already connected with this person.")
	}
	sent, err := queries.CountInvitationsTo(ctx, db.CountInvitationsToParams{SenderID: senderID, RecipientID: recipientID, Days: invitesToOnePersonDays})
	if err != nil {
		return recipientAccount, err
	}
	if sent >= invitesToOnePerson {
		return recipientAccount, CannotInvite("You can invite the same person twice in 30 days. Please try again later.")
	}
	if !allowsInvitation(people[recipient], people[sender], time.Now().UTC()) {
		return recipientAccount, CannotInvite("You can't send an invitation to this person.")
	}
	return people[recipient].AccountID, nil
}

// allowsInvitation applies "Who can send me invitations" (DEC-053). Hidden answers of the
// sender count too (DEC-201).
func allowsInvitation(recipient, sender matchable, today time.Time) bool {
	return recipient.WhoCanInvite == "anyone_verified" || len(missedMandatory(recipient, sender, today)) == 0
}
