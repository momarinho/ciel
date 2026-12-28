package config

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// CustomVisConfig defines a declarative, hot-reloadable visualizer loaded from
// ~/.config/ciel/visualizers/*.toml.
type CustomVisConfig struct {
	Name        string   `toml:"name"`
	Slug        string   `toml:"slug"`
	Author      string   `toml:"author"`
	Description string   `toml:"description"`
	Style       string   `toml:"style"`  // bars | mirror | wave | dots | blocks | braille
	Glyphs      string   `toml:"glyphs"` // custom glyph ramp (low -> high)
	Colors      []string `toml:"colors"` // optional hex color gradient (low -> peak)
	Mirror      bool     `toml:"mirror"`
	Invert      bool     `toml:"invert"`
	PeakCap     bool     `toml:"peak_cap"`
	BarWidth    int      `toml:"bar_width"`
	Gap         int      `toml:"gap"`
	Speed       float64  `toml:"speed"`
	BeatBoost   float64  `toml:"beat_boost"`

	FilePath string    `toml:"-"`
	ModTime  time.Time `toml:"-"`
}

// Normalize clamps and fills defaults for a custom visualizer preset.
func (c *CustomVisConfig) Normalize(filename string) {
	base := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	if strings.TrimSpace(c.Name) == "" {
		c.Name = base
	}
	if strings.TrimSpace(c.Slug) == "" {
		c.Slug = strings.ToLower(strings.ReplaceAll(base, " ", "-"))
	} else {
		c.Slug = strings.ToLower(strings.TrimSpace(c.Slug))
	}
	switch strings.ToLower(strings.TrimSpace(c.Style)) {
	case "bars", "mirror", "wave", "dots", "blocks", "braille", "ascii":
		c.Style = strings.ToLower(strings.TrimSpace(c.Style))
	default:
		c.Style = "bars"
	}
	if c.BarWidth < 1 || c.BarWidth > 8 {
		c.BarWidth = 2
	}
	if c.Gap < 0 || c.Gap > 4 {
		c.Gap = 1
	}
	if c.Speed <= 0 {
		c.Speed = 1.0
	} else if c.Speed > 4.0 {
		c.Speed = 4.0
	}
	if c.BeatBoost < 0 {
		c.BeatBoost = 0
	} else if c.BeatBoost > 2.5 {
		c.BeatBoost = 2.5
	}
	if c.Description == "" {
		c.Description = "custom " + c.Style + " visualizer"
	}
}

// CustomVisDir returns ~/.config/ciel/visualizers (respecting XDG_CONFIG_HOME).
func CustomVisDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ciel", "visualizers"), nil
}

// LoadCustomVisualizers reads all valid *.toml files from dir.
func LoadCustomVisualizers(dir string) ([]CustomVisConfig, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})
	var out []CustomVisConfig
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".toml") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		var cv CustomVisConfig
		if _, err := toml.DecodeFile(full, &cv); err != nil {
			continue
		}
		cv.Normalize(e.Name())
		cv.FilePath = full
		cv.ModTime = info.ModTime()
		out = append(out, cv)
	}
	return out, nil
}

// CustomVisMaxModTime returns the newest mtime across *.toml files and count for cheap hot-reload checks.
func CustomVisFingerprint(dir string) (count int, maxMod time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, time.Time{}
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".toml") {
			continue
		}
		count++
		if info, err := e.Info(); err == nil && info.ModTime().After(maxMod) {
			maxMod = info.ModTime()
		}
	}
	return count, maxMod
}

// WriteExampleVisualizer creates a starter template in dir if none exists yet.
func WriteExampleVisualizer(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	target := filepath.Join(dir, "synth-mirror.toml")
	if _, err := os.Stat(target); err == nil {
		return nil
	}
	const sample = `# Ciel Visualizer Studio preset (hot-reloads automatically on save!)
# Drop any *.toml file in ~/.config/ciel/visualizers/ and open 'w' in Ciel.

name = "Synth Mirror"
slug = "synth-mirror"
author = "ciel"
description = "Mirrored neon spectrum with peak caps"

# style: bars | mirror | wave | dots | blocks | braille | ascii
style = "mirror"
bar_width = 2
gap = 1
peak_cap = true
beat_boost = 0.8
speed = 1.0

# Optional custom glyph ramp (low -> high) for bars/mirror/blocks/ascii:
# glyphs = " ▁▂▃▄▅▆▇█"

# Optional hex color gradient (low -> peak). Omit to follow active theme.
colors = ["#05d9e8", "#7aa2f7", "#ff7edb", "#ff2a6d"]
`
	return os.WriteFile(target, []byte(sample), 0o644)
}

var slugSanitizeReplacer = strings.NewReplacer(
	" ", "-", "_", "-", "/", "-", "\\", "-", ":", "-", ".", "-",
)

// SanitizeVisSlug converts a preset name into a safe lowercase filename slug.
func SanitizeVisSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = slugSanitizeReplacer.Replace(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "custom-vis"
	}
	return out
}

// SaveCustomVisualizer writes a preset TOML file into dir and returns its path.
func SaveCustomVisualizer(dir string, cv CustomVisConfig) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if strings.TrimSpace(cv.Slug) == "" {
		cv.Slug = SanitizeVisSlug(cv.Name)
	} else {
		cv.Slug = SanitizeVisSlug(cv.Slug)
	}
	cv.Normalize(cv.Slug + ".toml")
	target := filepath.Join(dir, cv.Slug+".toml")

	var buf strings.Builder
	if err := toml.NewEncoder(&buf).Encode(cv); err != nil {
		return "", err
	}
	header := "# Created with Ciel Visualizer Studio (press W to edit)\n"
	if err := os.WriteFile(target, []byte(header+buf.String()), 0o644); err != nil {
		return "", err
	}
	return target, nil
}
