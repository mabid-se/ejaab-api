package matching

import (
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/storage"
)

const (
	notAvailable  = `{"errors":[],"message":"This profile is no longer available to you.","statusCode":404}`
	noProfile     = `{"errors":[],"message":"There is no profile yet.","statusCode":409}`
	logInAgain    = `{"errors":[],"message":"Please log in again.","statusCode":401}`
	photosOff     = `{"errors":[],"message":"Photos are not available right now. Please try again.","statusCode":503}`
	generalError  = `{"errors":[],"message":"Something went wrong. Please try again.","statusCode":500}`
	nobody        = "99999999-9999-4999-8999-999999999999"
	allLevelsList = "verified_users accepted_connections selected_users only_me"
)

// id returns the ID of a candidate, as the apps get it from a card.
func (a *app) id(t *testing.T, name string) string {
	t.Helper()
	return a.query(t, "SELECT id::text FROM candidates WHERE first_name = $1", name)
}

func profileURL(id string) string { return "/api/v1/candidates/" + id }

// open opens the profile of someone and expects that to work.
func (a *app) open(t *testing.T, token, name string) map[string]any {
	t.Helper()
	res := a.send("GET", profileURL(a.id(t, name)), token, "")
	var profile map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &profile); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected the profile of %s, got %d %s", name, res.Code, res.Body)
	}
	return profile
}

// setLevel chooses who sees one answer, or the default without a level.
func (a *app) setLevel(t *testing.T, name, field, level string) {
	t.Helper()
	a.exec(t, "DELETE FROM field_visibility WHERE field = $1", field)
	if level != "" {
		a.exec(t, "INSERT INTO field_visibility SELECT id, $2, $3 FROM candidates WHERE first_name = $1", name, field, level)
	}
}

// answerEverything fills in every answer of a candidate.
func (a *app) answerEverything(t *testing.T, name string) {
	t.Helper()
	a.change(t, name, `nationalities = '{PK,GB}', origin = 'PK', education_level_id = $1, field_of_study_id = $2,
		profession_id = $3, job_title = 'Senior doctor', height_cm = 163, about_me = 'About me.', about_my_family = 'My family.',
		looking_for = 'Someone kind.', practice = 'practising', prayer = 'usually', hijab = 'hijab',
		halal_diet = 'mostly', sect = 'sunni', movement = 'deobandi', madhhab = 'hanafi', marital_status = 'divorced',
		has_children = true, children_live_with_me = false, future_children = 'want', accept_partner_with_children = 'no',
		family_role = 'joint_decision', living_arrangement = 'flexible', relocation = 'willing', relocation_countries = '{GB}',
		career_plan = 'flexible', partner_career = 'continue', marriage_timeline = 'not_sure', revert = false, smoking = 'never',
		phone_number = '+923001234567', phone_visibility = 'open'`,
		a.option(t, "education_level", "Bachelor's"), a.option(t, "field_of_study", "Medicine"), a.option(t, "profession", "Doctor"))
	a.exec(t, `INSERT INTO candidate_languages (candidate_id, option_id, level)
		SELECT id, $2::uuid, 'native' FROM candidates WHERE first_name = $1`, name, a.option(t, "language", "Urdu"))
}

// answerBeard gives a woman the one answer that only men have, so that one person has them
// all. The database refuses that, so its rule is removed first, only in this test.
func (a *app) answerBeard(t *testing.T, name string) {
	t.Helper()
	a.exec(t, "ALTER TABLE candidates DROP CONSTRAINT candidates_beard_only_men")
	a.change(t, name, "beard = false")
}

// answersOf says which answers in the profile each privacy choice is about.
var answersOf = map[string][]string{
	"residence": {"basics.country", "basics.city"}, "nationalities": {"basics.nationalities"}, "origin": {"basics.origin"},
	"education":  {"educationAndWork.educationLevel", "educationAndWork.fieldOfStudy"},
	"profession": {"educationAndWork.profession", "educationAndWork.jobTitle"},
	"languages":  {"languagesAndHeight.languages"}, "height": {"languagesAndHeight.heightCm"},
	"aboutMe": {"texts.aboutMe"}, "aboutMyFamily": {"texts.aboutMyFamily"}, "lookingFor": {"texts.lookingFor"},
	"practice": {"religion.practice"}, "prayer": {"religion.prayer"}, "hijab": {"religion.hijab"}, "beard": {"religion.beard"},
	"halalDiet": {"religion.halalDiet"}, "sect": {"religion.sect"}, "movement": {"religion.movement"}, "madhhab": {"religion.madhhab"},
	"maritalStatus":     {"maritalStatusAndChildren.maritalStatus"},
	"existingChildren":  {"maritalStatusAndChildren.hasChildren", "maritalStatusAndChildren.childrenLiveWithMe"},
	"futureChildren":    {"maritalStatusAndChildren.futureChildren"},
	"familyRole":        {"familyAndRelocation.familyRole"},
	"livingArrangement": {"familyAndRelocation.livingArrangement"},
	"relocation":        {"familyAndRelocation.relocation", "familyAndRelocation.relocationCountries"},
	"careerPlan":        {"careerAndLifestyle.careerPlan"}, "partnerCareer": {"careerAndLifestyle.partnerCareer"},
	"marriageTimeline": {"careerAndLifestyle.marriageTimeline"}, "revert": {"careerAndLifestyle.revert"},
	"smoking": {"careerAndLifestyle.smoking"},
}

// without returns a copy of a profile in which these answers were never given.
func without(t *testing.T, profile map[string]any, answers []string) map[string]any {
	t.Helper()
	changed := maps.Clone(profile)
	for _, answer := range answers {
		section, key, _ := strings.Cut(answer, ".")
		answersThere := maps.Clone(changed[section].(map[string]any))
		if _, exists := answersThere[key]; !exists {
			t.Fatalf("the profile has no %s", answer)
		}
		answersThere[key] = nil
		if slices.Contains([]string{"nationalities", "languages", "relocationCountries"}, key) {
			answersThere[key] = []any{}
		}
		changed[section] = answersThere
	}
	return changed
}

func TestAVerifiedUserOpensAProfileWithTheDefaultPrivacy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.answerEverything(t, "Hafsa")
	a.exec(t, `INSERT INTO preferences (candidate_id, field, level, accepted_values)
		SELECT id, 'sect', 'mandatory', '{sunni}' FROM candidates WHERE first_name = 'Hafsa'`)
	chosen := func(list, name, parent string) string {
		return `{"id":"` + a.option(t, list, name) + `","name":"` + name + `","parentName":` + parent + `}`
	}
	parentOf := func(list, name string) string {
		return a.query(t, `SELECT coalesce('"' || parents.name || '"', 'null') FROM options
			LEFT JOIN options AS parents ON parents.id = options.parent_id WHERE options.id::text = $1`, a.option(t, list, name))
	}

	// The whole answer, so no date of birth, phone number, preference, or whether she accepts
	// a partner with children. Movement, madhhab and existing children are null.
	// He can't invite her, because he has not answered her Mandatory "sect". It never says why.
	expect(t, a.send("GET", profileURL(a.id(t, "Hafsa")), ali, ""), http.StatusOK,
		`{"basics":{"age":26,"city":{"id":"`+a.option(t, "city", "Lahore")+`","name":"Lahore"},"country":"PK",`+
			`"firstName":"Hafsa","gender":"female","lastName":"Khan","nationalities":["PK","GB"],"origin":"PK"},`+
			`"canInvite":false,"careerAndLifestyle":{"careerPlan":"flexible","marriageTimeline":"not_sure","partnerCareer":"continue","revert":false,"smoking":"never"},"chatReaders":[],`+
			`"educationAndWork":{"educationLevel":`+chosen("education_level", "Bachelor's", parentOf("education_level", "Bachelor's"))+
			`,"fieldOfStudy":`+chosen("field_of_study", "Medicine", parentOf("field_of_study", "Medicine"))+
			`,"jobTitle":"Senior doctor","profession":`+chosen("profession", "Doctor", parentOf("profession", "Doctor"))+`},`+
			`"familyAndRelocation":{"familyRole":"joint_decision","livingArrangement":"flexible","relocation":"willing","relocationCountries":["GB"]},`+
			`"id":"`+a.id(t, "Hafsa")+`",`+
			`"languagesAndHeight":{"heightCm":163,"languages":[{"languageId":"`+a.option(t, "language", "Urdu")+`","level":"native","name":"Urdu"}]},`+
			`"maritalStatusAndChildren":{"childrenLiveWithMe":null,"futureChildren":"want","hasChildren":null,"maritalStatus":"divorced"},`+
			`"phone":null,"photos":[],`+
			`"relation":"none","religion":{"beard":null,"halalDiet":"mostly","hijab":"hijab","madhhab":null,"movement":null,"practice":"practising","prayer":"usually","sect":"sunni"},`+
			`"shortlisted":false,"texts":{"aboutMe":"About me.","aboutMyFamily":"My family.","lookingFor":"Someone kind."}}`)
}

func TestEveryAnswerIsShownOnlyToWhomItsLevelAllows(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male")
	hafsa := a.candidate(t, "Hafsa", "female")
	a.answerEverything(t, "Hafsa")
	a.answerBeard(t, "Hafsa")
	expect(t, a.send("PUT", selectedURL+"/"+a.id(t, "Ali"), hafsa, ""), http.StatusNoContent, "")
	for field := range answersOf {
		a.setLevel(t, "Hafsa", field, "verified_users")
	}
	everything := a.open(t, ali, "Hafsa")
	if len(answersOf) != 29 {
		t.Errorf("expected the 29 answers with a privacy choice, got %d", len(answersOf))
	}

	for field, answers := range answersOf {
		hidden := without(t, everything, answers)
		if reflect.DeepEqual(hidden, everything) {
			t.Errorf("%s has no answer, so this test proves nothing", field)
		}
		for _, level := range strings.Fields(allLevelsList) {
			a.setLevel(t, "Hafsa", field, level)
			for _, viewer := range []struct {
				name, token string
				sees        bool
			}{
				{"Ali, whom she selected", ali, level == "verified_users" || level == "selected_users"},
				{"Bilal", bilal, level == "verified_users"},
			} {
				want := hidden
				if viewer.sees {
					want = everything
				}
				if got := a.open(t, viewer.token, "Hafsa"); !reflect.DeepEqual(got, want) {
					t.Errorf("%s for %s, seen by %s: expected %v, got %v", field, level, viewer.name, want, got)
				}
			}
		}
		a.setLevel(t, "Hafsa", field, "verified_users")
	}
}

func TestAHiddenAnswerLooksLikeOneThatWasNeverGiven(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.answerEverything(t, "Hafsa")
	a.answerBeard(t, "Hafsa")
	for field := range answersOf {
		a.setLevel(t, "Hafsa", field, "only_me")
	}
	hidden := a.send("GET", profileURL(a.id(t, "Hafsa")), ali, "").Body.String()

	a.exec(t, "DELETE FROM field_visibility")
	a.exec(t, "DELETE FROM candidate_languages")
	a.change(t, "Hafsa", `nationalities = '{}', origin = NULL, country = NULL, city_id = NULL, education_level_id = NULL,
		field_of_study_id = NULL, profession_id = NULL, job_title = NULL, height_cm = NULL, about_me = NULL, about_my_family = NULL,
		looking_for = NULL, practice = NULL, prayer = NULL, hijab = NULL, beard = NULL, halal_diet = NULL, sect = NULL,
		movement = NULL, madhhab = NULL, marital_status = NULL, has_children = NULL, children_live_with_me = NULL,
		future_children = NULL, family_role = NULL, living_arrangement = NULL, relocation = NULL, relocation_countries = '{}',
		career_plan = NULL, partner_career = NULL, marriage_timeline = NULL, revert = NULL, smoking = NULL`)
	expect(t, a.send("GET", profileURL(a.id(t, "Hafsa")), ali, ""), http.StatusOK, strings.TrimSpace(hidden))
}

func TestASurnameIsLeftOutWithFirstNameOnly(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.change(t, "Hafsa", "first_name_only = true")

	basics := a.open(t, ali, "Hafsa")["basics"].(map[string]any)
	if basics["firstName"] != "Hafsa" || basics["lastName"] != nil {
		t.Errorf("expected only the first name, got %v", basics)
	}
}

// shownPhotos returns the photos in a profile, such as "111… blurred".
func (a *app) shownPhotos(t *testing.T, token, name string) []string {
	t.Helper()
	shown := []string{}
	for _, one := range a.open(t, token, name)["photos"].([]any) {
		photo := one.(map[string]any)
		for id, short := range map[string]string{mainPhoto: "main", secondPhoto: "second"} {
			switch url := photo["url"].(string); {
			case strings.Contains(url, "/"+id+"?") && photo["blurred"] == false:
				shown = append(shown, short)
			case strings.Contains(url, "/"+id+"-blurred?") && photo["blurred"] == true:
				shown = append(shown, short+" blurred")
			}
		}
	}
	return shown
}

func TestAProfileHasOnlyThePhotosThatTheViewerMaySee(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, bilal := a.candidate(t, "Ali", "male"), a.candidate(t, "Bilal", "male")
	hafsa := a.candidate(t, "Hafsa", "female")
	a.addPhotos(t, "Hafsa")
	expect(t, a.send("PUT", selectedURL+"/"+a.id(t, "Ali"), hafsa, ""), http.StatusNoContent, "")

	const verified, accepted, selected, onlyMe = "verified_users", "accepted_connections", "selected_users", "only_me"
	both, second, none := []string{"main", "second"}, []string{"second"}, []string{}
	for _, c := range []struct {
		album, main      string // the second photo follows the album
		ali, bilal       []string
		aliCard, bilCard string // the photo on the card, from the same rule
	}{
		{verified, "", both, both, mainPhoto, mainPhoto},
		{verified, verified, both, both, mainPhoto, mainPhoto},
		{verified, accepted, second, second, secondPhoto, secondPhoto},
		{verified, selected, both, second, mainPhoto, secondPhoto},
		{verified, onlyMe, second, second, secondPhoto, secondPhoto},
		{accepted, "", none, none, "", ""},
		{accepted, selected, none, none, "", ""}, // the album doesn't allow it
		{selected, "", both, none, mainPhoto, ""},
		{selected, verified, both, none, mainPhoto, ""},
		{selected, accepted, second, none, secondPhoto, ""}, // the photo doesn't allow it
		{selected, onlyMe, second, none, secondPhoto, ""},
		{onlyMe, "", none, none, "", ""},
		{onlyMe, selected, none, none, "", ""},
	} {
		a.change(t, "Hafsa", "album_visibility = '"+c.album+"'")
		a.exec(t, "UPDATE photos SET visibility = nullif($2, '') WHERE id = $1", mainPhoto, c.main)
		for _, viewer := range []struct {
			name, token string
			want        []string
			card        string
		}{{"Ali, whom she selected", ali, c.ali, c.aliCard}, {"Bilal", bilal, c.bilal, c.bilCard}} {
			if got := a.shownPhotos(t, viewer.token, "Hafsa"); !slices.Equal(got, viewer.want) {
				t.Errorf("album %s, photo %q, %s: expected %v, got %v", c.album, c.main, viewer.name, viewer.want, got)
			}
			photo := a.find(t, viewer.token, `{}`).Data[0].Photo
			if (photo == nil) != (viewer.card == "") || photo != nil && !strings.Contains(photo.URL, "/"+viewer.card+"?") {
				t.Errorf("album %s, photo %q, card for %s: expected %q, got %+v", c.album, c.main, viewer.name, viewer.card, photo)
			}
		}
	}

	// Blur stays on for selected people too. A photo without a blurred copy is left out.
	a.change(t, "Hafsa", "album_visibility = 'selected_users', blur_until_accepted = true")
	a.exec(t, "UPDATE photos SET visibility = NULL, has_blurred_copy = (id = $1)", secondPhoto)
	if got := a.shownPhotos(t, ali, "Hafsa"); !slices.Equal(got, []string{"second blurred"}) {
		t.Errorf("expected only the blurred copy, got %v", got)
	}
	a.exec(t, "UPDATE photos SET removed_at = now()")
	if got := a.shownPhotos(t, ali, "Hafsa"); len(got) != 0 {
		t.Errorf("expected no removed photo, got %v", got)
	}
}

func TestAProfileThatIsNotAvailableAlwaysGivesTheSameAnswer(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	hafsa := a.candidate(t, "Hafsa", "female")
	a.candidate(t, "Bilal", "male")
	url := profileURL(a.id(t, "Hafsa"))
	// The same people can't be selected either.
	expectGone := func(why, id string) {
		t.Helper()
		t.Log(why) // shown only when the test fails
		expect(t, a.send("GET", profileURL(id), ali, ""), http.StatusNotFound, notAvailable)
		expect(t, a.send("PUT", selectedURL+"/"+id, ali, ""), http.StatusNotFound, notAvailable)
	}
	expectThere := func() {
		t.Helper()
		if res := a.send("GET", url, ali, ""); res.Code != http.StatusOK {
			t.Errorf("expected her profile again, got %d %s", res.Code, res.Body)
		}
	}

	for _, id := range []string{nobody, "not-an-id", a.id(t, "Bilal"), a.id(t, "Ali")} {
		expectGone("never there, or a man", id)
	}
	for _, kind := range []string{"blocked", "hidden_from", "rejected", "connection_ended"} {
		a.event(t, "Hafsa", kind, "Ali")
		expectGone(kind, a.id(t, "Hafsa"))
		// Who did it still sees the other one, except after a block.
		want := http.StatusOK
		if kind == "blocked" {
			want = http.StatusNotFound
		}
		if res := a.send("GET", profileURL(a.id(t, "Ali")), hafsa, ""); res.Code != want {
			t.Errorf("%s: expected %d for who did it, got %d", kind, want, res.Code)
		}
		a.undo(t, "Hafsa", kind, "Ali")
		expectThere()
	}
	a.event(t, "Ali", "blocked", "Hafsa")
	expectGone("he blocked her himself", a.id(t, "Hafsa"))
	a.undo(t, "Ali", "blocked", "Hafsa")

	for _, column := range []struct{ name, gone, back string }{
		{"profile_visibility", "hidden", "discoverable"}, {"profile_visibility", "found_match", "discoverable"},
		{"approval_status", "pending", "approved"}, {"verification_status", "expired", "verified"},
	} {
		a.change(t, "Hafsa", column.name+" = '"+column.gone+"'")
		expectGone(column.gone, a.id(t, "Hafsa"))
		a.change(t, "Hafsa", column.name+" = '"+column.back+"'")
		expectThere()
	}
	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'hafsa@example.com'")
	expectGone("deleted", a.id(t, "Hafsa"))
}

func TestNotInterestedDoesNotCloseAProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, hafsa := a.candidate(t, "Ali", "male"), a.candidate(t, "Hafsa", "female")
	a.event(t, "Ali", "not_interested", "Hafsa")
	a.open(t, ali, "Hafsa")
	a.open(t, hafsa, "Ali") // and she can't notice it
}

func TestOnlyVerifiedUsersWhoMayBrowseOpenAProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	url := profileURL(a.id(t, "Hafsa"))
	farhan := a.represent(t, "Farhan", "Ali", "assistant", "browse")
	a.open(t, farhan, "Hafsa")

	expect(t, a.send("GET", url, "", ""), http.StatusUnauthorized, logInAgain)
	expect(t, a.send("GET", url, a.signUp(t, "New", "candidate"), ""), http.StatusConflict, noProfile)
	wali := a.represent(t, "Usman", "Ali", "wali", "read_conversations")
	expect(t, a.send("GET", url, wali, ""), http.StatusForbidden, noPermission)

	a.exec(t, "UPDATE representatives SET verification_status = 'pending'")
	expect(t, a.send("GET", url, farhan, ""), http.StatusForbidden, verifyFirst)
	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")
	a.change(t, "Ali", "verification_status = 'pending'")
	expect(t, a.send("GET", url, farhan, ""), http.StatusForbidden, candidateVerifyFirst)
	expect(t, a.send("GET", url, ali, ""), http.StatusForbidden, verifyFirst)
	// Someone unverified doesn't learn whether a profile exists.
	expect(t, a.send("GET", profileURL(nobody), ali, ""), http.StatusForbidden, verifyFirst)
}

func TestAProfileSaysWhenSomethingBehindItFails(t *testing.T) {
	t.Parallel()
	a := newAppWith(t, storage.Bucket{})
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.open(t, ali, "Hafsa") // without photos nothing is missing
	a.addPhotos(t, "Hafsa")
	url := profileURL(a.id(t, "Hafsa"))
	expect(t, a.send("GET", url, ali, ""), http.StatusServiceUnavailable, photosOff)

	a.pool.Close()
	expect(t, a.send("GET", url, ali, ""), http.StatusInternalServerError, generalError)
}
