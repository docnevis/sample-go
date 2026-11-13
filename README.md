# notes

What the notes service is, how to build and run it, and the command-line flags it accepts.

## Overview

`notes` is a small HTTP service that stores notes and serves them as JSON. You can create, list, update and delete notes, and attach tags to them.

Notes go through a pluggable store. When you give a data file, the server keeps notes in that JSON file (`store.OpenFile`). Otherwise it keeps them in memory only (`store.NewMemory`). The HTTP handler comes from `api.New`, which receives the store and the logger.

## Quick start

You need Go 1.24.

Build the binary:

```sh
make build
```

Then start the server with `make run`, or run the binary directly with a data file:

```sh
./bin/notes -data notes.json
```

By default the server listens on `127.0.0.1:8080`. To change this, use `-addr` or the `NOTES_ADDR` environment variable. You can also set the data file with `NOTES_DATA` instead of `-data`. A flag given on the command line takes priority over its environment variable.

To check that the server is up and list the stored notes:

```sh
curl http://127.0.0.1:8080/healthz
curl http://127.0.0.1:8080/notes
```

The server rejects invalid configuration before it starts. Extra arguments that are not flags, a `-log-format` other than `text` or `json`, and a `-shutdown-timeout` that is not positive all make it print an error and exit with status 2.

## Command-line flags

<!-- docnevis:begin id=readme-cli-flag -->
| Flag | Type | Default | Env var | Description |
| --- | --- | --- | --- | --- |
| `addr` | string | 127.0.0.1:8080 | NOTES_ADDR | listen address |
| `data` | string | - | NOTES_DATA | JSON data file, empty for in-memory only |
| `log-format` | string | text | none | log format: text or json |
| `log-level` | string | info | NOTES_LOG_LEVEL | minimum log level: debug, info, warn or error |
| `read-timeout` | duration | 15s | none | maximum time to read a whole request |
| `shutdown-timeout` | duration | 10s | none | graceful shutdown timeout |
<!-- docnevis:end -->

## Shutdown and logging

The server watches for an interrupt (Ctrl-C) or `SIGTERM`. When it gets one, it logs `shutting down` and stops accepting new connections. It then gives in-flight requests up to `-shutdown-timeout` to finish (default `10s`). If they don't finish in time, the shutdown fails and the process exits with status 1. A clean shutdown exits with status 0.

Logs go to standard error. `-log-format text` (the default) uses slog's text handler, and `-log-format json` writes one JSON object per line. When the server starts, it logs a `listening` line with the bound address and the storage in use.

If `-data` is empty (and `NOTES_DATA` is not set), the server uses the in-memory store and logs its storage as `memory`. Any notes created are lost when the process exits.

## Further documentation

- [docs/api.md](docs/api.md): the HTTP endpoints and request and response formats.
- [docs/storage.md](docs/storage.md): the in-memory and JSON file stores.
- [docs/development.md](docs/development.md): building, testing and working on the code.
