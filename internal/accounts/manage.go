package accounts

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/config"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
)

const maxRepresentatives = 3 // DEC-050

const (
	errThreeRepresentatives = conflict("You can have up to 3 representatives. Please remove one first.")
	errCannotHelp           = conflict("Please use a representative account that doesn't manage a profile yet.")
	errNothingToConfirm     = conflict("There is nothing to confirm.")
)

var (
	errNoSuchRepresentative = errors.New("the profile has no representative with this ID")
	errWrongRole            = errors.New("not a role")
	errWrongPermissions     = errors.New("these permissions can't be given")
	errWrongRelationship    = errors.New("not a relationship")
)

// InviteRepresentative answers POST /api/v1/profile/representatives. The candidate shares
// the link from their own phone.
func InviteRepresentative(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ Role string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		token := rand.Text() + rand.Text() // long and random, so nobody can guess it
		var id pgtype.UUID
		var expiresAt pgtype.Timestamptz
		err := profiles.ChangeAndRecord(r.Context(), notifier, accountID, profiles.OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (profiles.Change, error) {
			invited := profiles.Change{Action: "representative_invited"}
			queries := db.New(tx)
			if rolePermissions[body.Role] == nil {
				return invited, errWrongRole
			}
			if !candidate.FirstName.Valid { // whoever opens the link must see who asks
				return invited, ErrNoOwnName
			}
			// The candidate is locked, so two new links can't both take the last place.
			current, err := queries.ListRepresentatives(ctx, candidate.ID)
			if err != nil {
				return invited, err
			}
			if len(current) >= maxRepresentatives {
				return invited, errThreeRepresentatives
			}
			id, err = queries.InviteRepresentative(ctx, db.InviteRepresentativeParams{
				CandidateID: candidate.ID, Role: body.Role, Permissions: rolePermissions[body.Role],
			})
			if err != nil {
				return invited, err
			}
			expiresAt, err = queries.CreateInvitationLink(ctx, db.CreateInvitationLinkParams{
				CandidateID: candidate.ID, RepresentativeLinkID: id, TokenHash: auth.HashToken(token),
			})
			return invited, err
		})
		if err != nil {
			writeRepresentativeError(w, r, notifier.Pool, accountID, err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, map[string]any{
			"id": id, "url": config.LinkAddress + token, "expiresAt": expiresAt.Time.UTC(),
		})
	}
}

// acceptInvitation makes someone wait for the candidate, who must confirm (FR-ROL-022).
// The account is locked, so it can't get another profile at the same moment.
func acceptInvitation(
	ctx context.Context, queries *db.Queries, accountID pgtype.UUID, accountType, relationship string, link db.LockOpenLinkRow,
) error {
	if !slices.Contains(relationships, relationship) {
		return errWrongRelationship
	}
	if accountType != "representative" {
		return errCannotHelp
	}
	own, err := queries.GetRepresentative(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoOwnName
	}
	if err != nil {
		return err
	}
	if own.Role.Valid { // they manage a profile, or wait for one
		return errCannotHelp
	}
	err = queries.AcceptInvitation(ctx, db.AcceptInvitationParams{
		ID: link.RepresentativeLinkID, AccountID: accountID,
		Relationship: pgtype.Text{String: relationship, Valid: true},
	})
	if err != nil {
		return err
	}
	return queries.UseLink(ctx, link.ID)
}

// ReadersChanged is called after a candidate gave someone the right to read the chats, or took it
// away. It gets the candidate's account. The package chat uses this one, so it can't be used here.
type ReadersChanged func(ctx context.Context, accountID pgtype.UUID)

// chatReader says as what the other side sees this representative in the chats: "wali" or
// "representative", or "" for someone who can't read them. ListChatReaders has the same rule.
func chatReader(person db.ListRepresentativesRow) string {
	switch {
	case person.Status != "active" || !slices.Contains(person.Permissions, profiles.ReadConversations):
		return ""
	case person.Role == "wali":
		return "wali"
	}
	return "representative"
}

// ConfirmRepresentative answers POST /api/v1/profile/representatives/{id}/confirm.
func ConfirmRepresentative(notifier notify.Service, readersChanged ReadersChanged) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var person db.ListRepresentativesRow
		err := profiles.ChangeAndRecord(r.Context(), notifier, accountID, profiles.OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (profiles.Change, error) {
			added := profiles.Change{Action: "representative_added"}
			var err error
			person, err = findRepresentative(ctx, tx, candidate.ID, r.PathValue("id"))
			if err != nil {
				return added, err
			}
			if person.Status != "waiting" {
				return added, errNothingToConfirm
			}
			return added, db.New(tx).ConfirmRepresentative(ctx, person.ID)
		})
		if err != nil {
			writeRepresentativeError(w, r, notifier.Pool, accountID, err)
			return
		}
		person.Status = "active"
		if chatReader(person) != "" {
			readersChanged(r.Context(), accountID)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// RemoveRepresentative answers DELETE /api/v1/profile/representatives/{id}. It counts at
// once, because every request of a representative reads whether they still have access.
func RemoveRepresentative(notifier notify.Service, readersChanged ReadersChanged) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var person db.ListRepresentativesRow
		err := profiles.ChangeAndRecord(r.Context(), notifier, accountID, profiles.OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (profiles.Change, error) {
			removed := profiles.Change{Action: "representative_removed"}
			var err error
			person, err = findRepresentative(ctx, tx, candidate.ID, r.PathValue("id"))
			if err != nil {
				return removed, err
			}
			return removed, endInvitation(ctx, db.New(tx), person.ID)
		})
		if err != nil {
			writeRepresentativeError(w, r, notifier.Pool, accountID, err)
			return
		}
		if person.AccountID.Valid { // an open link has no person yet
			notifier.Send(person.AccountID, notify.AccessChanged)
		}
		if chatReader(person) != "" { // as it was before
			readersChanged(r.Context(), accountID)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// endInvitation ends the access of a representative, and their link if it is still open.
func endInvitation(ctx context.Context, queries *db.Queries, id pgtype.UUID) error {
	if err := queries.EndRepresentative(ctx, id); err != nil {
		return err
	}
	return queries.CloseInvitationLink(ctx, id)
}

// findRepresentative finds one of the representatives of this candidate.
func findRepresentative(ctx context.Context, tx pgx.Tx, candidateID pgtype.UUID, text string) (db.ListRepresentativesRow, error) {
	var id pgtype.UUID
	if id.Scan(text) != nil { // not written like an ID
		return db.ListRepresentativesRow{}, errNoSuchRepresentative
	}
	rows, err := db.New(tx).ListRepresentatives(ctx, candidateID)
	if err != nil {
		return db.ListRepresentativesRow{}, err
	}
	for _, row := range rows {
		if row.ID == id {
			return row, nil
		}
	}
	return db.ListRepresentativesRow{}, errNoSuchRepresentative
}

// writeRepresentativeError answers when a candidate's change to their representatives was
// refused or failed.
func writeRepresentativeError(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, accountID pgtype.UUID, err error) {
	var notNow conflict
	switch {
	case errors.As(err, &notNow):
		httpx.WriteError(w, http.StatusConflict, string(notNow))
	case errors.Is(err, errNoSuchRepresentative):
		httpx.WriteError(w, http.StatusNotFound, "Representative not found.")
	case errors.Is(err, errWrongRole):
		httpx.WriteFieldError(w, "role", "Please choose a role.")
	case errors.Is(err, errWrongPermissions):
		httpx.WriteFieldError(w, "permissions", "Please choose from the options.")
	default:
		profiles.WriteChangeError(w, r, pool, accountID, err)
	}
}
