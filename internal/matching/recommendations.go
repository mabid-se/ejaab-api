package matching

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/settings"
)

// The two lists that a viewer gets each day. Nobody is in both.
const (
	recommendedList = "recommended" // both pass each other's Mandatory preferences
	closeList       = "close"       // misses exactly one of the viewer's (DEC-185)
)

// RecommendDaily is a daily job. It gives everyone who can be found a set of people who fit
// them (DEC-100), and their close matches. A failure doesn't stop the other sets, but the job
// then counts as failed. It is safe to repeat: whoever has a set for the day keeps it.
//
// Never log who was recommended to whom.
func RecommendDaily(pool *pgxpool.Pool, now func() time.Time) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		maker, err := newSetMaker(ctx, pool, dayInPakistan(now()))
		if err != nil {
			return err
		}
		made, empty, failed, closeMatches := 0, 0, 0, 0
		var lastErr error
		for _, viewer := range maker.people {
			sizes, err := maker.makeSet(ctx, viewer, recommendedList)
			if ctx.Err() != nil {
				// The time is over, or the server stops, so the others would fail too.
				return fmt.Errorf("stopped after %d sets: %w", made, ctx.Err())
			}
			if err != nil {
				failed++
				lastErr = err
				continue
			}
			if size, isNew := sizes[recommendedList]; isNew {
				made++
				if size == 0 {
					empty++
				}
			}
			if sizes[closeList] > 0 {
				closeMatches++
			}
		}
		slog.Info("recommendations made", "made", made, "empty", empty, "failed", failed, "closeMatches", closeMatches)
		if failed > 0 {
			return fmt.Errorf("%d sets failed, the last one: %w", failed, lastErr)
		}
		return nil
	}
}

// dayInPakistan returns the date in Pakistan, which is always 5 hours ahead of UTC.
func dayInPakistan(now time.Time) time.Time {
	return now.UTC().Add(5 * time.Hour).Truncate(24 * time.Hour)
}

// DayStartInPakistan returns the moment when the current day in Pakistan began.
func DayStartInPakistan(now time.Time) time.Time {
	return dayInPakistan(now).Add(-5 * time.Hour)
}

// setMaker has all that is needed to make the sets of one day.
type setMaker struct {
	pool           *pgxpool.Pool
	people         []matchable // everyone who can be found, the newest profile first
	minimum, limit int
	day            time.Time
}

func newSetMaker(ctx context.Context, pool *pgxpool.Pool, day time.Time) (setMaker, error) {
	maker := setMaker{pool: pool, day: day}
	var err error
	if maker.limit, err = settings.DailyRecommendations(ctx, pool); err != nil {
		return maker, err
	}
	if maker.minimum, err = settings.MinMatchScore(ctx, pool); err != nil {
		return maker, err
	}
	maker.people, err = listDiscoverable(ctx, db.New(pool), nil)
	return maker, err
}

// makeSet saves the lists that the viewer doesn't have yet for this day, and returns their
// sizes. It does nothing if the needed list is there already. An empty list has no rows, so
// it is tried again when it is needed again on the same day.
func (m setMaker) makeSet(ctx context.Context, viewer matchable, needed string) (sizes map[string]int, err error) {
	sizes = map[string]int{}
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		// The job and a request can make the same set at the same moment. The second one
		// waits here, and then finds the set of the first.
		if err := queries.LockViewer(ctx, viewer.ID); err != nil {
			return err
		}
		history, err := queries.ListRecommended(ctx, viewer.ID)
		if err != nil {
			return err
		}
		lastShown := map[pgtype.UUID]time.Time{}
		exists := map[string]bool{}
		for _, row := range history {
			if row.ShownOn.Time.Equal(m.day) {
				exists[row.List] = true
			}
			lastShown[row.CandidateID] = row.ShownOn.Time
		}
		if exists[needed] {
			return nil
		}
		excluded, err := queries.ListExcluded(ctx, viewer.ID)
		if err != nil {
			return err
		}
		chosen := chooseSet(viewer, m.people, excluded, lastShown, m.minimum, m.limit, m.day)
		for _, list := range []string{recommendedList, closeList} {
			if exists[list] {
				continue
			}
			err := queries.SaveRecommendations(ctx, db.SaveRecommendationsParams{
				ViewerID: viewer.ID, List: list, Day: pgtype.Date{Time: m.day, Valid: true}, Ids: chosen[list],
			})
			if err != nil {
				return err
			}
			sizes[list] = len(chosen[list])
		}
		return nil
	})
	return sizes, err
}

// listFor says in which list of the viewer the other person belongs. It is empty for
// neither: whoever the viewer fails, or misses more than one of the viewer's preferences.
func listFor(viewer, other matchable, day time.Time) string {
	misses := checkMandatory(viewer, other, day)
	switch {
	case misses.pass():
		return recommendedList
	case len(misses.first) == 1 && len(misses.second) == 0:
		return closeList
	}
	return ""
}

// chooseSet returns the best people for each list, the first card first. Whoever was never
// shown comes first, then whoever was shown longest ago, then the highest score, then the
// newest profile. People must be in the order of the newest profile.
func chooseSet(viewer matchable, people []matchable, excluded []pgtype.UUID, lastShown map[pgtype.UUID]time.Time, minimum, limit int, day time.Time) map[string][]pgtype.UUID {
	type match struct {
		id    pgtype.UUID
		shown time.Time // the zero time, which is before all others, when never
		score matchScore
	}
	matches := map[string][]match{}
	for _, other := range people {
		if other.Gender == viewer.Gender || slices.Contains(excluded, other.ID) {
			continue
		}
		score := scoreFor(viewer, other, day)
		if !score.reaches(minimum) {
			continue
		}
		if list := listFor(viewer, other, day); list != "" {
			matches[list] = append(matches[list], match{other.ID, lastShown[other.ID], score})
		}
	}
	chosen := map[string][]pgtype.UUID{}
	for list, found := range matches {
		// Go idea: a stable sort keeps the order of people who are equal, here the newest first.
		slices.SortStableFunc(found, func(a, b match) int {
			// All scores of one viewer count the same items, so the halves can be compared.
			return cmp.Or(a.shown.Compare(b.shown), cmp.Compare(b.score.halves, a.score.halves))
		})
		for _, one := range found[:min(limit, len(found))] {
			chosen[list] = append(chosen[list], one.id)
		}
	}
	return chosen
}

// listDiscoverable reads everyone who can be found, the newest profile first, with their
// answers and preferences. With ids, it reads only those people. nil means everyone.
func listDiscoverable(ctx context.Context, queries *db.Queries, ids []pgtype.UUID) ([]matchable, error) {
	candidates, err := queries.ListDiscoverable(ctx, ids)
	if err != nil {
		return nil, err
	}
	return withPreferences(ctx, queries, candidates)
}

// withPreferences adds what these candidates chose from the lists, and their preferences.
func withPreferences(ctx context.Context, queries *db.Queries, candidates []db.Candidate) ([]matchable, error) {
	people, err := withOptions(ctx, queries, candidates)
	if err != nil {
		return nil, err
	}
	preferences, err := queries.ListPreferencesOf(ctx, idsOf(candidates))
	if err != nil {
		return nil, err
	}
	preferencesOf := map[pgtype.UUID][]db.Preference{}
	for _, preference := range preferences {
		preferencesOf[preference.CandidateID] = append(preferencesOf[preference.CandidateID], preference)
	}
	for i := range people {
		people[i].preferences = preferencesOf[people[i].ID]
	}
	return people, nil
}
