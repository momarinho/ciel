package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPluginLoadAndDispatchJSONLine(t *testing.T) {
	dir := t.TempDir()
	pDir := filepath.Join(dir, "logger")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outFile := filepath.Join(dir, "events.jsonl")
	script := filepath.Join(pDir, "hook.sh")
	body := "#!/bin/sh\ncat >> " + outFile + "\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `
name = "logger"
command = ["sh", "./hook.sh"]
events = ["on_track_change"]
`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := Load(dir)
	if mgr.Count() != 1 {
		t.Fatalf("expected 1 plugin loaded, got %d", mgr.Count())
	}

	// Unsubscribed event should not fire.
	mgr.Dispatch(Event{Event: "on_pause", Title: "Ignored"})
	// Subscribed event should write JSON line.
	mgr.Dispatch(Event{Event: "on_track_change", Title: "Feather", Artist: "Nujabes"})

	var data []byte
	for i := 0; i < 40; i++ {
		data, _ = os.ReadFile(outFile)
		if len(data) > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	got := string(data)
	if !strings.Contains(got, `"event":"on_track_change"`) || !strings.Contains(got, `"title":"Feather"`) || strings.Contains(got, "Ignored") {
		t.Fatalf("unexpected plugin output: %q", got)
	}
}
