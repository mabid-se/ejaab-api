package matching

import (
	"net/http"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/storage"
)

const (
	verifyFirst          = `{"errors":[],"message":"Please verify your identity first.","statusCode":403}`
	candidateVerifyFirst = `{"errors":[],"message":"The candidate must verify their identity first.","statusCode":403}`
)

// expectBlurredCard searches and expects one card with only an age, a city and a profession.
func (a *app) expectBlurredCard(t *testing.T, token, body, city, profession string) {
	t.Helper()
	expect(t, a.search(token, body), http.StatusOK, `{"blurred":true,"data":[{"age":26,"city":`+city+
		`,"profession":`+profession+`}],"meta":{"page":1,"pageSize":20,"total":1}}`)
}

func TestAnUnverifiedUserSeesOnlyAgeCityAndProfession(t *testing.T) {
	t.Parallel()
	a := newAppWith(t, storage.Bucket{}) // no photo is shown, so the photo storage isn't needed
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.change(t, "Hafsa", "profession_id = $1", a.option(t, "profession", "Doctor"))
	a.addPhotos(t, "Hafsa")

	for _, status := range []string{"not_submitted", "pending", "rejected", "expired"} {
		a.change(t, "Ali", "verification_status = '"+status+"'")
		a.expectBlurredCard(t, ali, `{}`, `"Lahore"`, `"Doctor"`)
	}

	// What she hides from verified users is hidden here too.
	for _, level := range []string{"only_me", "accepted_connections"} {
		a.exec(t, "INSERT INTO field_visibility SELECT id, 'residence', $1 FROM candidates WHERE first_name = 'Hafsa'", level)
		a.expectBlurredCard(t, ali, `{}`, `null`, `"Doctor"`)
		a.exec(t, "INSERT INTO field_visibility SELECT id, 'profession', $1 FROM candidates WHERE first_name = 'Hafsa'", level)
		a.expectBlurredCard(t, ali, `{}`, `null`, `null`)
		a.exec(t, "DELETE FROM field_visibility")
	}
}

func TestARepresentativeSeesBlurredCardsUntilBothAreVerified(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	farhan := a.represent(t, "Farhan", "Ali", "assistant", "browse")
	const sect = `{"filters":[{"field":"sect","values":["sunni"]}]}`

	a.exec(t, "UPDATE representatives SET verification_status = 'pending'")
	a.expectBlurredCard(t, farhan, `{}`, `"Lahore"`, `null`)
	expect(t, a.search(farhan, sect), http.StatusForbidden, verifyFirst)

	a.exec(t, "UPDATE representatives SET verification_status = 'verified'")
	a.change(t, "Ali", "verification_status = 'pending'")
	a.expectBlurredCard(t, farhan, `{}`, `"Lahore"`, `null`)
	expect(t, a.search(farhan, sect), http.StatusForbidden, candidateVerifyFirst)

	a.change(t, "Ali", "verification_status = 'verified'")
	a.expectFound(t, farhan, `{}`, "Hafsa")

	// Being unverified doesn't replace the permission.
	a.change(t, "Ali", "verification_status = 'pending'")
	a.exec(t, "UPDATE representative_links SET permissions = '{edit_profile}'")
	expect(t, a.search(farhan, `{}`), http.StatusForbidden, noPermission)
}

func TestAnUnverifiedUserFiltersOnlyOnWhatTheCardTells(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	doctor, lahore := a.option(t, "profession", "Doctor"), a.option(t, "city", "Lahore")
	a.change(t, "Hafsa", "profession_id = $1", doctor)
	a.candidate(t, "Sara", "female")
	a.change(t, "Sara", "date_of_birth = '1980-01-01', country = 'GB', city_id = NULL")
	a.change(t, "Ali", "verification_status = 'pending'")

	allowed := []string{
		`{"field":"age","min":25,"max":30}`, `{"field":"country","values":["PK"]}`,
		`{"field":"city","values":["` + lahore + `"]}`, `{"field":"profession","values":["` + doctor + `"]}`,
	}
	for _, filter := range allowed {
		a.expectBlurredCard(t, ali, `{"filters":[`+filter+`]}`, `"Lahore"`, `"Doctor"`)
	}

	isAllowed := map[string]bool{"age": true, "country": true, "city": true, "profession": true}
	for field := range searchFields {
		if !isAllowed[field] { // refused even next to one that is allowed
			expect(t, a.search(ali, `{"filters":[`+allowed[0]+`,{"field":"`+field+`","values":["x"]}]}`),
				http.StatusForbidden, verifyFirst)
		}
	}
	expectFieldError(t, a.search(ali, `{"filters":[{"field":"caste","values":["x"]}]}`), "filters[0].field", chooseOptions)

	// Whoever hides the city is not found with it, so the filter tells nothing.
	a.exec(t, "INSERT INTO field_visibility SELECT id, 'residence', 'only_me' FROM candidates")
	expect(t, a.search(ali, `{"filters":[`+allowed[2]+`]}`), http.StatusOK,
		`{"blurred":true,"data":[],"meta":{"page":1,"pageSize":20,"total":0}}`)
}
