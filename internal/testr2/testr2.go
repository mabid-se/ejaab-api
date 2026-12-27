// Package testr2 gives tests a fake Cloudflare R2, so they never use the real one.
// Only tests import it, so it is not part of the built server.
package testr2

import (
	"bytes"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mabid-se/ejaab-api/internal/storage"
)

// Fake keeps files in memory. Like R2, it only opens a file with a signed link.
type Fake struct {
	// BeforePut, if set, runs before a file is stored, to change something meanwhile.
	BeforePut func()

	mu    sync.Mutex // the tests also send requests at the same moment
	files map[string][]byte
	down  string // refuses these methods, such as "PUT DELETE"
}

// New starts a fake R2 with one empty bucket.
func New(t *testing.T) (*Fake, storage.Bucket) {
	t.Helper()
	r2 := &Fake{files: map[string][]byte{}}
	server := httptest.NewServer(r2)
	t.Cleanup(server.Close)
	return r2, storage.NewBucket(server.URL, "fake-key", "fake-secret", "bucket")
}

func (r2 *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if r.Method == "PUT" && r2.BeforePut != nil {
		r2.BeforePut()
	}
	r2.mu.Lock()
	defer r2.mu.Unlock()
	file, found := strings.CutPrefix(r.URL.Path, "/bucket/")
	signed := r.Header.Get("Authorization") != "" || r.URL.Query().Get("X-Amz-Signature") != ""
	switch {
	case strings.Contains(r2.down, r.Method) || !found || !signed:
		w.WriteHeader(http.StatusForbidden)
	case r.Method == "PUT":
		if r.Header.Get("Content-Type") != "image/jpeg" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		r2.files[file] = body
	case r.Method == "DELETE":
		delete(r2.files, file)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == "GET" && r2.files[file] != nil:
		w.Write(r2.files[file])
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// Refuse makes R2 refuse these methods from now on, such as "PUT DELETE".
func (r2 *Fake) Refuse(methods string) {
	r2.mu.Lock()
	defer r2.mu.Unlock()
	r2.down = methods
}

// Files returns a copy of what is stored.
func (r2 *Fake) Files() map[string]string {
	r2.mu.Lock()
	defer r2.mu.Unlock()
	files := map[string]string{}
	for name, content := range r2.files {
		files[name] = string(content)
	}
	return files
}

// Picture makes a JPEG of this size in one colour.
func Picture(t *testing.T, width, height int) string {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, width, height))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	var file bytes.Buffer
	if err := jpeg.Encode(&file, img, nil); err != nil {
		t.Fatal(err)
	}
	return file.String()
}

// WithHiddenData adds a place and a time to a JPEG, as a phone does.
func WithHiddenData(picture string) string {
	const hidden = "Exif\x00\x00 31.5204 N 74.3587 E 2026:12:01 09:30:00"
	// A JPEG starts with two bytes. Hidden data comes after them, as a block with
	// the mark FF E1 and its length.
	return picture[:2] + "\xff\xe1\x00" + string([]byte{byte(len(hidden) + 2)}) + hidden + picture[2:] + "after the end"
}
