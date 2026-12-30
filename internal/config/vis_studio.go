package config

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// VisLayerConfig defines one independent layer inside a CustomVisConfig.
type VisLayerConfig struct {
	Style     string   `toml:"style"`               // none | bars | wave | dots | blocks | braille | ascii | shader | stars
	Glyphs    string   `toml:"glyphs,omitempty"`    // custom glyph ramp (low -> high)
	Colors    []string `toml:"colors,omitempty"`    // optional hex color gradient (low -> peak)
	Shader    string   `toml:"shader,omitempty"`    // formula when style == "shader"
	Mirror    bool     `toml:"mirror,omitempty"`    // vertical/center mirroring
	Invert    bool     `toml:"invert,omitempty"`    // flip upside down
	Reverse   bool     `toml:"reverse,omitempty"`   // mirror spectrum horizontally (high -> low)
	PeakCap   bool     `toml:"peak_cap,omitempty"`  // peak caps on bars/blocks
	FreqBand  string   `toml:"freq_band,omitempty"` // full | bass | mid | high
	Scale     float64  `toml:"scale,omitempty"`     // 0.3..2.5 amplitude multiplier
	Opacity   float64  `toml:"opacity,omitempty"`   // 0.2..1.0 color brightness multiplier
	Density   float64  `toml:"density,omitempty"`   // 0.2..2.0 star/wave/shader density
	Speed     float64  `toml:"speed,omitempty"`     // 0.2..3.0 per-layer speed multiplier
	BarWidth  int      `toml:"bar_width,omitempty"`
	Gap       int      `toml:"gap,omitempty"`
	BarCount  int      `toml:"bar_count,omitempty"` // 0 = auto, 4..96
	BarFill   string   `toml:"bar_fill,omitempty"`  // smooth | led
	RowGap    int      `toml:"row_gap,omitempty"`   // 1..2 vertical step for dots
	Thickness int      `toml:"thickness,omitempty"` // 1..4 for wave/braille
	FillArea  bool     `toml:"fill_area,omitempty"` // fill wave to centerline
	ShowAxis  bool     `toml:"show_axis,omitempty"` // draw center baseline on wave
	Contrast  float64  `toml:"contrast,omitempty"`  // 0.5..2.5 for ascii/shader
	Threshold float64  `toml:"threshold,omitempty"` // 0.0..0.6 cutoff for ascii/shader
	WaveAmt   float64  `toml:"wave_amt,omitempty"`  // 0.0..2.0 wave bend on ascii
	StarSet   string   `toml:"star_set,omitempty"`  // dots | crosses | sparks | pixels | ascii
	Warp      float64  `toml:"warp,omitempty"`      // 0.2..3.0 perspective warp on stars
}

func normalizeLayerStyle(raw string, allowNone bool) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "bars", "wave", "dots", "blocks", "braille", "ascii", "shader", "stars":
		return s
	case "mirror":
		return "bars"
	case "none":
		if allowNone {
			return "none"
		}
		return "bars"
	default:
		if allowNone {
			return "none"
		}
		return "bars"
	}
}

// Normalize clamps fields for a single visualizer layer.
func (l *VisLayerConfig) Normalize(allowNone bool) {
	if strings.EqualFold(strings.TrimSpace(l.Style), "mirror") {
		l.Mirror = true
	}
	l.Style = normalizeLayerStyle(l.Style, allowNone)
	if l.BarWidth < 1 || l.BarWidth > 6 {
		l.BarWidth = 2
	}
	if l.Gap < 0 || l.Gap > 4 {
		l.Gap = 1
	}
	switch strings.ToLower(strings.TrimSpace(l.FreqBand)) {
	case "full", "bass", "mid", "high":
		l.FreqBand = strings.ToLower(strings.TrimSpace(l.FreqBand))
	default:
		l.FreqBand = "full"
	}
	if l.Scale <= 0 {
		l.Scale = 1.0
	} else if l.Scale > 2.5 {
		l.Scale = 2.5
	} else if l.Scale < 0.3 {
		l.Scale = 0.3
	}
	if l.Opacity <= 0 {
		l.Opacity = 1.0
	} else if l.Opacity > 1.0 {
		l.Opacity = 1.0
	} else if l.Opacity < 0.2 {
		l.Opacity = 0.2
	}
	if l.Density <= 0 {
		l.Density = 1.0
	} else if l.Density > 2.0 {
		l.Density = 2.0
	} else if l.Density < 0.2 {
		l.Density = 0.2
	}
	if l.Speed <= 0 {
		l.Speed = 1.0
	} else if l.Speed > 3.0 {
		l.Speed = 3.0
	} else if l.Speed < 0.2 {
		l.Speed = 0.2
	}
	if l.BarCount < 0 {
		l.BarCount = 0
	} else if l.BarCount > 96 {
		l.BarCount = 96
	}
	switch strings.ToLower(strings.TrimSpace(l.BarFill)) {
	case "led", "smooth":
		l.BarFill = strings.ToLower(strings.TrimSpace(l.BarFill))
	default:
		l.BarFill = "smooth"
	}
	if l.RowGap < 1 || l.RowGap > 2 {
		l.RowGap = 1
	}
	if l.Thickness < 1 || l.Thickness > 4 {
		l.Thickness = 1
	}
	if l.Contrast <= 0 {
		l.Contrast = 1.0
	} else if l.Contrast > 2.5 {
		l.Contrast = 2.5
	} else if l.Contrast < 0.5 {
		l.Contrast = 0.5
	}
	if l.Threshold < 0 {
		l.Threshold = 0
	} else if l.Threshold > 0.6 {
		l.Threshold = 0.6
	}
	if l.WaveAmt < 0 {
		l.WaveAmt = 0
	} else if l.WaveAmt > 2.0 {
		l.WaveAmt = 2.0
	}
	switch strings.ToLower(strings.TrimSpace(l.StarSet)) {
	case "dots", "crosses", "sparks", "pixels", "ascii":
		l.StarSet = strings.ToLower(strings.TrimSpace(l.StarSet))
	default:
		l.StarSet = "dots"
	}
	if l.Warp <= 0 {
		l.Warp = 1.0
	} else if l.Warp > 3.0 {
		l.Warp = 3.0
	} else if l.Warp < 0.2 {
		l.Warp = 0.2
	}
}

// CustomVisConfig defines a declarative, hot-reloadable visualizer loaded from
// ~/.config/ciel/visualizers/*.toml.
type CustomVisConfig struct {
	Name        string          `toml:"name"`
	Slug        string          `toml:"slug"`
	Author      string          `toml:"author"`
	Description string          `toml:"description"`
	Style       string          `toml:"style"`  // legacy / primary style
	Glyphs      string          `toml:"glyphs"` // custom glyph ramp (low -> high)
	Colors      []string        `toml:"colors"` // optional hex color gradient (low -> peak)
	Shader      string          `toml:"shader,omitempty"`
	Layers      []string        `toml:"layers,omitempty"` // legacy stacked styles
	Mirror      bool            `toml:"mirror"`
	Invert      bool            `toml:"invert"`
	PeakCap     bool            `toml:"peak_cap"`
	BarWidth    int             `toml:"bar_width"`
	Gap         int             `toml:"gap"`
	Speed       float64         `toml:"speed"`
	BeatBoost   float64         `toml:"beat_boost"`
	Density     float64         `toml:"density,omitempty"`
	BarCount    int             `toml:"bar_count,omitempty"`
	BarFill     string          `toml:"bar_fill,omitempty"`
	RowGap      int             `toml:"row_gap,omitempty"`
	Thickness   int             `toml:"thickness,omitempty"`
	FillArea    bool            `toml:"fill_area,omitempty"`
	ShowAxis    bool            `toml:"show_axis,omitempty"`
	Contrast    float64         `toml:"contrast,omitempty"`
	Threshold   float64         `toml:"threshold,omitempty"`
	WaveAmt     float64         `toml:"wave_amt,omitempty"`
	StarSet     string          `toml:"star_set,omitempty"`
	Warp        float64         `toml:"warp,omitempty"`
	Layout      string          `toml:"layout,omitempty"`  // single | overlay | split-v | split-h
	Blend       string          `toml:"blend,omitempty"`   // over | add | xor (when layout == "overlay")
	Trail       float64         `toml:"trail,omitempty"`   // 0.0..0.9 MilkDrop-style decaying frame feedback
	Split       int             `toml:"split,omitempty"`   // 20..80 (% for Layer 1)
	Swap        bool            `toml:"swap,omitempty"`    // swap Layer 1 <-> Layer 2
	Divider     bool            `toml:"divider,omitempty"` // draw subtle seam line on split layouts
	Layer1      *VisLayerConfig `toml:"layer1,omitempty"`
	Layer2      *VisLayerConfig `toml:"layer2,omitempty"`

	FilePath string    `toml:"-"`
	ModTime  time.Time `toml:"-"`
}

// EffectiveLayers returns normalized Layer 1, Layer 2, and composition layout,
// synthesizing them seamlessly from legacy single-style configs when needed.
func (c *CustomVisConfig) EffectiveLayers() (l1, l2 VisLayerConfig, layout string) {
	if c.Layer1 != nil {
		l1 = *c.Layer1
		if c.Layer1.Colors != nil {
			l1.Colors = append([]string(nil), c.Layer1.Colors...)
		}
	} else {
		l1 = VisLayerConfig{
			Style:    c.Style,
			Glyphs:   c.Glyphs,
			Colors:   append([]string(nil), c.Colors...),
			Shader:   c.Shader,
			Mirror:   c.Mirror,
			Invert:   c.Invert,
			PeakCap:  c.PeakCap,
			BarWidth: c.BarWidth,
			Gap:      c.Gap,
		}
		if len(c.Layers) > 0 {
			l1.Style = c.Layers[0]
		}
	}
	l1.Normalize(false)

	if c.Layer2 != nil {
		l2 = *c.Layer2
		if c.Layer2.Colors != nil {
			l2.Colors = append([]string(nil), c.Layer2.Colors...)
		}
	} else if len(c.Layers) >= 2 {
		l2 = VisLayerConfig{
			Style:    c.Layers[1],
			Glyphs:   c.Glyphs,
			Colors:   append([]string(nil), c.Colors...),
			Shader:   c.Shader,
			Mirror:   c.Mirror,
			Invert:   c.Invert,
			PeakCap:  c.PeakCap,
			BarWidth: c.BarWidth,
			Gap:      c.Gap,
		}
	} else {
		l2 = VisLayerConfig{Style: "none", BarWidth: 2, Gap: 1}
	}
	l2.Normalize(true)

	switch strings.ToLower(strings.TrimSpace(c.Layout)) {
	case "single", "overlay", "split-v", "split-h":
		layout = strings.ToLower(strings.TrimSpace(c.Layout))
	default:
		if l2.Style != "none" {
			layout = "overlay"
		} else {
			layout = "single"
		}
	}
	return l1, l2, layout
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
	case "bars", "mirror", "wave", "dots", "blocks", "braille", "ascii", "shader", "stars":
		c.Style = strings.ToLower(strings.TrimSpace(c.Style))
	default:
		c.Style = "bars"
	}
	if len(c.Layers) > 0 {
		var clean []string
		for _, l := range c.Layers {
			s := strings.ToLower(strings.TrimSpace(l))
			switch s {
			case "bars", "mirror", "wave", "dots", "blocks", "braille", "ascii", "shader", "stars":
				clean = append(clean, s)
			}
		}
		if len(clean) > 4 {
			clean = clean[:4]
		}
		c.Layers = clean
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
	switch strings.ToLower(strings.TrimSpace(c.Layout)) {
	case "single", "overlay", "split-v", "split-h":
		c.Layout = strings.ToLower(strings.TrimSpace(c.Layout))
	default:
		if c.Layer2 != nil && !strings.EqualFold(c.Layer2.Style, "none") && strings.TrimSpace(c.Layer2.Style) != "" {
			c.Layout = "overlay"
		} else {
			c.Layout = "single"
		}
	}
	if c.Split < 20 || c.Split > 80 {
		c.Split = 50
	}
	switch strings.ToLower(strings.TrimSpace(c.Blend)) {
	case "over", "add", "xor":
		c.Blend = strings.ToLower(strings.TrimSpace(c.Blend))
	default:
		c.Blend = "over"
	}
	if c.Trail < 0 {
		c.Trail = 0
	} else if c.Trail > 0.9 {
		c.Trail = 0.9
	}
	if c.Layer1 != nil {
		c.Layer1.Normalize(false)
	}
	if c.Layer2 != nil {
		c.Layer2.Normalize(true)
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

const shareCodePrefix = "cielvis1:"

// EncodeShareCode serializes a CustomVisConfig into a compact, copy-pasteable share string.
func EncodeShareCode(cv CustomVisConfig) (string, error) {
	cv.FilePath = ""
	cv.ModTime = time.Time{}
	data, err := json.Marshal(cv)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(data); err != nil {
		_ = gw.Close()
		return "", err
	}
	if err := gw.Close(); err != nil {
		return "", err
	}
	return shareCodePrefix + base64.RawURLEncoding.EncodeToString(buf.Bytes()), nil
}

// DecodeShareCode parses a cielvis1:... share string back into a validated CustomVisConfig.
func DecodeShareCode(code string) (CustomVisConfig, error) {
	code = strings.TrimSpace(code)
	if !strings.HasPrefix(code, shareCodePrefix) {
		return CustomVisConfig{}, fmt.Errorf("invalid share code (expected %s prefix)", shareCodePrefix)
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(code, shareCodePrefix))
	if err != nil {
		return CustomVisConfig{}, fmt.Errorf("decode share code: %w", err)
	}
	gr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return CustomVisConfig{}, fmt.Errorf("decompress share code: %w", err)
	}
	defer gr.Close()
	data, err := io.ReadAll(io.LimitReader(gr, 32*1024))
	if err != nil {
		return CustomVisConfig{}, fmt.Errorf("read share code: %w", err)
	}
	var cv CustomVisConfig
	if err := json.Unmarshal(data, &cv); err != nil {
		return CustomVisConfig{}, fmt.Errorf("parse share code: %w", err)
	}
	cv.Slug = SanitizeVisSlug(cv.Name)
	cv.Normalize(cv.Slug + ".toml")
	return cv, nil
}
