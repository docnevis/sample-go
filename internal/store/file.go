package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"example.com/notes/internal/notes"
)

const FileFormatVersion = 1

var ErrCorrupt = errors.New("corrupt data file")

type fileContents struct {
	Version int         `json:"version"`
	Notes   []note.Note `json:"notes"`
}

type File struct {
	memory  *Memory
	path    string
	writeMu sync.Mutex
}

var _ Store = (*File)(nil)
var _ Store = (*Memory)(nil)

func OpenFile(path string, opts Options) (*File, error) {
	memory := NewMemory(opts)
	notes, err := readNotes(path)
	if err != nil {
		return nil, err
	}
	for _, stored := range notes {
		memory.put(stored)
	}
	return &File{memory: memory, path: path}, nil
}

func readNotes(path string) ([]note.Note, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: read %s: %w", path, err)
	}

	var contents fileContents
	if err := json.Unmarshal(data, &contents); err != nil {
		return nil, fmt.Errorf("store: %s: %w: %v", path, ErrCorrupt, err)
	}
	if contents.Version != FileFormatVersion {
		return nil, fmt.Errorf("store: %s: %w: unsupported version %d", path, ErrCorrupt, contents.Version)
	}

	seen := make(map[string]bool, len(contents.Notes))
	notes := make([]note.Note, 0, len(contents.Notes))
	for index, stored := range contents.Notes {
		if stored.ID == "" || seen[stored.ID] {
			return nil, fmt.Errorf("store: %s: %w: note %d has a missing or duplicate id", path, ErrCorrupt, index)
		}
		seen[stored.ID] = true
		normalized, err := revalidate(stored)
		if err != nil {
			return nil, fmt.Errorf("store: %s: %w: note %s: %v", path, ErrCorrupt, stored.ID, err)
		}
		notes = append(notes, normalized)
	}
	return notes, nil
}

func revalidate(stored note.Note) (note.Note, error) {
	rebuilt, err := note.New(stored.ID, note.Draft{
		Title:  stored.Title,
		Body:   stored.Body,
		Tags:   stored.Tags,
		Pinned: stored.Pinned,
	}, stored.CreatedAt)
	if err != nil {
		return note.Note{}, err
	}
	rebuilt.UpdatedAt = stored.UpdatedAt.UTC()
	return rebuilt, nil
}

func (f *File) Path() string {
	return f.path
}

func (f *File) persist() error {
	data, err := json.MarshalIndent(fileContents{Version: FileFormatVersion, Notes: f.memory.snapshot()}, "", "  ")
	if err != nil {
		return fmt.Errorf("store: encode: %w", err)
	}
	data = append(data, '\n')

	directory := filepath.Dir(f.path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("store: write %s: %w", f.path, err)
	}
	temporary, err := os.CreateTemp(directory, "."+filepath.Base(f.path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("store: write %s: %w", f.path, err)
	}
	defer os.Remove(temporary.Name())

	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return fmt.Errorf("store: write %s: %w", f.path, err)
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return fmt.Errorf("store: write %s: %w", f.path, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("store: write %s: %w", f.path, err)
	}
	if err := os.Rename(temporary.Name(), f.path); err != nil {
		return fmt.Errorf("store: write %s: %w", f.path, err)
	}
	return nil
}

func (f *File) Create(ctx context.Context, draft note.Draft) (note.Note, error) {
	f.writeMu.Lock()
	defer f.writeMu.Unlock()

	created, err := f.memory.Create(ctx, draft)
	if err != nil {
		return note.Note{}, err
	}
	if err := f.persist(); err != nil {
		f.memory.remove(created.ID)
		return note.Note{}, err
	}
	return created, nil
}

func (f *File) Get(ctx context.Context, id string) (note.Note, error) {
	return f.memory.Get(ctx, id)
}

func (f *File) Update(ctx context.Context, id string, patch note.Patch) (note.Note, error) {
	f.writeMu.Lock()
	defer f.writeMu.Unlock()

	previous, err := f.memory.Get(ctx, id)
	if err != nil {
		return note.Note{}, err
	}
	updated, err := f.memory.Update(ctx, id, patch)
	if err != nil {
		return note.Note{}, err
	}
	if err := f.persist(); err != nil {
		f.memory.put(previous)
		return note.Note{}, err
	}
	return updated, nil
}

func (f *File) Delete(ctx context.Context, id string) error {
	f.writeMu.Lock()
	defer f.writeMu.Unlock()

	previous, err := f.memory.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := f.memory.Delete(ctx, id); err != nil {
		return err
	}
	if err := f.persist(); err != nil {
		f.memory.put(previous)
		return err
	}
	return nil
}

func (f *File) List(ctx context.Context, query Query) (Page, error) {
	return f.memory.List(ctx, query)
}

func (f *File) Tags(ctx context.Context) ([]TagCount, error) {
	return f.memory.Tags(ctx)
}
