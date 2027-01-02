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
	Version         string `json:"version"`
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

type Citation struct {
	MediaID  string `json:"media_id"`
	StartSec int    `json:"start_sec"`
	EndSec   int    `json:"end_sec"`
	Quote    string `json:"quote"`
}

type AgentAction struct {
	Type         string     `json:"type"`
	MediaIDs     []string   `json:"media_ids,omitempty"`
	MediaID      string     `json:"media_id,omitempty"`
	TimestampSec int        `json:"timestamp_sec,omitempty"`
	StartSec     int        `json:"start_sec,omitempty"`
	EndSec       int        `json:"end_sec,omitempty"`
	Reason       string     `json:"reason,omitempty"`
	Summary      string     `json:"summary,omitempty"`
	Citations    []Citation `json:"citations,omitempty"`
}

type TelemetryRecord struct {
	RouteTier   string  `json:"route_tier"`
	ModelName   string  `json:"model_name"`
	RetrievalMS int     `json:"retrieval_ms"`
	LLMMS       int     `json:"llm_ms"`
	TokensIn    int     `json:"tokens_in"`
	TokensOut   int     `json:"tokens_out"`
	GuardrailOK bool    `json:"guardrail_ok"`
	Repaired    bool    `json:"repaired"`
	TopRRFScore float64 `json:"top_rrf_score"`
}

type AgentCommandResponse struct {
	Action    AgentAction     `json:"action"`
	Telemetry TelemetryRecord `json:"telemetry"`
	Error     string          `json:"error,omitempty"`
}

type TelemetryLog struct {
	ID          int     `json:"id"`
	CreatedAt   string  `json:"created_at"`
	Query       string  `json:"query"`
	RouteTier   string  `json:"route_tier"`
	ModelName   string  `json:"model_name"`
	RetrievalMS int     `json:"retrieval_ms"`
	LLMMS       int     `json:"llm_ms"`
	TokensIn    int     `json:"tokens_in"`
	TokensOut   int     `json:"tokens_out"`
	GuardrailOK int     `json:"guardrail_ok"`
	Repaired    int     `json:"repaired"`
	TopRRFScore float64 `json:"top_rrf_score"`
}

type DocContext struct {
	Category string `json:"category"`
	Title    string `json:"title"`
	Summary  string `json:"summary"`
}

type DocsAskResponse struct {
	Answer    string `json:"answer"`
	RouteTier string `json:"route_tier"`
	ModelName string `json:"model_name"`
	LLMMS     int    `json:"llm_ms"`
}

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func NewClient(host string, port int) *Client {
	return &Client{
		BaseURL: fmt.Sprintf("http://%s:%d", host, port),
		HTTP:    &http.Client{Timeout: 30 * time.Second},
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

func (c *Client) AgentCommand(ctx context.Context, prompt, currentMediaID string) (AgentCommandResponse, error) {
	body, err := json.Marshal(map[string]any{
		"prompt":           prompt,
		"current_media_id": currentMediaID,
	})
	if err != nil {
		return AgentCommandResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/agent/command", bytes.NewReader(body))
	if err != nil {
		return AgentCommandResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return AgentCommandResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return AgentCommandResponse{}, fmt.Errorf("sidecar /agent/command HTTP %d", resp.StatusCode)
	}
	var out AgentCommandResponse
	return out, json.NewDecoder(resp.Body).Decode(&out)
}

func (c *Client) RecentTelemetry(ctx context.Context, limit int) ([]TelemetryLog, error) {
	if limit <= 0 {
		limit = 10
	}
	url := fmt.Sprintf("%s/telemetry/recent?limit=%d", c.BaseURL, limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("sidecar /telemetry/recent HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Logs []TelemetryLog `json:"logs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return payload.Logs, nil
}

func (c *Client) AskDocs(ctx context.Context, question string, docs []DocContext) (DocsAskResponse, error) {
	body, err := json.Marshal(map[string]any{
		"question": question,
		"docs":     docs,
	})
	if err != nil {
		return DocsAskResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/docs/ask", bytes.NewReader(body))
	if err != nil {
		return DocsAskResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return DocsAskResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return DocsAskResponse{}, fmt.Errorf("sidecar /docs/ask HTTP %d", resp.StatusCode)
	}
	var out DocsAskResponse
	return out, json.NewDecoder(resp.Body).Decode(&out)
}
