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

	// Test SaveCustomVisualizer with ASCII style and slug sanitization.
	savedPath, err := SaveCustomVisualizer(dir, CustomVisConfig{
		Name:   "ASCII Pulse!",
		Author: "tester",
		Style:  "ascii",
		Glyphs: " .:+*#",
		Colors: []string{"#00ff41", "#b7ffc8"},
		Mirror: true,
	})
	if err != nil {
		t.Fatalf("SaveCustomVisualizer: %v", err)
	}
	if filepath.Base(savedPath) != "ascii-pulse.toml" {
		t.Fatalf("expected sanitized filename ascii-pulse.toml, got %s", savedPath)
	}
	presets, err = LoadCustomVisualizers(dir)
	if err != nil || len(presets) != 3 {
		t.Fatalf("expected 3 presets after save, got %d err=%v", len(presets), err)
	}

	// Test EncodeShareCode / DecodeShareCode round-trip with layers and shader.
	orig := CustomVisConfig{
		Name:   "Neon Tunnel",
		Author: "mateus",
		Style:  "shader",
		Shader: "sin(dist(x,y)*8 - t*4) * (0.4 + bass)",
		Layers: []string{"stars", "shader", "bars"},
		Colors: []string{"#05d9e8", "#ff2a6d"},
		Glyphs: " .:-=+*#%@",
	}
	code, err := EncodeShareCode(orig)
	if err != nil {
		t.Fatalf("EncodeShareCode: %v", err)
	}
	decoded, err := DecodeShareCode(code)
	if err != nil {
		t.Fatalf("DecodeShareCode: %v", err)
	}
	if decoded.Name != "Neon Tunnel" || decoded.Shader != orig.Shader || len(decoded.Layers) != 3 {
		t.Fatalf("unexpected decoded share code: %+v", decoded)
	}
}

func TestVisualizerConfigNormalizePreservesCustomSlug(t *testing.T) {
	vc := DefaultVisualizer()
	vc.Mode = "custom:my-vis"
	vc.Normalize()
	if vc.Mode != "custom:my-vis" {
		t.Fatalf("expected custom:my-vis preserved, got %q", vc.Mode)
	}

	vc.Mode = "  CUSTOM:My Vis!  "
	vc.Normalize()
	if vc.Mode != "custom:my-vis" {
		t.Fatalf("expected sanitized custom:my-vis, got %q", vc.Mode)
	}

	vc.Mode = "custom:"
	vc.Normalize()
	if vc.Mode != "arc-en-ciel" {
		t.Fatalf("expected empty custom: to fall back to arc-en-ciel, got %q", vc.Mode)
	}
}
