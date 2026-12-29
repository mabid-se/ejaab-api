package verification

import (
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/testdb"
	"github.com/mabid-se/ejaab-api/internal/testnotify"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	testSecret  = "fake-secret-that-is-32-characters"
	identityURL = "/api/v1/identity"
	documentURL = "/api/v1/identity/document"
	imagesURL   = "/api/v1/identity/images/"

	idCard   = `{"type":"national_id","country":"PK"}`
	passport = `{"type":"passport","country":"PK"}`

	nothing         = `{"document":null,"hasBack":false,"hasFront":false,"hasSelfie":false}`
	onlyIDCard      = `{"document":{"country":"PK","type":"national_id"},"hasBack":false,"hasFront":false,"hasSelfie":false}`
	noProfile       = `{"errors":[],"message":"There is no profile yet.","statusCode":409}`
	noDocument      = `{"errors":[],"message":"Please choose your document first.","statusCode":409}`
	onlyByCandidate = `{"errors":[],"message":"Only the candidate can take the selfie.","statusCode":403}`
	noPermission    = `{"errors":[],"message":"You do not have permission to do this.","statusCode":403}`
	tryAgain        = `{"errors":[],"message":"This is not available right now. Please try again.","statusCode":503}`
	tooMany         = `{"errors":[],"message":"Too many pictures today. Please try again tomorrow.","statusCode":429}`
)

// app is this part of the API with its own database and file storage.
type app struct {
	handler  http.Handler
	pool     *pgxpool.Pool
	r2       *testr2.Fake
	notifier notify.Service
	notices  testnotify.Fake
}

func newApp(t *testing.T) *app {
	t.Helper()
	r2, bucket := testr2.New(t)
	return newAppWith(t, r2, bucket)
}

func newAppWith(t *testing.T, r2 *testr2.Fake, bucket storage.Bucket) *app {
	t.Helper()
	pool := testdb.New(t)
	login := auth.Service{Pool: pool, Secret: []byte(testSecret)}
	notifier, notices := testnotify.New(t, pool)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/identity", login.ForUser(GetIdentity(pool)))
	mux.HandleFunc("PUT /api/v1/identity/document", login.ForUser(SetDocument(notifier, bucket)))
	mux.HandleFunc("PUT /api/v1/identity/images/{kind}", login.ForUser(SetImage(notifier, bucket)))
	mux.HandleFunc("GET /api/v1/representative/identity", login.ForUser(GetOwnIdentity(pool)))
	mux.HandleFunc("PUT /api/v1/representative/identity/document", login.ForUser(SetOwnDocument(pool, bucket)))
	mux.HandleFunc("PUT /api/v1/representative/identity/images/{kind}", login.ForUser(SetOwnImage(pool, bucket)))
	mux.HandleFunc("POST /api/v1/representative/identity/submit", login.ForUser(SubmitOwn(pool)))
	mux.HandleFunc("PUT /api/v1/representative", login.ForUser(accounts.SetRepresentativeName(pool)))
	mux.HandleFunc("PUT /api/v1/account/type", login.ForUser(accounts.SetType(pool)))
	mux.HandleFunc("GET /api/v1/profile/review", login.ForUser(GetReview(pool)))
	mux.HandleFunc("POST /api/v1/profile/submit", login.ForUser(Submit(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/basics", login.ForUser(profiles.SetBasics(notifier)))
	mux.HandleFunc("PUT /api/v1/account/candidate", login.ForUser(accounts.SetCandidate(pool)))
	mux.HandleFunc("DELETE /api/v1/profile/identity-change", login.ForUser(CancelChange(notifier)))
	mux.HandleFunc("DELETE /api/v1/representative/identity-change", login.ForUser(CancelOwnChange(pool)))
	mux.HandleFunc("GET "+verifiedOnlyURL, login.ForUser(Required(pool, verifiedOnly)))
	return &app{handler: httpx.Wrap(mux), pool: pool, r2: r2, notifier: notifier, notices: notices}
}

// query runs SQL that returns one text.
func (a *app) query(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var text string
	if err := a.pool.QueryRow(t.Context(), sql, args...).Scan(&text); err != nil {
		t.Fatal(err)
	}
	return text
}

func (a *app) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// signUp creates an account in Pakistan and returns an access token for it.
func (a *app) signUp(t *testing.T, name, accountType string) string {
	t.Helper()
	id := a.query(t, "INSERT INTO accounts (email, type, country) VALUES ($1, $2, 'PK') RETURNING id::text",
		name+"@example.com", accountType)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   id,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// ali signs up a candidate.
func (a *app) ali(t *testing.T) string {
	t.Helper()
	token := a.signUp(t, "ali", "candidate")
	a.exec(t, `INSERT INTO candidates (account_id, gender, date_of_birth)
		SELECT id, 'male', '2000-01-01' FROM accounts WHERE email = 'ali@example.com'`)
	return token
}

// farhan signs up a representative with a draft for Ali.
func (a *app) farhan(t *testing.T) string {
	t.Helper()
	token := a.signUp(t, "farhan", "representative")
	a.exec(t, `WITH
		father AS (INSERT INTO representatives (account_id, first_name)
			SELECT id, 'Farhan' FROM accounts WHERE email = 'farhan@example.com' RETURNING account_id),
		ali AS (INSERT INTO candidates (first_name, gender, date_of_birth, country)
			VALUES ('Ali', 'male', '2000-01-01', 'PK') RETURNING id)
		INSERT INTO representative_links (candidate_id, account_id, relationship, role, permissions)
		SELECT ali.id, father.account_id, 'father', 'full_manager', ARRAY['edit_profile', 'upload_photos', 'browse', 'shortlist',
			'send_invitations', 'send_messages', 'read_conversations'] FROM ali, father`)
	return token
}

func (a *app) send(method, url, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// save sends something and expects that to work.
func (a *app) save(t *testing.T, url, token, body string) {
	t.Helper()
	expect(t, a.send("PUT", url, token, body), http.StatusNoContent, "")
}

// expect checks the status and the whole body of an answer.
func expect(t *testing.T, res *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if got := strings.TrimSpace(res.Body.String()); res.Code != status || got != body {
		t.Errorf("expected %d %s, got %d %s", status, body, res.Code, got)
	}
}

func expectFieldError(t *testing.T, res *httptest.ResponseRecorder, field, message string) {
	t.Helper()
	expect(t, res, http.StatusBadRequest, `{"errors":[{"field":"`+field+`","message":"`+message+
		`"}],"message":"Please check the details you entered.","statusCode":400}`)
}

// expectIdentity reads what is there. The whole answer is compared, so a link or
// a file name in it would fail the test.
func (a *app) expectIdentity(t *testing.T, token, want string) {
	t.Helper()
	expect(t, a.send("GET", identityURL, token, ""), http.StatusOK, want)
}

// expectStored checks that these images, by their width, are the only files, and
// that the database knows them all.
func (a *app) expectStored(t *testing.T, widths map[string]int) {
	t.Helper()
	files := a.r2.Files()
	if len(files) != len(widths) {
		t.Errorf("expected %d files, got %d", len(widths), len(files))
	}
	for column, width := range widths {
		file := files[a.query(t, "SELECT coalesce("+column+"_file::text, '') FROM identity_files")]
		size, err := jpeg.DecodeConfig(strings.NewReader(file))
		if err != nil || size.Width != width {
			t.Errorf("expected a %s of %d pixels wide, got %d %v", column, width, size.Width, err)
		}
	}
}

func TestACandidateSendsADocumentAndASelfie(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	a.expectIdentity(t, ali, nothing)

	a.save(t, documentURL, ali, idCard)
	a.expectIdentity(t, ali, onlyIDCard)
	a.save(t, imagesURL+"front", ali, testr2.Picture(t, 501, 400))
	a.save(t, imagesURL+"back", ali, testr2.Picture(t, 502, 400))
	a.save(t, imagesURL+"selfie", ali, testr2.Picture(t, 503, 400))

	a.expectIdentity(t, ali, `{"document":{"country":"PK","type":"national_id"},"hasBack":true,"hasFront":true,"hasSelfie":true}`)
	a.expectStored(t, map[string]int{"front": 501, "back": 502, "selfie": 503})
}

func TestNobodyGetsAnImageBack(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	a.save(t, imagesURL+"selfie", ali, testr2.Picture(t, 400, 400))

	expect(t, a.send("GET", imagesURL+"selfie", ali, ""), http.StatusMethodNotAllowed,
		`{"errors":[],"message":"Method not allowed.","statusCode":405}`)
	a.expectIdentity(t, ali, `{"document":null,"hasBack":false,"hasFront":false,"hasSelfie":true}`)
}

func TestANewImageReplacesTheOldOneForGood(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	a.save(t, documentURL, ali, idCard)
	for _, kind := range []string{"front", "back", "selfie"} {
		a.save(t, imagesURL+kind, ali, testr2.Picture(t, 500, 400))
		a.save(t, imagesURL+kind, ali, testr2.Picture(t, 600, 400))
	}
	a.expectStored(t, map[string]int{"front": 600, "back": 600, "selfie": 600})

	a.r2.Refuse("DELETE") // the old file stays, but the new one counts
	a.save(t, imagesURL+"front", ali, testr2.Picture(t, 700, 400))
	a.r2.Refuse("")
	if size, err := jpeg.DecodeConfig(strings.NewReader(a.r2.Files()[a.query(t, "SELECT front_file::text FROM identity_files")])); err != nil || size.Width != 700 {
		t.Errorf("expected the new front, got %d %v", size.Width, err)
	}
}

func TestTwoSelfiesAtTheSameMomentLeaveOneFile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	small := testr2.Picture(t, 400, 400)

	for range 10 { // the requests must overlap, so one try could miss a mistake
		var group sync.WaitGroup
		for range 2 {
			group.Go(func() { a.send("PUT", imagesURL+"selfie", ali, small) })
		}
		group.Wait()
		a.expectStored(t, map[string]int{"selfie": 400})
	}
}

func TestWhichDocumentsAreAccepted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	for _, country := range []string{"AU", "CA", "DK", "GB", "IE", "NZ", "US"} {
		a.save(t, documentURL, ali, `{"type":"driving_licence","country":"`+country+`"}`)
	}
	a.save(t, documentURL, ali, `{"type":"passport","country":"IN"}`)
	a.save(t, documentURL, ali, idCard)

	for _, country := range []string{"PK", "IN", "AE"} {
		expectFieldError(t, a.send("PUT", documentURL, ali, `{"type":"driving_licence","country":"`+country+`"}`),
			"type", "Please use a passport or national ID card.")
	}
	const choose = "Please choose one of the options."
	for _, body := range []string{`{}`, `{"type":"visa","country":"PK"}`, `{"type":null,"country":"PK"}`} {
		expectFieldError(t, a.send("PUT", documentURL, ali, body), "type", choose)
	}
	for _, body := range []string{`{"type":"passport"}`, `{"type":"passport","country":"pk"}`, `{"type":"driving_licence","country":"ZZ"}`} {
		expectFieldError(t, a.send("PUT", documentURL, ali, body), "country", choose)
	}
	a.expectIdentity(t, ali, onlyIDCard)
}

func TestAnImageFollowsTheRulesForPhotos(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	good := testr2.Picture(t, 400, 400)
	const threeMB = 3 * 1024 * 1024

	for name, body := range map[string]string{
		"empty": "", "text": "not a picture", "only half": good[:len(good)/2],
		"too narrow": testr2.Picture(t, 399, 400), "too wide": testr2.Picture(t, 4097, 400),
		"over 3 MB": good + strings.Repeat("x", threeMB+1-len(good)),
	} {
		t.Run(name, func(t *testing.T) {
			expectFieldError(t, a.send("PUT", imagesURL+"selfie", ali, body), "image", "Please take the picture again.")
		})
	}
	a.expectIdentity(t, ali, nothing)
	if n := len(a.r2.Files()); n != 0 {
		t.Errorf("expected no stored files, got %d", n)
	}

	a.save(t, imagesURL+"selfie", ali, testr2.WithHiddenData(good))
	a.expectStored(t, map[string]int{"selfie": 400})
	for _, stored := range a.r2.Files() {
		for _, part := range []string{"Exif", "31.5204", "2026:12:01", "after the end"} {
			if strings.Contains(stored, part) {
				t.Errorf("the stored image still has %q", part)
			}
		}
	}
}

func TestARepresentativeSendsTheDocumentButNotTheSelfie(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	small := testr2.Picture(t, 400, 400)

	a.save(t, documentURL, farhan, idCard)
	a.save(t, imagesURL+"front", farhan, small)
	a.save(t, imagesURL+"back", farhan, small)
	expect(t, a.send("PUT", imagesURL+"selfie", farhan, small), http.StatusForbidden, onlyByCandidate)
	a.expectIdentity(t, farhan, `{"document":{"country":"PK","type":"national_id"},"hasBack":true,"hasFront":true,"hasSelfie":false}`)

	// After Ali joins (M2-19), only he can still take the selfie.
	ali := a.signUp(t, "ali", "candidate")
	a.exec(t, "UPDATE candidates SET account_id = accounts.id FROM accounts WHERE email = 'ali@example.com'")
	expect(t, a.send("PUT", imagesURL+"selfie", farhan, small), http.StatusForbidden, onlyByCandidate)
	a.save(t, imagesURL+"selfie", ali, small)
	a.expectIdentity(t, farhan, `{"document":{"country":"PK","type":"national_id"},"hasBack":true,"hasFront":true,"hasSelfie":true}`)
}

func TestTheDocumentNeedsThePermissionToEditTheProfile(t *testing.T) {
	t.Parallel()
	small := testr2.Picture(t, 400, 400)
	const allow = "UPDATE representative_links SET role = $1, permissions = $2::text::text[]"
	const full = `{"document":{"country":"PK","type":"national_id"},"hasBack":true,"hasFront":true,"hasSelfie":false}`

	for name, c := range map[string]struct{ role, permissions string }{
		"assistant":                    {"assistant", "{browse,shortlist}"},
		"wali":                         {"wali", "{read_conversations}"},
		"full manager without answers": {"full_manager", "{upload_photos,browse,shortlist}"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			farhan := a.farhan(t)
			a.save(t, documentURL, farhan, idCard)
			a.save(t, imagesURL+"front", farhan, small)
			a.save(t, imagesURL+"back", farhan, small)

			a.exec(t, allow, c.role, c.permissions)
			expect(t, a.send("PUT", documentURL, farhan, passport), http.StatusForbidden, noPermission)
			expect(t, a.send("PUT", imagesURL+"front", farhan, small), http.StatusForbidden, noPermission)
			expect(t, a.send("PUT", imagesURL+"back", farhan, small), http.StatusForbidden, noPermission)
			expect(t, a.send("PUT", imagesURL+"selfie", farhan, small), http.StatusForbidden, onlyByCandidate)
			a.expectIdentity(t, farhan, full) // reading is always allowed

			a.exec(t, allow, "assistant", "{edit_profile}")
			a.save(t, documentURL, farhan, passport)
			a.r2.BeforePut = func() { a.exec(t, allow, c.role, c.permissions) } // while the image is stored
			expect(t, a.send("PUT", imagesURL+"front", farhan, small), http.StatusForbidden, noPermission)
			a.expectStored(t, map[string]int{})
		})
	}
}

func TestAnotherDocumentDeletesTheOldImages(t *testing.T) {
	t.Parallel()
	for name, other := range map[string]string{
		"other type":    `{"type":"passport","country":"PK"}`,
		"other country": `{"type":"national_id","country":"AE"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			ali := a.ali(t)
			a.save(t, documentURL, ali, idCard)
			for _, kind := range []string{"front", "back", "selfie"} {
				a.save(t, imagesURL+kind, ali, testr2.Picture(t, 400, 400))
			}

			a.save(t, documentURL, ali, idCard) // the same one changes nothing
			a.expectStored(t, map[string]int{"front": 400, "back": 400, "selfie": 400})

			a.save(t, documentURL, ali, other)
			a.expectStored(t, map[string]int{"selfie": 400})
			if got := a.query(t, "SELECT (front_file IS NULL AND back_file IS NULL)::text FROM identity_files"); got != "true" {
				t.Error("the old front or back is still known")
			}
		})
	}
}

func TestAnImageOfTheOldDocumentIsRefusedWhenTheDocumentChangesMeanwhile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	small := testr2.Picture(t, 400, 400)
	a.save(t, documentURL, ali, idCard)
	a.r2.BeforePut = func() { a.send("PUT", documentURL, ali, passport) }

	expect(t, a.send("PUT", imagesURL+"front", ali, small), http.StatusConflict, noDocument)

	a.expectIdentity(t, ali, `{"document":{"country":"PK","type":"passport"},"hasBack":false,"hasFront":false,"hasSelfie":false}`)
	a.expectStored(t, map[string]int{}) // and its file is deleted again
}

func TestTheDocumentIsChosenBeforeItsImages(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	small := testr2.Picture(t, 400, 400)

	for _, kind := range []string{"front", "back"} {
		expect(t, a.send("PUT", imagesURL+kind, ali, small), http.StatusConflict, noDocument)
	}
	a.save(t, documentURL, ali, passport)
	a.save(t, imagesURL+"front", ali, small)
	expect(t, a.send("PUT", imagesURL+"back", ali, small), http.StatusConflict, noDocument)
	expect(t, a.send("PUT", imagesURL+"passport", ali, small), http.StatusNotFound,
		`{"errors":[],"message":"Not found.","statusCode":404}`)
	a.expectStored(t, map[string]int{"front": 400})
}

func TestWhenTheStorageFailsWhatWasThereStays(t *testing.T) {
	t.Parallel()
	t.Run("R2 refuses", func(t *testing.T) {
		t.Parallel()
		a := newApp(t)
		ali := a.ali(t)
		a.save(t, imagesURL+"selfie", ali, testr2.Picture(t, 500, 400))
		a.r2.Refuse("PUT")
		expect(t, a.send("PUT", imagesURL+"selfie", ali, testr2.Picture(t, 600, 400)), http.StatusServiceUnavailable, tryAgain)
		a.expectStored(t, map[string]int{"selfie": 500})
	})
	t.Run("R2 is not set up", func(t *testing.T) {
		t.Parallel()
		a := newAppWith(t, nil, storage.Bucket{})
		ali := a.ali(t)
		expect(t, a.send("PUT", imagesURL+"selfie", ali, testr2.Picture(t, 400, 400)), http.StatusServiceUnavailable, tryAgain)
		a.save(t, documentURL, ali, idCard)
		a.expectIdentity(t, ali, onlyIDCard)
	})
}

func TestThirtyImagesCanBeSentIn24Hours(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	small := testr2.Picture(t, 400, 400)
	// 28 images yesterday, and 5 that are too long ago to count.
	a.exec(t, `INSERT INTO identity_files (candidate_id, sent_at)
		SELECT id, array_fill(now() - interval '25 hours', ARRAY[5]) || array_fill(now() - interval '23 hours', ARRAY[28])
		FROM candidates`)
	a.save(t, documentURL, ali, idCard)

	a.save(t, imagesURL+"front", ali, small)  // number 29
	a.save(t, imagesURL+"selfie", ali, small) // number 30

	for _, kind := range []string{"front", "selfie"} {
		expect(t, a.send("PUT", imagesURL+kind, ali, small), http.StatusTooManyRequests, tooMany)
	}
	a.save(t, documentURL, ali, passport) // choosing a document doesn't start a new count
	expect(t, a.send("PUT", imagesURL+"front", ali, small), http.StatusTooManyRequests, tooMany)
	a.expectStored(t, map[string]int{"selfie": 400})
}

func TestOnlyALoggedInCandidateOrTheirRepresentativeHasAnIdentity(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.ali(t)
	small := testr2.Picture(t, 400, 400)
	requests := []struct{ method, url, body string }{
		{"GET", identityURL, ""}, {"PUT", documentURL, idCard}, {"PUT", imagesURL + "front", small}, {"PUT", imagesURL + "selfie", small},
	}

	for _, token := range []string{a.signUp(t, "hafsa", "candidate"), a.signUp(t, "omar", "representative")} {
		for _, r := range requests {
			expect(t, a.send(r.method, r.url, token, r.body), http.StatusConflict, noProfile)
		}
	}
	farhan := a.farhan(t)
	a.exec(t, "UPDATE candidates SET deleted_at = now() WHERE account_id IS NULL") // a cancelled draft
	for _, r := range requests {
		expect(t, a.send(r.method, r.url, farhan, r.body), http.StatusConflict, noProfile)
		if res := a.send(r.method, r.url, "", r.body); res.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d %s", res.Code, res.Body)
		}
	}
	a.expectIdentity(t, ali, nothing)
	if n := len(a.r2.Files()); n != 0 {
		t.Errorf("expected no stored files, got %d", n)
	}
}

func TestTheHistorySaysWhoChangedTheIDDocument(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.farhan(t)
	ali := a.signUp(t, "ali", "candidate")
	a.exec(t, "UPDATE candidates SET account_id = accounts.id FROM accounts WHERE email = 'ali@example.com'")
	small := testr2.Picture(t, 400, 400)
	expectHistory := func(want string) {
		t.Helper()
		if got := a.query(t, `SELECT coalesce(string_agg(split_part(email, '@', 1) || ' ' || action || fields::text, ', ' ORDER BY profile_history.created_at), '')
			FROM profile_history JOIN accounts ON accounts.id = account_id`); got != want {
			t.Errorf("expected the history %q, got %q", want, got)
		}
	}

	a.save(t, documentURL, ali, idCard)
	a.notices.Expect(t) // he did it himself
	a.save(t, imagesURL+"front", farhan, small)
	a.notices.Expect(t, "ali@example.com: There is an update to your profile.")
	expectHistory("ali id_document_changed{}, farhan id_document_changed{}")

	a.save(t, documentURL, farhan, idCard)    // the same one
	a.save(t, imagesURL+"selfie", ali, small) // not part of the document
	expect(t, a.send("PUT", imagesURL+"back", farhan, "no picture"), http.StatusBadRequest,
		`{"errors":[{"field":"image","message":"Please take the picture again."}],"message":"Please check the details you entered.","statusCode":400}`)
	expectHistory("ali id_document_changed{}, farhan id_document_changed{}")
}
