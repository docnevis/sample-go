---
module: internal/notes/
files: 2
source: 71c3b306864c36af
generated_by: DocNevis (claude-haiku-5-5)
---

# internal/notes/

## Purpose

Pure domain logic for notes in package note (directory internal/notes/): the Note, Draft, and Patch types, validation and normalization of titles, bodies, and tags, and in-memory search. It has no storage or I/O code. Changes here affect what counts as a valid note and how updates and search behave.

## Key files

- `internal/notes/note.go`: All logic: types Note, Draft, Patch; limits; tag regex; New, Apply, Clone, HasTag, Matches, and the normalizers.
- `internal/notes/note_test.go`: Unit tests for title and tag normalization, body limits, New, Apply (including the no-mutation and empty-patch cases), HasTag, and Matches.

## Public surface

- const MaxTitleLength (200 runes), MaxBodyLength (64 * 1024 bytes), MaxTags (20)
- var ErrNotFound
- type ValidationError {Field, Message} with pointer receiver Error()
- type Note {ID, Title, Body, Tags, Pinned, CreatedAt, UpdatedAt} with JSON tags
- type Draft {Title, Body, Tags, Pinned}
- type Patch with pointer fields {Title, Body, Tags, Pinned}; Patch.IsEmpty()
- NormalizeTitle(string) (string, error)
- ValidateBody(string) error
- NormalizeTag(string) string
- NormalizeTags([]string) ([]string, error)
- New(id string, Draft, now time.Time) (Note, error)
- Note.Apply(Patch, now time.Time) (Note, error)
- Note.Clone() Note
- Note.HasTag(string) bool
- SearchTerms(string) []string
- Note.Matches([]string) bool

## How it works

Creation and updates both go through the same validators: New normalizes the title, validates the body, and normalizes the tags, then sets CreatedAt and UpdatedAt to now in UTC. Apply works on a Clone, so the receiver is never mutated. It re-validates only the fields whose pointers are non-nil, and it bumps UpdatedAt only when at least one field pointer is non-nil. Tags are always returned sorted and deduplicated, which HasTag depends on because it uses binary search. Search is a case-insensitive substring match: SearchTerms splits the query on whitespace, and Matches requires every term to appear in the lowercased Title plus newline plus Body.

## Watch out for

- MaxBodyLength is 64 * 1024 bytes (byte count, via len), not characters. MaxTitleLength counts runes, via utf8.RuneCountInString.
- NormalizeTitle collapses all internal whitespace to single spaces, so the stored title can differ from the input.
- NormalizeTags silently drops tags that are empty after trimming. It errors on any other invalid tag. It checks the MaxTags count after deduplication.
- NormalizeTag removes at most one leading '#' after trimming and lowercasing. The tagPattern regex requires the first character to be a lowercase letter or digit, then allows lowercase letters, digits, '_' and '-', with a maximum length of 32 characters.
- HasTag assumes n.Tags is sorted. A Note built as a literal, rather than through New or Apply, can break HasTag.
- Clone turns nil Tags into an empty non-nil slice, so JSON output gets [] rather than null. Apply goes through Clone, so this holds for updated notes too.
- Apply sets UpdatedAt whenever any patch field is non-nil, even if the value is unchanged. An empty Patch{} leaves UpdatedAt alone.
- New does not validate the id. Empty-string ids are accepted.
- Matches is plain substring matching, not word matching. An empty terms slice matches everything. Non-empty terms are ANDed together.
- Validation failures are returned as *ValidationError, so callers have to use errors.As. Don't compare them by value.
- Changing the limits or the tagPattern regex changes what existing stored notes are considered valid. The body limit boundary is tested directly; the title limit is only tested one rune over.
