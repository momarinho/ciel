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
