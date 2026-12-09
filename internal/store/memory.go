package store

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"sync"
	"time"

	"example.com/notes/internal/notes"
)

type Options struct {
	Now   func() time.Time
	NewID func() string
}

func (o Options) withDefaults() Options {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.NewID == nil {
		o.NewID = RandomID
	}
	return o
}

func RandomID() string {
	buffer := make([]byte, 6)
	if _, err := rand.Read(buffer); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buffer)
}

type Memory struct {
	mu    sync.RWMutex
	notes map[string]note.Note
	opts  Options
}

func NewMemory(opts Options) *Memory {
	return &Memory{notes: make(map[string]note.Note), opts: opts.withDefaults()}
}

func (m *Memory) Create(ctx context.Context, draft note.Draft) (note.Note, error) {
	if err := ctx.Err(); err != nil {
		return note.Note{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	id := m.opts.NewID()
	for _, taken := m.notes[id]; taken; _, taken = m.notes[id] {
		id = m.opts.NewID()
	}
	created, err := note.New(id, draft, m.opts.Now())
	if err != nil {
		return note.Note{}, err
	}
	m.notes[id] = created
	return created.Clone(), nil
}

func (m *Memory) Get(ctx context.Context, id string) (note.Note, error) {
	if err := ctx.Err(); err != nil {
		return note.Note{}, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	found, ok := m.notes[id]
	if !ok {
		return note.Note{}, note.ErrNotFound
	}
	return found.Clone(), nil
}

func (m *Memory) Update(ctx context.Context, id string, patch note.Patch) (note.Note, error) {
	if err := ctx.Err(); err != nil {
		return note.Note{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	current, ok := m.notes[id]
	if !ok {
		return note.Note{}, note.ErrNotFound
	}
	updated, err := current.Apply(patch, m.opts.Now())
	if err != nil {
		return note.Note{}, err
	}
	m.notes[id] = updated
	return updated.Clone(), nil
}

func (m *Memory) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.notes[id]; !ok {
		return note.ErrNotFound
	}
	delete(m.notes, id)
	return nil
}

func (m *Memory) List(ctx context.Context, query Query) (Page, error) {
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	query, err := query.Normalize()
	if err != nil {
		return Page{}, err
	}
	terms := note.SearchTerms(query.Search)

	m.mu.RLock()
	matches := make([]note.Note, 0, len(m.notes))
	for _, candidate := range m.notes {
		if query.accepts(candidate, terms) {
			matches = append(matches, candidate.Clone())
		}
	}
	m.mu.RUnlock()

	slices.SortFunc(matches, query.compare)
	start := min(query.Offset, len(matches))
	end := min(start+query.Limit, len(matches))
	return Page{
		Notes:  matches[start:end],
		Total:  len(matches),
		Offset: query.Offset,
		Limit:  query.Limit,
	}, nil
}

func (m *Memory) Tags(ctx context.Context) ([]TagCount, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.RLock()
	counts := make(map[string]int)
	for _, stored := range m.notes {
		for _, tag := range stored.Tags {
			counts[tag]++
		}
	}
	m.mu.RUnlock()

	result := make([]TagCount, 0, len(counts))
	for tag, count := range counts {
		result = append(result, TagCount{Tag: tag, Count: count})
	}
	slices.SortFunc(result, func(a, b TagCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Tag, b.Tag))
	})
	return result, nil
}

func (m *Memory) snapshot() []note.Note {
	m.mu.RLock()
	defer m.mu.RUnlock()

	notes := make([]note.Note, 0, len(m.notes))
	for _, stored := range m.notes {
		notes = append(notes, stored.Clone())
	}
	slices.SortFunc(notes, func(a, b note.Note) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return notes
}

func (m *Memory) put(n note.Note) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notes[n.ID] = n
}

func (m *Memory) remove(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.notes, id)
}
