# AGENTS.md

Guidance for AI coding agents working in this repository. Sections between `docnevis`
markers are generated from the code by DocNevis and updated when the code changes; edit
the text outside them freely.

## Overview

<!-- docnevis:begin id=agents-overview source=dc533ff43fcbaf2f -->
`notes` is a small Go (1.24) HTTP service that stores notes and serves them as JSON. It supports creating, listing, updating and deleting notes and attaching tags, through routes such as `GET /notes`, `GET /notes/{id}`, `GET /notes/pinned`, `GET /notes/count`, `GET /notes/{id}/tags`, `POST /notes`, `PATCH /notes/{id}`, `DELETE /notes/{id}`, `GET /labels`, `GET /version` and `GET /healthz`. Notes are persisted through a pluggable `Store` interface: `store.OpenFile` keeps them in a JSON file given by `-data`/`NOTES_DATA`, otherwise `store.NewMemory` keeps them in memory only. The HTTP handler is built by `api.New` from the store and a logger, and the binary's entry point is `./cmd/notes`. Flags include `-addr`, `-data`, `-log-format`, `-log-level`, `-read-timeout` and `-shutdown-timeout`; invalid configuration exits with status 2, and a graceful shutdown happens on SIGINT/SIGTERM.
<!-- docnevis:end -->

## Commands

<!-- docnevis:begin id=agents-commands source=dc533ff43fcbaf2f -->
- `make build`: Build binary to bin/notes
- `make test`: Run all tests
- `make race`: Run tests with race detector
- `make cover`: Run tests with coverage report
- `make vet`: Run go vet
- `make fmt`: Format code with gofmt
- `make all`: Vet, test and build
- `make run`: Build and run with notes.json
- `./bin/notes -data notes.json`: Run server with data file
- `curl http://127.0.0.1:8080/healthz`: Check server is up
- `curl http://127.0.0.1:8080/notes`: List stored notes
- `make clean`: Remove build output
<!-- docnevis:end -->

## Layout

<!-- docnevis:begin id=agents-layout -->
- `./` (3 files, top level): Build, test, and run tooling plus the Go module definition (module example.com/notes, Go 1.24) for a notes program. ([card](ai-docs/cards/root.md))
- `.github/` (2 files): GitHub Actions workflow that runs the docnevis/docnevis action to check and fix documentation on pull requests and pushes to main. ([card](ai-docs/cards/github.md))
- `cmd/` (2 files): Entry point for the `notes` HTTP server binary. ([card](ai-docs/cards/cmd.md))
- `internal/api/` (4 files): HTTP JSON API layer for the notes service. ([card](ai-docs/cards/internal-api.md))
- `internal/notes/` (2 files): Pure domain logic for notes in package note (directory internal/notes/): the Note, Draft, and Patch types, validation and normalization of titles, bodies, and... ([card](ai-docs/cards/internal-notes.md))
- `internal/store/` (5 files): Note storage for the notes app: the Store interface, an in-memory implementation (Memory), and a JSON-file implementation (File) that wraps Memory and persists... ([card](ai-docs/cards/internal-store.md))
<!-- docnevis:end -->

## What the code defines

<!-- docnevis:begin id=agents-facts -->
- **api_route** (11): An HTTP route registered on the server's router or mux, with its method, path pattern and handler. Documented in `docs/api.md`, `docs/storage.md`.
  `DELETE /notes/{id}`, `GET /healthz`, `GET /labels`, `GET /notes`, `GET /notes/count`, `GET /notes/pinned`, `GET /notes/{id}`, `GET /notes/{id}/tags`, `GET /version`, `PATCH /notes/{id}`, `POST /notes`
- **cli_flag** (6): A command-line flag defined with the flag package (flag.String, flag.Int, fs.StringVar, etc.) for the notes binary. Documented in `README.md`.
  `addr`, `data`, `log-format`, `log-level`, `read-timeout`, `shutdown-timeout`
- **note_field** (7): An exported field of the Note domain type, with its Go type, JSON tag and any validation rule applied to it. Documented in `docs/api.md`.
  `Body`, `CreatedAt`, `ID`, `Pinned`, `Tags`, `Title`, `UpdatedAt`
- **store_backend** (3): An implementation of the store interface (or the interface itself) that persists notes, with its constructor and persistence behavior. Documented in `docs/storage.md`.
  `File`, `Memory`, `Store`
- **make_target** (9): A target declared in the Makefile with the command it runs. Documented in `docs/development.md`.
  `all`, `build`, `clean`, `cover`, `fmt`, `race`, `run`, `test`, `vet`
<!-- docnevis:end -->

## Documentation

<!-- docnevis:begin id=agents-docs -->
- [notes](README.md)
- [HTTP API](https://github.com/docnevis/sample-go-docs/blob/main/docs/api.md)
- [Development guide](https://github.com/docnevis/sample-go-docs/blob/main/docs/development.md)
- [Storage backends](https://github.com/docnevis/sample-go-docs/blob/main/docs/storage.md)
<!-- docnevis:end -->

## Working with the docs

<!-- docnevis:begin id=agents-rules -->
- Sections between `docnevis:begin` and `docnevis:end` markers, in these docs and in
  this file, are generated. Change the code or `.docnevis.yml`, not the generated text.
- After changing code, run `docnevis check` to see which docs it made outdated, and
  `docnevis run --mode write` to update them.
- `.docnevis/decisions.json` records parts of the docs reviewed as "no change needed".
<!-- docnevis:end -->
