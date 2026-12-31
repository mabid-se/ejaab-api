package matching

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const (
	mainPhoto   = "11111111-1111-4111-8111-111111111111"
	secondPhoto = "22222222-2222-4222-8222-222222222222"
)

// addPhotos gives a candidate two photos. The main one is the first.
func (a *app) addPhotos(t *testing.T, name string) {
	t.Helper()
	a.exec(t, `INSERT INTO photos (id, candidate_id, position)
		SELECT unnest(ARRAY[$1, $2]::uuid[]), id, unnest(ARRAY[2, 1]) FROM candidates WHERE first_name = $3`,
		secondPhoto, mainPhoto, name)
}

func TestACardHasOnlyWhatTheSearcherMaySee(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.change(t, "Hafsa", "profession_id = $1", a.option(t, "profession", "Doctor"))
	id := a.query(t, "SELECT id::text FROM candidates WHERE first_name = 'Hafsa'")
	expectCard := func(lastName, country, city, profession string) {
		t.Helper()
		expect(t, a.search(ali, `{}`), http.StatusOK, `{"blurred":false,"data":[{"age":26,"city":`+city+`,"country":`+country+
			`,"firstName":"Hafsa","id":"`+id+`","lastName":`+lastName+`,"photo":null,"profession":`+profession+
			`,"relation":"none","shortlisted":false}],"meta":{"page":1,"pageSize":20,"total":1}}`)
	}

	expectCard(`"Khan"`, `"PK"`, `"Lahore"`, `"Doctor"`)
	a.change(t, "Hafsa", "first_name_only = true")
	expectCard(`null`, `"PK"`, `"Lahore"`, `"Doctor"`)
	for _, hidden := range []string{"only_me", "accepted_connections"} {
		a.exec(t, "INSERT INTO field_visibility SELECT id, 'residence', $1 FROM candidates", hidden)
		expectCard(`null`, `null`, `null`, `"Doctor"`)
		a.exec(t, "INSERT INTO field_visibility SELECT id, 'profession', $1 FROM candidates", hidden)
		expectCard(`null`, `null`, `null`, `null`)
		a.exec(t, "DELETE FROM field_visibility")
	}
	a.exec(t, "INSERT INTO field_visibility SELECT id, 'profession', 'verified_users' FROM candidates")
	expectCard(`null`, `"PK"`, `"Lahore"`, `"Doctor"`)

	// An answer that she never gave looks the same as a hidden one.
	a.change(t, "Hafsa", "profession_id = NULL, city_id = NULL")
	expectCard(`null`, `"PK"`, `null`, `null`)
}

func TestACardShowsTheFirstPhotoThatTheSearcherMaySee(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.addPhotos(t, "Hafsa")
	expectPhoto := func(want string) {
		t.Helper()
		photo := a.find(t, ali, `{}`).Data[0].Photo
		switch {
		case want == "" && photo != nil:
			t.Error("expected no photo")
		case want != "" && (photo == nil || photo.Blurred || !strings.Contains(photo.URL, "/"+want+"?")):
			t.Errorf("expected the photo %s, got %+v", want, photo)
		}
	}

	expectPhoto(mainPhoto)
	for _, level := range []string{"only_me", "accepted_connections"} {
		a.exec(t, "UPDATE photos SET visibility = $2 WHERE id = $1", mainPhoto, level)
		expectPhoto(secondPhoto)
	}
	a.exec(t, "UPDATE photos SET visibility = 'verified_users'")
	expectPhoto(mainPhoto)

	// The album is stricter than the level of a photo.
	for _, level := range []string{"only_me", "accepted_connections"} {
		a.change(t, "Hafsa", "album_visibility = '"+level+"'")
		expectPhoto("")
	}
	a.change(t, "Hafsa", "album_visibility = 'verified_users'")
	expectPhoto(mainPhoto)

	a.exec(t, "UPDATE photos SET removed_at = now() WHERE id = $1", mainPhoto)
	expectPhoto(secondPhoto)
	a.exec(t, "UPDATE photos SET removed_at = now()")
	expectPhoto("")
}

func TestABlurredPhotoLeadsOnlyToItsBlurredCopy(t *testing.T) {
	t.Parallel()
	r2, bucket := testr2.New(t)
	a := newAppWith(t, bucket)
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.addPhotos(t, "Hafsa")
	for _, id := range []string{mainPhoto, secondPhoto} {
		for file, content := range map[string]string{id: "clear", id + "-blurred": "copy"} {
			if err := bucket.SaveJPEG(t.Context(), file, []byte(content)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(r2.Files()) != 4 {
		t.Fatal("expected two photos with a copy")
	}
	// expectOpens follows the link on her card, as the app does.
	expectOpens := func(photo, content string, blurred bool) {
		t.Helper()
		shown := a.find(t, ali, `{}`).Data[0].Photo
		if shown == nil || shown.Blurred != blurred || !strings.Contains(shown.URL, "/"+photo) {
			t.Fatalf("expected the photo %s with blurred %t, got %+v", photo, blurred, shown)
		}
		res, err := http.Get(shown.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if body, err := io.ReadAll(res.Body); err != nil || string(body) != content {
			t.Errorf("expected the %s file, got %q %v", content, body, err)
		}
	}

	a.change(t, "Hafsa", "blur_until_accepted = true")
	if photo := a.find(t, ali, `{}`).Data[0].Photo; photo != nil {
		t.Errorf("expected no photo, because the old photos have no copy, got %+v", photo)
	}
	a.exec(t, "UPDATE photos SET has_blurred_copy = true")
	expectOpens(mainPhoto, "copy", true)
	a.exec(t, "UPDATE photos SET visibility = 'only_me' WHERE id = $1", mainPhoto)
	expectOpens(secondPhoto, "copy", true)
	a.change(t, "Hafsa", "album_visibility = 'only_me'") // blur doesn't open a closed album
	if photo := a.find(t, ali, `{}`).Data[0].Photo; photo != nil {
		t.Errorf("expected no photo from a closed album, got %+v", photo)
	}
	a.change(t, "Hafsa", "album_visibility = 'verified_users', blur_until_accepted = false")
	expectOpens(secondPhoto, "clear", false)
}

func TestSearchSaysWhenThePhotoStorageIsOff(t *testing.T) {
	t.Parallel()
	a := newAppWith(t, storage.Bucket{})
	ali := a.candidate(t, "Ali", "male")
	a.candidate(t, "Hafsa", "female")
	a.expectFound(t, ali, `{}`, "Hafsa") // without photos nothing is missing
	a.addPhotos(t, "Hafsa")

	expect(t, a.search(ali, `{}`), http.StatusServiceUnavailable,
		`{"errors":[],"message":"Photos are not available right now. Please try again.","statusCode":503}`)
}
