package profiles

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const fieldPrivacyURL = "/api/v1/profile/privacy/fields"

// startingFields is who sees each answer before the candidate chooses anything.
const startingFields = `{"aboutMe":"verified_users","aboutMyFamily":"verified_users","beard":"verified_users",` +
	`"careerPlan":"verified_users","education":"verified_users","existingChildren":"accepted_connections",` +
	`"familyRole":"verified_users","futureChildren":"verified_users","halalDiet":"verified_users",` +
	`"height":"verified_users","hijab":"verified_users","languages":"verified_users",` +
	`"livingArrangement":"verified_users","lookingFor":"verified_users","madhhab":"accepted_connections",` +
	`"maritalStatus":"verified_users","marriageTimeline":"verified_users","movement":"accepted_connections",` +
	`"nationalities":"verified_users","origin":"verified_users","partnerCareer":"verified_users",` +
	`"practice":"verified_users","prayer":"verified_users","profession":"verified_users",` +
	`"relocation":"verified_users","residence":"verified_users","revert":"verified_users",` +
	`"sect":"verified_users","smoking":"verified_users"}`

// withLevel returns the fields with another level for one of them.
func withLevel(t *testing.T, fields, field, level string) string {
	t.Helper()
	var levels map[string]string
	if err := json.Unmarshal([]byte(fields), &levels); err != nil || levels[field] == "" {
		t.Fatalf("no field %q in %s", field, fields)
	}
	levels[field] = level
	text, _ := json.Marshal(levels) // simple values like these always work
	return string(text)
}

func TestMostAnswersAreForVerifiedUsersAtFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	a.expectPrivacyPart(t, a.candidate(t, "hafsa", "female"), "fields", startingFields)
}

func TestACandidateChoosesWhoSeesOneAnswer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")

	expect(t, a.send("PUT", fieldPrivacyURL, hafsa, `{"smoking":"only_me"}`), http.StatusNoContent, "")
	want := withLevel(t, startingFields, "smoking", "only_me")
	a.expectPrivacyPart(t, hafsa, "fields", want)

	// Two at once. One of them replaces the first choice, the other opens a stricter default.
	expect(t, a.send("PUT", fieldPrivacyURL, hafsa, `{"smoking":"accepted_connections","madhhab":"verified_users"}`),
		http.StatusNoContent, "")
	want = withLevel(t, withLevel(t, want, "smoking", "accepted_connections"), "madhhab", "verified_users")
	a.expectPrivacyPart(t, hafsa, "fields", want)

	expect(t, a.send("PUT", fieldPrivacyURL, hafsa, `{}`), http.StatusNoContent, "") // no field, no change
	a.expectPrivacyPart(t, hafsa, "fields", want)
	a.expectPrivacyPart(t, ali, "fields", startingFields) // only hers changed
}

func TestEveryAnswerInTheListCanBeSaved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	// The database has its own list of fields, so this proves that both are the same.
	for _, level := range []string{"selected_users", "only_me"} {
		all := strings.NewReplacer("verified_users", level, "accepted_connections", level).Replace(startingFields)
		expect(t, a.send("PUT", fieldPrivacyURL, hafsa, all), http.StatusNoContent, "")
		a.expectPrivacyPart(t, hafsa, "fields", all)
	}
}

func TestOnlyKnownFieldsAndLevelsAreAccepted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")

	for _, field := range []string{
		"age", "name", "firstName", "gender", "phone", "Smoking", "nothing",
		"acceptPartnerWithChildren", // nobody else ever sees it, so there is no choice (AC-9)
	} {
		// "smoking" is right, but must not be saved either.
		body := `{"smoking":"only_me","` + field + `":"only_me"}`
		expectFieldError(t, a.send("PUT", fieldPrivacyURL, hafsa, body), field, chooseOption)
	}
	for _, level := range []string{`"public"`, `"Only_Me"`, `"Selected users"`, `""`, `null`} {
		body := `{"smoking":"only_me","sect":` + level + `}`
		expectFieldError(t, a.send("PUT", fieldPrivacyURL, hafsa, body), "sect", chooseOption)
	}
	a.expectPrivacyPart(t, hafsa, "fields", startingFields)
}
