package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

const (
	settingsURL    = "/api/v1/admin/settings"
	openMarketsURL = settingsURL + "/open_markets"
)

// setting is one platform setting in an answer.
type setting struct {
	Key, Value string
	UpdatedAt  time.Time
}

// readSetting opens the settings and returns one of them.
func (a *api) readSetting(t *testing.T, token, key string) setting {
	t.Helper()
	res := a.call("GET", settingsURL, "Bearer "+token)
	var got struct{ Data []setting }
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200 and settings, got %d %s", res.Code, res.Body)
	}
	for _, one := range got.Data {
		if one.Key == key {
			return one
		}
	}
	t.Fatalf("expected the setting %s, got %s", key, res.Body)
	return setting{}
}

func (a *api) readOpenMarkets(t *testing.T, token string) setting {
	t.Helper()
	return a.readSetting(t, token, "open_markets")
}

func TestAnAdminSeesEachSettingWithItsLastChange(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	changed := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	a.exec(t, "UPDATE settings SET updated_at = $1", changed)

	expectJSON(t, a.call("GET", settingsURL, "Bearer "+token), http.StatusOK,
		`{"data":[{"key":"consent_reminder_days","value":"14","updatedAt":"2026-12-01T09:30:00Z"},`+
			`{"key":"daily_invitations","value":"30","updatedAt":"2026-12-01T09:30:00Z"},`+
			`{"key":"daily_recommendations","value":"10","updatedAt":"2026-12-01T09:30:00Z"},`+
			`{"key":"document_reminder_days","value":"30","updatedAt":"2026-12-01T09:30:00Z"},`+
			`{"key":"invitation_expiry_days","value":"90","updatedAt":"2026-12-01T09:30:00Z"},`+
			`{"key":"invitation_reminder_days","value":"7","updatedAt":"2026-12-01T09:30:00Z"},`+
			`{"key":"invitation_second_reminder_days","value":"30","updatedAt":"2026-12-01T09:30:00Z"},`+
			`{"key":"max_mandatory_preferences","value":"5","updatedAt":"2026-12-01T09:30:00Z"},`+
			`{"key":"max_photos","value":"16","updatedAt":"2026-12-01T09:30:00Z"},`+
			`{"key":"min_match_score","value":"40","updatedAt":"2026-12-01T09:30:00Z"},`+
			`{"key":"open_markets","value":"PK","updatedAt":"2026-12-01T09:30:00Z"}],"meta":{"page":1,"pageSize":11,"total":11}}`)
}

func TestACountryThatAnAdminOpensCanBeChosenAtOnce(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	res := a.post(userLoginURL, "email", "hafsa@example.com", "code", a.ask(t, userCodeURL, "hafsa@example.com"))
	var hafsa struct{ AccessToken string }
	if err := json.Unmarshal(res.Body.Bytes(), &hafsa); err != nil || hafsa.AccessToken == "" {
		t.Fatalf("expected an app token, got %d %s", res.Code, res.Body)
	}
	chooseUK := func() *httptest.ResponseRecorder {
		return a.send("PUT", userCountryURL, "Bearer "+hafsa.AccessToken, `{"country":"GB"}`)
	}
	expectError(t, chooseUK(), http.StatusBadRequest, "country", "Ejaab is not available in your country yet.")
	before := a.readOpenMarkets(t, token)

	saved := a.send("PUT", openMarketsURL, "Bearer "+token, `{"value":"PK,GB"}`)

	after := a.readOpenMarkets(t, token)
	if after.Value != "PK,GB" || !after.UpdatedAt.After(before.UpdatedAt) {
		t.Errorf("expected PK,GB and a later time than %v, got %+v", before.UpdatedAt, after)
	}
	expectJSON(t, saved, http.StatusOK,
		`{"key":"open_markets","value":"PK,GB","updatedAt":"`+after.UpdatedAt.Format(time.RFC3339Nano)+`"}`)
	if res := chooseUK(); res.Code != http.StatusNoContent {
		t.Errorf("expected 204, got %d %s", res.Code, res.Body)
	}
}

// saveOpenMarkets changes the setting and expects that to work.
func (a *api) saveOpenMarkets(t *testing.T, token, value string) {
	t.Helper()
	res := a.send("PUT", openMarketsURL, "Bearer "+token, `{"value":"`+value+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
	}
}

func TestAChangedSettingIsInTheAuditLog(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")

	a.saveOpenMarkets(t, token, "PK,GB")

	got := a.readLog(t, token, "?action=setting_changed")
	if len(got.Data) != 1 {
		t.Fatalf("expected 1 entry, got %+v", got)
	}
	expectEntry(t, got.Data[0], "sana@example.com", "setting_changed", "open_markets", "PK", "PK,GB")
}

func TestABadlyWrittenSettingIsRefused(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	before := a.readOpenMarkets(t, token)

	for _, body := range []string{
		`{}`, `{"value":""}`, `{"value":"Pakistan"}`, `{"value":"pk"}`, `{"value":"PK,,GB"}`, `{"value":"PK, GB"}`, `{"value":"PK\n"}`,
	} {
		expectError(t, a.send("PUT", openMarketsURL, "Bearer "+token, body),
			http.StatusBadRequest, "value", "Please enter at least one country code, such as PK,GB.")
	}
	expectError(t, a.send("PUT", openMarketsURL, "Bearer "+token, `{"value":["PK"]}`),
		http.StatusBadRequest, "", "The request could not be read.")

	a.expectNothingChanged(t, token, before)
}

func TestAnAdminChangesTheMandatoryLimit(t *testing.T) {
	t.Parallel()
	expectAWholeNumber(t, "max_mandatory_preferences", "5", 1, 20)
}

func TestAnAdminChangesThePhotoLimit(t *testing.T) {
	t.Parallel()
	expectAWholeNumber(t, "max_photos", "16", 1, 20)
}

func TestAnAdminChangesTheDaysBeforeAConsentReminder(t *testing.T) {
	t.Parallel()
	expectAWholeNumber(t, "consent_reminder_days", "14", 1, 90)
}

func TestAnAdminChangesTheDaysBeforeADocumentReminder(t *testing.T) {
	t.Parallel()
	expectAWholeNumber(t, "document_reminder_days", "30", 1, 90)
}

func TestAnAdminChangesTheMinimumMatchScore(t *testing.T) {
	t.Parallel()
	expectAWholeNumber(t, "min_match_score", "40", 0, 100)
}

func TestAnAdminChangesHowManyPeopleAreRecommendedEachDay(t *testing.T) {
	t.Parallel()
	expectAWholeNumber(t, "daily_recommendations", "10", 1, 20)
}

// M5-02, AC-5 and AC-6
func TestAnAdminChangesHowManyInvitationsAreSentEachDay(t *testing.T) {
	t.Parallel()
	expectAWholeNumber(t, "daily_invitations", "30", 1, 100)
}

// M5-06, AC-7
func TestAnAdminChangesTheDaysBeforeAnInvitationReminder(t *testing.T) {
	t.Parallel()
	expectAWholeNumber(t, "invitation_reminder_days", "7", 1, 90)
}

// M5-06, AC-7
func TestAnAdminChangesTheDaysBeforeTheSecondInvitationReminder(t *testing.T) {
	t.Parallel()
	expectAWholeNumber(t, "invitation_second_reminder_days", "30", 1, 90)
}

// M5-07, AC-7
func TestAnAdminChangesTheDaysBeforeAnInvitationExpires(t *testing.T) {
	t.Parallel()
	expectAWholeNumber(t, "invitation_expiry_days", "90", 1, 365)
}

// expectAWholeNumber checks a setting that holds a number from lowest to highest: what it is
// at first, what is refused, and that each change is saved and in the audit log.
func expectAWholeNumber(t *testing.T, key, first string, lowest, highest int) {
	t.Helper()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	save := func(body string) *httptest.ResponseRecorder {
		return a.send("PUT", settingsURL+"/"+key, "Bearer "+token, body)
	}

	for _, value := range []string{"", strconv.Itoa(lowest - 1), strconv.Itoa(highest + 1), "1000", "-1", "+5", "05", "5.5", "5 ", "five", "PK"} {
		expectError(t, save(`{"value":"`+value+`"}`), http.StatusBadRequest, "value",
			"Please enter a whole number from "+strconv.Itoa(lowest)+" to "+strconv.Itoa(highest)+".")
	}
	if got := a.readSetting(t, token, key).Value; got != first {
		t.Errorf("expected %s, got %s", first, got)
	}

	for _, value := range []string{strconv.Itoa(lowest), strconv.Itoa(highest), "9", "10", "7"} {
		if res := save(`{"value":"` + value + `"}`); res.Code != http.StatusOK {
			t.Errorf("expected 200 for %s, got %d %s", value, res.Code, res.Body)
		}
	}
	if got := a.readSetting(t, token, key).Value; got != "7" {
		t.Errorf("expected 7, got %s", got)
	}
	entries := a.readLog(t, token, "?action=setting_changed").Data // the newest first
	if len(entries) != 5 {
		t.Fatalf("expected 5 entries, got %+v", entries)
	}
	expectEntry(t, entries[0], "sana@example.com", "setting_changed", key, "10", "7")
}

// expectNothingChanged checks that the setting is as before, with an empty log.
func (a *api) expectNothingChanged(t *testing.T, token string, before setting) {
	t.Helper()
	if after := a.readOpenMarkets(t, token); after != before {
		t.Errorf("expected %+v, got %+v", before, after)
	}
	if got := a.readLog(t, token, ""); len(got.Data) != 0 {
		t.Errorf("expected an empty log, got %+v", got.Data)
	}
}

func TestSavingTheSameValueChangesNothing(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	before := a.readOpenMarkets(t, token)

	a.saveOpenMarkets(t, token, "PK")

	a.expectNothingChanged(t, token, before)
}

func TestTwoChangesAtTheSameMomentAreBothInTheLog(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "bilal", "admin")
	sana, bilal := a.logIn(t, "sana@example.com"), a.logIn(t, "bilal@example.com")

	for range 30 { // the requests must overlap, so one try could miss a mistake
		a.exec(t, "DELETE FROM audit_log")
		a.exec(t, "UPDATE settings SET value = 'PK'")

		var group sync.WaitGroup
		for token, body := range map[string]string{sana: `{"value":"PK,GB"}`, bilal: `{"value":"PK,AE"}`} {
			group.Go(func() {
				if res := a.send("PUT", openMarketsURL, "Bearer "+token, body); res.Code != http.StatusOK {
					t.Errorf("expected 200, got %d %s", res.Code, res.Body)
				}
			})
		}
		group.Wait()

		got := a.readLog(t, sana, "").Data // the newest first
		if len(got) != 2 {
			t.Fatalf("expected 2 entries, got %+v", got)
		}
		if *got[1].OldValue != "PK" || *got[0].OldValue != *got[1].NewValue || *got[0].NewValue != a.readOpenMarkets(t, sana).Value {
			t.Fatalf("expected one change after the other, got %s to %s, then %s to %s",
				*got[1].OldValue, *got[1].NewValue, *got[0].OldValue, *got[0].NewValue)
		}
	}
}

func TestAnUnknownSettingCannotBeChanged(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	before := a.readOpenMarkets(t, token)

	for _, value := range []string{"PK", ""} {
		expectError(t, a.send("PUT", settingsURL+"/no_such_setting", "Bearer "+token, `{"value":"`+value+`"}`),
			http.StatusNotFound, "", "Setting not found.")
	}

	a.expectNothingChanged(t, token, before)
}

func TestOnlySuperAdminsAndAdminsManageSettings(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	a.addAdmins(t, "omar", "moderator")
	sana, omar := a.logIn(t, "sana@example.com"), a.logIn(t, "omar@example.com")
	before := a.readOpenMarkets(t, sana)

	for _, role := range []string{"senior_moderator", "moderator", "verification_officer", "support"} {
		a.exec(t, "UPDATE admin_users SET role = $1 WHERE email = 'omar@example.com'", role)
		expectError(t, a.call("GET", settingsURL, "Bearer "+omar), http.StatusForbidden, "", notAllowed)
		expectError(t, a.send("PUT", openMarketsURL, "Bearer "+omar, `{"value":"PK,GB"}`), http.StatusForbidden, "", notAllowed)
	}
	expectError(t, a.call("GET", settingsURL, ""), http.StatusUnauthorized, "", logInAgain)
	expectError(t, a.send("PUT", openMarketsURL, "", `{"value":"PK,GB"}`), http.StatusUnauthorized, "", logInAgain)
	a.expectNothingChanged(t, sana, before)

	a.exec(t, "UPDATE admin_users SET role = 'admin' WHERE email = 'omar@example.com'")
	a.saveOpenMarkets(t, omar, "PK,GB")
	if got := a.readOpenMarkets(t, omar); got.Value != "PK,GB" {
		t.Errorf("expected PK,GB, got %+v", got)
	}
}

func TestASettingThatCannotBeSavedInTheLogDoesNotChange(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	before := a.readOpenMarkets(t, token)
	a.exec(t, `CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'refused by the test'; END $$`)
	a.exec(t, "CREATE TRIGGER refuse BEFORE INSERT ON audit_log FOR EACH STATEMENT EXECUTE FUNCTION refuse()")

	res := a.send("PUT", openMarketsURL, "Bearer "+token, `{"value":"PK,GB"}`)

	expectError(t, res, http.StatusInternalServerError, "", "Something went wrong. Please try again.")
	a.expectNothingChanged(t, token, before)
}

func TestAFailedSettingsReadIsReported(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	token := a.logIn(t, "sana@example.com")
	a.exec(t, "ALTER TABLE settings RENAME TO settings_away") // so only the settings fail, not the login check

	expectError(t, a.call("GET", settingsURL, "Bearer "+token), http.StatusInternalServerError, "", "Something went wrong. Please try again.")
}
