package config

import (
	"os"
	"path/filepath"
	"strings"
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
	if cfg.Player.AutoResume != "all" || cfg.Player.SeekStepSec != 10 || cfg.Player.DefaultLayout != "compact" || !cfg.Player.ShowRightPanel || !cfg.Player.FullscreenHUD {
		t.Fatalf("expected defaults for new player fields, got %+v", cfg.Player)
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
	cfg.Player.AutoResume = "invalid"
	cfg.Player.SeekStepSec = 999
	cfg.Player.DefaultLayout = "invalid"
	cfg.Player.ShowRightPanel = false
	cfg.Player.FullscreenHUD = false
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
	if loaded.Player.AutoResume != "all" || loaded.Player.SeekStepSec != 10 || loaded.Player.DefaultLayout != "compact" {
		t.Fatalf("unexpected normalized new player fields: %+v", loaded.Player)
	}
	if loaded.Player.ShowRightPanel || loaded.Player.FullscreenHUD {
		t.Fatalf("expected show_right_panel=false fullscreen_hud=false preserved: %+v", loaded.Player)
	}
	if !loaded.Player.Shuffle || loaded.Player.Mouse {
		t.Fatalf("expected shuffle=true mouse=false preserved: %+v", loaded.Player)
	}
	if loaded.Visualizer.Gravity != 3.0 || loaded.Visualizer.DriversHigh.GridDensity != 12 {
		t.Fatalf("unexpected normalized visualizer: %+v", loaded.Visualizer)
	}
}

func TestEnvironmentPathOverrides(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "custom.toml")
	dbPath := filepath.Join(dir, "custom.db")
	t.Setenv("CIEL_CONFIG_PATH", "~/custom-ciel.toml")
	t.Setenv("CIEL_DB_PATH", "~/custom-ciel.db")

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ConfigPath(); err != nil || got != filepath.Join(home, "custom-ciel.toml") {
		t.Fatalf("ConfigPath override: got %q err=%v", got, err)
	}
	if got, err := DBPath(); err != nil || got != filepath.Join(home, "custom-ciel.db") {
		t.Fatalf("DBPath override: got %q err=%v", got, err)
	}

	// Explicit environment overrides take precedence over XDG paths.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg-config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg-data"))
	t.Setenv("CIEL_CONFIG_PATH", cfgPath)
	t.Setenv("CIEL_DB_PATH", dbPath)
	if got, err := ConfigPath(); err != nil || got != cfgPath {
		t.Fatalf("CIEL_CONFIG_PATH precedence: got %q err=%v", got, err)
	}
	if got, err := DBPath(); err != nil || got != dbPath {
		t.Fatalf("CIEL_DB_PATH precedence: got %q err=%v", got, err)
	}
}

func TestSavePreservesCommentsAndUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	original := `# user-authored header comment
custom_top_level = "keep me"

[player]
  # shuffle is intentional
  shuffle = false # inline comment survives
  theme = "default"
  music_dirs = [
    "~/Music", # keep the array comment too
  ]
  custom_player_key = 42

[radio]
  # custom server comment
  custom_servers = ["https://example.invalid"]
  unknown_radio_key = "keep"
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	cfg.Player.Shuffle = true
	cfg.Player.Theme = "nord"
	cfg.Player.Volume = 0.35
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"# user-authored header comment",
		`custom_top_level = "keep me"`,
		"# shuffle is intentional",
		"# inline comment survives",
		"# keep the array comment too",
		"custom_player_key = 42",
		"# custom server comment",
		`unknown_radio_key = "keep"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("Save lost %q:\n%s", want, text)
		}
	}
	if !strings.Contains(text, "shuffle = true # inline comment survives") {
		t.Fatalf("expected shuffle value updated while preserving inline comment:\n%s", text)
	}
	if !strings.Contains(text, `theme = "nord"`) || !strings.Contains(text, "volume = 0.35") {
		t.Fatalf("expected known values updated:\n%s", text)
	}
	if strings.Count(text, "\n[player]") != 1 {
		t.Fatalf("expected no duplicate [player] table:\n%s", text)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load after merge: %v\n%s", err, text)
	}
	if !loaded.Player.Shuffle || loaded.Player.Theme != "nord" || loaded.Player.Volume != 0.35 {
		t.Fatalf("unexpected merged config: %+v", loaded.Player)
	}
}
