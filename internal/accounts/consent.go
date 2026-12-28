package accounts

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/config"
	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
)

const maxLinksPerDay = 5

// consentText is what a candidate agrees to. The app shows the same text, which is in
// openapi.yaml at /api/v1/links/accept: change both together. %s becomes the name of
// the representative.
const consentText = "I agree to this profile, and I agree that %s manages it for me."

const (
	errNothingToAgree = conflict("There is no draft that needs consent.")
	errWrongAccount   = conflict("Please log in with the candidate's own account.")
)

var (
	errTooManyLinks = errors.New("too many links in 24 hours")
	errLinkClosed   = errors.New("the link doesn't work any more")
	errNotAgreed    = errors.New("the candidate did not say yes")
)

// CreateConsentLink answers POST /api/v1/representative/consent-link.
func CreateConsentLink(pool *pgxpool.Pool, email notify.Resend) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ Email string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		to := "" // stays empty when the link is only shared from the phone
		if body.Email != "" {
			var ok bool
			if to, ok = auth.CleanEmail(body.Email); !ok {
				httpx.WriteFieldError(w, "email", auth.BadEmail)
				return
			}
		}
		token := rand.Text() + rand.Text() // long and random, so nobody can guess it
		address := config.LinkAddress + token

		var link db.CreateLinkRow
		var candidateID pgtype.UUID
		var representative string
		err := AsRepresentative(r.Context(), pool, accountID, func(queries *db.Queries) error {
			draft, err := lockDraft(r, queries, accountID)
			if errors.Is(err, errNoDraft) || errors.Is(err, errCandidateJoined) {
				return errNothingToAgree
			}
			if err != nil {
				return err
			}
			candidateID = draft.ID
			made, err := queries.CountNewLinks(r.Context(), accountID)
			if err != nil {
				return err
			}
			if made >= maxLinksPerDay {
				return errTooManyLinks
			}
			own, err := queries.GetRepresentative(r.Context(), accountID)
			if err != nil {
				return err
			}
			representative = fullName(pgtype.Text{String: own.FirstName, Valid: true}, own.LastName)
			link, err = queries.CreateLink(r.Context(), db.CreateLinkParams{
				CandidateID: candidateID, TokenHash: auth.HashToken(token),
			})
			return err
		})
		if err != nil {
			writeChangeError(w, err)
			return
		}

		// The link exists now, so the rest also finishes when the phone hangs up.
		ctx := context.WithoutCancel(r.Context())
		if to != "" {
			if err := email.SendConsentLink(ctx, to, representative, address); err != nil {
				slog.Error("consent link not sent", "error", err)
				// Forget this link. The older one still works, and the user can try again.
				if err := db.New(pool).DeleteLink(ctx, link.ID); err != nil {
					slog.Error("unsent consent link not deleted", "error", err)
				}
				httpx.WriteError(w, http.StatusServiceUnavailable, "We could not send the email. Please try again.")
				return
			}
		}
		err = db.New(pool).CloseOlderLinks(ctx, db.CloseOlderLinksParams{CandidateID: candidateID, CreatedAt: link.CreatedAt})
		if err != nil {
			httpx.WriteServerError(w, "older consent links not closed", err)
			return
		}
		httpx.WriteJSON(w, http.StatusCreated, map[string]any{"url": address, "expiresAt": link.ExpiresAt.Time.UTC()})
	}
}

// ViewLink answers POST /api/v1/links/view. It is public: whoever has the link may see
// who sent it. The token is in the body, because addresses end up in logs.
func ViewLink(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Token string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		link, err := lockOpenLink(r.Context(), db.New(pool), body.Token)
		if err != nil {
			writeChangeError(w, err)
			return
		}
		if link.Kind == "representative" {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{
				"kind": link.Kind, "candidateFirstName": link.CandidateFirstName, "role": link.Role,
			})
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"kind": link.Kind, "candidateFirstName": link.CandidateFirstName,
			"representativeName": fullName(link.FirstName, link.LastName), "relationship": link.Relationship,
		})
	}
}

// AcceptLink answers POST /api/v1/links/accept, for both kinds of link.
func AcceptLink(notifier notify.Service) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			Token        string
			Agreed       bool   // for a consent link
			Relationship string // for an invitation
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		var link db.LockOpenLinkRow
		err := pgx.BeginFunc(r.Context(), notifier.Pool, func(tx pgx.Tx) error {
			ctx, queries := r.Context(), db.New(tx)
			accountType, err := queries.LockAccount(ctx, accountID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrAccountDeleted
			}
			if err != nil {
				return err
			}
			link, err = lockOpenLink(ctx, queries, body.Token)
			if err != nil {
				return err
			}
			if link.Kind == "representative" {
				return acceptInvitation(ctx, queries, accountID, accountType.String, body.Relationship, link)
			}
			if !body.Agreed {
				return errNotAgreed
			}
			return acceptConsent(ctx, queries, accountID, accountType.String, link)
		})
		if err != nil {
			writeChangeError(w, err)
			return
		}
		if link.Kind == "representative" {
			notifier.Send(link.CandidateAccountID, notify.RepresentativeWaiting)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// acceptConsent makes the draft the user's own profile, and keeps a record of what they
// agreed to.
func acceptConsent(
	ctx context.Context, queries *db.Queries, accountID pgtype.UUID, accountType string, link db.LockOpenLinkRow,
) error {
	hasDetails, err := queries.HasDetails(ctx, accountID)
	if err != nil {
		return err
	}
	if hasDetails || accountType == "representative" {
		return errWrongAccount
	}
	if err := queries.JoinCandidate(ctx, db.JoinCandidateParams{ID: link.CandidateID, AccountID: accountID}); err != nil {
		return err
	}
	if err := queries.BecomeCandidate(ctx, db.BecomeCandidateParams{ID: accountID, Country: link.Country}); err != nil {
		return err
	}
	err = queries.SaveConsent(ctx, db.SaveConsentParams{
		CandidateID: link.CandidateID, AccountID: accountID,
		RepresentativeID: link.RepresentativeID, Relationship: link.Relationship.String,
		ConsentText: fmt.Sprintf(consentText, fullName(link.FirstName, link.LastName)),
	})
	if err != nil {
		return err
	}
	return queries.UseLink(ctx, link.ID)
}

// DeclineLink answers POST /api/v1/links/decline. It is public, so nobody needs an
// account to say no. A draft is hidden, as when the representative cancels it. An
// invitation is cancelled, as when the candidate removes it.
func DeclineLink(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Token string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		err := pgx.BeginFunc(r.Context(), pool, func(tx pgx.Tx) error {
			queries := db.New(tx)
			link, err := lockOpenLink(r.Context(), queries, body.Token)
			if err != nil {
				return err
			}
			if link.Kind == "representative" {
				return endInvitation(r.Context(), queries, link.RepresentativeLinkID)
			}
			if err := queries.UseLink(r.Context(), link.ID); err != nil {
				return err
			}
			return hideDraft(r.Context(), queries, link.CandidateID)
		})
		if err != nil {
			writeChangeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// lockOpenLink finds a link that still works. The error is the same for every reason
// why it doesn't, so a stranger learns nothing.
func lockOpenLink(ctx context.Context, queries *db.Queries, token string) (db.LockOpenLinkRow, error) {
	link, err := queries.LockOpenLink(ctx, auth.HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return link, errLinkClosed
	}
	return link, err
}

// fullName writes a name as "Farhan Ahmed", or "Farhan" without a surname.
func fullName(first, last pgtype.Text) string {
	if !last.Valid {
		return first.String
	}
	return first.String + " " + last.String
}
