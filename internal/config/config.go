package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Player  PlayerConfig  `toml:"player"`
	YouTube YouTubeConfig `toml:"youtube"`
	Sidecar SidecarConfig `toml:"sidecar"`
	LLM     LLMConfig     `toml:"llm"`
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

func Default() Config {
	return Config{
		Player: PlayerConfig{
			MusicDirs: []string{"~/Music"},
			Shuffle:   false,
			Repeat:    "off",
			Theme:     "ciel-dark",
			FPS:       60,
		},
		YouTube: YouTubeConfig{
			CookiesFrom: "firefox",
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
