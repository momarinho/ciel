package scrobble

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListenBrainzAndLastFMScrobble(t *testing.T) {
	var gotLBAuth, gotLBType string
	lbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotLBAuth = r.Header.Get("Authorization")
		var payload struct {
			ListenType string `json:"listen_type"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		gotLBType = payload.ListenType
		w.WriteHeader(http.StatusOK)
	}))
	defer lbSrv.Close()

	var gotLFMMethod, gotLFMSig string
	lfmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotLFMMethod = r.FormValue("method")
		gotLFMSig = r.FormValue("api_sig")
		w.WriteHeader(http.StatusOK)
	}))
	defer lfmSrv.Close()

	t.Setenv("TEST_LB_TOK", "tok123")
	t.Setenv("TEST_LFM_KEY", "key1")
	t.Setenv("TEST_LFM_SEC", "sec1")
	t.Setenv("TEST_LFM_SK", "sk1")

	s := New(Config{
		ListenBrainzEnabled:  true,
		ListenBrainzURL:      lbSrv.URL,
		ListenBrainzTokenEnv: "TEST_LB_TOK",
		LastFMEnabled:        true,
		LastFMURL:            lfmSrv.URL,
		LastFMAPIKeyEnv:      "TEST_LFM_KEY",
		LastFMSecretEnv:      "TEST_LFM_SEC",
		LastFMSessionEnv:     "TEST_LFM_SK",
	})
	if !s.Enabled() {
		t.Fatalf("expected scrobbler enabled")
	}

	tr := Track{Artist: "Nujabes", Title: "Feather", Album: "Modal Soul", DurationSec: 175, StartedAt: 1700000000}
	if err := s.Scrobble(context.Background(), tr); err != nil {
		t.Fatalf("Scrobble: %v", err)
	}
	if gotLBAuth != "Token tok123" || gotLBType != "single" {
		t.Fatalf("unexpected LB request: auth=%q type=%q", gotLBAuth, gotLBType)
	}
	if gotLFMMethod != "track.scrobble" || len(gotLFMSig) != 32 {
		t.Fatalf("unexpected LFM request: method=%q sig=%q", gotLFMMethod, gotLFMSig)
	}
}
