package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Player     PlayerConfig     `toml:"player"`
	Audio      AudioConfig      `toml:"audio"`
	Visualizer VisualizerConfig `toml:"visualizer"`
	Radio      RadioConfig      `toml:"radio"`
	Subsonic   SubsonicConfig   `toml:"subsonic"`
	Plugins    PluginsConfig    `toml:"plugins"`
	Scrobble   ScrobbleConfig   `toml:"scrobble"`
	YouTube    YouTubeConfig    `toml:"youtube"`
	Sidecar    SidecarConfig    `toml:"sidecar"`
	LLM        LLMConfig        `toml:"llm"`
	Sync       SyncConfig       `toml:"sync"`
}

type SyncConfig struct {
	OnStart bool `toml:"on_start"`
}

type PluginsConfig struct {
	Enabled bool `toml:"enabled"`
}

type SubsonicConfig struct {
	URL         string `toml:"url"`
	Username    string `toml:"username"`
	PasswordEnv string `toml:"password_env"`
}

type ScrobbleConfig struct {
	ListenBrainzEnabled  bool   `toml:"listenbrainz_enabled"`
	ListenBrainzTokenEnv string `toml:"listenbrainz_token_env"`
}

type AudioConfig struct {
	EQ           EQConfig        `toml:"eq"`
	Normalize    NormalizeConfig `toml:"normalize"`
	CrossfadeSec int             `toml:"crossfade_sec"` // 0 = off (gapless), 1..5 = seconds
}

type NormalizeConfig struct {
	Enabled  bool    `toml:"enabled"`
	Mode     string  `toml:"mode"` // track | album | rms
	PreampDB float64 `toml:"preamp_db"`
	Limiter  bool    `toml:"limiter"`
}

func DefaultNormalize() NormalizeConfig {
	return NormalizeConfig{
		Enabled:  false,
		Mode:     "track",
		PreampDB: 0.0,
		Limiter:  true,
	}
}

func (a *AudioConfig) NormalizeValues() {
	a.EQ.Normalize()
	if a.CrossfadeSec < 0 {
		a.CrossfadeSec = 0
	}
	if a.CrossfadeSec > 5 {
		a.CrossfadeSec = 5
	}
	if a.Normalize.PreampDB < -12 {
		a.Normalize.PreampDB = -12
	}
	if a.Normalize.PreampDB > 12 {
		a.Normalize.PreampDB = 12
	}
	switch strings.ToLower(strings.TrimSpace(a.Normalize.Mode)) {
	case "track", "album", "rms":
		a.Normalize.Mode = strings.ToLower(strings.TrimSpace(a.Normalize.Mode))
	default:
		a.Normalize.Mode = "track"
	}
}

type EQConfig struct {
	Enabled bool        `toml:"enabled"`
	Preset  string      `toml:"preset"`
	Bands   [10]float64 `toml:"bands"`
}

func DefaultEQ() EQConfig {
	return EQConfig{
		Enabled: false,
		Preset:  "flat",
	}
}

func (e *EQConfig) Normalize() {
	if strings.TrimSpace(e.Preset) == "" {
		e.Preset = "flat"
	}
	for i := range e.Bands {
		if e.Bands[i] < -12 {
			e.Bands[i] = -12
		}
		if e.Bands[i] > 12 {
			e.Bands[i] = 12
		}
	}
}

type RadioConfig struct {
	CustomServers []string `toml:"custom_servers"`
}

type PlayerConfig struct {
	MusicDirs        []string `toml:"music_dirs"`
	Shuffle          bool     `toml:"shuffle"`
	Repeat           string   `toml:"repeat"` // off | one | all
	Theme            string   `toml:"theme"`
	FPS              int      `toml:"fps"`
	Volume           float64  `toml:"volume"` // 0.0..1.0
	Mouse            bool     `toml:"mouse"`
	AutoMonitor      bool     `toml:"auto_monitor"`       // automatically visualize system audio when idle/paused
	DefaultTab       string   `toml:"default_tab"`        // all | local | youtube | podcasts | radio | favorites | recent | music
	AutoResume       string   `toml:"auto_resume"`        // all | spoken | off
	SeekStepSec      int      `toml:"seek_step_sec"`      // 1..60 (default 10)
	DefaultLayout    string   `toml:"default_layout"`     // compact | cockpit
	ShowRightPanel   bool     `toml:"show_right_panel"`   // show right sidebar in wide compact mode
	FullscreenHUD    bool     `toml:"fullscreen_hud"`     // show bottom track HUD in V fullscreen
	MiniResizeWindow bool     `toml:"mini_resize_window"` // shrink/restore Hyprland window when toggling mini mode (Z)
}

func (p *PlayerConfig) Normalize() {
	switch strings.ToLower(strings.TrimSpace(p.Repeat)) {
	case "off", "one", "all":
		p.Repeat = strings.ToLower(strings.TrimSpace(p.Repeat))
	default:
		p.Repeat = "off"
	}
	if p.FPS < 15 || p.FPS > 120 {
		p.FPS = 60
	}
	if p.Volume < 0 {
		p.Volume = 0
	}
	if p.Volume > 1 {
		p.Volume = 1
	}
	switch strings.ToLower(strings.TrimSpace(p.DefaultTab)) {
	case "all", "local", "youtube", "podcasts", "radio", "favorites", "recent", "music":
		p.DefaultTab = strings.ToLower(strings.TrimSpace(p.DefaultTab))
	default:
		p.DefaultTab = "all"
	}
	switch strings.ToLower(strings.TrimSpace(p.AutoResume)) {
	case "all", "spoken", "off":
		p.AutoResume = strings.ToLower(strings.TrimSpace(p.AutoResume))
	default:
		p.AutoResume = "all"
	}
	if p.SeekStepSec < 1 || p.SeekStepSec > 60 {
		p.SeekStepSec = 10
	}
	switch strings.ToLower(strings.TrimSpace(p.DefaultLayout)) {
	case "compact", "cockpit":
		p.DefaultLayout = strings.ToLower(strings.TrimSpace(p.DefaultLayout))
	default:
		p.DefaultLayout = "compact"
	}
}

type YouTubeConfig struct {
	CookiesFrom string `toml:"cookies_from"`
}

type SidecarConfig struct {
	Enabled      bool   `toml:"enabled"`
	Host         string `toml:"host"`
	Port         int    `toml:"port"`
	WhisperModel string `toml:"whisper_model"`
}

func (s *SidecarConfig) Normalize() {
	if strings.TrimSpace(s.Host) == "" {
		s.Host = "127.0.0.1"
	}
	if s.Port <= 0 {
		s.Port = 8421
	}
	if strings.TrimSpace(s.WhisperModel) == "" {
		s.WhisperModel = "base"
	}
}

type LLMConfig struct {
	Local LocalLLMConfig `toml:"local"`
	Cloud CloudLLMConfig `toml:"cloud"`
}

type LocalLLMConfig struct {
	BaseURL    string `toml:"base_url"`
	APIKey     string `toml:"api_key"`
	ChatModel  string `toml:"chat_model"`
	EmbedModel string `toml:"embed_model"`
	EmbedDims  int    `toml:"embed_dims"`
}

type CloudLLMConfig struct {
	Enabled   bool   `toml:"enabled"`
	BaseURL   string `toml:"base_url"`
	APIKeyEnv string `toml:"api_key_env"`
	ChatModel string `toml:"chat_model"`
}

func Default() Config {
	return Config{
		Player: PlayerConfig{
			MusicDirs:        []string{"~/Music"},
			Shuffle:          false,
			Repeat:           "off",
			Theme:            "ciel-dark",
			FPS:              60,
			Volume:           1.0,
			Mouse:            true,
			AutoMonitor:      true,
			DefaultTab:       "all",
			AutoResume:       "all",
			SeekStepSec:      10,
			DefaultLayout:    "compact",
			ShowRightPanel:   true,
			FullscreenHUD:    true,
			MiniResizeWindow: true,
		},
		Audio: AudioConfig{
			EQ:           DefaultEQ(),
			Normalize:    DefaultNormalize(),
			CrossfadeSec: 0,
		},
		Visualizer: DefaultVisualizer(),
		Radio: RadioConfig{
			CustomServers: []string{},
		},
		Subsonic: SubsonicConfig{
			PasswordEnv: "CIEL_SUBSONIC_PASSWORD",
		},
		Plugins: PluginsConfig{
			Enabled: true,
		},
		Scrobble: ScrobbleConfig{
			ListenBrainzEnabled:  false,
			ListenBrainzTokenEnv: "CIEL_LISTENBRAINZ_TOKEN",
		},
		YouTube: YouTubeConfig{
			CookiesFrom: "",
		},
		Sidecar: SidecarConfig{
			Enabled:      true,
			Host:         "127.0.0.1",
			Port:         8421,
			WhisperModel: "base",
		},
		LLM: LLMConfig{
			Local: LocalLLMConfig{
				BaseURL:    "http://127.0.0.1:11434/v1",
				APIKey:     "ollama",
				ChatModel:  "qwen2.5:3b",
				EmbedModel: "nomic-embed-text",
				EmbedDims:  768,
			},
			Cloud: CloudLLMConfig{
				Enabled:   true,
				BaseURL:   "https://api.openai.com/v1",
				APIKeyEnv: "CIEL_CLOUD_API_KEY",
				ChatModel: "gpt-4o-mini",
			},
		},
		Sync: SyncConfig{OnStart: false},
	}
}

func ConfigPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("CIEL_CONFIG_PATH")); override != "" {
		return expandUserPath(override), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ciel", "config.toml"), nil
}

func ThemesDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ciel", "themes"), nil
}

func DBPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("CIEL_DB_PATH")); override != "" {
		return expandUserPath(override), nil
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "ciel", "library.db"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "ciel", "library.db"), nil
}

func expandUserPath(path string) string {
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func Load(path string) (Config, error) {
	cfg := Default()

	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := Save(path, cfg); err != nil {
			return cfg, err
		}
		cfg.expandPaths()
		return cfg, nil
	}

	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return cfg, err
	}
	cfg.Player.Normalize()
	cfg.Audio.NormalizeValues()
	cfg.Visualizer.Normalize()
	cfg.Sidecar.Normalize()
	cfg.expandPaths()
	return cfg, nil
}

func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	canonical, err := encodeTOML(cfg)
	if err != nil {
		return err
	}
	data := canonical
	if existing, readErr := os.ReadFile(path); readErr == nil {
		merged, mergeErr := mergeTOML(string(existing), canonical)
		if mergeErr != nil {
			return mergeErr
		}
		data = []byte(merged)
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (c *Config) expandPaths() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	for i, dir := range c.Player.MusicDirs {
		if dir == "~" {
			c.Player.MusicDirs[i] = home
		} else if strings.HasPrefix(dir, "~/") {
			c.Player.MusicDirs[i] = filepath.Join(home, dir[2:])
		}
	}
}
