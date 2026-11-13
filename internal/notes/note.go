package note

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxTitleLength = 200
	MaxBodyLength  = 64 * 1024
	MaxTags        = 20
)

var ErrNotFound = errors.New("note not found")

var tagPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

func invalid(field, format string, args ...any) error {
	return &ValidationError{Field: field, Message: fmt.Sprintf(format, args...)}
}

type Note struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Tags      []string  `json:"tags"`
	Pinned    bool      `json:"pinned"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Draft struct {
	Title  string   `json:"title"`
	Body   string   `json:"body"`
	Tags   []string `json:"tags"`
	Pinned bool     `json:"pinned"`
}

type Patch struct {
	Title  *string   `json:"title"`
	Body   *string   `json:"body"`
	Tags   *[]string `json:"tags"`
	Pinned *bool     `json:"pinned"`
}

func (p Patch) IsEmpty() bool {
	return p.Title == nil && p.Body == nil && p.Tags == nil && p.Pinned == nil
}

func NormalizeTitle(title string) (string, error) {
	normalized := strings.Join(strings.Fields(title), " ")
	if normalized == "" {
		return "", invalid("title", "must not be empty")
	}
	if utf8.RuneCountInString(normalized) > MaxTitleLength {
		return "", invalid("title", "must be at most %d characters", MaxTitleLength)
	}
	return normalized, nil
}

func ValidateBody(body string) error {
	if len(body) > MaxBodyLength {
		return invalid("body", "must be at most %d bytes", MaxBodyLength)
	}
	if !utf8.ValidString(body) {
		return invalid("body", "must be valid UTF-8")
	}
	return nil
}

func NormalizeTag(tag string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(tag)), "#")
}

func NormalizeTags(tags []string) ([]string, error) {
	normalized := make([]string, 0, len(tags))
	for _, tag := range tags {
		value := NormalizeTag(tag)
		if value == "" {
			continue
		}
		if !tagPattern.MatchString(value) {
			return nil, invalid("tags", "invalid tag %q", tag)
		}
		normalized = append(normalized, value)
	}
	slices.Sort(normalized)
	normalized = slices.Compact(normalized)
	if len(normalized) > MaxTags {
		return nil, invalid("tags", "at most %d tags are allowed", MaxTags)
	}
	return normalized, nil
}

func New(id string, draft Draft, now time.Time) (Note, error) {
	title, err := NormalizeTitle(draft.Title)
	if err != nil {
		return Note{}, err
	}
	if err := ValidateBody(draft.Body); err != nil {
		return Note{}, err
	}
	tags, err := NormalizeTags(draft.Tags)
	if err != nil {
		return Note{}, err
	}
	now = now.UTC()
	return Note{
		ID:        id,
		Title:     title,
		Body:      draft.Body,
		Tags:      tags,
		Pinned:    draft.Pinned,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (n Note) Apply(patch Patch, now time.Time) (Note, error) {
	updated := n.Clone()
	if patch.Title != nil {
		title, err := NormalizeTitle(*patch.Title)
		if err != nil {
			return Note{}, err
		}
		updated.Title = title
	}
	if patch.Body != nil {
		if err := ValidateBody(*patch.Body); err != nil {
			return Note{}, err
		}
		updated.Body = *patch.Body
	}
	if patch.Tags != nil {
		tags, err := NormalizeTags(*patch.Tags)
		if err != nil {
			return Note{}, err
		}
		updated.Tags = tags
	}
	if patch.Pinned != nil {
		updated.Pinned = *patch.Pinned
	}
	if !patch.IsEmpty() {
		updated.UpdatedAt = now.UTC()
	}
	return updated, nil
}

func (n Note) Clone() Note {
	n.Tags = slices.Clone(n.Tags)
	if n.Tags == nil {
		n.Tags = []string{}
	}
	return n
}

func (n Note) HasTag(tag string) bool {
	_, found := slices.BinarySearch(n.Tags, NormalizeTag(tag))
	return found
}

func SearchTerms(query string) []string {
	return strings.Fields(strings.ToLower(query))
}

func (n Note) Matches(terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(n.Title + "\n" + n.Body)
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}
