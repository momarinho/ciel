package tui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/charmbracelet/lipgloss"
)

type externalThemeFile struct {
	Name    string `toml:"name"`
	Fg      string `toml:"fg"`
	Muted   string `toml:"muted"`
	Border  string `toml:"border"`
	Accent  string `toml:"accent"`
	Accent2 string `toml:"accent2"`
	Low     string `toml:"low"`
	Mid     string `toml:"mid"`
	High    string `toml:"high"`
	Peak    string `toml:"peak"`
}

// LoadThemeList returns the 23 built-in themes merged with any valid *.toml themes in dir.
// External themes with the same name override built-in ones.
func LoadThemeList(dir string) []Theme {
	out := make([]Theme, len(Themes))
	copy(out, Themes)
	if strings.TrimSpace(dir) == "" {
		return out
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	base := Themes[0]
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".toml") {
			continue
		}
		var ef externalThemeFile
		if _, err := toml.DecodeFile(filepath.Join(dir, e.Name()), &ef); err != nil {
			continue
		}
		name := strings.TrimSpace(ef.Name)
		if name == "" {
			name = strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		}
		if name == "" {
			continue
		}

		th := Theme{
			Name:    name,
			Fg:      colorOr(ef.Fg, base.Fg),
			Muted:   colorOr(ef.Muted, base.Muted),
			Border:  colorOr(ef.Border, base.Border),
			Accent:  colorOr(ef.Accent, base.Accent),
			Accent2: colorOr(ef.Accent2, base.Accent2),
			Low:     colorOr(ef.Low, base.Low),
			Mid:     colorOr(ef.Mid, base.Mid),
			High:    colorOr(ef.High, base.High),
			Peak:    colorOr(ef.Peak, base.Peak),
		}

		replaced := false
		for i := range out {
			if out[i].Name == name {
				out[i] = th
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, th)
		}
	}
	return out
}

func colorOr(raw string, fallback lipgloss.Color) lipgloss.Color {
	if s := strings.TrimSpace(raw); s != "" {
		return lipgloss.Color(s)
	}
	return fallback
}

func findTheme(list []Theme, name string) Theme {
	for _, t := range list {
		if t.Name == name {
			return t
		}
	}
	if len(list) > 0 {
		return list[0]
	}
	return Themes[0]
}

func findThemeIndex(list []Theme, name string) int {
	for i, t := range list {
		if t.Name == name {
			return i
		}
	}
	return 0
}

func nextThemeInList(list []Theme, name string) Theme {
	if len(list) == 0 {
		return Themes[0]
	}
	idx := findThemeIndex(list, name)
	return list[(idx+1)%len(list)]
}
