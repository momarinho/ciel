package sidecar

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientHealthIngestAndSSE(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","db":true,"ollama":true,"cloud_configured":false,"pending_jobs":1}`))
	})
	mux.HandleFunc("/ingest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"queued":1,"media_ids":["yt_123"]}`))
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, ": connected\n\nevent: ingest_progress\ndata: {\"media_id\":\"yt_123\",\"status\":\"running\",\"stage\":\"subtitles\",\"pending\":1}\n\n")
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	ctx := context.Background()

	h, err := client.Health(ctx)
	if err != nil || !h.DB || h.PendingJobs != 1 {
		t.Fatalf("unexpected health: %+v (err=%v)", h, err)
	}

	ing, err := client.EnqueueIngest(ctx, []string{"yt_123"})
	if err != nil || ing.Queued != 1 {
		t.Fatalf("unexpected ingest: %+v (err=%v)", ing, err)
	}

	var got []IngestEvent
	err = client.StreamEvents(ctx, func(ev IngestEvent) {
		got = append(got, ev)
	})
	if err != nil || len(got) != 1 || got[0].Stage != "subtitles" {
		t.Fatalf("unexpected SSE events: %+v (err=%v)", got, err)
	}
}

func TestClientAgentCommandAndTelemetry(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/agent/command", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"action":{"type":"seek_to","media_id":"yt_123","timestamp_sec":42,"reason":"WAL"},"telemetry":{"route_tier":"local","model_name":"qwen2.5:3b","retrieval_ms":5,"llm_ms":110,"tokens_in":90,"tokens_out":20,"guardrail_ok":true,"repaired":false,"top_rrf_score":0.032}}`))
	})
	mux.HandleFunc("/telemetry/recent", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"logs":[{"id":1,"created_at":"2026-12-13T00:00:00Z","query":"jump to WAL","route_tier":"local","model_name":"qwen2.5:3b","retrieval_ms":5,"llm_ms":110,"tokens_in":90,"tokens_out":20,"guardrail_ok":1,"repaired":0,"top_rrf_score":0.032}]}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	ctx := context.Background()

	resp, err := client.AgentCommand(ctx, "jump to WAL", "yt_123")
	if err != nil || resp.Action.Type != "seek_to" || resp.Action.TimestampSec != 42 {
		t.Fatalf("unexpected agent response: %+v (err=%v)", resp, err)
	}
	logs, err := client.RecentTelemetry(ctx, 10)
	if err != nil || len(logs) != 1 || logs[0].RouteTier != "local" {
		t.Fatalf("unexpected telemetry logs: %+v (err=%v)", logs, err)
	}
}
