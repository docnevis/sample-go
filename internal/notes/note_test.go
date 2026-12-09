package note

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

var created = time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)

func ptr[T any](value T) *T {
	return &value
}

func TestNormalizeTitle(t *testing.T) {
	got, err := NormalizeTitle("  Weekly \t  review  ")
	if err != nil || got != "Weekly review" {
		t.Fatalf("NormalizeTitle = %q, %v", got, err)
	}

	for _, title := range []string{"", "   ", strings.Repeat("é", MaxTitleLength+1)} {
		var validation *ValidationError
		if _, err := NormalizeTitle(title); !errors.As(err, &validation) || validation.Field != "title" {
			t.Errorf("NormalizeTitle(%q) error = %v, want title validation error", title, err)
		}
	}
}

func TestNormalizeTags(t *testing.T) {
	got, err := NormalizeTags([]string{"Work", "#ideas", "work", " ", "go-lang"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"go-lang", "ideas", "work"}; !slices.Equal(got, want) {
		t.Errorf("NormalizeTags = %v, want %v", got, want)
	}

	if got, _ := NormalizeTags(nil); got == nil || len(got) != 0 {
		t.Errorf("NormalizeTags(nil) = %#v, want empty non-nil slice", got)
	}

	if _, err := NormalizeTags([]string{"two words"}); err == nil {
		t.Error("expected error for tag containing a space")
	}

	tooMany := make([]string, MaxTags+1)
	for i := range tooMany {
		tooMany[i] = strings.Repeat("t", i+1)
	}
	if _, err := NormalizeTags(tooMany); err == nil {
		t.Error("expected error for too many tags")
	}
}

func TestValidateBody(t *testing.T) {
	if err := ValidateBody(strings.Repeat("x", MaxBodyLength)); err != nil {
		t.Errorf("body at the limit rejected: %v", err)
	}
	if err := ValidateBody(strings.Repeat("x", MaxBodyLength+1)); err == nil {
		t.Error("expected error for oversized body")
	}
	if err := ValidateBody("\xff"); err == nil {
		t.Error("expected error for invalid UTF-8")
	}
}

func TestNew(t *testing.T) {
	local := created.In(time.FixedZone("CET", 3600))
	n, err := New("abc", Draft{Title: " Groceries ", Body: "milk", Tags: []string{"Home"}, Pinned: true}, local)
	if err != nil {
		t.Fatal(err)
	}
	if n.ID != "abc" || n.Title != "Groceries" || !n.Pinned || !slices.Equal(n.Tags, []string{"home"}) {
		t.Errorf("unexpected note %+v", n)
	}
	if n.CreatedAt.Location() != time.UTC || !n.CreatedAt.Equal(created) || !n.UpdatedAt.Equal(created) {
		t.Errorf("timestamps not normalized to UTC: %v %v", n.CreatedAt, n.UpdatedAt)
	}
}

func TestApply(t *testing.T) {
	original, _ := New("abc", Draft{Title: "Draft", Tags: []string{"a"}}, created)
	later := created.Add(time.Hour)

	updated, err := original.Apply(Patch{Title: ptr("Final"), Tags: ptr([]string{"b", "a"}), Pinned: ptr(true)}, later)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Final" || !updated.Pinned || !slices.Equal(updated.Tags, []string{"a", "b"}) {
		t.Errorf("unexpected update %+v", updated)
	}
	if !updated.UpdatedAt.Equal(later) || !updated.CreatedAt.Equal(created) {
		t.Errorf("unexpected timestamps %v %v", updated.CreatedAt, updated.UpdatedAt)
	}
	if original.Title != "Draft" || !slices.Equal(original.Tags, []string{"a"}) {
		t.Errorf("original was mutated: %+v", original)
	}

	unchanged, _ := original.Apply(Patch{}, later)
	if !unchanged.UpdatedAt.Equal(created) {
		t.Error("empty patch must not touch UpdatedAt")
	}

	if _, err := original.Apply(Patch{Title: ptr("  ")}, later); err == nil {
		t.Error("expected validation error for blank title")
	}
}

func TestHasTagAndMatches(t *testing.T) {
	n, _ := New("abc", Draft{Title: "Trip to Turin", Body: "Book the train", Tags: []string{"travel", "italy"}}, created)

	if !n.HasTag("#Travel") || n.HasTag("work") {
		t.Error("HasTag returned unexpected result")
	}
	cases := map[string]bool{
		"":             true,
		"turin":        true,
		"TRAIN book":   true,
		"turin plane":  false,
		"   trip   to": true,
	}
	for query, want := range cases {
		if got := n.Matches(SearchTerms(query)); got != want {
			t.Errorf("Matches(%q) = %v, want %v", query, got, want)
		}
	}
}
