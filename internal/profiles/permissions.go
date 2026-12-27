package profiles

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mabid-se/ejaab-api/internal/db"
)

// Permissions are what a representative may do, in the order in which the apps get
// them. The database and openapi.yaml have the same list. Browse and the ones after it
// are checked in M4, M5 and M6.
var Permissions = []string{
	EditProfile, UploadPhotos, "browse", "shortlist", "send_invitations", "send_messages", "read_conversations",
}

const (
	EditProfile  = "edit_profile" // also the preferences and the ID document
	UploadPhotos = "upload_photos"

	// OnlyCandidate is for what no representative may ever do. It is not in
	// Permissions, so nobody can get it.
	OnlyCandidate = "only_candidate"
)

var (
	// ErrOnlyCandidate says that a representative tried what only the candidate may do.
	ErrOnlyCandidate = errors.New("only the candidate may do this")
	errNoPermission  = errors.New("the representative does not have this permission")
)

// checkPermission returns an error if a representative may not make a change that needs
// this permission. The candidate is locked by now, and the permissions are read after
// that: a change by the candidate that we waited for already counts.
func checkPermission(ctx context.Context, tx pgx.Tx, candidateID, accountID pgtype.UUID, permission string) error {
	permissions, err := db.New(tx).GetPermissions(ctx, db.GetPermissionsParams{CandidateID: candidateID, AccountID: accountID})
	switch {
	case errors.Is(err, pgx.ErrNoRows): // the access ended while we waited
		return ErrNoProfile
	case err != nil:
		return err
	case permission == OnlyCandidate:
		return ErrOnlyCandidate
	case !slices.Contains(permissions, permission):
		return errNoPermission
	}
	return nil
}
