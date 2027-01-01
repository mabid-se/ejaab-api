package admin

import (
	"net/http"
	"slices"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// home answers GET /api/v1/admin/home: how much work waits in each queue. It uses the
// same counts as the queues, so the numbers are the same as there.
func (s service) home(w http.ResponseWriter, r *http.Request, admin db.GetLoggedInAdminRow) {
	// Go idea: nil becomes null in the JSON. It stays for a queue that this admin may not open.
	counts := map[string]any{"identityChecks": nil, "profileReviews": nil, "editReviews": nil, "chatImages": nil}
	allowed := permissionsOf(admin.Role)
	q := db.New(s.Pool)
	if slices.Contains(allowed, reviewIdentity) {
		waiting, err := q.CountIdentityChecks(r.Context())
		if err != nil {
			httpx.WriteServerError(w, "identity checks not counted", err)
			return
		}
		counts["identityChecks"] = waiting
	}
	if slices.Contains(allowed, reviewProfiles) {
		waiting, err := q.CountProfileReviews(r.Context())
		if err != nil {
			httpx.WriteServerError(w, "profile reviews not counted", err)
			return
		}
		counts["profileReviews"], counts["editReviews"] = waiting.Profiles, waiting.Edits
		if counts["chatImages"], err = q.CountWaitingImages(r.Context()); err != nil {
			httpx.WriteServerError(w, "chat images not counted", err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, counts)
}
