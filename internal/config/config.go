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
	Visualizer VisualizerConfig `toml:"visualizer"`
	Radio      RadioConfig      `toml:"radio"`
	YouTube    YouTubeConfig    `toml:"youtube"`
	Sidecar    SidecarConfig    `toml:"sidecar"`
	LLM        LLMConfig        `toml:"llm"`
}

type RadioConfig struct {
	CustomServers []string `toml:"custom_servers"`
}

type VisualizerConfig struct {
	Mode           string   `toml:"mode"`            // arc-en-ciel | bebop | cava | hyperspace | drivers-high | scope
	BarStyle       string   `toml:"bar_style"`       // cava | led | block | dot
	Bars           int      `toml:"bars"`            // 0 = auto
	BarWidth       int      `toml:"bar_width"`       // 1..6
	BarSpacing     int      `toml:"bar_spacing"`     // 0..4
	Orientation    string   `toml:"orientation"`     // bottom | top | center | stereo-mirror
	Reverse        bool     `toml:"reverse"`
	Gradient       []string `toml:"gradient"`        // empty = interpolate active theme Low -> Mid -> High -> Peak
	PeakHold       bool     `toml:"peak_hold"`
	PeakChar       string   `toml:"peak_char"`
	Monstercat     bool     `toml:"monstercat"`
	Gravity        float64  `toml:"gravity"`
	NoiseReduction float64  `toml:"noise_reduction"`
	Sensitivity    float64  `toml:"sensitivity"`
}

type PlayerConfig struct {
	MusicDirs []string `toml:"music_dirs"`
	Shuffle   bool     `toml:"shuffle"`
	Repeat    string   `toml:"repeat"` // off | one | all
	Theme     string   `toml:"theme"`
	FPS       int      `toml:"fps"`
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

func DefaultVisualizer() VisualizerConfig {
	return VisualizerConfig{
		Mode:           "arc-en-ciel",
		BarStyle:       "cava",
		Bars:           0,
		BarWidth:       2,
		BarSpacing:     1,
		Orientation:    "bottom",
		Reverse:        false,
		Gradient:       []string{},
		PeakHold:       true,
		PeakChar:       "▔",
		Monstercat:     true,
		Gravity:        1.0,
		NoiseReduction: 0.77,
		Sensitivity:    1.0,
	}
}

func (v *VisualizerConfig) Normalize() {
	switch strings.ToLower(strings.TrimSpace(v.Mode)) {
	case "arc-en-ciel", "bebop", "cava", "hyperspace", "drivers-high", "scope":
		v.Mode = strings.ToLower(strings.TrimSpace(v.Mode))
	default:
		v.Mode = "arc-en-ciel"
	}

	switch strings.ToLower(strings.TrimSpace(v.BarStyle)) {
	case "cava", "led", "block", "dot":
		v.BarStyle = strings.ToLower(strings.TrimSpace(v.BarStyle))
	default:
		v.BarStyle = "cava"
	}

	switch strings.ToLower(strings.TrimSpace(v.Orientation)) {
	case "bottom", "top", "center", "stereo-mirror":
		v.Orientation = strings.ToLower(strings.TrimSpace(v.Orientation))
	default:
		v.Orientation = "bottom"
	}

	if v.Bars < 0 {
		v.Bars = 0
	}
	if v.Bars > 256 {
		v.Bars = 256
	}
	if v.BarWidth < 1 {
		v.BarWidth = 1
	}
	if v.BarWidth > 6 {
		v.BarWidth = 6
	}
	if v.BarSpacing < 0 {
		v.BarSpacing = 0
	}
	if v.BarSpacing > 4 {
		v.BarSpacing = 4
	}
	if strings.TrimSpace(v.PeakChar) == "" {
		v.PeakChar = "▔"
	}
	if v.Gravity < 0.2 {
		v.Gravity = 0.2
	}
	if v.Gravity > 3.0 {
		v.Gravity = 3.0
	}
	if v.NoiseReduction < 0 {
		v.NoiseReduction = 0
	}
	if v.NoiseReduction > 0.95 {
		v.NoiseReduction = 0.95
	}
	if v.Sensitivity < 0.2 {
		v.Sensitivity = 0.2
	}
	if v.Sensitivity > 3.0 {
		v.Sensitivity = 3.0
	}
	if v.Gradient == nil {
		v.Gradient = []string{}
	}
}

func Default() Config {
	return Config{
		Player: PlayerConfig{
			MusicDirs: []string{"~/Music"},
			Shuffle:   false,
			Repeat:    "off",
			Theme:     "ciel-dark",
			FPS:       60,
		},
		Visualizer: DefaultVisualizer(),
		Radio: RadioConfig{
			CustomServers: []string{},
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
	}
}

func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ciel", "config.toml"), nil
}

func DBPath() (string, error) {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "ciel", "library.db"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "ciel", "library.db"), nil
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
	cfg.Visualizer.Normalize()
	cfg.expandPaths()
	return cfg, nil
}

func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(cfg)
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
