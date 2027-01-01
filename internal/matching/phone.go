package matching

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// readPhone returns the phone number of a person for the profile, or nil when there is none
// or the viewer may not see it. A connected person always sees it. An Open number is also
// for whoever may invite the person (DEC-175). Never log it, or who saw it.
func readPhone(ctx context.Context, queries *db.Queries, viewerID pgtype.UUID, one person) (any, error) {
	if !one.PhoneNumber.Valid {
		return nil, nil
	}
	if one.relation != "connected" {
		if one.PhoneVisibility.String != "open" {
			return nil, nil
		}
		allowed, err := passesInvitationSetting(ctx, queries, viewerID, one.ID)
		if err != nil || !allowed {
			return nil, err
		}
	}
	return map[string]any{"number": one.PhoneNumber, "verified": one.PhoneVerifiedAt.Valid}, nil
}

// passesInvitationSetting says whether the recipient's "Who can send me invitations" allows
// this sender. Unlike CheckInvitation, it looks at nothing else. It reads both people again,
// because the answers in a person are without the hidden ones, and those count here.
func passesInvitationSetting(ctx context.Context, queries *db.Queries, senderID, recipientID pgtype.UUID) (bool, error) {
	rows, err := queries.ListPeople(ctx, db.ListPeopleParams{Ids: []pgtype.UUID{senderID, recipientID}})
	if err != nil {
		return false, err
	}
	var candidates []db.Candidate
	for _, row := range rows {
		candidates = append(candidates, row.Candidate)
	}
	people, err := withPreferences(ctx, queries, candidates)
	if err != nil {
		return false, err
	}
	sender, recipient := people[0], people[1] // the same order as the IDs
	return allowsInvitation(recipient, sender, time.Now().UTC()), nil
}
