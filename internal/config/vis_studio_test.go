package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualizerStudioExampleAndLoad(t *testing.T) {
	dir := t.TempDir()
	if err := WriteExampleVisualizer(dir); err != nil {
		t.Fatalf("WriteExampleVisualizer: %v", err)
	}
	presets, err := LoadCustomVisualizers(dir)
	if err != nil {
		t.Fatalf("LoadCustomVisualizers: %v", err)
	}
	if len(presets) != 1 || presets[0].Slug != "synth-mirror" || presets[0].Style != "mirror" {
		t.Fatalf("unexpected loaded presets: %+v", presets)
	}
	count, mod := CustomVisFingerprint(dir)
	if count != 1 || mod.IsZero() {
		t.Fatalf("unexpected fingerprint: count=%d mod=%v", count, mod)
	}

	// Write a second preset with minimal fields to test defaults.
	if err := os.WriteFile(filepath.Join(dir, "minimal.toml"), []byte("style = \"invalid\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	presets, err = LoadCustomVisualizers(dir)
	if err != nil || len(presets) != 2 {
		t.Fatalf("expected 2 presets, got %d err=%v", len(presets), err)
	}
	if presets[0].Style != "bars" || presets[0].BarWidth != 2 {
		t.Fatalf("expected normalized defaults for minimal.toml, got %+v", presets[0])
	}
}
