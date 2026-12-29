package accounts

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// VerificationNeeded says who must still verify their identity before this user may send
// invitations, messages and images, and see full profiles: "candidate", "representative",
// both, or nobody. It also says whether the user is a representative. A deleted account
// gives pgx.ErrNoRows.
func VerificationNeeded(ctx context.Context, queries *db.Queries, accountID pgtype.UUID) (needed []string, isRepresentative bool, err error) {
	row, err := queries.GetVerification(ctx, accountID)
	if err != nil {
		return nil, false, err
	}
	isRepresentative = row.Type.String == "representative"
	needed = []string{} // not nil, so the apps never receive null
	// A representative may have no candidate yet. Everyone else is a candidate, or has not
	// chosen yet and is not verified, so they must never get an empty list.
	if !row.CandidateVerified && (row.HasCandidate || !isRepresentative) {
		needed = append(needed, "candidate")
	}
	if isRepresentative && !row.RepresentativeVerified {
		needed = append(needed, "representative")
	}
	return needed, isRepresentative, nil
}
