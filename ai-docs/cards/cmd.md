---
module: cmd/
files: 2
source: 7fefc8636485595a
generated_by: DocNevis (claude-haiku-5-5)
---

# cmd/

## Purpose

Entry point for the `notes` HTTP server binary. It parses flags and environment variables, builds a logger, opens the note store, serves the `internal/api` handler on a TCP listener, and shuts down gracefully on SIGINT or SIGTERM.

## Key files

- `cmd/notes/main.go`: Defines config, parseConfig (flags, env defaults, validation), logLevels and newLogger, openStore, run (store, listener, http.Server, graceful shutdown), and main (signal handling, exit codes).
- `cmd/notes/main_test.go`: Covers defaults and env precedence, NOTES_LOG_LEVEL, flag-over-env override, -read-timeout parsing and rejection of non-positive values, invalid-argument rejection (log-format, log-level, shutdown-timeout, extra args, unknown flags), serve-and-restart persistence through a JSON data file, and startup failure on corrupt data.

## Public surface

- CLI flags: -addr (default from NOTES_ADDR, else 127.0.0.1:8080), -data (from NOTES_DATA, empty means in-memory), -log-format (text or json, default text), -log-level (debug, info, warn or error, default from NOTES_LOG_LEVEL, else info), -read-timeout (default 15s, must be positive), -shutdown-timeout (default 10s, must be positive)
- Environment variables NOTES_ADDR, NOTES_DATA and NOTES_LOG_LEVEL
- Exit codes: 0 on success or -h, 2 on config errors, 1 when the server stops with an error
- Internal dependencies: api.New(notes, logger), store.Store, store.NewMemory, store.OpenFile

## How it works

main calls parseConfig on os.Args and os.Getenv, then builds a signal-aware context and a logger via newLogger using cfg.logFormat and cfg.logLevel. run opens the store (in-memory or file-backed), listens on cfg.addr, and starts an http.Server with ReadTimeout taken from cfg.readTimeout and fixed read-header, write, and idle timeouts. It sends the bound address to the optional ready channel, which is nil in production and used by tests. On context cancellation it calls Shutdown with a fresh timeout context built from context.Background and waits for Serve to return http.ErrServerClosed.

## Watch out for

- The env default is read when the flag is registered, so -addr, -data and -log-level override NOTES_ADDR, NOTES_DATA and NOTES_LOG_LEVEL. An empty NOTES_DATA silently selects in-memory storage.
- Adding a flag means updating parseConfig, the test's default and error tables, and the config struct. Validation lives in parseConfig, not in newLogger or run. newLogger indexes logLevels directly, so an unvalidated level would silently map to the zero value.
- run never closes the store it opens. Startup fails on corrupt data files; the test checks for the substring "corrupt" in the error.
- run sends to ready unconditionally when it is non-nil. An unbuffered channel with no reader will block the server before it serves.
- Shutdown uses context.Background with cfg.shutdownTimeout rather than the cancelled ctx. If Serve fails before shutdown, run returns that error without calling Shutdown.
- Write, idle and read-header timeouts are hard-coded and not configurable. -read-timeout and -shutdown-timeout are the only timeout flags.
- -h returns nil from main without an exit error. Other flag-parse errors are printed as "notes: ..." and exit 2.
