package accounts

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	rolesURL = "/api/v1/profile/representatives"

	onlyCandidateMay   = `{"errors":[],"message":"Only the candidate can change this.","statusCode":403}`
	noRepresentative   = `{"errors":[],"message":"Representative not found.","statusCode":404}`
	roleProblemText    = "Please choose a role."
	permissionsProblem = "Please choose from the options."
	browseAndShortlist = `["browse","shortlist"]`
	onlyReads          = `["read_conversations"]`
)

// aliAndFarhan signs up Farhan with his draft, and Ali, who agrees to it. It returns the
// address with which Ali changes what Farhan may do.
func (a *app) aliAndFarhan(t *testing.T) (ali, farhan, url string) {
	t.Helper()
	farhan = a.withDraft(t, "farhan@example.com")
	ali = a.joins(t, farhan, "ali@example.com")
	return ali, farhan, a.representativeURL(t, ali)
}

// representativeURL returns the address of a candidate's only representative.
func (a *app) representativeURL(t *testing.T, candidate string) string {
	t.Helper()
	res := a.send("GET", rolesURL, candidate, "")
	var list struct{ Data []struct{ ID string } }
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || len(list.Data) != 1 {
		t.Fatalf("expected one representative, got %d %s", res.Code, res.Body)
	}
	return rolesURL + "/" + list.Data[0].ID
}

// farhanAs is Farhan in the answers to Ali.
func farhanAs(url, role, permissions string) string {
	return `{"id":"` + strings.TrimPrefix(url, rolesURL+"/") + `","name":"Farhan Ahmed","permissions":` + permissions +
		`,"relationship":"father","role":"` + role + `","status":"active"}`
}

// expectRole checks what Ali sees, and what Farhan's own account says.
func (a *app) expectRole(t *testing.T, ali, farhan, url, role, permissions string) {
	t.Helper()
	expect(t, a.send("GET", rolesURL, ali, ""), http.StatusOK,
		`{"data":[`+farhanAs(url, role, permissions)+`],"meta":{"page":1,"pageSize":1,"total":1}}`)
	own := strings.NewReplacer("waiting", "selfie_needed", "full_manager", role, everyPermission, permissions).Replace(aliAsSon)
	a.expectRepresentative(t, farhan, own)
}

func TestTheCandidateSeesTheirRepresentatives(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan, url := a.aliAndFarhan(t)

	a.expectRole(t, ali, farhan, url, "full_manager", everyPermission)

	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")
	a.saveDetails(t, hafsa, "female", "2000-05-31")
	const nobody = `{"data":[],"meta":{"page":1,"pageSize":0,"total":0}}`
	expect(t, a.send("GET", rolesURL, hafsa, ""), http.StatusOK, nobody)
	a.exec(t, "UPDATE representative_links SET status = 'ended', ended_at = now()")
	expect(t, a.send("GET", rolesURL, ali, ""), http.StatusOK, nobody)
	expect(t, a.send("PATCH", url, ali, `{"role":"wali"}`), http.StatusNotFound, noRepresentative)
}

func TestAnotherRoleBringsItsOwnPermissions(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan, url := a.aliAndFarhan(t)

	// The list is always answered in the same order, and each permission once.
	for _, c := range []struct{ body, role, permissions string }{
		{`{"role":"assistant"}`, "assistant", browseAndShortlist},
		{`{"role":"wali"}`, "wali", onlyReads},
		{`{"role":"full_manager","permissions":null}`, "full_manager", everyPermission},
		{`{"permissions":["browse","edit_profile","browse"]}`, "full_manager", `["edit_profile","browse"]`},
		{`{"role":"full_manager"}`, "full_manager", `["edit_profile","browse"]`}, // not another role, so nothing changes
		{`{"role":"assistant","permissions":["shortlist","upload_photos"]}`, "assistant", `["upload_photos","shortlist"]`},
		{`{"permissions":[]}`, "assistant", `[]`},
		{`{"permissions":["send_messages","read_conversations"]}`, "assistant", `["send_messages","read_conversations"]`},
		{`{"role":"wali"}`, "wali", onlyReads},
		{`{"role":"assistant","permissions":["browse"]}`, "assistant", `["browse"]`},
	} {
		expect(t, a.send("PATCH", url, ali, c.body), http.StatusOK, farhanAs(url, c.role, c.permissions))
		a.expectRole(t, ali, farhan, url, c.role, c.permissions)
	}
}

func TestAWrongRoleOrPermissionChangesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan, url := a.aliAndFarhan(t)
	refuse := func(body, field, message string) {
		t.Helper()
		expect(t, a.send("PATCH", url, ali, body), http.StatusBadRequest, fieldError(field, message))
	}

	refuse(`{}`, "role", roleProblemText)
	refuse(`{"role":""}`, "role", roleProblemText)
	refuse(`{"role":"owner","permissions":["browse"]}`, "role", roleProblemText)
	refuse(`{"role":"assistant","permissions":["accept_invitations"]}`, "permissions", permissionsProblem)
	refuse(`{"permissions":["browse","delete_profile"]}`, "permissions", permissionsProblem)
	refuse(`{"permissions":["change_roles"]}`, "permissions", permissionsProblem)
	refuse(`{"permissions":["send_messages"]}`, "permissions", permissionsProblem) // it needs read_conversations
	refuse(`{"role":"wali","permissions":["read_conversations","browse"]}`, "permissions", permissionsProblem)
	a.expectRole(t, ali, farhan, url, "full_manager", everyPermission)

	expect(t, a.send("PATCH", url, ali, `{"role":"wali"}`), http.StatusOK, farhanAs(url, "wali", onlyReads))
	refuse(`{"permissions":["edit_profile"]}`, "permissions", permissionsProblem)
	refuse(`{"permissions":[]}`, "permissions", permissionsProblem)
	a.expectRole(t, ali, farhan, url, "wali", onlyReads)
}

func TestOnlyTheCandidateOpensAndChangesTheirRepresentatives(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan, url := a.aliAndFarhan(t)
	hafsa := a.signUp(t, "hafsa@example.com")
	a.choose(t, hafsa, "candidate")
	bilal := a.representative(t, "bilal@example.com") // manages nobody
	sendBoth := func(token string, status int, want string) {
		t.Helper()
		for _, res := range []*httptest.ResponseRecorder{
			a.send("GET", rolesURL, token, ""), a.send("PATCH", url, token, `{"role":"assistant"}`),
		} {
			expect(t, res, status, want)
		}
	}

	sendBoth(farhan, http.StatusForbidden, onlyCandidateMay)
	expect(t, a.send("PATCH", url, farhan, `{"role":"owner"}`), http.StatusForbidden, onlyCandidateMay)
	sendBoth(bilal, http.StatusConflict, noProfile)
	sendBoth(hafsa, http.StatusConflict, noProfile) // no gender and date of birth yet
	sendBoth("", http.StatusUnauthorized, logInAgain)

	a.saveDetails(t, hafsa, "female", "2000-05-31")
	for _, other := range []string{url, rolesURL + "/22222222-2222-4222-8222-222222222222", rolesURL + "/farhan"} {
		expect(t, a.send("PATCH", other, hafsa, `{"role":"assistant"}`), http.StatusNotFound, noRepresentative)
		expect(t, a.send("PATCH", other, hafsa, `{"role":"owner"}`), http.StatusNotFound, noRepresentative)
	}
	a.expectRole(t, ali, farhan, url, "full_manager", everyPermission)

	a.pool.Close()
	sendBoth(ali, http.StatusInternalServerError, serverError)
}

func TestNoRoleLetsARepresentativeDeleteTheProfile(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali, farhan, url := a.aliAndFarhan(t)

	for _, role := range []string{"full_manager", "assistant", "wali"} {
		if res := a.send("PATCH", url, ali, `{"role":"`+role+`"}`); res.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d %s", res.Code, res.Body)
		}
		expect(t, a.send("DELETE", draftURL, farhan, ""), http.StatusConflict, onlyCandidateNow)
	}
	a.expectCount(t, 1, "candidates WHERE deleted_at IS NULL")
}
