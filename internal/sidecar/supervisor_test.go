package sidecar

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSupervisorResolveDirAndVenvCommand(t *testing.T) {
	dir := t.TempDir()
	sup := NewSupervisor("127.0.0.1", 8421, dir)
	got, err := sup.resolveDir()
	if err != nil || got != dir {
		t.Fatalf("resolveDir: got %q err=%v", got, err)
	}
	uvicorn := filepath.Join(dir, ".venv", "bin", "uvicorn")
	if err := os.MkdirAll(filepath.Dir(uvicorn), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(uvicorn, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := sup.buildCommand(dir)
	if cmd.Path != uvicorn {
		t.Fatalf("expected venv uvicorn command, got %q", cmd.Path)
	}
	joined := strings.Join(cmd.Args, " ")
	if !strings.Contains(joined, "ciel_sidecar.main:app") || !strings.Contains(joined, "--port 8421") {
		t.Fatalf("unexpected sidecar command args: %v", cmd.Args)
	}
}

func TestSupervisorAttachesToHealthySidecar(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok","db":true,"ollama":false,"cloud_configured":false,"pending_jobs":0,"version":"dev"}`))
	}))
	defer srv.Close()

	sup := NewSupervisor("127.0.0.1", 8421, "")
	sup.Client.BaseURL = srv.URL
	if err := sup.Start(context.Background()); err != nil {
		t.Fatalf("Start should attach to existing healthy sidecar: %v", err)
	}
	sup.Stop()
}
