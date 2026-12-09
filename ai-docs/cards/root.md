---
module: ./
files: 3
source: fe251131de780607
generated_by: DocNevis (claude-haiku-5-5)
---

# ./

## Purpose

Build, test, and run tooling plus the Go module definition (module example.com/notes, Go 1.24) for a notes program. The Makefile builds the binary from ./cmd/notes, but that package is not among the files this card covers.

## Key files

- `Makefile`: Defines the build, test, race, cover, vet, fmt, run, clean and all targets; sets BINARY := bin/notes and PACKAGE := ./cmd/notes.
- `go.mod`: Declares module path example.com/notes and the Go version 1.24.
- `.gitignore`: Ignores /bin/, /notes.json (the default data file used by run), and .docnevis/cache/.

## Public surface

- Make targets: all (vet, test, build), build, test, race, cover, vet, fmt, run, clean
- Module import path: example.com/notes
- Binary output: bin/notes, built from ./cmd/notes
- Binary flag used by run: -data notes.json
- Coverage output: bin/coverage.out

## How it works

The Makefile wraps standard go commands: build runs go build -o bin/notes ./cmd/notes, test and race run go test ./... (race adds -race), and cover makes bin/, writes a coverage profile to bin/coverage.out, and prints it with go tool cover -func. vet runs go vet ./..., and fmt runs gofmt -w . across the tree. run depends on build and then executes bin/notes with -data notes.json, while clean removes the bin directory. go.mod sets the module path to example.com/notes, which is the prefix for internal imports.

## Watch out for

- PACKAGE points to ./cmd/notes, which is not in the files covered here. Build and run fail unless that main package exists, so check it before changing the build.
- run always rebuilds first and passes -data notes.json relative to the working directory. That file is gitignored, so it is local data.
- fmt rewrites every .go file in place with gofmt -w .; it does not only check formatting.
- all runs vet before test and build, so a vet failure stops the build.
- clean removes only bin/ and leaves notes.json and .docnevis/cache/ alone.
- cover creates bin/ itself with mkdir -p, so it works on a fresh checkout; the coverage file lives under bin/ and is removed by clean.
- Targets are declared .PHONY. Adding a target that shares a name with a file or directory needs a matching .PHONY entry.
