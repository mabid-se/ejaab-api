package matching

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
)

// ListRecommendations answers GET /api/v1/recommendations: the set of today, each card with
// its explanation. Never log who was recommended to whom.
func ListRecommendations(pool *pgxpool.Pool, bucket storage.Bucket, now func() time.Time) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return listToday(pool, bucket, now, recommendedList)
}

// ListCloseMatches answers GET /api/v1/close-matches: people who miss exactly one of the
// viewer's own Mandatory preferences (DEC-185). Never log which one.
func ListCloseMatches(pool *pgxpool.Pool, bucket storage.Bucket, now func() time.Time) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return listToday(pool, bucket, now, closeList)
}

// listToday answers with one of the two lists of today.
func listToday(pool *pgxpool.Pool, bucket storage.Bucket, now func() time.Time, list string) func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
	return func(w http.ResponseWriter, r *http.Request, accountID pgtype.UUID) {
		candidate, ok := readVerified(w, r, pool, accountID, profiles.Browse)
		if !ok {
			return
		}
		today := now()
		queries := db.New(pool)
		self, err := listDiscoverable(r.Context(), queries, []pgtype.UUID{candidate.ID})
		if err != nil {
			httpx.WriteServerError(w, "recommendations not read", err)
			return
		}
		cards := []map[string]any{} // not nil, so the apps never receive null
		// Whoever can't be found themselves gets no recommendations.
		if len(self) > 0 {
			fitting, err := readSet(r.Context(), pool, self[0], list, dayInPakistan(today))
			if err != nil {
				httpx.WriteServerError(w, "recommendations not read", err)
				return
			}
			if cards, err = explainedCards(r.Context(), queries, bucket, self[0], fitting, today.UTC()); err != nil {
				writeReadError(w, err)
				return
			}
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"data": cards, "profileNotLive": len(self) == 0,
			// Always one page: a set has at most 20 people.
			"meta": map[string]int{"page": 1, "pageSize": 20, "total": len(cards)},
		})
	}
}

// readSet returns one list of the viewer for this day, in order, and makes it first if there
// is none. A lot can change after a set was made, so whoever can't be found by the viewer any
// more, or no longer belongs in this list, is left out.
func readSet(ctx context.Context, pool *pgxpool.Pool, viewer matchable, list string, day time.Time) ([]matchable, error) {
	if list == closeList && !slices.ContainsFunc(viewer.preferences, func(p db.Preference) bool { return p.Level == "mandatory" }) {
		return nil, nil // nothing can be missed, so don't compare everyone for it
	}
	queries := db.New(pool)
	set := db.ListSetParams{ViewerID: viewer.ID, List: list, ShownOn: pgtype.Date{Time: day, Valid: true}}
	ids, err := queries.ListSet(ctx, set)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		maker, err := newSetMaker(ctx, pool, day)
		if err != nil {
			return nil, err
		}
		if _, err := maker.makeSet(ctx, viewer, list); err != nil {
			return nil, err
		}
		if ids, err = queries.ListSet(ctx, set); err != nil {
			return nil, err
		}
	}
	if len(ids) == 0 { // nobody fits. Without IDs, listDiscoverable would read everyone
		return nil, nil
	}
	people, err := listDiscoverable(ctx, queries, ids)
	if err != nil {
		return nil, err
	}
	excluded, err := queries.ListExcluded(ctx, viewer.ID)
	if err != nil {
		return nil, err
	}
	people = slices.DeleteFunc(people, func(other matchable) bool {
		return slices.Contains(excluded, other.ID) || listFor(viewer, other, day) != list
	})
	slices.SortFunc(people, func(a, b matchable) int { // back in the order of the set
		return slices.Index(ids, a.ID) - slices.Index(ids, b.ID)
	})
	return people, nil
}

// explainedCards returns a card with an explanation for each of these people, in the same
// order. The card of a close match also says what is missed.
func explainedCards(ctx context.Context, queries *db.Queries, bucket storage.Bucket, viewer matchable, others []matchable, today time.Time) ([]map[string]any, error) {
	var ids []pgtype.UUID
	for _, other := range others {
		ids = append(ids, other.ID)
	}
	// The same people again, now without what the viewer may not see.
	people, err := listPeople(ctx, queries, viewer.ID, ids)
	if err != nil {
		return nil, err
	}
	cards, err := cardsOf(ctx, bucket, people)
	if err != nil {
		return nil, err
	}
	names, err := readOptionNames(ctx, queries, viewer, others)
	if err != nil {
		return nil, err
	}
	for i := range cards {
		explained := explain(viewer, people[i], others[i].options, names, today)
		cards[i]["explanation"] = explained
		// The same day as in readSet, or the two could disagree about an age.
		if missed := missedMandatory(viewer, others[i], dayInPakistan(today)); len(missed) == 1 {
			cards[i]["missed"] = missedIn(explained, missed[0])
		}
	}
	return cards, nil
}

// readOptionNames returns the name of every option that the viewer prefers or the others
// chose, by ID.
func readOptionNames(ctx context.Context, queries *db.Queries, viewer matchable, others []matchable) (map[string]string, error) {
	var texts []string
	for _, preference := range viewer.preferences {
		texts = append(texts, preference.AcceptedValues...)
	}
	for _, other := range others {
		for _, options := range other.options {
			texts = append(texts, options...)
		}
	}
	var ids []pgtype.UUID
	for _, text := range texts {
		var id pgtype.UUID
		if id.Scan(text) == nil { // otherwise it is an answer or a country code
			ids = append(ids, id)
		}
	}
	options, err := queries.ListOptionNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, option := range options {
		names[option.ID.String()] = option.Name
	}
	return names, nil
}
