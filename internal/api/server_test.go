package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/notes/internal/notes"
	"example.com/notes/internal/store"
)

type fixture struct {
	t       *testing.T
	handler http.Handler
	logs    *bytes.Buffer
}

func newFixture(t *testing.T, notes store.Store) *fixture {
	t.Helper()
	if notes == nil {
		var mu sync.Mutex
		current := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
		nextID := 0
		notes = store.NewMemory(store.Options{
			Now: func() time.Time {
				mu.Lock()
				defer mu.Unlock()
				current = current.Add(time.Minute)
				return current
			},
			NewID: func() string {
				mu.Lock()
				defer mu.Unlock()
				nextID++
				return fmt.Sprintf("n%d", nextID)
			},
		})
	}
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	return &fixture{t: t, handler: New(notes, logger), logs: logs}
}

func (f *fixture) do(method, target, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	return recorder
}

func decode[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode %q: %v", recorder.Body.String(), err)
	}
	return value
}

func expectStatus(t *testing.T, recorder *httptest.ResponseRecorder, want int) {
	t.Helper()
	if recorder.Code != want {
		t.Fatalf("status = %d, want %d, body %s", recorder.Code, want, recorder.Body.String())
	}
}

func TestHealth(t *testing.T) {
	f := newFixture(t, nil)
	response := f.do(http.MethodGet, "/healthz", "")
	expectStatus(t, response, http.StatusOK)
	if got := decode[map[string]string](t, response)["status"]; got != "ok" {
		t.Errorf("status field = %q", got)
	}
}

func TestVersion(t *testing.T) {
	f := newFixture(t, nil)
	response := f.do(http.MethodGet, "/version", "")
	expectStatus(t, response, http.StatusOK)
	if got := decode[map[string]string](t, response)["version"]; got != Version {
		t.Errorf("version field = %q, want %q", got, Version)
	}
}

func TestNoteLifecycle(t *testing.T) {
	f := newFixture(t, nil)

	created := f.do(http.MethodPost, "/notes", `{"title": "Read SICP", "body": "chapter 1", "tags": ["Books"]}`)
	expectStatus(t, created, http.StatusCreated)
	if location := created.Header().Get("Location"); location != "/notes/n1" {
		t.Errorf("Location = %q", location)
	}
	if contentType := created.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("Content-Type = %q", contentType)
	}
	createdNote := decode[note.Note](t, created)
	if createdNote.Title != "Read SICP" || createdNote.Tags[0] != "books" {
		t.Errorf("unexpected note %+v", createdNote)
	}

	fetched := f.do(http.MethodGet, "/notes/n1", "")
	expectStatus(t, fetched, http.StatusOK)

	tags := f.do(http.MethodGet, "/notes/n1/tags", "")
	expectStatus(t, tags, http.StatusOK)
	if got := decode[map[string][]string](t, tags)["tags"]; len(got) != 1 || got[0] != "books" {
		t.Errorf("tags = %v", got)
	}
	expectStatus(t, f.do(http.MethodGet, "/notes/missing/tags", ""), http.StatusNotFound)

	patched := f.do(http.MethodPatch, "/notes/n1", `{"pinned": true, "body": "chapter 2"}`)
	expectStatus(t, patched, http.StatusOK)

	pinned := f.do(http.MethodGet, "/notes/pinned", "")
	expectStatus(t, pinned, http.StatusOK)
	if page := decode[store.Page](t, pinned); page.Total != 1 || page.Notes[0].ID != "n1" {
		t.Errorf("pinned page = %+v", page)
	}
	patchedNote := decode[note.Note](t, patched)
	if !patchedNote.Pinned || patchedNote.Body != "chapter 2" || patchedNote.Title != "Read SICP" {
		t.Errorf("unexpected patch result %+v", patchedNote)
	}

	deleted := f.do(http.MethodDelete, "/notes/n1", "")
	expectStatus(t, deleted, http.StatusNoContent)
	if deleted.Body.Len() != 0 {
		t.Errorf("delete returned a body: %q", deleted.Body.String())
	}

	missing := f.do(http.MethodGet, "/notes/n1", "")
	expectStatus(t, missing, http.StatusNotFound)
	if got := decode[errorResponse](t, missing).Error; got != "note not found" {
		t.Errorf("error = %q", got)
	}
}

func TestListNotes(t *testing.T) {
	f := newFixture(t, nil)
	for _, body := range []string{
		`{"title": "Alpha", "tags": ["x"]}`,
		`{"title": "Beta", "tags": ["x", "y"], "pinned": true}`,
		`{"title": "Gamma", "body": "has the word alpha"}`,
	} {
		expectStatus(t, f.do(http.MethodPost, "/notes", body), http.StatusCreated)
	}

	cases := []struct {
		target string
		titles []string
		total  int
	}{
		{"/notes", []string{"Beta", "Gamma", "Alpha"}, 3},
		{"/notes?sort=title", []string{"Beta", "Alpha", "Gamma"}, 3},
		{"/notes?tag=x", []string{"Beta", "Alpha"}, 2},
		{"/notes?q=alpha", []string{"Gamma", "Alpha"}, 2},
		{"/notes?pinned=false&limit=1", []string{"Gamma"}, 2},
		{"/notes?offset=2", []string{"Alpha"}, 3},
	}
	for target, want := range map[string]int{
		"/notes/count":               3,
		"/notes/count?tag=x":         2,
		"/notes/count?pinned=true":   1,
		"/notes/count?q=nothing":     0,
		"/notes/count?limit=1&tag=x": 2,
	} {
		response := f.do(http.MethodGet, target, "")
		expectStatus(t, response, http.StatusOK)
		if got := decode[map[string]int](t, response)["count"]; got != want {
			t.Errorf("%s: count = %d, want %d", target, got, want)
		}
	}
	for _, tc := range cases {
		t.Run(tc.target, func(t *testing.T) {
			response := f.do(http.MethodGet, tc.target, "")
			expectStatus(t, response, http.StatusOK)
			page := decode[store.Page](t, response)
			titles := make([]string, len(page.Notes))
			for i, n := range page.Notes {
				titles[i] = n.Title
			}
			if strings.Join(titles, ",") != strings.Join(tc.titles, ",") || page.Total != tc.total {
				t.Errorf("titles = %v total = %d, want %v total = %d", titles, page.Total, tc.titles, tc.total)
			}
		})
	}

	empty := f.do(http.MethodGet, "/notes?tag=none", "")
	if !strings.Contains(empty.Body.String(), `"notes": []`) {
		t.Errorf("empty page must encode notes as []: %s", empty.Body.String())
	}
}

func TestListTags(t *testing.T) {
	f := newFixture(t, nil)
	f.do(http.MethodPost, "/notes", `{"title": "a", "tags": ["go", "web"]}`)
	f.do(http.MethodPost, "/notes", `{"title": "b", "tags": ["go"]}`)

	response := f.do(http.MethodGet, "/labels", "")
	expectStatus(t, response, http.StatusOK)
	tags := decode[map[string][]store.TagCount](t, response)["tags"]
	if len(tags) != 2 || tags[0] != (store.TagCount{Tag: "go", Count: 2}) {
		t.Errorf("tags = %v", tags)
	}
}

func TestRequestErrors(t *testing.T) {
	f := newFixture(t, nil)
	f.do(http.MethodPost, "/notes", `{"title": "existing"}`)

	cases := []struct {
		name    string
		method  string
		target  string
		body    string
		status  int
		message string
	}{
		{"blank title", http.MethodPost, "/notes", `{"title": " "}`, http.StatusUnprocessableEntity, "must not be empty"},
		{"bad tag", http.MethodPost, "/notes", `{"title": "x", "tags": ["no spaces"]}`, http.StatusUnprocessableEntity, "invalid tag"},
		{"malformed json", http.MethodPost, "/notes", `{"title": `, http.StatusBadRequest, "malformed JSON"},
		{"unknown field", http.MethodPost, "/notes", `{"title": "x", "colour": "red"}`, http.StatusBadRequest, `"colour"`},
		{"wrong type", http.MethodPost, "/notes", `{"title": 42}`, http.StatusBadRequest, `"title"`},
		{"two objects", http.MethodPost, "/notes", `{"title": "a"} {"title": "b"}`, http.StatusBadRequest, "single JSON object"},
		{"empty body", http.MethodPost, "/notes", "", http.StatusBadRequest, "must not be empty"},
		{"empty patch", http.MethodPatch, "/notes/n1", `{}`, http.StatusBadRequest, "at least one field"},
		{"patch missing", http.MethodPatch, "/notes/zz", `{"pinned": true}`, http.StatusNotFound, "not found"},
		{"delete missing", http.MethodDelete, "/notes/zz", "", http.StatusNotFound, "not found"},
		{"bad limit", http.MethodGet, "/notes?limit=abc", "", http.StatusBadRequest, "integer"},
		{"limit too large", http.MethodGet, "/notes?limit=1000", "", http.StatusUnprocessableEntity, "between 1 and 100"},
		{"bad sort", http.MethodGet, "/notes?sort=size", "", http.StatusUnprocessableEntity, "must be one of"},
		{"bad pinned", http.MethodGet, "/notes?pinned=maybe", "", http.StatusBadRequest, "true or false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := f.do(tc.method, tc.target, tc.body)
			expectStatus(t, response, tc.status)
			if got := decode[errorResponse](t, response).Error; !strings.Contains(got, tc.message) {
				t.Errorf("error = %q, want it to contain %q", got, tc.message)
			}
		})
	}
}

func TestContentTypeAndSizeLimits(t *testing.T) {
	f := newFixture(t, nil)

	request := httptest.NewRequest(http.MethodPost, "/notes", strings.NewReader(`{"title": "x"}`))
	request.Header.Set("Content-Type", "text/plain")
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	expectStatus(t, recorder, http.StatusUnsupportedMediaType)

	huge := `{"title": "x", "body": "` + strings.Repeat("a", MaxRequestBodyBytes) + `"}`
	expectStatus(t, f.do(http.MethodPost, "/notes", huge), http.StatusRequestEntityTooLarge)
}

func TestRoutingErrors(t *testing.T) {
	f := newFixture(t, nil)
	expectStatus(t, f.do(http.MethodPut, "/notes/n1", `{}`), http.StatusMethodNotAllowed)
	expectStatus(t, f.do(http.MethodGet, "/unknown", ""), http.StatusNotFound)
}

type failingStore struct {
	store.Store
}

func (failingStore) List(context.Context, store.Query) (store.Page, error) {
	return store.Page{}, errors.New("database unavailable")
}

func (failingStore) Get(context.Context, string) (note.Note, error) {
	panic("unexpected state")
}

func TestInternalErrorsAreHiddenAndLogged(t *testing.T) {
	f := newFixture(t, failingStore{})

	response := f.do(http.MethodGet, "/notes", "")
	expectStatus(t, response, http.StatusInternalServerError)
	if got := decode[errorResponse](t, response).Error; got != "internal server error" {
		t.Errorf("error = %q", got)
	}
	if !strings.Contains(f.logs.String(), "database unavailable") {
		t.Errorf("error not logged: %s", f.logs.String())
	}

	panicked := f.do(http.MethodGet, "/notes/n1", "")
	expectStatus(t, panicked, http.StatusInternalServerError)
	if !strings.Contains(f.logs.String(), "unexpected state") {
		t.Errorf("panic not logged: %s", f.logs.String())
	}
}

func TestRequestsAreLogged(t *testing.T) {
	f := newFixture(t, nil)
	f.do(http.MethodGet, "/notes/missing", "")
	logs := f.logs.String()
	for _, want := range []string{"method=GET", "path=/notes/missing", "status=404"} {
		if !strings.Contains(logs, want) {
			t.Errorf("log %q missing %q", logs, want)
		}
	}
}
