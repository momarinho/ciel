package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadLegacyConfigPreservesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	legacy := `
[player]
  theme = "nord"
  fps = 30
`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load legacy config: %v", err)
	}
	if cfg.Player.Theme != "nord" || cfg.Player.FPS != 30 {
		t.Fatalf("unexpected player values: %+v", cfg.Player)
	}
	if cfg.Player.Volume != 1.0 || !cfg.Player.Mouse {
		t.Fatalf("expected defaults for omitted volume/mouse, got %+v", cfg.Player)
	}
	if cfg.Visualizer.BarWidth != 2 || cfg.Visualizer.DriversHigh.Skyline != "eq" {
		t.Fatalf("expected visualizer defaults, got %+v", cfg.Visualizer)
	}
	if len(cfg.Radio.CustomServers) != 0 {
		t.Fatalf("expected empty custom_servers by default, got %v", cfg.Radio.CustomServers)
	}
}

func TestNormalizeClampsAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	cfg := Default()
	cfg.Player.Volume = 2.5
	cfg.Player.FPS = 999
	cfg.Player.Repeat = "invalid"
	cfg.Player.Shuffle = true
	cfg.Player.Mouse = false
	cfg.Visualizer.Gravity = 9.0
	cfg.Visualizer.DriversHigh.GridDensity = 99

	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Player.Volume != 1.0 || loaded.Player.FPS != 60 || loaded.Player.Repeat != "off" {
		t.Fatalf("unexpected normalized player: %+v", loaded.Player)
	}
	if !loaded.Player.Shuffle || loaded.Player.Mouse {
		t.Fatalf("expected shuffle=true mouse=false preserved: %+v", loaded.Player)
	}
	if loaded.Visualizer.Gravity != 3.0 || loaded.Visualizer.DriversHigh.GridDensity != 12 {
		t.Fatalf("unexpected normalized visualizer: %+v", loaded.Visualizer)
	}
}
