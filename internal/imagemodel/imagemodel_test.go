package imagemodel

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The model is a fake here. The real one is tried by hand, see docs/DOCKER_SETUP.md.

func TestAPictureGetsTheNumberOfTheModel(t *testing.T) {
	for answer, want := range map[string]float64{`{"nsfw": 0.02}`: 0.02, `{"nsfw": 0}`: 0, `{"nsfw": 1}`: 1} {
		var request, kind, sent string
		model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			request, kind, sent = r.Method+" "+r.URL.Path, r.Header.Get("Content-Type"), string(body)
			io.WriteString(w, answer)
		}))
		defer model.Close()

		got, err := Check(t.Context(), model.URL, []byte("fake jpeg"))

		if err != nil || got != want {
			t.Errorf("%s: expected %v, got %v %v", answer, want, got, err)
		}
		if request != "POST /check" || kind != "image/jpeg" || sent != "fake jpeg" {
			t.Errorf("the model got %q, %q, %q", request, kind, sent)
		}
	}
}

func TestAStrangeAnswerIsNeverClean(t *testing.T) {
	for name, answer := range map[string]struct {
		status int
		body   string
	}{
		"empty":            {200, ``},
		"not JSON":         {200, `ok`},
		"no number":        {200, `{}`},
		"null":             {200, `{"nsfw": null}`},
		"text":             {200, `{"nsfw": "0.02"}`},
		"below 0":          {200, `{"nsfw": -0.1}`},
		"above 1":          {200, `{"nsfw": 1.1}`},
		"more than one":    {200, `{"nsfw": 0.02} {"nsfw": 0.9}`},
		"error of the app": {500, `{"nsfw": 0.02}`},
		"not a picture":    {400, `{"nsfw": 0.02}`},
	} {
		t.Run(name, func(t *testing.T) {
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(answer.status)
				io.WriteString(w, answer.body)
			}))
			defer model.Close()

			if got, err := Check(t.Context(), model.URL, []byte("fake jpeg")); err == nil {
				t.Errorf("expected an error, got the number %v", got)
			}
		})
	}
}

func TestAModelThatIsOffIsAnError(t *testing.T) {
	model := httptest.NewServer(http.NotFoundHandler())
	model.Close() // now nobody answers at this address

	if got, err := Check(t.Context(), model.URL, []byte("fake jpeg")); err == nil {
		t.Errorf("expected an error, got the number %v", got)
	}
}

func TestASlowModelIsAnErrorWithin10Seconds(t *testing.T) {
	t.Parallel()
	done := make(chan struct{})
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The start of an answer comes at once, and the rest never.
		io.WriteString(w, `{"nsfw":`)
		w.(http.Flusher).Flush()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
		}
	}))
	defer model.Close()
	defer close(done) // runs first, because Close waits for the handler
	start := time.Now()

	got, err := Check(t.Context(), model.URL, []byte("fake jpeg"))

	if err == nil {
		t.Errorf("expected an error, got the number %v", got)
	}
	if waited := time.Since(start); waited > 10*time.Second {
		t.Errorf("it took %v", waited)
	}
}

func TestWithoutAnAddressNoPictureIsClean(t *testing.T) {
	if got, err := Check(t.Context(), "", []byte("fake jpeg")); err == nil {
		t.Errorf("expected an error, got the number %v", got)
	}
}

func TestTheLogShowsTheDurationAndTheCauseButNeverTheNumber(t *testing.T) {
	var text bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&text, nil)))
	defer slog.SetDefault(old)
	for _, c := range []struct {
		status int
		cause  string
	}{{200, ""}, {503, "503"}} {
		text.Reset()
		model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(c.status)
			io.WriteString(w, `{"nsfw": 0.8765}`)
		}))
		defer model.Close()

		Check(t.Context(), model.URL, []byte("fake jpeg"))

		if log := text.String(); !strings.Contains(log, "duration=") || !strings.Contains(log, c.cause) {
			t.Errorf("status %d: the log misses the duration or the cause: %q", c.status, log)
		}
		if log := text.String(); strings.Contains(log, "0.8765") || strings.Contains(log, "fake jpeg") {
			t.Errorf("the log shows the number or the picture: %q", log)
		}
	}
}
