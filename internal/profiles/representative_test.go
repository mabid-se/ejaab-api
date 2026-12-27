package profiles

import (
	"net/http"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const onlyCandidateMessage = `{"errors":[],"message":"Only the candidate can change this.","statusCode":403}`

// representative signs up someone who made a draft for a candidate called Ali.
func (a *app) representative(t *testing.T, name string) string {
	t.Helper()
	token := a.signUp(t, name, "representative")
	a.exec(t, `WITH
		father AS (INSERT INTO representatives (account_id, first_name)
			SELECT id, 'Farhan' FROM accounts WHERE email = $1 RETURNING account_id),
		ali AS (INSERT INTO candidates (first_name, gender, date_of_birth, country)
			VALUES ('Ali', 'male', now() - interval '26 years 1 month', 'PK') RETURNING id)
		INSERT INTO representative_links (candidate_id, account_id, relationship, role, permissions)
		SELECT ali.id, father.account_id, 'father', 'full_manager', ARRAY['edit_profile', 'upload_photos', 'browse', 'shortlist',
			'send_invitations', 'send_messages', 'read_conversations'] FROM ali, father`, name+"@example.com")
	return token
}

func TestARepresentativeReadsTheDraft(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan")

	a.expectPart(t, farhan, "basics", `{"age":26,"city":null,"country":"PK","firstName":"Ali","gender":"male",`+
		`"lastName":null,"nationalities":[],"origin":null}`)
	a.expectPart(t, farhan, "missing", `["nationalities","city","maritalStatus","sect","photo"]`)
}

func TestARepresentativeFillsInEverySection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan, bilal := a.representative(t, "farhan"), a.representative(t, "bilal")

	for _, section := range []struct{ url, body string }{
		{basicsURL, basics(a.city(t, "Lahore"), map[string]any{"firstName": "Ali"})},
		{workURL, `{"jobTitle":"Engineer"}`},
		{languagesURL, `{"heightCm":180,"languages":[]}`},
		{textsURL, `{"aboutMe":"I like books."}`},
		{religionURL, `{"sect":"sunni"}`},
		{maritalURL, `{"maritalStatus":"never_married"}`},
		{familyURL, `{"relocationCountries":[]}`},
		{careerURL, `{"smoking":"never"}`},
	} {
		if res := a.send("PUT", section.url, farhan, section.body); res.Code != http.StatusNoContent {
			t.Errorf("%s: expected 204, got %d %s", section.url, res.Code, res.Body)
		}
	}
	a.prefer(t, farhan, "smoking", `{"values":["never"]}`)
	a.prefer(t, farhan, "age", `{"min":25}`)
	expect(t, a.send("DELETE", preferencesURL+"/age", farhan, ""), http.StatusNoContent, "")
	first, second, third := a.addPhoto(t, farhan), a.addPhoto(t, farhan), a.addPhoto(t, farhan)
	expect(t, a.send("PUT", photosURL+"/order", farhan, ids(third.ID, first.ID, second.ID)), http.StatusNoContent, "")
	expect(t, a.send("DELETE", photosURL+"/"+first.ID, farhan, ""), http.StatusNoContent, "")

	a.expectPart(t, farhan, "missing", `[]`)
	a.expectPreferences(t, farhan, `{"field":"smoking","level":"preferred","values":["never"]}`)
	a.expectPhotos(t, farhan, third.ID, second.ID)

	// Bilal manages another profile, which is still empty. He sees nothing of Ali's.
	a.expectPart(t, bilal, "missing", `["nationalities","city","maritalStatus","sect","photo"]`)
	a.expectPreferences(t, bilal)
	a.expectPhotos(t, bilal)
	expect(t, a.send("DELETE", photosURL+"/"+second.ID, bilal, ""), http.StatusNotFound,
		`{"errors":[],"message":"Photo not found.","statusCode":404}`)
	a.expectPhotos(t, farhan, third.ID, second.ID)
}

func TestARepresentativeNeverOpensOrChangesPrivacy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan")
	photo := a.addPhoto(t, farhan)
	const settings = `SELECT concat(who_can_invite, album_visibility, blur_until_accepted, first_name_only, phone_number,
		(SELECT count(*) FROM field_visibility), (SELECT string_agg(visibility, '') FROM photos)) FROM candidates`
	before := a.query(t, settings)

	expect(t, a.send("GET", privacyURL, farhan, ""), http.StatusForbidden, onlyCandidateMessage)
	for _, change := range changes {
		expect(t, a.send(change.method, change.url, farhan, change.body), http.StatusForbidden, onlyCandidateMessage)
	}
	expect(t, a.send("PUT", visibilityURL(photo.ID), farhan, `{"visibility":"only_me"}`), http.StatusForbidden, onlyCandidateMessage)
	// The rule comes before any other problem in the request.
	expect(t, a.send("PUT", phoneURL, farhan, `{}`), http.StatusForbidden, onlyCandidateMessage)

	if after := a.query(t, settings); after != before {
		t.Errorf("expected %s, got %s", before, after)
	}
}

func TestNobodyOpensOrChangesACancelledDraft(t *testing.T) {
	t.Parallel()
	for name, cancel := range map[string]string{
		"hidden draft": "UPDATE candidates SET deleted_at = now()",
		"ended link":   "UPDATE representative_links SET status = 'ended', ended_at = now()",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			farhan := a.representative(t, "farhan")
			a.exec(t, cancel)

			for _, url := range []string{"/api/v1/profile", preferencesURL, photosURL, privacyURL} {
				expect(t, a.send("GET", url, farhan, ""), http.StatusConflict, noProfile)
			}
			expect(t, a.send("PUT", careerURL, farhan, `{"smoking":"never"}`), http.StatusConflict, noProfile)
			expect(t, a.send("POST", photosURL, farhan, testr2.Picture(t, 400, 400)), http.StatusConflict, noProfile)
		})
	}
}

func TestTheCandidateAndTheRepresentativeShareOneProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan")
	ali := a.signUp(t, "ali", "candidate")
	a.exec(t, "UPDATE candidates SET account_id = id_of.id FROM accounts AS id_of WHERE email = 'ali@example.com'") // M2-19

	expect(t, a.send("PUT", textsURL, farhan, `{"aboutMe":"I like books."}`), http.StatusNoContent, "")
	a.expectPart(t, ali, "texts", `{"aboutMe":"I like books.","aboutMyFamily":null,"lookingFor":null}`)
	for _, change := range changes {
		expect(t, a.send(change.method, change.url, ali, change.body), http.StatusNoContent, "")
		expect(t, a.send(change.method, change.url, farhan, change.body), http.StatusForbidden, onlyCandidateMessage)
	}

	a.exec(t, "UPDATE accounts SET deleted_at = now() WHERE email = 'farhan@example.com'")
	if res := a.send("GET", "/api/v1/profile", farhan, ""); res.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for a deleted account, got %d %s", res.Code, res.Body)
	}
	a.expectPart(t, ali, "missing", `["nationalities","city","maritalStatus","sect","photo"]`)
}

func TestTheProfileSaysWhereTheConsentStands(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	farhan := a.representative(t, "farhan")
	a.expectPart(t, farhan, "consentStatus", `"waiting"`)

	// Ali agrees with his link, which internal/accounts tests.
	ali := a.signUp(t, "ali", "candidate")
	a.exec(t, "UPDATE candidates SET account_id = accounts.id FROM accounts WHERE email = 'ali@example.com'")
	a.exec(t, `INSERT INTO consents (candidate_id, account_id, representative_id, relationship, consent_text)
		SELECT candidate_id, candidates.account_id, representative_links.account_id, 'father', 'I agree.'
		FROM representative_links JOIN candidates ON candidates.id = candidate_id`)
	a.expectPart(t, farhan, "consentStatus", `"selfie_needed"`)
	a.expectPart(t, ali, "consentStatus", `"selfie_needed"`)

	a.exec(t, "INSERT INTO identity_files (candidate_id, selfie_file) SELECT id, gen_random_uuid() FROM candidates")
	a.expectPart(t, farhan, "consentStatus", `"complete"`)
	a.expectPart(t, ali, "consentStatus", `"complete"`)
}
