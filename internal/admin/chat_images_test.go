package admin

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	imagesURL = "/api/v1/admin/chat-images"

	imageNotFound = "Image not found."
	unknownImage  = "99999999-9999-4999-8999-999999999999"
)

// newImageAPI is newAPI with Omar, who is a Moderator, and with two images from Ali that wait for
// him. He got the first one a day later than the second.
func newImageAPI(t *testing.T) (a *api, omar, later, earlier string) {
	t.Helper()
	_, bucket := testr2.New(t)
	return newImageAPIWith(t, bucket)
}

func newImageAPIWith(t *testing.T, bucket storage.Bucket) (a *api, omar, later, earlier string) {
	t.Helper()
	a = newAPIWith(t, &api{chatImages: bucket})
	a.addAdmins(t, "omar", "moderator")
	a.exec(t, `WITH people AS (
			INSERT INTO accounts (email, type) VALUES ('ali@example.com', 'candidate'), ('hafsa@example.com', 'candidate') RETURNING id, email
		) INSERT INTO candidates (account_id, first_name, gender, date_of_birth, verification_status, approval_status)
		SELECT id, CASE email WHEN 'ali@example.com' THEN 'Ali' ELSE 'Hafsa' END, 'male', '2000-01-01', 'verified', 'approved' FROM people`)
	a.exec(t, `INSERT INTO chats (candidate_id_1, candidate_id_2) SELECT min(id::text)::uuid, max(id::text)::uuid FROM candidates`)
	add := func(day, status string) string {
		return a.text(t, `WITH message AS (
				INSERT INTO messages (id, chat_id, candidate_id, account_id, created_at)
				SELECT gen_random_uuid(), chats.id, candidates.id, candidates.account_id, $1::text::timestamptz
				FROM chats, candidates WHERE first_name = 'Ali' RETURNING id, created_at
			) INSERT INTO chat_images (message_id, file, status, sent_at)
			SELECT id, gen_random_uuid(), $2, created_at FROM message RETURNING message_id::text`, day+"T10:00:00Z", status)
	}
	add("2026-12-01", "delivered")
	add("2026-12-01", "rejected")
	return a, "Bearer " + a.logIn(t, "omar@example.com"), add("2026-12-03", "in_review"), add("2026-12-02", "in_review")
}

// AC-6
func TestAModeratorSeesOnlyTheImage(t *testing.T) {
	t.Parallel()
	a, omar, later, earlier := newImageAPI(t)

	expectJSON(t, a.call("GET", imagesURL, omar), http.StatusOK, `{"data":[{"id":"`+earlier+`","sentAt":"2026-12-02T10:00:00Z"},`+
		`{"id":"`+later+`","sentAt":"2026-12-03T10:00:00Z"}],"meta":{"page":1,"pageSize":50,"total":2}}`)
	expectJSON(t, a.call("GET", imagesURL+"?page=2", omar), http.StatusOK, `{"data":[],"meta":{"page":2,"pageSize":50,"total":2}}`)
	expectError(t, a.call("GET", imagesURL+"?page=0", omar), http.StatusBadRequest, "page", "Please enter a page number from 1.")

	res := a.call("GET", imagesURL+"/"+later, omar)
	var got map[string]string
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK || len(got) != 3 ||
		got["id"] != later || got["sentAt"] != "2026-12-03T10:00:00Z" ||
		!strings.Contains(got["url"], a.text(t, "SELECT file::text FROM chat_images WHERE message_id = $1", later)) ||
		!strings.Contains(got["url"], "X-Amz-Expires=900&") {
		t.Errorf("expected only the image, got %d %s", res.Code, res.Body)
	}

	expectJSON(t, a.call("POST", imagesURL+"/"+later+"/reject", omar), http.StatusNoContent, "")
	expectJSON(t, a.call("POST", imagesURL+"/"+earlier+"/approve", omar), http.StatusNoContent, "")
	sana := a.logIn(t, "sana@example.com")
	log := a.readLog(t, sana, "?adminId="+a.text(t, "SELECT id::text FROM admin_users WHERE email = 'omar@example.com'"))
	if len(log.Data) != 3 {
		t.Fatalf("expected a view and two decisions, got %+v", log.Data)
	}
	expectEntry(t, log.Data[0], "omar@example.com", "chat_image_approved", earlier, "", "")
	expectEntry(t, log.Data[1], "omar@example.com", "chat_image_rejected", later, "", "")
	expectEntry(t, log.Data[2], "omar@example.com", "chat_image_viewed", later, "", "")
	if log := a.readLog(t, sana, "?action=chat_image_viewed"); len(log.Data) != 1 {
		t.Errorf("expected that the log can be filtered, got %+v", log.Data)
	}
}

func TestOnlyTheFirstDecisionAboutAnImageCounts(t *testing.T) {
	t.Parallel()
	a, omar, image, _ := newImageAPI(t)
	expectJSON(t, a.call("POST", imagesURL+"/"+image+"/reject", omar), http.StatusNoContent, "")
	for _, decision := range []string{"approve", "reject"} {
		expectError(t, a.call("POST", imagesURL+"/"+image+"/"+decision, omar), http.StatusConflict, "", "This was already decided.")
		for _, unknown := range []string{unknownImage, "not-an-id"} {
			expectError(t, a.call("POST", imagesURL+"/"+unknown+"/"+decision, omar), http.StatusNotFound, "", imageNotFound)
		}
	}
	for _, gone := range []string{image, unknownImage, "not-an-id"} {
		expectError(t, a.call("GET", imagesURL+"/"+gone, omar), http.StatusNotFound, "", imageNotFound)
	}
	if got := a.text(t, "SELECT status FROM chat_images WHERE message_id = $1", image); got != "rejected" {
		t.Errorf("expected rejected, got %s", got)
	}
}

func TestOnlyModeratorsAndAboveSeeChatImages(t *testing.T) {
	t.Parallel()
	a, _, image, _ := newImageAPI(t)
	requests := []struct{ method, url string }{
		{"GET", imagesURL}, {"GET", imagesURL + "/" + image}, {"POST", imagesURL + "/" + image + "/approve"}, {"POST", imagesURL + "/" + image + "/reject"},
	}
	for role, allowed := range map[string]bool{
		"super_admin": true, "admin": true, "senior_moderator": true, "moderator": true, "verification_officer": false, "support": false,
	} {
		a.exec(t, "INSERT INTO admin_users (email, role) VALUES ($1 || '@example.com', $1)", role)
		token := "Bearer " + a.logIn(t, role+"@example.com")
		if allowed {
			if res := a.call("GET", imagesURL, token); res.Code != http.StatusOK {
				t.Errorf("%s: expected 200, got %d %s", role, res.Code, res.Body)
			}
			continue
		}
		for _, one := range requests {
			expectError(t, a.call(one.method, one.url, token), http.StatusForbidden, "", "You do not have permission to do this.")
		}
	}
	for _, one := range requests {
		expectError(t, a.call(one.method, one.url, ""), http.StatusUnauthorized, "", logInAgain)
	}
	if got := a.count(t, "SELECT count(*) FROM chat_images WHERE status = 'in_review'"); got != 2 {
		t.Errorf("expected that both images still wait, got %d", got)
	}
}

// Without a record in the audit log, nobody sees or decides anything.
func TestAnImageIsNotShownOrDecidedWithoutARecord(t *testing.T) {
	t.Parallel()
	a, omar, image, _ := newImageAPI(t)
	a.exec(t, "ALTER TABLE audit_log RENAME TO gone")
	expectError(t, a.call("GET", imagesURL+"/"+image, omar), http.StatusInternalServerError, "", somethingWrong)
	expectError(t, a.call("POST", imagesURL+"/"+image+"/approve", omar), http.StatusInternalServerError, "", somethingWrong)
	if got := a.text(t, "SELECT status FROM chat_images WHERE message_id = $1", image); got != "in_review" {
		t.Errorf("expected that it still waits, got %s", got)
	}
}

func TestWithoutFileStorageAChatImageCannotBeOpened(t *testing.T) {
	t.Parallel()
	a, omar, image, _ := newImageAPIWith(t, storage.Bucket{})
	expectError(t, a.call("GET", imagesURL+"/"+image, omar), http.StatusServiceUnavailable, "", "Photos are not available right now. Please try again.")
	if got := a.count(t, "SELECT count(*) FROM audit_log WHERE action = 'chat_image_viewed'"); got != 0 {
		t.Errorf("expected no view in the audit log, got %d", got)
	}
}
