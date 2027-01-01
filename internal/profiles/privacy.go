package profiles

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// GetPrivacy answers GET /api/v1/profile/privacy. The settings are not part of
// GET /api/v1/profile, because only the candidate may ever see them.
func GetPrivacy(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		queries := db.New(pool)
		profile, err := queries.GetProfile(r.Context(), accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			WriteNoProfile(w, r, pool, accountID)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "privacy settings not read", err)
			return
		}
		if profile.Candidate.AccountID != accountID {
			WriteChangeError(w, r, pool, accountID, ErrOnlyCandidate)
			return
		}
		chosen, err := queries.ListFieldVisibility(r.Context(), []pgtype.UUID{profile.Candidate.ID})
		if err != nil {
			httpx.WriteServerError(w, "field visibility not read", err)
			return
		}
		foundMatch, err := readFoundMatch(r.Context(), queries, profile.Candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "found match not read", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"whoCanInvite": profile.Candidate.WhoCanInvite,
			"photos": map[string]any{
				"albumVisibility":   profile.Candidate.AlbumVisibility,
				"blurUntilAccepted": profile.Candidate.BlurUntilAccepted,
			},
			"firstNameOnly":     profile.Candidate.FirstNameOnly,
			"fields":            fieldLevels(chosen),
			"phone":             readPhone(profile.Candidate),
			"profileVisibility": profile.Candidate.ProfileVisibility,
			"foundMatch":        foundMatch,
			"chat":              map[string]bool{"readReceipts": profile.Candidate.ReadReceipts, "onlineStatus": profile.Candidate.OnlineStatus},
		})
	}
}

// SetWhoCanInvite answers PUT /api/v1/profile/privacy/invitations.
func SetWhoCanInvite(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ WhoCanInvite string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			// Unlike the answers in a profile, this one can't be empty. The database
			// has the same list.
			if !slices.Contains([]string{"anyone_verified", "meets_mandatory"}, body.WhoCanInvite) {
				return wrongAnswer{"whoCanInvite", optionProblem}
			}
			return db.New(tx).SaveWhoCanInvite(ctx, db.SaveWhoCanInviteParams{
				ID: candidate.ID, WhoCanInvite: body.WhoCanInvite,
			})
		})
	}
}

// visibilityLevels says who can see something, from most to least open. The
// database has the same list.
var visibilityLevels = []string{"verified_users", "accepted_connections", "selected_users", "only_me"}

// SetPhotoPrivacy answers PUT /api/v1/profile/privacy/photos.
func SetPhotoPrivacy(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			AlbumVisibility   string
			BlurUntilAccepted *bool // nil when left out, so photos never lose their blur by accident
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			if !slices.Contains(visibilityLevels, body.AlbumVisibility) {
				return wrongAnswer{"albumVisibility", optionProblem}
			}
			if body.BlurUntilAccepted == nil {
				return wrongAnswer{"blurUntilAccepted", optionProblem}
			}
			// The levels of single photos stay as they are: photoVisibility makes sure
			// that the stricter one counts.
			return db.New(tx).SavePhotoPrivacy(ctx, db.SavePhotoPrivacyParams{
				ID: candidate.ID, AlbumVisibility: body.AlbumVisibility, BlurUntilAccepted: *body.BlurUntilAccepted,
			})
		})
	}
}

// defaultFieldLevels are the fields whose visibility a candidate can choose, with who
// sees them until then (DEC-088). The database has the same list of names. Age, name
// and gender have no choice. acceptPartnerWithChildren is not here because nobody
// else ever sees it.
var defaultFieldLevels = map[string]string{
	"existingChildren": "accepted_connections", // both answers together
	"movement":         "accepted_connections",
	"madhhab":          "accepted_connections",

	"residence":         "verified_users", // country and city together
	"nationalities":     "verified_users",
	"origin":            "verified_users",
	"education":         "verified_users",
	"profession":        "verified_users", // with the job title
	"languages":         "verified_users",
	"height":            "verified_users",
	"aboutMe":           "verified_users",
	"aboutMyFamily":     "verified_users",
	"lookingFor":        "verified_users",
	"practice":          "verified_users",
	"prayer":            "verified_users",
	"hijab":             "verified_users",
	"beard":             "verified_users",
	"halalDiet":         "verified_users",
	"sect":              "verified_users",
	"maritalStatus":     "verified_users",
	"futureChildren":    "verified_users",
	"familyRole":        "verified_users",
	"livingArrangement": "verified_users",
	"relocation":        "verified_users",
	"careerPlan":        "verified_users",
	"partnerCareer":     "verified_users",
	"marriageTimeline":  "verified_users",
	"revert":            "verified_users",
	"smoking":           "verified_users",
}

// fieldLevels returns who sees each field: the candidate's choice, or the default.
func fieldLevels(chosen []db.FieldVisibility) map[string]string {
	levels := maps.Clone(defaultFieldLevels) // a copy, so the defaults never change
	for _, choice := range chosen {
		levels[choice.Field] = choice.Level
	}
	return levels
}

// SetFieldVisibility answers PUT /api/v1/profile/privacy/fields. Fields that are left
// out don't change.
func SetFieldVisibility(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body map[string]string // the level of each field; null arrives as ""
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			choices := db.SaveFieldVisibilityParams{CandidateID: candidate.ID}
			for field, level := range body {
				if defaultFieldLevels[field] == "" || !slices.Contains(visibilityLevels, level) {
					return wrongAnswer{field, optionProblem}
				}
				choices.Fields = append(choices.Fields, field)
				choices.Levels = append(choices.Levels, level)
			}
			return db.New(tx).SaveFieldVisibility(ctx, choices)
		})
	}
}

// SetNamePrivacy answers PUT /api/v1/profile/privacy/name.
func SetNamePrivacy(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			FirstNameOnly *bool // nil when left out, so a surname is never shown by accident
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			if body.FirstNameOnly == nil {
				return wrongAnswer{"firstNameOnly", optionProblem}
			}
			return db.New(tx).SaveNamePrivacy(ctx, db.SaveNamePrivacyParams{
				ID: candidate.ID, FirstNameOnly: *body.FirstNameOnly,
			})
		})
	}
}

// SetChatPrivacy answers PUT /api/v1/profile/privacy/chat (DEC-063). presenceSwitched is called
// when the candidate hides or shows their online status.
func SetChatPrivacy(pool *pgxpool.Pool, presenceSwitched func(ctx context.Context, accountID pgtype.UUID)) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			ReadReceipts, OnlineStatus *bool // nil when left out, so they are never switched by accident
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		switched := false
		err := ChangeProfile(r.Context(), pool, accountID, OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			if body.ReadReceipts == nil {
				return wrongAnswer{"readReceipts", optionProblem}
			}
			if body.OnlineStatus == nil {
				return wrongAnswer{"onlineStatus", optionProblem}
			}
			switched = candidate.OnlineStatus != *body.OnlineStatus
			return db.New(tx).SaveChatPrivacy(ctx, db.SaveChatPrivacyParams{
				ID: candidate.ID, ReadReceipts: *body.ReadReceipts, OnlineStatus: *body.OnlineStatus,
			})
		})
		if err != nil {
			WriteChangeError(w, r, pool, accountID, err)
			return
		}
		if switched {
			presenceSwitched(r.Context(), accountID)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// SetProfileVisibility answers PUT /api/v1/profile/privacy/visibility. It hides the profile
// from everyone new, or shows it again (DEC-061). The view discoverable_candidates reads the
// choice, together with what the moderators decided, so showing a profile never makes it live.
// Either choice also ends "Found my match".
func SetProfileVisibility(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct{ Visibility string }
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			// The database also knows found_match, which has its own endpoint, SetFoundMatch.
			if !slices.Contains([]string{"discoverable", "hidden"}, body.Visibility) {
				return wrongAnswer{"visibility", optionProblem}
			}
			queries := db.New(tx)
			if err := queries.EndFoundMatch(ctx, candidate.ID); err != nil {
				return err
			}
			return queries.SaveProfileVisibility(ctx, db.SaveProfileVisibilityParams{
				ID: candidate.ID, ProfileVisibility: body.Visibility,
			})
		})
	}
}

// SetFoundMatch answers PUT /api/v1/profile/found-match (DEC-059). It hides the profile,
// closes all pending invitations and saves both answers. Sending it again changes the
// answers. Never log who found a match.
func SetFoundMatch(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		var body struct {
			MetOnEjaab   *bool // nil when the candidate doesn't say
			StoryConsent *bool // nil when left out, so a consent never ends by accident
		}
		if !httpx.ReadJSON(w, r, &body) {
			return
		}
		saveSection(w, r, pool, accountID, OnlyCandidate, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
			if body.StoryConsent == nil {
				return wrongAnswer{"storyConsent", optionProblem}
			}
			met := pgtype.Bool{}
			if body.MetOnEjaab != nil {
				met = pgtype.Bool{Bool: *body.MetOnEjaab, Valid: true}
			}
			if *body.StoryConsent && !met.Bool {
				return wrongAnswer{"storyConsent", "This is only possible if you met on Ejaab."}
			}
			queries := db.New(tx)
			err := queries.SaveProfileVisibility(ctx, db.SaveProfileVisibilityParams{
				ID: candidate.ID, ProfileVisibility: "found_match",
			})
			if err != nil {
				return err
			}
			err = queries.SaveFoundMatch(ctx, db.SaveFoundMatchParams{
				CandidateID: candidate.ID, MetOnEjaab: met, StoryConsent: *body.StoryConsent,
			})
			if err != nil {
				return err
			}
			// The candidate is locked, and everything that sends or answers an invitation locks
			// both people first. So nothing can become pending after this.
			return queries.CloseInvitations(ctx, db.CloseInvitationsParams{CandidateID: candidate.ID, AccountID: accountID})
		})
	}
}

// readFoundMatch returns the two answers of a candidate who found a match, or nil.
func readFoundMatch(ctx context.Context, queries *db.Queries, candidateID pgtype.UUID) (any, error) {
	match, err := queries.GetFoundMatch(ctx, candidateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return map[string]any{"metOnEjaab": match.MetOnEjaab, "storyConsent": match.StoryConsent}, err
}
