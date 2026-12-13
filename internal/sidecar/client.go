package sidecar

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type HealthResponse struct {
	Status          string `json:"status"`
	DB              bool   `json:"db"`
	Ollama          bool   `json:"ollama"`
	CloudConfigured bool   `json:"cloud_configured"`
	PendingJobs     int    `json:"pending_jobs"`
}

type IngestResponse struct {
	Queued   int      `json:"queued"`
	MediaIDs []string `json:"media_ids"`
}

type IngestEvent struct {
	MediaID string `json:"media_id"`
	Status  string `json:"status"`
	Stage   string `json:"stage"`
	Pending int    `json:"pending"`
	Error   string `json:"error,omitempty"`
}

type SearchResult struct {
	MediaID  string  `json:"media_id"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	StartSec int     `json:"start_sec"`
	EndSec   int     `json:"end_sec"`
	Snippet  string  `json:"snippet"`
	RRFScore float64 `json:"rrf_score"`
	BM25Rank int     `json:"bm25_rank"`
	VecRank  int     `json:"vec_rank"`
}

type SearchResponse struct {
	RetrievalMS int            `json:"retrieval_ms"`
	Results     []SearchResult `json:"results"`
}

type Chunk struct {
	ID         int    `json:"id"`
	MediaID    string `json:"media_id"`
	ChunkIndex int    `json:"chunk_index"`
	StartSec   int    `json:"start_sec"`
	EndSec     int    `json:"end_sec"`
	Content    string `json:"content"`
}

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func NewClient(host string, port int) *Client {
	return &Client{
		BaseURL: fmt.Sprintf("http://%s:%d", host, port),
		HTTP:    &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) Health(ctx context.Context) (HealthResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/health", nil)
	if err != nil {
		return HealthResponse{}, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return HealthResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return HealthResponse{}, fmt.Errorf("sidecar /health HTTP %d", resp.StatusCode)
	}
	var out HealthResponse
	return out, json.NewDecoder(resp.Body).Decode(&out)
}

func (c *Client) EnqueueIngest(ctx context.Context, mediaIDs []string) (IngestResponse, error) {
	body, err := json.Marshal(map[string]any{"media_ids": mediaIDs})
	if err != nil {
		return IngestResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/ingest", bytes.NewReader(body))
	if err != nil {
		return IngestResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return IngestResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return IngestResponse{}, fmt.Errorf("sidecar /ingest HTTP %d", resp.StatusCode)
	}
	var out IngestResponse
	return out, json.NewDecoder(resp.Body).Decode(&out)
}

func (c *Client) Search(ctx context.Context, query, mediaKind string, topK int) (SearchResponse, error) {
	body, err := json.Marshal(map[string]any{
		"query":      query,
		"media_kind": mediaKind,
		"top_k":      topK,
	})
	if err != nil {
		return SearchResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/search", bytes.NewReader(body))
	if err != nil {
		return SearchResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return SearchResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return SearchResponse{}, fmt.Errorf("sidecar /search HTTP %d", resp.StatusCode)
	}
	var out SearchResponse
	return out, json.NewDecoder(resp.Body).Decode(&out)
}

func (c *Client) Chunks(ctx context.Context, mediaID string) ([]Chunk, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/chunks/"+mediaID, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("sidecar /chunks HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Chunks []Chunk `json:"chunks"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return payload.Chunks, nil
}

// StreamEvents listens to GET /events (SSE) and invokes onEvent until ctx is canceled.
func (c *Client) StreamEvents(ctx context.Context, onEvent func(IngestEvent)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/events", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")

	sseClient := &http.Client{} // No fixed timeout for long-lived SSE streams
	resp, err := sseClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("sidecar /events HTTP %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var eventName string
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "" || strings.HasPrefix(line, ":"):
			continue
		case strings.HasPrefix(line, "event:"):
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			if eventName != "ingest_progress" {
				continue
			}
			raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			var ev IngestEvent
			if err := json.Unmarshal([]byte(raw), &ev); err == nil && onEvent != nil {
				onEvent(ev)
			}
		}
	}
	return scanner.Err()
}
