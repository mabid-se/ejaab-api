package profiles

import (
	"net/http"
	"testing"
)

const (
	neededWhileLive = "This is needed while your profile is live."
	chooseMainFirst = `{"errors":[],"message":"Please choose another main photo first.","statusCode":409}`
	needsOnePhoto   = `{"errors":[],"message":"Your profile needs at least one photo.","statusCode":409}`
)

func TestTheMainPhotoOfAnApprovedProfileCannotBeRemoved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	main, second := a.addPhoto(t, hafsa).ID, a.addPhoto(t, hafsa).ID
	a.exec(t, "UPDATE candidates SET approval_status = 'approved'")

	expect(t, a.send("DELETE", photosURL+"/"+main, hafsa, ""), http.StatusConflict, chooseMainFirst)
	expect(t, a.send("DELETE", photosURL+"/22222222-2222-4222-8222-222222222222", hafsa, ""), http.StatusNotFound, photoNotFound)
	a.expectPhotos(t, hafsa, main, second)

	expect(t, a.send("DELETE", photosURL+"/"+second, hafsa, ""), http.StatusNoContent, "")
	expect(t, a.send("DELETE", photosURL+"/"+main, hafsa, ""), http.StatusConflict, needsOnePhoto)
	a.expectPhotos(t, hafsa, main)

	// While the profile is not live, every photo can go.
	for _, status := range []string{"draft", "pending", "rejected"} {
		a.exec(t, "UPDATE photos SET removed_at = NULL")
		a.exec(t, "UPDATE candidates SET approval_status = $1", status)
		expect(t, a.send("DELETE", photosURL+"/"+main, hafsa, ""), http.StatusNoContent, "")
	}
}

func TestNeededAnswersOfAnApprovedProfileCannotBeEmptied(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	a.exec(t, "UPDATE candidates SET marital_status = 'widowed', sect = 'sunni', approval_status = 'approved'")

	expectFieldError(t, a.send("PUT", maritalURL, hafsa, `{"hasChildren":false}`), "maritalStatus", neededWhileLive)
	expectFieldError(t, a.send("PUT", religionURL, hafsa, `{"prayer":"always"}`), "sect", neededWhileLive)
	if got := a.query(t, "SELECT concat_ws(' ', marital_status, has_children, sect, prayer) FROM candidates"); got != "widowed sunni" {
		t.Errorf("expected no change, got %s", got)
	}

	// Another answer is fine.
	expect(t, a.send("PUT", maritalURL, hafsa, `{"maritalStatus":"divorced"}`), http.StatusNoContent, "")
	expect(t, a.send("PUT", religionURL, hafsa, `{"sect":"prefer_not_to_say"}`), http.StatusNoContent, "")
}
