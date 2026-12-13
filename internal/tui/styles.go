package tui

import "github.com/charmbracelet/lipgloss"

type Theme struct {
	Name    string
	Fg      lipgloss.Color
	Muted   lipgloss.Color
	Border  lipgloss.Color
	Accent  lipgloss.Color
	Accent2 lipgloss.Color
	Low     lipgloss.Color
	Mid     lipgloss.Color
	High    lipgloss.Color
	Peak    lipgloss.Color
}

var Themes = []Theme{
	{
		Name:    "btop-emerald",
		Fg:      lipgloss.Color("#c8dcd0"),
		Muted:   lipgloss.Color("#5c7468"),
		Border:  lipgloss.Color("#2b3e35"),
		Accent:  lipgloss.Color("#4ec990"),
		Accent2: lipgloss.Color("#63a4ff"),
		Low:     lipgloss.Color("#34a873"),
		Mid:     lipgloss.Color("#6ee7b7"),
		High:    lipgloss.Color("#f6c177"),
		Peak:    lipgloss.Color("#eb6f92"),
	},
	{
		Name:    "ciel-dark",
		Fg:      lipgloss.Color("#dce6f2"),
		Muted:   lipgloss.Color("#64748b"),
		Border:  lipgloss.Color("#263244"),
		Accent:  lipgloss.Color("#38bdf8"),
		Accent2: lipgloss.Color("#a78bfa"),
		Low:     lipgloss.Color("#38bdf8"),
		Mid:     lipgloss.Color("#a78bfa"),
		High:    lipgloss.Color("#fb7185"),
		Peak:    lipgloss.Color("#fbbf24"),
	},
	{
		Name:    "bebop-noir",
		Fg:      lipgloss.Color("#ece2d0"),
		Muted:   lipgloss.Color("#7d6e5d"),
		Border:  lipgloss.Color("#3a3026"),
		Accent:  lipgloss.Color("#e8a849"),
		Accent2: lipgloss.Color("#56b6c2"),
		Low:     lipgloss.Color("#56b6c2"),
		Mid:     lipgloss.Color("#e8a849"),
		High:    lipgloss.Color("#e05a47"),
		Peak:    lipgloss.Color("#f8e1a0"),
	},
	{
		Name:    "tokyo-night",
		Fg:      lipgloss.Color("#c0caf5"),
		Muted:   lipgloss.Color("#565f89"),
		Border:  lipgloss.Color("#292e42"),
		Accent:  lipgloss.Color("#7aa2f7"),
		Accent2: lipgloss.Color("#bb9af7"),
		Low:     lipgloss.Color("#73daca"),
		Mid:     lipgloss.Color("#7aa2f7"),
		High:    lipgloss.Color("#bb9af7"),
		Peak:    lipgloss.Color("#f7768e"),
	},
}

func ThemeByName(name string) Theme {
	for _, t := range Themes {
		if t.Name == name {
			return t
		}
	}
	return Themes[0]
}

func ThemeIndex(name string) int {
	for i, t := range Themes {
		if t.Name == name {
			return i
		}
	}
	return 0
}

func NextTheme(name string) Theme {
	idx := ThemeIndex(name)
	return Themes[(idx+1)%len(Themes)]
}
