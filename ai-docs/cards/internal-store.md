---
module: internal/store/
files: 5
source: 2cac041e0997b98c
generated_by: DocNevis (claude-haiku-5-5)
---

# internal/store/

## Purpose

Note storage for the notes app: the Store interface, an in-memory implementation (Memory), and a JSON-file implementation (File) that wraps Memory and persists every write. Callers depend on the Store interface and on the query, paging, and sorting rules defined here.

## Key files

- `internal/store/store.go`: Store interface, Query and Page types, SortOrder constants, DefaultLimit/MaxLimit, Query.Normalize (validation and defaults), and the sort/filter comparison logic.
- `internal/store/memory.go`: Memory: map-backed store guarded by sync.RWMutex. Also Options (Now, NewID defaults), RandomID, and the unexported snapshot/put/remove helpers used by File.
- `internal/store/file.go`: File: wraps a Memory, loads and validates the JSON file on open, and persists the whole file atomically (temp file + rename) on each write, with rollback on failure.
- `internal/store/file_test.go`: Tests reopen persistence, corrupt-input rejection, load normalization, and rollback on a read-only directory.
- `internal/store/memory_test.go`: Test helpers (testOptions, seed, ids, ptr) used by other tests in the package, plus List, Tags, Normalize, and concurrency tests.

## Public surface

- Store interface: Create, Get, Update, Delete, List, Tags
- NewMemory(Options) *Memory
- OpenFile(path, Options) (*File, error)
- File.Path()
- Options{Now, NewID}
- RandomID()
- Query{Tag, Search, Pinned, Sort, Offset, Limit}
- Query.Normalize()
- SortOrder: SortUpdated, SortCreated, SortTitle
- Page{Notes, Total, Offset, Limit}
- TagCount{Tag, Count}
- DefaultLimit (20), MaxLimit (100)
- ErrCorrupt, FileFormatVersion (1)

## How it works

Memory holds notes in a map under an RWMutex, and every method checks ctx.Err() first. Create assigns an ID from NewID, skipping IDs already in use, then validates via note.New, and Create, Get, Update, and List return clones so callers cannot mutate internal state. List filters by tag, pinned state, and search terms, sorts pinned notes first, applies the requested sort key, breaks ties by ID, then slices the page. File wraps a Memory and serializes writes with writeMu: each mutation applies to memory, then persist writes the full snapshot as indented JSON to a temp file, syncs it, and renames it over the target, restoring the previous state on failure (remove for Create, put of the saved copy for Update and Delete). On open, a missing file means an empty store; otherwise each note is re-validated via note.New, normalized, and checked for missing or duplicate IDs, and any failure returns an error wrapping ErrCorrupt.

## Watch out for

- Limit 0 is replaced by DefaultLimit, so there is no way to request an empty page. Limit above MaxLimit or negative is a ValidationError.
- Query.Normalize defaults Sort to SortUpdated and normalizes Tag with note.NormalizeTag. List and Tags depend on this, so do not bypass it.
- File writes rewrite the entire JSON file on every mutation (O(n) per write). Writes are serialized by writeMu, and rollback depends on that lock holding across memory mutation and persist.
- Any change to the on-disk format must bump FileFormatVersion. readNotes rejects any version other than 1 as corrupt.
- Loaded notes are rebuilt through note.New and their UpdatedAt is converted to UTC. Hand-edited titles, tags, and bodies are silently normalized on load, not rejected, and the file is rewritten only on the next write.
- os.CreateTemp creates the temp file with 0600 permissions, and the rename carries those permissions to the data file.
- A missing file is not created until the first successful write.
- Memory.Create uses NewID in a loop to avoid collisions, so a stub NewID that always returns the same value will loop forever. Tests use a counter-based stub.
- Get/List/Tags on File read without writeMu and rely on Memory's own lock, so they can observe a mutation before persist completes and before any rollback.
- TestFileRollsBackWhenWriteFails is skipped when running as root, so the rollback path is not exercised in root environments.
