package options

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/testdb"
)

const testSecret = "fake-secret-that-is-32-characters"

// app is the option lists part of the API with its own database.
type app struct {
	handler http.Handler
	pool    *pgxpool.Pool
}

func newApp(t *testing.T) *app {
	t.Helper()
	pool := testdb.New(t)
	login := auth.Service{Pool: pool, Secret: []byte(testSecret)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/option-lists/{list}", login.ForUser(Get(pool)))
	return &app{handler: httpx.Wrap(mux), pool: pool}
}

// open asks for a list as Hafsa, or without a login if token is empty.
func (a *app) open(list, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "/api/v1/option-lists/"+list, nil)
	req.Header.Set("Authorization", token)
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

// hafsa returns the login of a user.
func hafsa(t *testing.T) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   "11111111-1111-4111-8111-111111111111",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + token
}

type option struct {
	ID, Name string
	Children []option
}

// read opens a list and returns its options.
func (a *app) read(t *testing.T, list string) []option {
	t.Helper()
	res := a.open(list, hafsa(t))
	var got struct {
		Data []option
		Meta struct{ Page, PageSize, Total int }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil || res.Code != http.StatusOK {
		t.Fatalf("expected 200 and options, got %d %s", res.Code, res.Body)
	}
	if n := len(got.Data); got.Meta.Page != 1 || got.Meta.PageSize != n || got.Meta.Total != n {
		t.Errorf("expected everything on page 1, got %+v", got.Meta)
	}
	return got.Data
}

// find returns the option with this name, or nil.
func find(options []option, name string) *option {
	for i := range options {
		if options[i].Name == name {
			return &options[i]
		}
	}
	return nil
}

func TestANewDatabaseHasTheEducationLevelsInOrder(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	got := a.read(t, "education_level")

	want := []string{"Below Matric", "Matric / O-Level", "Intermediate / A-Level", "Diploma", "Bachelor's",
		"Master's", "MPhil", "Doctorate", "Islamic studies (Madrasa)", "Other"}
	if len(got) != len(want) {
		t.Fatalf("expected %d levels, got %+v", len(want), got)
	}
	for i, name := range want {
		if got[i].Name != name || got[i].ID == "" || got[i].Children == nil || len(got[i].Children) != 0 {
			t.Errorf("expected %s without children, got %+v", name, got[i])
		}
	}
}

func TestANewDatabaseHasStartingOptionsInEveryList(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	for _, c := range []struct {
		list, first, second string // second is empty in a one-level list
		atLeast             int
	}{
		{"field_of_study", "Engineering", "Civil", 20},
		{"profession", "IT", "Software engineer", 25},
		{"language", "Urdu", "", 40},
		{"city", "PK", "Lahore", 1},
	} {
		got := a.read(t, c.list)
		if len(got) < c.atLeast {
			t.Errorf("%s: expected at least %d options, got %d", c.list, c.atLeast, len(got))
		}
		first := find(got, c.first)
		if first == nil || (c.second != "" && find(first.Children, c.second) == nil) {
			t.Errorf("%s: expected %s with %q, got %+v", c.list, c.first, c.second, first)
		}
	}

	professions := a.read(t, "profession")
	for _, name := range []string{"Homemaker", "Student", "Not working"} {
		if find(professions, name) == nil {
			t.Errorf("expected the profession %s", name)
		}
	}
	if last := professions[len(professions)-1].Name; last != "Other" {
		t.Errorf("expected Other to be last, got %s", last)
	}
	if cities := find(a.read(t, "city"), "PK").Children; len(cities) < 150 {
		t.Errorf("expected about 150 cities, got %d", len(cities))
	}
}

func TestHiddenOptionsAreLeftOutWithEverythingUnderThem(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	if _, err := a.pool.Exec(t.Context(), "UPDATE options SET hidden = true WHERE name IN ('IT', 'Nurse')"); err != nil {
		t.Fatal(err)
	}

	got := a.read(t, "profession")

	if find(got, "IT") != nil {
		t.Error("a hidden industry is still shown")
	}
	for _, industry := range got {
		if find(industry.Children, "Software engineer") != nil {
			t.Error("a role under a hidden industry is still shown")
		}
	}
	healthcare := find(got, "Healthcare")
	if healthcare == nil || find(healthcare.Children, "Nurse") != nil || find(healthcare.Children, "Doctor") == nil {
		t.Errorf("expected Healthcare with Doctor and without Nurse, got %+v", healthcare)
	}
}

func TestUsersDoNotSeeAdminDetails(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	var got struct{ Data []map[string]any }
	if err := json.Unmarshal(a.open("language", hafsa(t)).Body.Bytes(), &got); err != nil || len(got.Data) == 0 {
		t.Fatalf("expected options, got %v", err)
	}
	// The contract has exactly these: id, name, children.
	if len(got.Data[0]) != 3 {
		t.Errorf("expected 3 fields, got %v", got.Data[0])
	}
}

// expect checks the status and the message of an error.
func expect(t *testing.T, res *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	var body struct{ Message string }
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || res.Code != status || body.Message != message {
		t.Errorf("expected %d %q, got %d %s", status, message, res.Code, res.Body)
	}
}

func TestAListThatCannotBeOpenedGivesAnError(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	expect(t, a.open("sect", hafsa(t)), http.StatusNotFound, "Not found.")
	expect(t, a.open("profession", ""), http.StatusUnauthorized, "Please log in again.")
	a.pool.Close()
	expect(t, a.open("profession", hafsa(t)), http.StatusInternalServerError, "Something went wrong. Please try again.")
}
