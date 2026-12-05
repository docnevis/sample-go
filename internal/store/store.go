package store

import (
	"cmp"
	"context"
	"strings"

	"example.com/notes/internal/notes"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
)

type SortOrder string

const (
	SortUpdated SortOrder = "updated"
	SortCreated SortOrder = "created"
	SortTitle   SortOrder = "title"
)

type Query struct {
	Tag    string
	Search string
	Pinned *bool
	Sort   SortOrder
	Offset int
	Limit  int
}

type Page struct {
	Notes  []note.Note `json:"notes"`
	Total  int         `json:"total"`
	Offset int         `json:"offset"`
	Limit  int         `json:"limit"`
}

type TagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

type Store interface {
	Create(ctx context.Context, draft note.Draft) (note.Note, error)
	Get(ctx context.Context, id string) (note.Note, error)
	Update(ctx context.Context, id string, patch note.Patch) (note.Note, error)
	Delete(ctx context.Context, id string) error
	List(ctx context.Context, query Query) (Page, error)
	Tags(ctx context.Context) ([]TagCount, error)
}

func (q Query) Normalize() (Query, error) {
	if q.Sort == "" {
		q.Sort = SortUpdated
	}
	switch q.Sort {
	case SortUpdated, SortCreated, SortTitle:
	default:
		return Query{}, &note.ValidationError{Field: "sort", Message: "must be one of updated, created, title"}
	}
	if q.Offset < 0 {
		return Query{}, &note.ValidationError{Field: "offset", Message: "must not be negative"}
	}
	if q.Limit < 0 || q.Limit > MaxLimit {
		return Query{}, &note.ValidationError{Field: "limit", Message: "must be between 1 and 100"}
	}
	if q.Limit == 0 {
		q.Limit = DefaultLimit
	}
	q.Tag = note.NormalizeTag(q.Tag)
	return q, nil
}

func (q Query) accepts(n note.Note, terms []string) bool {
	if q.Tag != "" && !n.HasTag(q.Tag) {
		return false
	}
	if q.Pinned != nil && n.Pinned != *q.Pinned {
		return false
	}
	return n.Matches(terms)
}

func (q Query) compare(a, b note.Note) int {
	if a.Pinned != b.Pinned {
		if a.Pinned {
			return -1
		}
		return 1
	}
	var result int
	switch q.Sort {
	case SortCreated:
		result = b.CreatedAt.Compare(a.CreatedAt)
	case SortTitle:
		result = cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	default:
		result = b.UpdatedAt.Compare(a.UpdatedAt)
	}
	return cmp.Or(result, cmp.Compare(a.ID, b.ID))
}
