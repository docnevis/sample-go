package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"example.com/notes/internal/notes"
)

func TestFileMissingFileStartsEmpty(t *testing.T) {
	s, err := OpenFile(filepath.Join(t.TempDir(), "missing.json"), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	page, _ := s.List(context.Background(), Query{})
	if page.Total != 0 {
		t.Errorf("Total = %d, want 0", page.Total)
	}
}

func TestFilePersistsAcrossReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nested", "notes.json")

	first, err := OpenFile(path, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	seed(t, first)
	if _, err := first.Update(ctx, "n01", note.Patch{Title: ptr("Groceries")}); err != nil {
		t.Fatal(err)
	}
	if err := first.Delete(ctx, "n03"); err != nil {
		t.Fatal(err)
	}

	second, err := OpenFile(path, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	page, _ := second.List(ctx, Query{Sort: SortCreated})
	if got := ids(page.Notes); len(got) != 3 || got[0] != "n02" {
		t.Errorf("ids after reopen = %v", got)
	}
	renamed, err := second.Get(ctx, "n01")
	if err != nil || renamed.Title != "Groceries" {
		t.Errorf("Get = %+v, %v", renamed, err)
	}

	var contents fileContents
	data, _ := os.ReadFile(path)
	if err := json.Unmarshal(data, &contents); err != nil || contents.Version != FileFormatVersion {
		t.Errorf("unexpected file contents: %s", data)
	}

	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".*.tmp"))
	if len(leftovers) != 0 {
		t.Errorf("temporary files left behind: %v", leftovers)
	}
}

func TestFileRejectsCorruptData(t *testing.T) {
	cases := map[string]string{
		"invalid json":      `{not json`,
		"unknown version":   `{"version": 9, "notes": []}`,
		"missing id":        `{"version": 1, "notes": [{"title": "x"}]}`,
		"duplicate id":      `{"version": 1, "notes": [{"id": "a", "title": "x"}, {"id": "a", "title": "y"}]}`,
		"invalid note data": `{"version": 1, "notes": [{"id": "a", "title": "  "}]}`,
	}
	for name, contents := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "notes.json")
			if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := OpenFile(path, testOptions()); !errors.Is(err, ErrCorrupt) {
				t.Errorf("error = %v, want ErrCorrupt", err)
			}
		})
	}
}

func TestFileNormalizesLoadedNotes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.json")
	contents := `{"version": 1, "notes": [{"id": "a", "title": " Hand  edited ", "tags": ["Zeta", "alpha"]}]}`
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := OpenFile(path, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	loaded, _ := s.Get(context.Background(), "a")
	if loaded.Title != "Hand edited" || !loaded.HasTag("zeta") || loaded.Tags[0] != "alpha" {
		t.Errorf("loaded note not normalized: %+v", loaded)
	}
}

func TestFileRollsBackWhenWriteFails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
	ctx := context.Background()
	directory := t.TempDir()
	s, err := OpenFile(filepath.Join(directory, "notes.json"), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	seed(t, s)

	if err := os.Chmod(directory, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(directory, 0o700) })

	if _, err := s.Create(ctx, note.Draft{Title: "unsaved"}); err == nil {
		t.Error("Create succeeded on read-only directory")
	}
	if _, err := s.Update(ctx, "n01", note.Patch{Title: ptr("unsaved")}); err == nil {
		t.Error("Update succeeded on read-only directory")
	}
	if err := s.Delete(ctx, "n02"); err == nil {
		t.Error("Delete succeeded on read-only directory")
	}

	page, _ := s.List(ctx, Query{})
	if page.Total != 4 {
		t.Errorf("Total = %d, want 4 after failed writes", page.Total)
	}
	if kept, _ := s.Get(ctx, "n01"); kept.Title != "Shopping list" {
		t.Errorf("update was not rolled back: %+v", kept)
	}
}
