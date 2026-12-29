package profiles

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"reflect"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
)

// Change is what the history says about a change: never the old or new answers. An empty
// Change means that nothing changed.
type Change struct {
	Action string   // one of the actions in the database and openapi.yaml
	Fields []string // the answers that changed, if there are any
}

// ChangeAndRecord is ChangeProfile for a change that belongs in the history. The entry is
// saved together with the change. If a representative made it, the candidate is notified,
// at most once an hour. Privacy settings and the phone number don't use this, because
// representatives read the history too.
func ChangeAndRecord(
	ctx context.Context, notifier notify.Service, accountID pgtype.UUID, permission string,
	save func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (Change, error),
) error {
	var notified pgtype.UUID // stays empty when nobody must hear about it
	err := ChangeProfile(ctx, notifier.Pool, accountID, permission, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error {
		change, err := save(ctx, tx, candidate)
		if err != nil || change.Action == "" {
			return err
		}
		queries := db.New(tx)
		if err := addHistory(ctx, queries, candidate.ID, accountID, change); err != nil {
			return err
		}
		if !candidate.AccountID.Valid || candidate.AccountID == accountID { // a draft, or their own change
			return nil
		}
		started, err := queries.StartChangeNotice(ctx, candidate.ID)
		if started > 0 {
			notified = candidate.AccountID
		}
		return err
	})
	if err == nil && notified.Valid {
		notifier.Send(notified, notify.ProfileChanged)
	}
	return err
}

func addHistory(ctx context.Context, queries *db.Queries, candidateID, accountID pgtype.UUID, change Change) error {
	if change.Fields == nil {
		change.Fields = []string{} // nil would be saved as NULL, which the column refuses
	}
	return queries.AddHistory(ctx, db.AddHistoryParams{
		CandidateID: candidateID, AccountID: accountID, Action: change.Action, Fields: change.Fields,
	})
}

// saveChange is saveSection for a change that belongs in the history.
func saveChange(
	w http.ResponseWriter, r *http.Request, notifier notify.Service, accountID pgtype.UUID, permission string,
	save func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (Change, error),
) {
	if err := ChangeAndRecord(r.Context(), notifier, accountID, permission, save); err != nil {
		WriteChangeError(w, r, notifier.Pool, accountID, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// saveAnswers saves a section of the profile and answers 204, or says what is wrong. The
// save function checks the answers and writes them. saveAnswers itself finds out which
// ones are different.
func saveAnswers(
	w http.ResponseWriter, r *http.Request, notifier notify.Service, accountID pgtype.UUID,
	save func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error,
) {
	saveConfirmedAnswers(w, r, notifier, accountID, false, save)
}

// saveConfirmedAnswers is saveAnswers for a section with an answer that an officer checks.
// confirmed says whether the user saw the warning about that.
func saveConfirmedAnswers(
	w http.ResponseWriter, r *http.Request, notifier notify.Service, accountID pgtype.UUID, confirmed bool,
	save func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) error,
) {
	saveChange(w, r, notifier, accountID, EditProfile, func(ctx context.Context, tx pgx.Tx, candidate db.Candidate) (Change, error) {
		return changedAnswers(ctx, db.New(tx), accountID, candidate, confirmed, func() error { return save(ctx, tx, candidate) })
	})
}

// RecordCorrection runs a correction of the gender or date of birth, which are not in a
// section, and adds it to the history. The first time there is no profile yet, so there
// is nothing to correct, and correct gets an empty candidate.
func RecordCorrection(
	ctx context.Context, queries *db.Queries, accountID pgtype.UUID, confirmed bool, correct func(candidate db.Candidate) error,
) error {
	candidate, err := lockCandidate(ctx, queries, accountID)
	if errors.Is(err, ErrNoProfile) {
		return correct(candidate)
	}
	if err != nil {
		return err
	}
	change, err := changedAnswers(ctx, queries, accountID, candidate, confirmed, func() error { return correct(candidate) })
	if err != nil || change.Action == "" {
		return err
	}
	return addHistory(ctx, queries, candidate.ID, accountID, change)
}

// checkedAnswers are the ones that an officer compares with the ID document.
var checkedAnswers = []string{"firstName", "lastName", "gender", "dateOfBirth"}

// changedAnswers runs save and compares the answers before and after it. A new answer that
// waits for an officer counts as changed. If one of them is being checked now, it returns
// ErrInReview, and if the user must confirm it first, ErrIdentityNotConfirmed. After an
// error, nothing may be saved.
func changedAnswers(
	ctx context.Context, queries *db.Queries, accountID pgtype.UUID, candidate db.Candidate, confirmed bool, save func() error,
) (Change, error) {
	before, err := allAnswers(ctx, queries, candidate)
	if err != nil {
		return Change{}, err
	}
	if err := save(); err != nil {
		return Change{}, err
	}
	candidate, err = lockCandidate(ctx, queries, accountID)
	if err != nil {
		return Change{}, err
	}
	after, err := allAnswers(ctx, queries, candidate)
	if err != nil {
		return Change{}, err
	}
	var fields []string
	for _, field := range slices.Sorted(maps.Keys(after)) {
		if !reflect.DeepEqual(before[field], after[field]) {
			fields = append(fields, field)
		}
	}
	if fields == nil {
		return Change{}, nil
	}
	if slices.ContainsFunc(fields, func(field string) bool { return slices.Contains(checkedAnswers, field) }) {
		inReview, err := queries.HasPendingCheck(ctx, db.HasPendingCheckParams{CandidateID: candidate.ID})
		if err != nil {
			return Change{}, err
		}
		if inReview {
			return Change{}, ErrInReview
		}
		if WasVerified(candidate.VerificationStatus) && !confirmed {
			return Change{}, ErrIdentityNotConfirmed
		}
	}
	return Change{"profile_changed", fields}, nil
}

// allAnswers returns every answer in a profile, with the names that the apps know from
// GET /api/v1/profile. A name, gender or date of birth that waits replaces the live one.
func allAnswers(ctx context.Context, queries *db.Queries, candidate db.Candidate) (map[string]any, error) {
	candidate, err := withChange(ctx, queries, candidate)
	if err != nil {
		return nil, err
	}
	languages, err := queries.ListCandidateLanguages(ctx, candidate.ID)
	if err != nil {
		return nil, err
	}
	answers := map[string]any{
		"firstName": candidate.FirstName, "lastName": candidate.LastName,
		"gender": candidate.Gender, "dateOfBirth": candidate.DateOfBirth,
		"nationalities": candidate.Nationalities, "origin": candidate.Origin,
		"country": candidate.Country, "city": candidate.CityID,
		"educationLevel": candidate.EducationLevelID, "fieldOfStudy": candidate.FieldOfStudyID,
		"profession": candidate.ProfessionID, "jobTitle": candidate.JobTitle,
		"languages": languages, "heightCm": candidate.HeightCm,
	}
	for _, section := range []map[string]any{
		readTexts(candidate), readReligion(candidate), readMaritalStatusAndChildren(candidate),
		readFamilyAndRelocation(candidate), readCareerAndLifestyle(candidate),
	} {
		maps.Copy(answers, section)
	}
	return answers, nil
}

const historyPageSize = 50

// GetHistory answers GET /api/v1/profile/history. The candidate and everyone who has
// access see all of it, also what removed representatives did.
func GetHistory(pool *pgxpool.Pool) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		page, ok := httpx.ReadPage(w, r)
		if !ok {
			return
		}
		queries := db.New(pool)
		profile, err := queries.GetProfile(r.Context(), accountID)
		if errors.Is(err, pgx.ErrNoRows) {
			WriteNoProfile(w, r, pool, accountID)
			return
		}
		if err != nil {
			httpx.WriteServerError(w, "profile not read", err)
			return
		}
		total, err := queries.CountHistory(r.Context(), profile.Candidate.ID)
		if err != nil {
			httpx.WriteServerError(w, "history not counted", err)
			return
		}
		rows, err := queries.ListHistory(r.Context(), db.ListHistoryParams{
			CandidateID: profile.Candidate.ID, PageSize: historyPageSize, Skip: (page - 1) * historyPageSize,
		})
		if err != nil {
			httpx.WriteServerError(w, "history not read", err)
			return
		}
		list := []map[string]any{} // not nil, so the apps never receive null
		for _, row := range rows {
			list = append(list, map[string]any{
				"at": row.CreatedAt.Time.UTC(), "by": map[string]any{"name": row.Name, "isCandidate": row.IsCandidate},
				"action": row.Action, "fields": row.Fields,
			})
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"data": list, "meta": map[string]int64{"page": page, "pageSize": historyPageSize, "total": total},
		})
	}
}
