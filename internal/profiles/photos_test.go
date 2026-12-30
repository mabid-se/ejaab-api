package profiles

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/testr2"
)

const photosURL = "/api/v1/profile/photos"

type photo struct{ ID, URL, Visibility string }

// addPhoto adds a photo and expects that to work.
func (a *app) addPhoto(t *testing.T, token string) photo {
	t.Helper()
	return readPhoto(t, a.send("POST", photosURL, token, testr2.Picture(t, 400, 400)))
}

func readPhoto(t *testing.T, res *httptest.ResponseRecorder) photo {
	t.Helper()
	var added photo
	if err := json.Unmarshal(res.Body.Bytes(), &added); err != nil || res.Code != http.StatusCreated || added.ID == "" {
		t.Fatalf("expected 201 and a photo, got %d %s", res.Code, res.Body)
	}
	return added
}

// photos opens the list of photos.
func (a *app) photos(t *testing.T, token string) []photo {
	t.Helper()
	res := a.send("GET", photosURL, token, "")
	var list struct {
		Data []photo
		Meta struct{ Page, PageSize, Total int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &list); err != nil || res.Code != http.StatusOK || list.Data == nil {
		t.Fatalf("expected 200 and a list, got %d %s", res.Code, res.Body)
	}
	if n := len(list.Data); list.Meta.Page != 1 || list.Meta.PageSize != n || list.Meta.Total != n {
		t.Errorf("expected page 1 with all %d photos, got %+v", n, list.Meta)
	}
	return list.Data
}

// expectPhotos checks which photos there are, in their order.
func (a *app) expectPhotos(t *testing.T, token string, want ...string) {
	t.Helper()
	var got []string
	for _, one := range a.photos(t, token) {
		got = append(got, one.ID)
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("expected the photos %v, got %v", want, got)
	}
}

// open opens a link as an app does, without a login.
func open(t *testing.T, link string) string {
	t.Helper()
	res, err := http.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("expected the link to work, got %d %v", res.StatusCode, err)
	}
	return string(body)
}

func TestACandidateAddsAPhotoAndOpensItWithALink(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	a.expectPhotos(t, hafsa)

	added := readPhoto(t, a.send("POST", photosURL, hafsa, testr2.Picture(t, 640, 480)))

	list := a.photos(t, hafsa)
	if len(list) != 1 || list[0].ID != added.ID {
		t.Fatalf("expected only the photo %s, got %v", added.ID, list)
	}
	for _, link := range []string{added.URL, list[0].URL} {
		// R2 itself refuses the link after this many seconds: 15 minutes.
		if !strings.Contains(link, "X-Amz-Expires=900&") {
			t.Error("the link doesn't stop working after 15 minutes")
		}
		img, err := jpeg.Decode(strings.NewReader(open(t, link)))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 640 || img.Bounds().Dy() != 480 {
			t.Errorf("expected 640 by 480, got %v", img.Bounds())
		}
		if got := color.GrayModel.Convert(img.At(320, 240)).(color.Gray).Y; got < 195 || got > 205 {
			t.Errorf("expected the same picture, with grey 200, got %d", got)
		}
	}
}

func TestANewPhotoGetsATinyBlurredCopy(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	// The left half is black and the right half is white, with thin lines everywhere.
	img := image.NewGray(image.Rect(0, 0, 640, 480))
	for y := range 480 {
		for x := range 640 {
			if x >= 320 != (x%8 == 0) {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	var sent bytes.Buffer
	if err := jpeg.Encode(&sent, img, nil); err != nil {
		t.Fatal(err)
	}

	added := readPhoto(t, a.send("POST", photosURL, hafsa, sent.String()))

	files := a.r2.Files()
	small, err := jpeg.Decode(strings.NewReader(files[added.ID+"-blurred"]))
	if err != nil || len(files) != 2 {
		t.Fatalf("expected the photo and a blurred JPEG, got %d files and %v", len(files), err)
	}
	if small.Bounds().Dx() != 16 || small.Bounds().Dy() != 12 {
		t.Errorf("expected 16 by 12 pixels, got %v", small.Bounds())
	}
	// The halves are still there, but the lines became part of one grey: 1 of 8 is different.
	grey := func(x int) int { return int(color.GrayModel.Convert(small.At(x, 6)).(color.Gray).Y) }
	if left, right := grey(3), grey(12); left < 17 || left > 47 || right < 208 || right > 238 {
		t.Errorf("expected a grey of about 32 and 223, got %d and %d", left, right)
	}
	if got := a.query(t, "SELECT has_blurred_copy::text FROM photos"); got != "true" {
		t.Error("the photo doesn't say that it has a copy")
	}
}

func TestAVeryWideOrHighPhotoGetsACopyToo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	for _, c := range []struct{ width, height, wantHeight int }{{4096, 400, 2}, {400, 4096, 164}} {
		added := readPhoto(t, a.send("POST", photosURL, hafsa, testr2.Picture(t, c.width, c.height)))
		size, err := jpeg.DecodeConfig(strings.NewReader(a.r2.Files()[added.ID+"-blurred"]))
		if err != nil || size.Width != 16 || size.Height != c.wantHeight {
			t.Errorf("expected 16 by %d, got %d by %d %v", c.wantHeight, size.Width, size.Height, err)
		}
	}
}

func TestThePlaceAndTimeInsideAPhotoAreRemoved(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	photo := testr2.WithHiddenData(testr2.Picture(t, 400, 400))

	added := readPhoto(t, a.send("POST", photosURL, hafsa, photo))

	stored := open(t, added.URL)
	for _, part := range []string{"Exif", "31.5204", "2026:12:01", "after the end"} {
		if strings.Contains(stored, part) {
			t.Errorf("the stored photo still has %q", part)
		}
	}
	if _, err := jpeg.Decode(strings.NewReader(stored)); err != nil {
		t.Error(err)
	}
}

func TestAPhotoMustBeAJPEGOfTheRightSize(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	var asPNG bytes.Buffer
	if err := png.Encode(&asPNG, image.NewGray(image.Rect(0, 0, 500, 500))); err != nil {
		t.Fatal(err)
	}
	good := testr2.Picture(t, 400, 400)
	const threeMB = 3 * 1024 * 1024
	fill := func(size int) string { return good + strings.Repeat("x", size-len(good)) }

	for name, body := range map[string]string{
		"empty": "", "text": "not a picture", "PNG": asPNG.String(), "only half": good[:len(good)/2],
		"too narrow": testr2.Picture(t, 399, 400), "too low": testr2.Picture(t, 400, 399),
		"too wide": testr2.Picture(t, 4097, 400), "too high": testr2.Picture(t, 400, 4097), "over 3 MB": fill(threeMB + 1),
	} {
		t.Run(name, func(t *testing.T) {
			expectFieldError(t, a.send("POST", photosURL, hafsa, body), "photo",
				"Please choose a JPEG photo of up to 3 MB, at least 400 pixels wide and high.")
		})
	}
	a.expectPhotos(t, hafsa)
	if n := len(a.r2.Files()); n != 0 {
		t.Errorf("expected no stored files, got %d", n)
	}

	for _, body := range []string{good, testr2.Picture(t, 4096, 400), testr2.Picture(t, 400, 4096), fill(threeMB)} {
		readPhoto(t, a.send("POST", photosURL, hafsa, body))
	}
}

// addPhotoRows fills a profile with photos that have no file.
func (a *app) addPhotoRows(t *testing.T, name string, count int, removed bool, age string) {
	t.Helper()
	a.exec(t, `INSERT INTO photos (id, candidate_id, position, created_at, removed_at)
		SELECT gen_random_uuid(), candidates.id, n, now() - $3::text::interval, CASE WHEN $4 THEN now() END
		FROM generate_series(1, $2::integer) AS n, candidates JOIN accounts ON accounts.id = account_id WHERE email = $1`,
		name+"@example.com", count, age, removed)
}

func tooManyPhotos(limit int) string {
	return fmt.Sprintf(`{"errors":[],"message":"You can have up to %d photos. Please remove one first.","statusCode":409}`, limit)
}

func TestACandidateCanHaveUpTo16PhotosAndAdminsCanChangeThat(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	a.addPhotoRows(t, "hafsa", 15, false, "2 days")
	small := testr2.Picture(t, 400, 400)

	a.addPhoto(t, hafsa)
	expect(t, a.send("POST", photosURL, hafsa, small), http.StatusConflict, tooManyPhotos(16))
	a.addPhoto(t, ali) // her photos don't count for him

	a.exec(t, "UPDATE settings SET value = '17' WHERE key = 'max_photos'")
	last := a.addPhoto(t, hafsa)
	expect(t, a.send("POST", photosURL, hafsa, small), http.StatusConflict, tooManyPhotos(17))
	expect(t, a.send("DELETE", photosURL+"/"+last.ID, hafsa, ""), http.StatusNoContent, "")
	a.addPhoto(t, hafsa) // a removed photo makes room

	a.exec(t, "DELETE FROM settings WHERE key = 'max_photos'") // the API never guesses a limit
	if res := a.send("POST", photosURL, hafsa, small); res.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d %s", res.Code, res.Body)
	}
}

func TestTwoPhotosAtTheSameMomentCantBothTakeTheLastPlace(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	small := testr2.Picture(t, 400, 400)

	for range 15 { // the requests must overlap, so one try could miss a mistake
		a.exec(t, "DELETE FROM photos")
		a.addPhotoRows(t, "hafsa", 15, false, "2 days")
		before := len(a.r2.Files())

		codes := make([]int, 2)
		var group sync.WaitGroup
		for i := range codes {
			group.Go(func() { codes[i] = a.send("POST", photosURL, hafsa, small).Code })
		}
		group.Wait()

		if codes[0]+codes[1] != http.StatusCreated+http.StatusConflict {
			t.Fatalf("expected one 201 and one 409, got %v", codes)
		}
		if n := len(a.photos(t, hafsa)); n != 16 {
			t.Fatalf("expected 16 photos, got %d", n)
		}
		if n := len(a.r2.Files()) - before; n != 2 {
			t.Fatalf("expected only the photo that was added and its blurred copy, got %d new files", n)
		}
	}
}

// ids writes a request with a new order.
func ids(list ...string) string {
	text, _ := json.Marshal(map[string][]string{"ids": list}) // texts always work
	return string(text)
}

func TestACandidateChangesTheOrder(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	const orderURL = photosURL + "/order"
	expect(t, a.send("PUT", orderURL, hafsa, `{"ids":[]}`), http.StatusNoContent, "") // no photos, nothing to order
	one, two, three := a.addPhoto(t, hafsa).ID, a.addPhoto(t, hafsa).ID, a.addPhoto(t, hafsa).ID
	his := a.addPhoto(t, ali).ID
	a.expectPhotos(t, hafsa, one, two, three)

	expect(t, a.send("PUT", orderURL, hafsa, ids(three, one, two)), http.StatusNoContent, "")
	a.expectPhotos(t, hafsa, three, one, two)

	for _, body := range []string{
		`{}`, `{"ids":null}`, ids(), ids(one, two), ids(one, two, two), ids(one, two, three, three),
		ids(one, two, his), ids(one, two, three, his), ids(one, two, "not an ID"),
	} {
		expectFieldError(t, a.send("PUT", orderURL, hafsa, body), "ids", "Please list each photo once.")
	}
	a.expectPhotos(t, hafsa, three, one, two)
	a.expectPhotos(t, ali, his)

	four := a.addPhoto(t, hafsa).ID
	a.expectPhotos(t, hafsa, three, one, two, four) // a new photo is the last one
}

const photoNotFound = `{"errors":[],"message":"Photo not found.","statusCode":404}`

func TestARemovedPhotoIsGoneAndTheOthersKeepTheirOrder(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa := a.candidate(t, "hafsa", "female")
	one, two, three := a.addPhoto(t, hafsa).ID, a.addPhoto(t, hafsa).ID, a.addPhoto(t, hafsa).ID

	expect(t, a.send("DELETE", photosURL+"/"+one, hafsa, ""), http.StatusNoContent, "")

	a.expectPhotos(t, hafsa, two, three)
	expect(t, a.send("DELETE", photosURL+"/"+one, hafsa, ""), http.StatusNotFound, photoNotFound) // already removed
	expectFieldError(t, a.send("PUT", photosURL+"/order", hafsa, ids(one, two, three)), "ids", "Please list each photo once.")
}

func TestAProfileWithoutAPhotoIsNotComplete(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	const without = `["firstName","nationalities","city","maritalStatus","sect","photo"]`

	a.expectPart(t, hafsa, "missing", without)
	added := a.addPhoto(t, hafsa)
	a.expectPart(t, hafsa, "missing", `["firstName","nationalities","city","maritalStatus","sect"]`)
	a.expectPart(t, ali, "missing", without)
	expect(t, a.send("DELETE", photosURL+"/"+added.ID, hafsa, ""), http.StatusNoContent, "")
	a.expectPart(t, hafsa, "missing", without)
}

func TestNobodyRemovesThePhotoOfSomeoneElse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	hers := a.addPhoto(t, hafsa).ID

	for _, id := range []string{hers, "22222222-2222-4222-8222-222222222222", "not-an-ID"} {
		expect(t, a.send("DELETE", photosURL+"/"+id, ali, ""), http.StatusNotFound, photoNotFound)
	}
	a.expectPhotos(t, hafsa, hers)
	a.expectPhotos(t, ali)
}

func TestWhenTheStorageFailsNothingIsSavedAndTheRestWorks(t *testing.T) {
	t.Parallel()
	const tryAgain = `{"errors":[],"message":"Photos are not available right now. Please try again.","statusCode":503}`
	small := testr2.Picture(t, 400, 400)

	t.Run("R2 refuses", func(t *testing.T) {
		a := newApp(t)
		hafsa := a.candidate(t, "hafsa", "female")
		a.r2.Refuse("PUT")
		expect(t, a.send("POST", photosURL, hafsa, small), http.StatusServiceUnavailable, tryAgain)
		a.expectPhotos(t, hafsa)
		if n := a.query(t, "SELECT count(*)::text FROM photos"); n != "0" {
			t.Errorf("expected nothing saved, got %s", n)
		}
		a.expectPart(t, hafsa, "languagesAndHeight", `{"heightCm":null,"languages":[]}`)
	})
	t.Run("R2 refuses only the blurred copy", func(t *testing.T) {
		a := newApp(t)
		hafsa := a.candidate(t, "hafsa", "female")
		puts := 0
		a.r2.BeforePut = func() {
			if puts++; puts == 2 {
				a.r2.Refuse("PUT")
			}
		}
		expect(t, a.send("POST", photosURL, hafsa, small), http.StatusServiceUnavailable, tryAgain)
		a.expectPhotos(t, hafsa)
		if puts != 2 || len(a.r2.Files()) != 0 {
			t.Errorf("expected two tries and no file left, got %d tries and %d files", puts, len(a.r2.Files()))
		}
	})
	t.Run("R2 is not set up", func(t *testing.T) {
		a := newAppWith(t, nil, storage.NewBucket(storage.EUAddress(""), "", "", ""))
		hafsa := a.candidate(t, "hafsa", "female")
		expect(t, a.send("POST", photosURL, hafsa, small), http.StatusServiceUnavailable, tryAgain)
		a.expectPhotos(t, hafsa)
		a.addPhotoRows(t, "hafsa", 1, false, "2 days")
		expect(t, a.send("GET", photosURL, hafsa, ""), http.StatusServiceUnavailable, tryAgain)
		a.expectPart(t, hafsa, "languagesAndHeight", `{"heightCm":null,"languages":[]}`)
	})
}

func TestACandidateCanAdd30PhotosIn24Hours(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hafsa, ali := a.candidate(t, "hafsa", "female"), a.candidate(t, "ali", "male")
	a.addPhotoRows(t, "hafsa", 29, true, "23 hours")
	a.addPhotoRows(t, "hafsa", 5, true, "25 hours") // too long ago to count

	a.addPhoto(t, hafsa) // number 30

	expect(t, a.send("POST", photosURL, hafsa, testr2.Picture(t, 400, 400)), http.StatusTooManyRequests,
		`{"errors":[],"message":"Too many photos today. Please try again tomorrow.","statusCode":429}`)
	if n := len(a.r2.Files()); n != 2 {
		t.Errorf("expected only the 30th photo and its blurred copy, got %d files", n)
	}
	a.addPhoto(t, ali)
}

func TestOnlyALoggedInCandidateHasPhotos(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	requests := []struct{ method, url, body string }{
		{"GET", photosURL, ""}, {"POST", photosURL, testr2.Picture(t, 400, 400)}, {"PUT", photosURL + "/order", `{"ids":[]}`},
		{"DELETE", photosURL + "/22222222-2222-4222-8222-222222222222", ""},
		{"PUT", photosURL + "/22222222-2222-4222-8222-222222222222/visibility", `{"visibility":"only_me"}`},
	}

	for _, token := range []string{a.signUp(t, "hafsa", "candidate"), a.signUp(t, "farhan", "representative")} {
		for _, r := range requests {
			expect(t, a.send(r.method, r.url, token, r.body), http.StatusConflict, noProfile)
		}
	}
	for _, r := range requests {
		if res := a.send(r.method, r.url, "", r.body); res.Code != http.StatusUnauthorized {
			t.Errorf("expected 401, got %d %s", res.Code, res.Body)
		}
	}
	if n := len(a.r2.Files()); n != 0 {
		t.Errorf("expected no stored files, got %d", n)
	}
}
