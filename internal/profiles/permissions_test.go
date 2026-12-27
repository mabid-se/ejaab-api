package profiles

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	noPermission = `{"errors":[],"message":"You do not have permission to do this.","statusCode":403}`

	everyPermission = "{edit_profile,upload_photos,browse,shortlist,send_invitations,send_messages,read_conversations}"
)

// allow sets what every representative may do. internal/accounts tests how a candidate
// does that.
func (a *app) allow(t *testing.T, role, permissions string) {
	t.Helper()
	a.exec(t, "UPDATE representative_links SET role = $1, permissions = $2::text::text[]", role, permissions)
}

func TestEveryProfileEndpointChecksThePermission(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		role, permissions string
		edit, upload      bool
	}{
		"full manager":                {"full_manager", everyPermission, true, true},
		"assistant":                   {"assistant", "{browse,shortlist}", false, false},
		"wali":                        {"wali", "{read_conversations}", false, false},
		"full manager without photos": {"full_manager", "{edit_profile,browse}", true, false},
		"full manager without answers": {"full_manager",
			"{upload_photos,browse,shortlist,send_invitations,send_messages,read_conversations}", false, true},
		"assistant with photos": {"assistant", "{upload_photos}", false, true},
		"no permissions":        {"assistant", "{}", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			farhan := a.representative(t, "farhan")
			ali := a.signUp(t, "ali", "candidate")
			a.exec(t, "UPDATE candidates SET account_id = accounts.id FROM accounts WHERE email = 'ali@example.com'")
			first, second := a.addPhoto(t, ali), a.addPhoto(t, ali)
			a.allow(t, c.role, c.permissions)

			// Everyone who has access can read, and only Ali opens and changes his privacy.
			for _, url := range []string{"/api/v1/profile", preferencesURL, photosURL} {
				if res := a.send("GET", url, farhan, ""); res.Code != http.StatusOK {
					t.Errorf("GET %s: expected 200, got %d %s", url, res.Code, res.Body)
				}
			}
			expect(t, a.send("GET", privacyURL, farhan, ""), http.StatusForbidden, onlyCandidateMessage)
			expect(t, a.send("PUT", visibilityURL(first.ID), farhan, `{"visibility":"only_me"}`), http.StatusForbidden, onlyCandidateMessage)
			for _, change := range changes {
				expect(t, a.send(change.method, change.url, farhan, change.body), http.StatusForbidden, onlyCandidateMessage)
			}

			// Each change works for Ali. For Farhan it needs the permission.
			for _, change := range []struct {
				method, url, body string
				status            int
				allowed           bool
			}{
				{"PUT", basicsURL, basics(a.city(t, "Lahore"), nil), 204, c.edit},
				{"PUT", workURL, `{"jobTitle":"Engineer"}`, 204, c.edit},
				{"PUT", languagesURL, `{"heightCm":180,"languages":[]}`, 204, c.edit},
				{"PUT", textsURL, `{"aboutMe":"I like books."}`, 204, c.edit},
				{"PUT", religionURL, `{"sect":"sunni"}`, 204, c.edit},
				{"PUT", maritalURL, `{"maritalStatus":"never_married"}`, 204, c.edit},
				{"PUT", familyURL, `{"relocationCountries":[]}`, 204, c.edit},
				{"PUT", careerURL, `{"smoking":"never"}`, 204, c.edit},
				{"PUT", preferencesURL + "/age", `{"min":25}`, 204, c.edit},
				{"DELETE", preferencesURL + "/age", "", 204, c.edit},
				{"PUT", photosURL + "/order", ids(second.ID, first.ID), 204, c.upload},
				{"POST", photosURL, testr2.Picture(t, 400, 400), 201, c.upload},
				{"DELETE", photosURL + "/" + first.ID, "", 204, c.upload},
				{"DELETE", photosURL + "/" + second.ID, "", 204, c.upload},
			} {
				files, before := len(a.r2.Files()), a.query(t, everything)
				res := a.send(change.method, change.url, farhan, change.body)
				if change.allowed {
					if res.Code != change.status {
						t.Errorf("%s %s: expected %d, got %d %s", change.method, change.url, change.status, res.Code, res.Body)
					}
					continue
				}
				expect(t, res, http.StatusForbidden, noPermission)
				if a.query(t, everything) != before || len(a.r2.Files()) != files {
					t.Errorf("%s %s was refused but changed something", change.method, change.url)
				}
				if res := a.send(change.method, change.url, ali, change.body); res.Code != change.status {
					t.Errorf("%s %s by the candidate: expected %d, got %d %s", change.method, change.url, change.status, res.Code, res.Body)
				}
			}
		})
	}
}

// everything reads all that a representative could change, as one text.
const everything = `SELECT concat((SELECT string_agg(candidates::text, ';') FROM candidates),
	(SELECT string_agg(preferences::text, ';') FROM preferences), (SELECT string_agg(photos::text, ';') FROM photos))`

func TestAPermissionThatIsSwitchedOffCountsAtOnce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change string
		status int
		want   string
	}{
		"permission": {"UPDATE representative_links SET permissions = '{browse}'", http.StatusForbidden, noPermission},
		"access":     {"UPDATE representative_links SET status = 'ended', ended_at = now()", http.StatusConflict, noProfile},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			farhan := a.representative(t, "farhan")

			// Ali's change is not finished yet when Farhan's request arrives, so it waits.
			tx, err := a.pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(t.Context())
			for _, sql := range []string{"SELECT FROM candidates FOR UPDATE", c.change} {
				if _, err := tx.Exec(t.Context(), sql); err != nil {
					t.Fatal(err)
				}
			}
			answer := make(chan *httptest.ResponseRecorder)
			go func() { answer <- a.send("PUT", textsURL, farhan, `{"aboutMe":"I like books."}`) }()
			const isWaiting = "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))::text"
			for tries := 0; a.query(t, isWaiting, int32(tx.Conn().PgConn().PID())) != "true"; tries++ {
				if tries == 500 {
					t.Fatal("the request never waited")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}

			expect(t, <-answer, c.status, c.want)
			if text := a.query(t, "SELECT coalesce(about_me, '') FROM candidates"); text != "" {
				t.Errorf("expected no text, got %q", text)
			}
		})
	}
}

func TestAPhotoIsRefusedWhenThePermissionIsSwitchedOffMeanwhile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan")
	a.r2.BeforePut = func() { a.allow(t, "assistant", "{browse}") }

	expect(t, a.send("POST", photosURL, farhan, testr2.Picture(t, 400, 400)), http.StatusForbidden, noPermission)

	a.expectPhotos(t, farhan)
	if n := len(a.r2.Files()); n != 0 {
		t.Errorf("expected no stored files, got %d", n)
	}
}
