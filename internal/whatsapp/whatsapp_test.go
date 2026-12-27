// These tests are in their own package, because internal/profiles imports
// internal/whatsapp, and Go doesn't allow two packages to import each other.
package whatsapp_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/testdb"
	"github.com/mabid-se/ejaab-api/internal/whatsapp"
)

const (
	loginSecret = "fake-secret-that-is-32-characters"
	appSecret   = "fake-app-secret"
	verifyToken = "fake-verify-token"

	startURL   = "/api/v1/profile/phone/verification"
	phoneURL   = "/api/v1/profile/phone"
	webhookURL = "/api/v1/webhooks/whatsapp"

	hafsaPhone = "923001234567" // a made-up number, as Meta writes it: without the +

	notAllowed   = `{"errors":[],"message":"Not allowed.","statusCode":403}`
	notAvailable = `{"errors":[],"message":"WhatsApp verification is not available right now.","statusCode":503}`
)

// working is a service with everything set, and a number that is not the made-up one
// from the code.
var working = whatsapp.Service{Number: "447700900999", AppSecret: appSecret, VerifyToken: verifyToken}

type app struct {
	handler http.Handler
	pool    *pgxpool.Pool
}

func newApp(t *testing.T, wa whatsapp.Service) *app {
	t.Helper()
	pool := testdb.New(t)
	wa.Pool = pool
	login := auth.Service{Pool: pool, Secret: []byte(loginSecret)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/profile/privacy", login.ForUser(profiles.GetPrivacy(pool)))
	mux.HandleFunc("PUT "+phoneURL, login.ForUser(profiles.SetPhone(pool)))
	mux.HandleFunc("DELETE "+phoneURL, login.ForUser(profiles.DeletePhone(pool)))
	mux.HandleFunc("POST "+startURL, login.ForUser(profiles.StartPhoneVerification(pool, wa)))
	mux.HandleFunc("GET "+webhookURL, wa.CheckWebhook)
	mux.HandleFunc("POST "+webhookURL, wa.ReceiveMessage)
	return &app{handler: httpx.Wrap(mux), pool: pool}
}

func (a *app) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// signUp creates an account and returns an access token for it.
func (a *app) signUp(t *testing.T, name, accountType string) string {
	t.Helper()
	var id string
	err := a.pool.QueryRow(t.Context(), "INSERT INTO accounts (email, type, country) VALUES ($1, $2, 'PK') RETURNING id::text",
		name+"@example.com", accountType).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: id, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}).SignedString([]byte(loginSecret))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (a *app) candidate(t *testing.T, name string) string {
	t.Helper()
	token := a.signUp(t, name, "candidate")
	a.exec(t, `INSERT INTO candidates (account_id, gender, date_of_birth)
		SELECT id, 'female', '1998-01-01' FROM accounts WHERE email = $1`, name+"@example.com")
	return token
}

func (a *app) send(method, address, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, address, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

func expect(t *testing.T, res *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if got := strings.TrimSpace(res.Body.String()); res.Code != status || got != body {
		t.Errorf("expected %d %s, got %d %s", status, body, res.Code, got)
	}
}

// savePhone saves a number, given without the +.
func (a *app) savePhone(t *testing.T, token, number, visibility string) {
	t.Helper()
	expect(t, a.send("PUT", phoneURL, token, `{"number":"+`+number+`","visibility":"`+visibility+`"}`), http.StatusNoContent, "")
}

// start asks for a link and returns the message that WhatsApp would show.
func (a *app) start(t *testing.T, token string) string {
	t.Helper()
	res := a.send("POST", startURL, token, "")
	var body struct {
		URL       string
		ExpiresAt time.Time
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || res.Code != http.StatusCreated {
		t.Fatalf("expected 201 with a link, got %d %s", res.Code, res.Body)
	}
	if left := time.Until(body.ExpiresAt); left < 29*time.Minute || left > 31*time.Minute {
		t.Errorf("expected about 30 minutes, got %s", left)
	}
	link, err := url.Parse(body.URL)
	if err != nil {
		t.Fatal(err)
	}
	if link.Scheme != "https" || link.Host != "wa.me" || link.Path != "/447700900999" || strings.Contains(body.URL, "+") {
		t.Errorf("not a WhatsApp link to our number: %s", body.URL)
	}
	message := link.Query().Get("text")
	if !regexp.MustCompile(`^Ejaab code: [A-Z0-9]{8}$`).MatchString(message) {
		t.Errorf("unexpected message %q", message)
	}
	return message
}

// textFrom is one text message, written as Meta sends it.
func textFrom(sender, text string) string {
	return `{"from":"` + sender + `","from_user_id":"PK.1234","id":"wamid.fake","timestamp":"1798300000","type":"text","text":{"body":"` + text + `"}}`
}

// webhookBody is what Meta sends, with these messages in it.
func webhookBody(messages ...string) string {
	return `{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
		"messaging_product":"whatsapp","metadata":{"display_phone_number":"447700900999","phone_number_id":"2"},
		"contacts":[{"profile":{"name":"Hafsa"},"wa_id":"923001234567","user_id":"PK.1234"}],
		"messages":[` + strings.Join(messages, ",") + `]}}]}]}`
}

func sign(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func (a *app) postSigned(body, signature string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", webhookURL, strings.NewReader(body))
	if signature != "" {
		req.Header.Set("X-Hub-Signature-256", signature)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// receive sends a body as Meta does. The answer must always be an empty 200.
func (a *app) receive(t *testing.T, body string) {
	t.Helper()
	expect(t, a.postSigned(body, sign(body, appSecret)), http.StatusOK, "")
}

func (a *app) expectVerified(t *testing.T, token string, want bool) {
	t.Helper()
	res := a.send("GET", "/api/v1/profile/privacy", token, "")
	var body struct{ Phone struct{ Verified *bool } }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || body.Phone.Verified == nil {
		t.Fatalf("no phone in %d %s", res.Code, res.Body)
	}
	if *body.Phone.Verified != want {
		t.Errorf("expected verified %v, got %v", want, *body.Phone.Verified)
	}
}

func TestACandidateVerifiesTheirNumberWithAWhatsAppMessage(t *testing.T) {
	t.Parallel()
	a := newApp(t, working)
	hafsa, sara := a.candidate(t, "hafsa"), a.candidate(t, "sara")
	a.savePhone(t, hafsa, hafsaPhone, "private")
	a.savePhone(t, sara, hafsaPhone, "private") // the same number, for example of a parent

	message := a.start(t, hafsa)
	a.expectVerified(t, hafsa, false) // starting is not enough

	a.receive(t, webhookBody(textFrom(hafsaPhone, message)))
	a.expectVerified(t, hafsa, true)
	a.expectVerified(t, sara, false) // only the candidate who got the code

	a.receive(t, webhookBody(textFrom(hafsaPhone, message))) // Meta sends it twice
	a.expectVerified(t, hafsa, true)
}

func TestAMessageFromAnotherNumberVerifiesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t, working)
	hafsa, ali := a.candidate(t, "hafsa"), a.candidate(t, "ali")
	a.savePhone(t, hafsa, hafsaPhone, "private")
	a.savePhone(t, ali, "923007654321", "private")

	message := a.start(t, hafsa)
	a.receive(t, webhookBody(textFrom("923007654321", message)))
	a.expectVerified(t, hafsa, false)
	a.expectVerified(t, ali, false)

	a.receive(t, webhookBody(textFrom(hafsaPhone, message))) // the code still works for her
	a.expectVerified(t, hafsa, true)
}

func TestAWrongOldOrReplacedCodeVerifiesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t, working)
	hafsa := a.candidate(t, "hafsa")
	a.savePhone(t, hafsa, hafsaPhone, "private")

	replaced := a.start(t, hafsa)
	newest := a.start(t, hafsa)
	for _, text := range []string{replaced, "Ejaab code: AAAAAAAA", "Ejaab code: ", "Salam", newest[:len(newest)-1]} {
		a.receive(t, webhookBody(textFrom(hafsaPhone, text)))
		a.expectVerified(t, hafsa, false)
	}

	a.exec(t, "UPDATE phone_codes SET created_at = created_at - interval '31 minutes'")
	a.receive(t, webhookBody(textFrom(hafsaPhone, newest)))
	a.expectVerified(t, hafsa, false)

	a.exec(t, "UPDATE phone_codes SET created_at = created_at + interval '2 minutes'") // now 29 minutes old
	a.receive(t, webhookBody(textFrom(hafsaPhone, newest)))
	a.expectVerified(t, hafsa, true)
}

func TestAChangedOrRemovedNumberIsNoLongerVerified(t *testing.T) {
	t.Parallel()
	a := newApp(t, working)
	hafsa := a.candidate(t, "hafsa")
	remove := func() { expect(t, a.send("DELETE", phoneURL, hafsa, ""), http.StatusNoContent, "") }
	change := func() { a.savePhone(t, hafsa, "923007654321", "private") }

	for _, leave := range []func(){remove, change} {
		a.savePhone(t, hafsa, hafsaPhone, "private")
		used := a.start(t, hafsa)
		a.savePhone(t, hafsa, hafsaPhone, "open") // the code still works after this
		a.receive(t, webhookBody(textFrom(hafsaPhone, used)))
		a.savePhone(t, hafsa, hafsaPhone, "private")
		a.expectVerified(t, hafsa, true) // only Private or Open changed

		waiting := a.start(t, hafsa)
		leave()
		a.savePhone(t, hafsa, hafsaPhone, "private") // back to the first number
		a.expectVerified(t, hafsa, false)
		for _, old := range []string{used, waiting} {
			a.receive(t, webhookBody(textFrom(hafsaPhone, old)))
			a.expectVerified(t, hafsa, false)
		}
	}
}

func TestAMessageThatIsNotSignedByMetaIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t, working)
	hafsa := a.candidate(t, "hafsa")
	a.savePhone(t, hafsa, hafsaPhone, "private")
	body := webhookBody(textFrom(hafsaPhone, a.start(t, hafsa)))
	good := sign(body, appSecret)

	for _, signature := range []string{
		"", "sha256=", "sha256=zz", strings.TrimPrefix(good, "sha256="), good[:len(good)-2],
		sign(body, "another-secret"), sign(body, ""), sign(body+" ", appSecret),
	} {
		expect(t, a.postSigned(body, signature), http.StatusForbidden, notAllowed)
	}
	a.expectVerified(t, hafsa, false)
}

func TestMessagesWithoutANumberOrOfAnotherKindBreakNothing(t *testing.T) { // not parallel: it reads the log
	var logged bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(before)

	a := newApp(t, working)
	hafsa := a.candidate(t, "hafsa")
	a.savePhone(t, hafsa, hafsaPhone, "private")
	message := a.start(t, hafsa)

	for _, body := range []string{
		`{}`, `[]`, `not JSON`, ``, `null`, webhookBody(),
		`{"entry":[{"changes":[{"field":"messages","value":{"statuses":[{"id":"wamid.fake","status":"read"}]}}]}]}`,
		webhookBody(`{"from":"` + hafsaPhone + `","type":"image","image":{"id":"1"}}`),
	} {
		a.receive(t, body)
	}
	if strings.Contains(logged.String(), "without a phone number") {
		t.Error("only a message without a phone number may be logged as one")
	}

	// Someone with a WhatsApp username: Meta leaves the number out.
	hidden := `{"from_user_id":"PK.1234","type":"text","text":{"body":"` + message + `"}}`
	a.receive(t, webhookBody(hidden))
	a.expectVerified(t, hafsa, false)
	if !strings.Contains(logged.String(), "without a phone number") {
		t.Error("expected a line in the log")
	}

	// Meta can put many messages in one request. The good one still counts.
	a.receive(t, webhookBody(hidden, textFrom("923007654321", "Salam"), textFrom(hafsaPhone, message)))
	a.expectVerified(t, hafsa, true)

	code := strings.TrimPrefix(message, "Ejaab code: ")
	for _, private := range []string{hafsaPhone, "923007654321", code, "Salam", "PK.1234"} {
		if strings.Contains(logged.String(), private) {
			t.Errorf("the log shows %q", private)
		}
	}
}

func TestStartingNeedsANumberAndACandidate(t *testing.T) {
	t.Parallel()
	a := newApp(t, working)

	expect(t, a.send("POST", startURL, a.candidate(t, "hafsa"), ""), http.StatusConflict,
		`{"errors":[],"message":"Please add your phone number first.","statusCode":409}`)
	expect(t, a.send("POST", startURL, a.signUp(t, "omar", "representative"), ""), http.StatusConflict,
		`{"errors":[],"message":"There is no profile yet.","statusCode":409}`)
	if res := a.send("POST", startURL, "", ""); res.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without a login, got %d", res.Code)
	}
}

func TestACandidateCanStartTenTimesIn24Hours(t *testing.T) {
	t.Parallel()
	a := newApp(t, working)
	hafsa, ali := a.candidate(t, "hafsa"), a.candidate(t, "ali")
	a.savePhone(t, hafsa, hafsaPhone, "private")
	a.savePhone(t, ali, "923007654321", "private")

	for range 9 {
		a.start(t, hafsa)
	}
	a.savePhone(t, hafsa, "923001111111", "private") // another number doesn't give new tries
	tenth := a.start(t, hafsa)
	expect(t, a.send("POST", startURL, hafsa, ""), http.StatusTooManyRequests,
		`{"errors":[],"message":"Too many tries today. Please try again tomorrow.","statusCode":429}`)
	a.start(t, ali) // the limit is for each candidate

	a.receive(t, webhookBody(textFrom("923001111111", tenth))) // the refused try didn't cancel this code
	a.expectVerified(t, hafsa, true)

	a.exec(t, "UPDATE phone_codes SET created_at = created_at - interval '24 hours'")
	a.start(t, hafsa)
}

func TestVerificationIsOffUntilItIsSetUp(t *testing.T) {
	t.Parallel()
	for name, wa := range map[string]whatsapp.Service{
		"no app secret":   {Number: "447700900999", VerifyToken: verifyToken},
		"no verify token": {Number: "447700900999", AppSecret: appSecret},
		"made-up number":  {Number: "15555550100", AppSecret: appSecret, VerifyToken: verifyToken},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t, wa)
			hafsa := a.candidate(t, "hafsa")
			a.savePhone(t, hafsa, hafsaPhone, "private") // saving a number still works

			expect(t, a.send("POST", startURL, hafsa, ""), http.StatusServiceUnavailable, notAvailable)

			if wa.AppSecret == "" || wa.VerifyToken == "" {
				// An empty secret must never count as the right one.
				expect(t, a.postSigned(`{}`, sign(`{}`, wa.AppSecret)), http.StatusForbidden, notAllowed)
				expect(t, a.send("GET", webhookURL+"?hub.mode=subscribe&hub.challenge=1&hub.verify_token="+wa.VerifyToken, "", ""),
					http.StatusForbidden, notAllowed)
			}
		})
	}
}

func TestMetaCanCheckTheEndpoint(t *testing.T) {
	t.Parallel()
	a := newApp(t, working)

	// Plain text, so a browser never runs a challenge that looks like a web page.
	res := a.send("GET", webhookURL+"?hub.mode=subscribe&hub.challenge=%3Cb%3E1158201444&hub.verify_token="+verifyToken, "", "")
	expect(t, res, http.StatusOK, "<b>1158201444")
	if got := res.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain") {
		t.Errorf("expected plain text, got %q", got)
	}

	for _, query := range []string{
		"", "?hub.mode=subscribe&hub.challenge=1", "?hub.mode=subscribe&hub.challenge=1&hub.verify_token=wrong",
		"?hub.mode=other&hub.challenge=1&hub.verify_token=" + verifyToken,
	} {
		expect(t, a.send("GET", webhookURL+query, "", ""), http.StatusForbidden, notAllowed)
	}
}

func TestARepresentativeNeverVerifiesThePhoneNumber(t *testing.T) {
	t.Parallel()
	for name, wa := range map[string]whatsapp.Service{
		"set up":     {Number: "15555550123", AppSecret: appSecret, VerifyToken: verifyToken},
		"not set up": {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t, wa)
			farhan := a.signUp(t, "farhan", "representative")
			a.exec(t, `WITH
				father AS (INSERT INTO representatives (account_id, first_name) SELECT id, 'Farhan' FROM accounts RETURNING account_id),
				ali AS (INSERT INTO candidates (first_name, gender, date_of_birth) VALUES ('Ali', 'male', '2001-03-15') RETURNING id)
				INSERT INTO representative_links (candidate_id, account_id, relationship, role, permissions)
				SELECT ali.id, father.account_id, 'father', 'full_manager', '{}' FROM ali, father`)

			expect(t, a.send("POST", startURL, farhan, ""), http.StatusForbidden,
				`{"errors":[],"message":"Only the candidate can change this.","statusCode":403}`)
		})
	}
}
