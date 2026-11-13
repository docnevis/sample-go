package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeEnv(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestParseConfig(t *testing.T) {
	cfg, err := parseConfig(nil, fakeEnv(nil), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.addr != "127.0.0.1:8080" || cfg.dataPath != "" || cfg.logFormat != "text" || cfg.logLevel != "info" || cfg.readTimeout != 15*time.Second || cfg.shutdownTimeout != 10*time.Second {
		t.Errorf("unexpected defaults %+v", cfg)
	}

	cfg, err = parseConfig([]string{"-log-format", "json"}, fakeEnv(map[string]string{"NOTES_ADDR": ":9000", "NOTES_DATA": "notes.json"}), io.Discard)
	if err != nil || cfg.addr != ":9000" || cfg.dataPath != "notes.json" || cfg.logFormat != "json" {
		t.Errorf("environment not applied: %+v, %v", cfg, err)
	}

	cfg, err = parseConfig(nil, fakeEnv(map[string]string{"NOTES_LOG_LEVEL": "debug"}), io.Discard)
	if err != nil || cfg.logLevel != "debug" {
		t.Errorf("NOTES_LOG_LEVEL not applied: %+v, %v", cfg, err)
	}

	cfg, _ = parseConfig([]string{"-addr", ":7000"}, fakeEnv(map[string]string{"NOTES_ADDR": ":9000"}), io.Discard)
	if cfg.addr != ":7000" {
		t.Errorf("flag must override environment, got %q", cfg.addr)
	}

	cfg, err = parseConfig([]string{"-read-timeout", "30s"}, fakeEnv(nil), io.Discard)
	if err != nil || cfg.readTimeout != 30*time.Second {
		t.Errorf("-read-timeout not applied: %+v, %v", cfg, err)
	}

	for _, args := range [][]string{
		{"-read-timeout", "0s"},
		{"-log-format", "xml"},
		{"-log-level", "verbose"},
		{"-shutdown-timeout", "0s"},
		{"extra"},
		{"-unknown"},
	} {
		if _, err := parseConfig(args, fakeEnv(nil), io.Discard); err == nil {
			t.Errorf("parseConfig(%v) succeeded, want error", args)
		}
	}
}

func TestRunServesAndShutsDown(t *testing.T) {
	cfg := config{
		addr:            "127.0.0.1:0",
		dataPath:        filepath.Join(t.TempDir(), "notes.json"),
		shutdownTimeout: time.Second,
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, cfg, slog.New(slog.DiscardHandler), ready)
	}()

	var addr string
	select {
	case addr = <-ready:
	case err := <-done:
		t.Fatalf("run exited early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("server did not start")
	}

	response, err := http.Post("http://"+addr+"/notes", "application/json", strings.NewReader(`{"title": "from the test"}`))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d", response.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down")
	}

	restarted := make(chan string, 1)
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	done = make(chan error, 1)
	go func() {
		done <- run(ctx, cfg, slog.New(slog.DiscardHandler), restarted)
	}()
	addr = <-restarted

	response, err = http.Get("http://" + addr + "/notes")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var page struct {
		Total int `json:"total"`
	}
	if err := json.NewDecoder(response.Body).Decode(&page); err != nil || page.Total != 1 {
		t.Errorf("note not persisted across restart: total=%d err=%v", page.Total, err)
	}
	cancel()
	<-done
}

func TestRunFailsOnCorruptData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := run(context.Background(), config{addr: "127.0.0.1:0", dataPath: path, shutdownTimeout: time.Second}, slog.New(slog.DiscardHandler), nil)
	if err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Errorf("error = %v, want corrupt data error", err)
	}
}
