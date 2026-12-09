package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/notes/internal/api"
	"example.com/notes/internal/store"
)

type config struct {
	addr            string
	dataPath        string
	logFormat       string
	logLevel        string
	readTimeout     time.Duration
	shutdownTimeout time.Duration
}

func parseConfig(args []string, getenv func(string) string, output io.Writer) (config, error) {
	flags := flag.NewFlagSet("notes", flag.ContinueOnError)
	flags.SetOutput(output)

	cfg := config{}
	flags.StringVar(&cfg.addr, "addr", envOr(getenv, "NOTES_ADDR", "127.0.0.1:8080"), "listen address")
	flags.StringVar(&cfg.dataPath, "data", getenv("NOTES_DATA"), "JSON data file, empty for in-memory only")
	flags.StringVar(&cfg.logFormat, "log-format", "text", "log format: text or json")
	flags.StringVar(&cfg.logLevel, "log-level", envOr(getenv, "NOTES_LOG_LEVEL", "info"), "minimum log level: debug, info, warn or error")
	flags.DurationVar(&cfg.readTimeout, "read-timeout", 15*time.Second, "maximum time to read a whole request")
	flags.DurationVar(&cfg.shutdownTimeout, "shutdown-timeout", 10*time.Second, "graceful shutdown timeout")

	if err := flags.Parse(args); err != nil {
		return config{}, err
	}
	if flags.NArg() > 0 {
		return config{}, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if cfg.logFormat != "text" && cfg.logFormat != "json" {
		return config{}, fmt.Errorf("invalid -log-format %q, expected text or json", cfg.logFormat)
	}
	if _, ok := logLevels[cfg.logLevel]; !ok {
		return config{}, fmt.Errorf("invalid -log-level %q, expected debug, info, warn or error", cfg.logLevel)
	}
	if cfg.readTimeout <= 0 {
		return config{}, errors.New("-read-timeout must be positive")
	}
	if cfg.shutdownTimeout <= 0 {
		return config{}, errors.New("-shutdown-timeout must be positive")
	}
	return cfg, nil
}

func envOr(getenv func(string) string, key, fallback string) string {
	if value := getenv(key); value != "" {
		return value
	}
	return fallback
}

var logLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

func newLogger(format, level string, output io.Writer) *slog.Logger {
	options := &slog.HandlerOptions{Level: logLevels[level]}
	if format == "json" {
		return slog.New(slog.NewJSONHandler(output, options))
	}
	return slog.New(slog.NewTextHandler(output, options))
}

func openStore(path string) (store.Store, error) {
	if path == "" {
		return store.NewMemory(store.Options{}), nil
	}
	return store.OpenFile(path, store.Options{})
}

func run(ctx context.Context, cfg config, logger *slog.Logger, ready chan<- string) error {
	notes, err := openStore(cfg.dataPath)
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return err
	}

	server := &http.Server{
		Handler:           api.New(notes, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       cfg.readTimeout,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	serveErrors := make(chan error, 1)
	go func() {
		serveErrors <- server.Serve(listener)
	}()

	storage := "memory"
	if cfg.dataPath != "" {
		storage = cfg.dataPath
	}
	logger.Info("listening", "addr", listener.Addr().String(), "storage", storage)
	if ready != nil {
		ready <- listener.Addr().String()
	}

	select {
	case err := <-serveErrors:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down", "timeout", cfg.shutdownTimeout)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveErrors; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func main() {
	cfg, err := parseConfig(os.Args[1:], os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "notes:", err)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := newLogger(cfg.logFormat, cfg.logLevel, os.Stderr)
	if err := run(ctx, cfg, logger, nil); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
