---
module: internal/api/
files: 4
source: 7861a2cb87386fd4
generated_by: DocNevis (claude-haiku-5-5)
---

# internal/api/

## Purpose

HTTP JSON API layer for the notes service. It registers the health, version, note and label routes on a standard library mux, decodes and validates request bodies, maps errors to JSON responses, and wraps everything in logging and panic-recovery middleware.

## Key files

- `internal/api/server.go`: Server type, Version variable, New() which builds the http.NewServeMux routes and middleware chain, all handlers (including handleHealth, handleVersion, handlePinnedNotes, handleCountNotes and handleNoteTags), and query-string parsing (parseListQuery).
- `internal/api/respond.go`: writeJSON, decodeJSON (content-type check, size cap, strict decoding), describeDecodeError, and writeError, which maps errors to status codes.
- `internal/api/middleware.go`: logRequests (access log via statusRecorder) and recoverPanics (converts panics to a 500 JSON response).
- `internal/api/server_test.go`: End-to-end tests through the handler using an in-memory store; the reference for expected status codes and messages, including TestVersion, TestNoteLifecycle (pinned and tags routes) and TestListNotes.

## Public surface

- New(notes store.Store, logger *slog.Logger) *Server (nil logger falls back to a discard handler)
- (*Server).ServeHTTP
- MaxRequestBodyBytes constant (1 << 20 bytes)
- Version package variable (default dev, meant to be set by release builds with -ldflags; reported by GET /version)
- Routes: GET /healthz, GET /version, GET /notes, POST /notes, GET /notes/pinned, GET /notes/count, GET /notes/{id}, GET /notes/{id}/tags, PATCH /notes/{id}, DELETE /notes/{id}, GET /labels
- Error body shape: errorResponse {error, field omitted when empty}
- Query params on GET /notes: tag, q, sort, offset, limit, pinned

## How it works

New builds an http.NewServeMux with the eleven routes and wraps it as recoverPanics(logRequests(mux)); ServeHTTP delegates to that chain. Handlers call the store.Store methods and send results with writeJSON; GET /version returns the Version variable and GET /healthz returns a fixed ok status. GET /notes/pinned calls store.List with only Pinned set to true, so it ignores the other query parameters that GET /notes accepts. GET /notes/count takes the same filters as GET /notes via parseListQuery and returns only the page Total as {"count": n}. GET /notes/{id}/tags loads the whole note via store.Get and returns only its Tags wrapped in a tags object. Request bodies go through decodeJSON, which rejects non-JSON Content-Type, caps size with MaxRequestBodyBytes, disallows unknown fields, and requires exactly one object. writeError picks the status: note.ValidationError gives 422 with a field, requestError gives its own status, note.ErrNotFound gives 404, and anything else is logged and returned as a generic 500.

## Watch out for

- Empty PATCH bodies are rejected in handleUpdateNote (400), not in the store.
- Content-Type is only checked when non-empty; a missing header is accepted, but a non-JSON type returns 415.
- Oversized bodies return 413 via http.MaxBytesError, but only if the decoder hits the limit.
- Panics skip logRequests because the panic unwinds through it, so a panicking request logs only the panic entry, not a request line.
- recoverPanics re-panics http.ErrAbortHandler and sets Connection: close on the 500 response.
- statusRecorder defines WriteHeader, Write and Unwrap; it does not define Flush or Hijack, so those are not forwarded to the underlying writer.
- Internal error details never reach the client; they appear only in logs. Tests check this via the log buffer.
- The Location header is built by plain string concatenation with created.ID and is not URL-escaped.
- Routing 404 and 405 come from the mux defaults; the tests rely on them.
- Version defaults to dev, so release binaries report dev unless the -ldflags -X flag sets api.Version at build time.
- GET /notes/pinned is a literal path that the mux matches ahead of GET /notes/{id}, so a note whose id is 'pinned' cannot be fetched through GET /notes/{id}.
- GET /notes/count is a literal path that the mux matches ahead of GET /notes/{id}, so a note whose id is 'count' cannot be fetched through GET /notes/{id}.
- GET /notes/pinned does not honour sort, offset, limit, tag or q; changing those requires changing handlePinnedNotes, not parseListQuery.
