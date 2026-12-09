package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"example.com/notes/internal/notes"
)

func testOptions() Options {
	var mu sync.Mutex
	current := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	nextID := 0
	return Options{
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
			return fmt.Sprintf("n%02d", nextID)
		},
	}
}

func ptr[T any](value T) *T {
	return &value
}

func ids(notes []note.Note) []string {
	result := make([]string, len(notes))
	for i, n := range notes {
		result[i] = n.ID
	}
	return result
}

func seed(t *testing.T, s Store) {
	t.Helper()
	drafts := []note.Draft{
		{Title: "Shopping list", Body: "milk, eggs", Tags: []string{"home"}},
		{Title: "Go generics", Body: "type parameters", Tags: []string{"go", "learning"}, Pinned: true},
		{Title: "Archive photos", Body: "sort the 2025 album", Tags: []string{"home", "photos"}},
		{Title: "concurrency patterns", Body: "worker pools in Go", Tags: []string{"go"}},
	}
	for _, draft := range drafts {
		if _, err := s.Create(context.Background(), draft); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMemoryCRUD(t *testing.T) {
	ctx := context.Background()
	s := NewMemory(testOptions())

	created, err := s.Create(ctx, note.Draft{Title: "First", Tags: []string{"A"}})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != "n01" || !slices.Equal(created.Tags, []string{"a"}) {
		t.Fatalf("unexpected note %+v", created)
	}

	created.Tags[0] = "mutated"
	fetched, err := s.Get(ctx, "n01")
	if err != nil || fetched.Tags[0] != "a" {
		t.Fatalf("store leaked internal state: %+v, %v", fetched, err)
	}

	updated, err := s.Update(ctx, "n01", note.Patch{Body: ptr("details")})
	if err != nil || updated.Body != "details" || !updated.UpdatedAt.After(updated.CreatedAt) {
		t.Fatalf("unexpected update %+v, %v", updated, err)
	}

	if err := s.Delete(ctx, "n01"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "n01"); !errors.Is(err, note.ErrNotFound) {
		t.Errorf("Get after delete error = %v, want ErrNotFound", err)
	}
	if err := s.Delete(ctx, "n01"); !errors.Is(err, note.ErrNotFound) {
		t.Errorf("second Delete error = %v, want ErrNotFound", err)
	}
	if _, err := s.Update(ctx, "missing", note.Patch{Body: ptr("x")}); !errors.Is(err, note.ErrNotFound) {
		t.Errorf("Update missing error = %v, want ErrNotFound", err)
	}
}

func TestMemoryCreateRejectsInvalidDraft(t *testing.T) {
	s := NewMemory(testOptions())
	var validation *note.ValidationError
	if _, err := s.Create(context.Background(), note.Draft{Title: ""}); !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
	page, _ := s.List(context.Background(), Query{})
	if page.Total != 0 {
		t.Errorf("invalid draft was stored")
	}
}

func TestMemoryCreateSkipsCollidingIDs(t *testing.T) {
	calls := 0
	s := NewMemory(Options{NewID: func() string {
		calls++
		if calls <= 2 {
			return "same"
		}
		return "other"
	}})
	ctx := context.Background()
	first, _ := s.Create(ctx, note.Draft{Title: "one"})
	second, _ := s.Create(ctx, note.Draft{Title: "two"})
	if first.ID != "same" || second.ID != "other" {
		t.Errorf("ids = %q, %q", first.ID, second.ID)
	}
}

func TestMemoryList(t *testing.T) {
	s := NewMemory(testOptions())
	seed(t, s)
	ctx := context.Background()

	cases := []struct {
		name  string
		query Query
		want  []string
	}{
		{"pinned first then newest", Query{}, []string{"n02", "n04", "n03", "n01"}},
		{"by title", Query{Sort: SortTitle}, []string{"n02", "n03", "n04", "n01"}},
		{"by tag", Query{Tag: "#HOME"}, []string{"n03", "n01"}},
		{"search", Query{Search: "go"}, []string{"n02", "n04"}},
		{"unpinned only", Query{Pinned: ptr(false), Tag: "go"}, []string{"n04"}},
		{"paged", Query{Offset: 1, Limit: 2}, []string{"n04", "n03"}},
		{"past the end", Query{Offset: 10}, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page, err := s.List(ctx, tc.query)
			if err != nil {
				t.Fatal(err)
			}
			if got := ids(page.Notes); !slices.Equal(got, tc.want) {
				t.Errorf("ids = %v, want %v", got, tc.want)
			}
		})
	}

	page, _ := s.List(ctx, Query{Limit: 1})
	if page.Total != 4 || page.Limit != 1 || len(page.Notes) != 1 {
		t.Errorf("unexpected page metadata %+v", page)
	}

	if _, err := s.Update(ctx, "n01", note.Patch{Body: ptr("milk, eggs, bread")}); err != nil {
		t.Fatal(err)
	}
	page, _ = s.List(ctx, Query{Pinned: ptr(false)})
	if got := ids(page.Notes); got[0] != "n01" {
		t.Errorf("recently updated note not first: %v", got)
	}
}

func TestQueryNormalize(t *testing.T) {
	normalized, err := Query{}.Normalize()
	if err != nil || normalized.Limit != DefaultLimit || normalized.Sort != SortUpdated {
		t.Errorf("defaults not applied: %+v, %v", normalized, err)
	}
	for _, q := range []Query{{Sort: "random"}, {Offset: -1}, {Limit: MaxLimit + 1}, {Limit: -5}} {
		if _, err := q.Normalize(); err == nil {
			t.Errorf("Normalize(%+v) succeeded, want error", q)
		}
	}
}

func TestMemoryTags(t *testing.T) {
	s := NewMemory(testOptions())
	seed(t, s)
	tags, err := s.Tags(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []TagCount{{"go", 2}, {"home", 2}, {"learning", 1}, {"photos", 1}}
	if !slices.Equal(tags, want) {
		t.Errorf("Tags = %v, want %v", tags, want)
	}
}

func TestMemoryHonorsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewMemory(testOptions()).Create(ctx, note.Draft{Title: "x"}); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func TestMemoryConcurrentAccess(t *testing.T) {
	s := NewMemory(Options{})
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			created, err := s.Create(ctx, note.Draft{Title: fmt.Sprintf("note %d", i), Tags: []string{"bulk"}})
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = s.Update(ctx, created.ID, note.Patch{Pinned: ptr(i%2 == 0)})
			_, _ = s.List(ctx, Query{Tag: "bulk"})
		}()
	}
	wg.Wait()

	page, _ := s.List(ctx, Query{Limit: MaxLimit})
	if page.Total != 50 {
		t.Errorf("Total = %d, want 50", page.Total)
	}
}
