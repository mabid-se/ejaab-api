// These tests are in their own package, activity_test, because they use auth,
// and auth uses activity. Go doesn't allow two packages to import each other.
package activity_test

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/activity"
	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/testdb"
)

const (
	testSecret = "fake-secret-that-is-32-characters"
	phone      = "Ejaab/1.0.0 (Android 15; Pixel 8)"
	guest      = "5b0c8a52-0f1e-4c39-9d3a-6a1f0e7b2c11"
)

// app is the events endpoint with its own database.
type app struct {
	handler http.Handler
	pool    *pgxpool.Pool
}

// newApp uses the tiny location file, which only knows 203.0.113.0 to .255.
func newApp(t *testing.T) *app {
	t.Helper()
	return newAppWith(t, activity.OpenPlaces(locationFile(t)))
}

func newAppWith(t *testing.T, places *activity.Places) *app {
	t.Helper()
	pool := testdb.New(t)
	login := auth.Service{Pool: pool, Secret: []byte(testSecret)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/events", login.ForUserOrGuest(activity.Record(pool, places)))
	return &app{handler: httpx.Wrap(mux), pool: pool}
}

// signUp creates an account with an answer about analytics (true, false or nil
// for no answer) and returns its ID and an access token.
func (a *app) signUp(t *testing.T, email string, allowed any) (id, token string) {
	t.Helper()
	err := a.pool.QueryRow(t.Context(), `
		INSERT INTO accounts (email, analytics_consent, analytics_consent_at)
		VALUES ($1, $2::boolean, CASE WHEN $2::boolean IS NOT NULL THEN now() END) RETURNING id::text`,
		email, allowed).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id, tokenFor(t, id, time.Now().Add(time.Minute))
}

func tokenFor(t *testing.T, accountID string, expires time.Time) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: accountID, ExpiresAt: jwt.NewNumericDate(expires),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// send sends events from an internet address. An empty token sends no header.
func (a *app) send(ip, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/v1/events", strings.NewReader(body))
	req.RemoteAddr = ip + ":5000"
	req.Header.Set("User-Agent", phone)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// record sends events and expects them to be received.
func (a *app) record(t *testing.T, ip, token, body string) {
	t.Helper()
	if res := a.send(ip, token, body); res.Code != http.StatusNoContent || res.Body.Len() != 0 {
		t.Fatalf("expected 204 and no body, got %d %s", res.Code, res.Body)
	}
}

func (a *app) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// row is one saved entry, with "" for an empty value.
type row struct {
	Account, Guest, Name, Kind, Detail string
	Count                              int
	Device, Country, City, ShortIP     string
}

// saved returns every entry, sorted by name, detail and time.
func (a *app) saved(t *testing.T) []row {
	t.Helper()
	rows, err := a.pool.Query(t.Context(), `
		SELECT coalesce(account_id::text, ''), coalesce(guest_id::text, ''), name, kind, coalesce(detail, ''),
		       count, coalesce(device, ''), coalesce(country, ''), coalesce(city, ''), short_ip
		FROM activity_events ORDER BY name, detail, created_at`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (a *app) expectSaved(t *testing.T, want ...row) {
	t.Helper()
	got := a.saved(t)
	if len(got) != len(want) {
		t.Fatalf("expected %d entries, got %+v", len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d:\nexpected %+v\ngot      %+v", i, want[i], got[i])
		}
	}
}

// awayFromTheHour waits if a new clock hour starts within seconds, because a test
// that counts would then see two entries.
func awayFromTheHour() {
	now := time.Now()
	if next := now.Truncate(time.Hour).Add(time.Hour); next.Sub(now) < 10*time.Second {
		time.Sleep(next.Sub(now) + time.Second)
	}
}

// locationFile writes a location file in the real format (MaxMind DB). It puts
// 203.0.113.0 to 203.0.113.255 in Lahore and knows no other address.
func locationFile(t *testing.T) string {
	t.Helper()
	// The file starts with a tree. Each step reads one bit of the address and has
	// two 3-byte numbers: where to go for 0 and for 1. The number "steps" means
	// "not found", and steps+16 is the first record after the tree.
	address := append(make([]byte, 12), 203, 0, 113) // an IPv4 address inside IPv6
	steps := len(address) * 8
	var file []byte
	for i := range steps {
		next := [2]int{steps, steps}
		bit := address[i/8] >> (7 - i%8) & 1
		next[bit] = i + 1
		if i == steps-1 {
			next[bit] = steps + 16
		}
		for _, n := range next {
			file = append(file, byte(n>>16), byte(n>>8), byte(n))
		}
	}
	file = append(file, make([]byte, 16)...)

	text := func(s string) string { return string(rune(0x40|len(s))) + s }
	object := func(pairs ...string) string {
		return string([]byte{byte(0xE0 | len(pairs)/2)}) + strings.Join(pairs, "")
	}
	number := func(n uint16) string { return string(binary.BigEndian.AppendUint16([]byte{0xA2}, n)) }

	file = append(file, object(
		text("city"), object(text("names"), object(text("en"), text("Lahore"))),
		text("country"), object(text("iso_code"), text("PK")),
	)...)
	file = append(file, "\xAB\xCD\xEFMaxMind.com"...)
	file = append(file, object(
		text("node_count"), number(uint16(steps)),
		text("record_size"), number(24),
		text("ip_version"), number(6),
		text("binary_format_major_version"), number(2),
		text("binary_format_minor_version"), number(0),
		text("database_type"), text("Test"),
	)...)

	path := filepath.Join(t.TempDir(), "places.mmdb")
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEventsOfAUserWhoAgreedAreSaved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id, token := a.signUp(t, "hafsa@example.com", true)

	a.record(t, "203.0.113.77", token, `{"events":[
		{"name":"screen_viewed","detail":"home"},
		{"name":"action_done","detail":"choose-country"},
		{"name":"app_opened"}]}`)

	entry := row{Account: id, Kind: "usage", Count: 1, Device: phone, Country: "PK", City: "Lahore", ShortIP: "203.0.113.0"}
	action, opened, viewed := entry, entry, entry
	action.Name, action.Detail = "action_done", "choose-country"
	opened.Name = "app_opened"
	viewed.Name, viewed.Detail = "screen_viewed", "home"
	a.expectSaved(t, action, opened, viewed)

	var old bool
	err := a.pool.QueryRow(t.Context(), "SELECT bool_or(created_at < now() - interval '1 minute') FROM activity_events").Scan(&old)
	if err != nil || old {
		t.Errorf("expected the current time, got old=%v %v", old, err)
	}
}

const home = `{"events":[{"name":"screen_viewed","detail":"home"}]}`

func TestTheSameScreenInOneHourIsOneEntryWithACount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id, token := a.signUp(t, "hafsa@example.com", true)
	awayFromTheHour()

	// The first view is moved to the start of this hour, and the others come from
	// somewhere else. The entry keeps the first time, device and location.
	a.record(t, "203.0.113.77", token, home)
	a.exec(t, "UPDATE activity_events SET created_at = date_trunc('hour', now())")
	a.record(t, "192.0.2.1", token, home)
	a.record(t, "192.0.2.1", token, `{"events":[
		{"name":"screen_viewed","detail":"home"},{"name":"screen_viewed","detail":"home"},{"name":"screen_viewed","detail":"home"}]}`)
	first := row{Account: id, Name: "screen_viewed", Kind: "usage", Detail: "home", Count: 5,
		Device: phone, Country: "PK", City: "Lahore", ShortIP: "203.0.113.0"}
	a.expectSaved(t, first)

	// Now that entry is from the last moment of the hour before.
	a.exec(t, "UPDATE activity_events SET created_at = created_at - interval '1 millisecond'")
	a.record(t, "192.0.2.1", token, home)
	second := row{Account: id, Name: "screen_viewed", Kind: "usage", Detail: "home", Count: 1, Device: phone, ShortIP: "192.0.2.0"}
	a.expectSaved(t, first, second)
}

func TestAnEventWithoutADetailIsCountedToo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	_, token := a.signUp(t, "hafsa@example.com", true)
	awayFromTheHour()

	a.record(t, "192.0.2.1", token, `{"events":[{"name":"app_opened"}]}`)
	a.record(t, "192.0.2.1", token, `{"events":[{"name":"app_opened"}]}`)

	if got := a.saved(t); len(got) != 1 || got[0].Count != 2 {
		t.Errorf("expected one entry with the count 2, got %+v", got)
	}
}

func TestTwoPeopleHaveSeparateEntries(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, hafsaToken := a.signUp(t, "hafsa@example.com", true)
	_, aliToken := a.signUp(t, "ali@example.com", true)
	a.record(t, "192.0.2.1", hafsaToken, home)
	a.record(t, "192.0.2.1", aliToken, home)
	// A visitor who sends Hafsa's account ID as their guest ID can't add to hers.
	a.record(t, "192.0.2.1", "", guestBody(hafsa))

	got := a.saved(t)
	if len(got) != 3 {
		t.Fatalf("expected 3 entries, got %+v", got)
	}
	for _, entry := range got {
		if entry.Count != 1 {
			t.Errorf("expected the count 1, got %+v", entry)
		}
	}
}

func TestWithoutConsentNothingIsSaved(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]any{"refused": false, "never answered": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			_, token := a.signUp(t, "hafsa@example.com", answer)

			a.record(t, "203.0.113.77", token, home) // checks for the same 204

			a.expectSaved(t)
		})
	}
}

func guestBody(guestID string) string {
	return `{"guestId":"` + guestID + `","events":[{"name":"screen_viewed","detail":"home"}]}`
}

func TestEventsOfAWebsiteVisitorAreSavedWithoutAnAccount(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	awayFromTheHour()

	a.record(t, "203.0.113.77", "", guestBody(guest))
	a.record(t, "203.0.113.77", "", guestBody(guest))

	a.expectSaved(t, row{Guest: guest, Name: "screen_viewed", Kind: "usage", Detail: "home", Count: 2,
		Device: phone, Country: "PK", City: "Lahore", ShortIP: "203.0.113.0"})
}

func TestAGuestIDIsIgnoredWhenThereIsAToken(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id, token := a.signUp(t, "hafsa@example.com", true)

	a.record(t, "192.0.2.1", token, guestBody(guest))
	a.record(t, "192.0.2.1", token, guestBody("not-an-id"))

	for _, entry := range a.saved(t) {
		if entry.Account != id || entry.Guest != "" {
			t.Errorf("expected only the account, got %+v", entry)
		}
	}
}

func TestOnlyAShortenedAddressIsSaved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	_, token := a.signUp(t, "hafsa@example.com", true)
	for ip, want := range map[string]string{
		"203.0.113.77":                 "203.0.113.0",
		"[::ffff:203.0.113.77]":        "203.0.113.0", // IPv4 written as IPv6
		"[2001:db8:12:3456:789a::bcd]": "2001:db8:12::",
	} {
		a.exec(t, "DELETE FROM activity_events")

		a.record(t, ip, token, home)

		if got := a.saved(t); len(got) != 1 || got[0].ShortIP != want {
			t.Errorf("%s: expected %s, got %+v", ip, want, got)
		}
	}
}

func TestEventsAreSavedWithoutAUsableLocationFile(t *testing.T) {
	t.Parallel()
	broken := filepath.Join(t.TempDir(), "broken.mmdb")
	if err := os.WriteFile(broken, []byte("this is not a location file"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"not set": "", "missing": "no-such-file.mmdb", "broken": broken} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAppWith(t, activity.OpenPlaces(path))
			id, token := a.signUp(t, "hafsa@example.com", true)

			a.record(t, "203.0.113.77", token, home)

			a.expectSaved(t, row{Account: id, Name: "screen_viewed", Kind: "usage", Detail: "home", Count: 1,
				Device: phone, ShortIP: "203.0.113.0"})
		})
	}
}

func TestAStrangeDeviceIsStillSaved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	_, token := a.signUp(t, "hafsa@example.com", true)
	for device, want := range map[string]string{
		"":                       "",
		"broken \xff letter":     "broken � letter", // Postgres refuses the byte \xff
		strings.Repeat("é", 300): strings.Repeat("é", 200),
	} {
		a.exec(t, "DELETE FROM activity_events")
		req := httptest.NewRequest("POST", "/api/v1/events", strings.NewReader(home))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", device)
		rec := httptest.NewRecorder()

		a.handler.ServeHTTP(rec, req)

		if got := a.saved(t); rec.Code != http.StatusNoContent || len(got) != 1 || got[0].Device != want {
			t.Errorf("%q: got %d %+v", device, rec.Code, got)
		}
	}
}

// expectError checks the status, the message and the wrong field ("" for none).
func expectError(t *testing.T, res *httptest.ResponseRecorder, status int, field, message string) {
	t.Helper()
	var body struct {
		StatusCode int
		Message    string
		Errors     []struct{ Field, Message string }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("expected the error format, got %d %q", res.Code, res.Body)
	}
	if res.Code != status || body.StatusCode != status {
		t.Errorf("expected status %d, got %d %s", status, res.Code, res.Body)
	}
	if field == "" {
		if body.Message != message || len(body.Errors) != 0 {
			t.Errorf("expected message %q, got %s", message, res.Body)
		}
	} else if len(body.Errors) != 1 || body.Errors[0].Field != field || body.Errors[0].Message == "" {
		t.Errorf("expected field %q, got %s", field, res.Body)
	}
}

func TestBadEventsAreAllRefusedAndTheFieldIsNamed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	_, token := a.signUp(t, "hafsa@example.com", true)
	good := `{"name":"app_opened"}`
	events := func(list string) string { return `{"events":[` + list + `]}` }
	cases := map[string]struct{ body, field string }{
		"no list":               {`{}`, "events"},
		"empty list":            {events(""), "events"},
		"51 events":             {events(good + strings.Repeat(","+good, 50)), "events"},
		"unknown name":          {events(good + `,{"name":"danced"}`), "events[1].name"},
		"no name":               {events(`{"detail":"home"}`), "events[0].name"},
		"sign-up":               {events(good + "," + good + `,{"name":"signed_up"}`), "events[2].name"},
		"login":                 {events(`{"name":"logged_in"}`), "events[0].name"},
		"screen without detail": {events(`{"name":"screen_viewed"}`), "events[0].detail"},
		"action without detail": {events(`{"name":"action_done"}`), "events[0].detail"},
		"detail not allowed":    {events(`{"name":"app_opened","detail":"home"}`), "events[0].detail"},
		"capitals":              {events(good + `,{"name":"screen_viewed","detail":"Home"}`), "events[1].detail"},
		"an email":              {events(`{"name":"screen_viewed","detail":"hafsa@example.com"}`), "events[0].detail"},
		"a second line":         {events(`{"name":"screen_viewed","detail":"home\n"}`), "events[0].detail"},
		"51 letters":            {events(`{"name":"screen_viewed","detail":"` + strings.Repeat("a", 51) + `"}`), "events[0].detail"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			expectError(t, a.send("192.0.2.1", token, c.body), 400, c.field, "")
		})
	}
	t.Run("badly written guest ID", func(t *testing.T) {
		for _, id := range []string{"hafsa", guest + "0", strings.ReplaceAll(guest, "-", ""), strings.ReplaceAll(guest, "-", "+")} {
			expectError(t, a.send("192.0.2.1", "", guestBody(id)), 400, "guestId", "")
		}
	})
	a.expectSaved(t)
}

func TestTheLargestAllowedRequestIsSaved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	_, token := a.signUp(t, "hafsa@example.com", true)
	awayFromTheHour()
	longest := `{"name":"action_done","detail":"` + strings.Repeat("a-9z8", 10) + `"}`

	a.record(t, "192.0.2.1", token, `{"events":[`+longest+strings.Repeat(","+longest, 49)+`]}`)

	if got := a.saved(t); len(got) != 1 || got[0].Count != 50 {
		t.Errorf("expected one entry with the count 50, got %+v", got)
	}
}

// expectCount runs an SQL query that counts.
func (a *app) expectCount(t *testing.T, want int, sql string) {
	t.Helper()
	var got int
	if err := a.pool.QueryRow(t.Context(), sql).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("expected %d, got %d for: %s", want, got, sql)
	}
}

const three = `"events":[{"name":"screen_viewed","detail":"new-1"},{"name":"screen_viewed","detail":"new-2"},{"name":"screen_viewed","detail":"new-3"}]}`

func TestAUserWith2000EntriesInADayGetsNoNewOnes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id, token := a.signUp(t, "hafsa@example.com", true)
	_, aliToken := a.signUp(t, "ali@example.com", true)
	awayFromTheHour()
	// 1,999 entries that count, one that is too old and one login.
	a.exec(t, `INSERT INTO activity_events (account_id, name, kind, detail, short_ip)
		SELECT $1, 'screen_viewed', 'usage', 'old-' || n, '192.0.2.0' FROM generate_series(1, 1999) n`, id)
	a.exec(t, `INSERT INTO activity_events (account_id, name, kind, detail, short_ip, created_at)
		VALUES ($1, 'screen_viewed', 'usage', 'too-old', '192.0.2.0', now() - interval '24 hours 1 minute')`, id)
	a.exec(t, `INSERT INTO activity_events (account_id, name, kind, short_ip) VALUES ($1, 'logged_in', 'safety', '192.0.2.0')`, id)

	a.record(t, "192.0.2.1", token, "{"+three)
	a.expectCount(t, 1, "SELECT count(*) FROM activity_events WHERE detail LIKE 'new-%'")

	// An entry that exists still counts, and other people are not affected.
	a.record(t, "192.0.2.1", token, `{"events":[{"name":"screen_viewed","detail":"old-7"}]}`)
	a.expectCount(t, 2, "SELECT count FROM activity_events WHERE detail = 'old-7'")
	a.record(t, "192.0.2.1", aliToken, "{"+three)
	a.expectCount(t, 4, "SELECT count(*) FROM activity_events WHERE detail LIKE 'new-%'")
}

func TestGuestsAtOneAddressWith10000EntriesInADayGetNoNewOnes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	_, token := a.signUp(t, "hafsa@example.com", true)
	// Many different guests, because anybody can make up new guest IDs.
	a.exec(t, `INSERT INTO activity_events (guest_id, name, kind, detail, short_ip)
		SELECT gen_random_uuid(), 'screen_viewed', 'usage', 'home', '192.0.2.0' FROM generate_series(1, 9999)`)

	a.record(t, "192.0.2.200", "", `{"guestId":"`+guest+`",`+three)
	a.expectCount(t, 1, "SELECT count(*) FROM activity_events WHERE detail LIKE 'new-%'")

	// Another address and a logged-in user are not affected.
	a.record(t, "198.51.100.1", "", `{"guestId":"`+guest+`",`+three)
	a.expectCount(t, 3, "SELECT count(*) FROM activity_events WHERE short_ip = '198.51.100.0' OR count > 1")
	a.record(t, "192.0.2.200", token, "{"+three)
	a.expectCount(t, 3, "SELECT count(*) FROM activity_events WHERE account_id IS NOT NULL")
}

// connectAll opens every database connection. Opening one is slow, so without this
// the first request would be finished before the others start.
func (a *app) connectAll(t *testing.T) {
	t.Helper()
	for range a.pool.Config().MaxConns {
		conn, err := a.pool.Acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release() // only when all of them are open
	}
}

func TestRequestsThatArriveTogetherAreAllCounted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	awayFromTheHour()
	// The same 20 screens in opposite orders, so that two requests would block each
	// other if each kept its own order.
	var forward, backward []string
	for i := range 20 {
		view := fmt.Sprintf(`{"name":"screen_viewed","detail":"screen-%d"}`, i)
		forward = append(forward, view)
		backward = append([]string{view}, backward...)
	}

	a.connectAll(t)
	var all sync.WaitGroup
	for i := range 40 {
		all.Go(func() {
			// Two addresses, so the two halves don't wait for the same lock.
			ip, views := "192.0.2.1", forward
			if i%2 == 1 {
				ip, views = "198.51.100.1", backward
			}
			body := `{"guestId":"` + guest + `","events":[` + strings.Join(views, ",") + `]}`
			if res := a.send(ip, "", body); res.Code != http.StatusNoContent {
				t.Errorf("expected 204, got %d %s", res.Code, res.Body)
			}
		})
	}
	all.Wait()

	a.expectCount(t, 20, "SELECT count(*) FROM activity_events")
	a.expectCount(t, 800, "SELECT sum(count) FROM activity_events")
}

func TestTheDailyLimitHoldsWhenRequestsArriveTogether(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id, token := a.signUp(t, "hafsa@example.com", true)
	a.exec(t, `INSERT INTO activity_events (account_id, name, kind, detail, short_ip)
		SELECT $1, 'screen_viewed', 'usage', 'old-' || n, '192.0.2.0' FROM generate_series(1, 1950) n`, id)

	a.connectAll(t)
	var all sync.WaitGroup
	for i := range 8 {
		var views []string
		for n := range 50 {
			views = append(views, fmt.Sprintf(`{"name":"screen_viewed","detail":"new-%d-%d"}`, i, n))
		}
		all.Go(func() {
			a.send("192.0.2.1", token, `{"events":[`+strings.Join(views, ",")+`]}`)
		})
	}
	all.Wait()

	a.expectCount(t, 2000, "SELECT count(*) FROM activity_events")
}

func TestWithoutAGoodTokenOrAGuestIDTheAnswerIs401(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id, _ := a.signUp(t, "hafsa@example.com", true)
	deleted, deletedToken := a.signUp(t, "ali@example.com", true)
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE id = $1", deleted)

	for name, c := range map[string]struct{ token, body string }{
		"no token and no guest ID":    {"", home},
		"empty guest ID":              {"", guestBody("")},
		"wrong token":                 {"wrong", home},
		"wrong token with a guest ID": {"wrong", guestBody(guest)},
		"expired token":               {tokenFor(t, id, time.Now().Add(-time.Minute)), guestBody(guest)},
		"deleted account":             {deletedToken, home},
	} {
		t.Run(name, func(t *testing.T) {
			expectError(t, a.send("192.0.2.1", c.token, c.body), 401, "", "Please log in again.")
		})
	}
	a.expectSaved(t)
}

func TestADatabaseFailureGivesAServerError(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	_, token := a.signUp(t, "hafsa@example.com", true)
	a.pool.Close()

	expectError(t, a.send("192.0.2.1", token, home), 500, "", "Something went wrong. Please try again.")
	expectError(t, a.send("192.0.2.1", "", guestBody(guest)), 500, "", "Something went wrong. Please try again.")
}
