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
		Name:    "default",
		Fg:      lipgloss.Color("7"),
		Muted:   lipgloss.Color("8"),
		Border:  lipgloss.Color("8"),
		Accent:  lipgloss.Color("6"),
		Accent2: lipgloss.Color("5"),
		Low:     lipgloss.Color("2"),
		Mid:     lipgloss.Color("6"),
		High:    lipgloss.Color("3"),
		Peak:    lipgloss.Color("1"),
	},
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
	{
		Name:    "catppuccin",
		Fg:      lipgloss.Color("#cdd6f4"),
		Muted:   lipgloss.Color("#6c7086"),
		Border:  lipgloss.Color("#313244"),
		Accent:  lipgloss.Color("#cba6f7"),
		Accent2: lipgloss.Color("#89b4fa"),
		Low:     lipgloss.Color("#a6e3a1"),
		Mid:     lipgloss.Color("#89b4fa"),
		High:    lipgloss.Color("#fab387"),
		Peak:    lipgloss.Color("#f38ba8"),
	},
	{
		Name:    "catppuccin-latte",
		Fg:      lipgloss.Color("#4c4f69"),
		Muted:   lipgloss.Color("#8c8fa1"),
		Border:  lipgloss.Color("#ccd0da"),
		Accent:  lipgloss.Color("#8839ef"),
		Accent2: lipgloss.Color("#1e66f5"),
		Low:     lipgloss.Color("#40a02b"),
		Mid:     lipgloss.Color("#1e66f5"),
		High:    lipgloss.Color("#fe640b"),
		Peak:    lipgloss.Color("#d20f39"),
	},
	{
		Name:    "gruvbox",
		Fg:      lipgloss.Color("#ebdbb2"),
		Muted:   lipgloss.Color("#928374"),
		Border:  lipgloss.Color("#3c3836"),
		Accent:  lipgloss.Color("#fabd2f"),
		Accent2: lipgloss.Color("#83a598"),
		Low:     lipgloss.Color("#b8bb26"),
		Mid:     lipgloss.Color("#fabd2f"),
		High:    lipgloss.Color("#fe8019"),
		Peak:    lipgloss.Color("#fb4934"),
	},
	{
		Name:    "gruvbox-light",
		Fg:      lipgloss.Color("#3c3836"),
		Muted:   lipgloss.Color("#7c6f64"),
		Border:  lipgloss.Color("#d5c4a1"),
		Accent:  lipgloss.Color("#b57614"),
		Accent2: lipgloss.Color("#076678"),
		Low:     lipgloss.Color("#79740e"),
		Mid:     lipgloss.Color("#b57614"),
		High:    lipgloss.Color("#af3a03"),
		Peak:    lipgloss.Color("#9d0006"),
	},
	{
		Name:    "nord",
		Fg:      lipgloss.Color("#d8dee9"),
		Muted:   lipgloss.Color("#616e88"),
		Border:  lipgloss.Color("#3b4252"),
		Accent:  lipgloss.Color("#88c0d0"),
		Accent2: lipgloss.Color("#81a1c1"),
		Low:     lipgloss.Color("#a3be8c"),
		Mid:     lipgloss.Color("#88c0d0"),
		High:    lipgloss.Color("#ebcb8b"),
		Peak:    lipgloss.Color("#bf616a"),
	},
	{
		Name:    "dracula",
		Fg:      lipgloss.Color("#f8f8f2"),
		Muted:   lipgloss.Color("#6272a4"),
		Border:  lipgloss.Color("#44475a"),
		Accent:  lipgloss.Color("#bd93f9"),
		Accent2: lipgloss.Color("#8be9fd"),
		Low:     lipgloss.Color("#50fa7b"),
		Mid:     lipgloss.Color("#8be9fd"),
		High:    lipgloss.Color("#ffb86c"),
		Peak:    lipgloss.Color("#ff5555"),
	},
	{
		Name:    "rose-pine",
		Fg:      lipgloss.Color("#e0def4"),
		Muted:   lipgloss.Color("#6e6a86"),
		Border:  lipgloss.Color("#26233a"),
		Accent:  lipgloss.Color("#ebbcba"),
		Accent2: lipgloss.Color("#9ccfd8"),
		Low:     lipgloss.Color("#31748f"),
		Mid:     lipgloss.Color("#9ccfd8"),
		High:    lipgloss.Color("#f6c177"),
		Peak:    lipgloss.Color("#eb6f92"),
	},
	{
		Name:    "kanagawa",
		Fg:      lipgloss.Color("#dcd7ba"),
		Muted:   lipgloss.Color("#727169"),
		Border:  lipgloss.Color("#2a2a37"),
		Accent:  lipgloss.Color("#7e9cd8"),
		Accent2: lipgloss.Color("#957fb8"),
		Low:     lipgloss.Color("#76946a"),
		Mid:     lipgloss.Color("#7e9cd8"),
		High:    lipgloss.Color("#e6c384"),
		Peak:    lipgloss.Color("#e82424"),
	},
	{
		Name:    "everforest",
		Fg:      lipgloss.Color("#d3c6aa"),
		Muted:   lipgloss.Color("#7a8478"),
		Border:  lipgloss.Color("#374145"),
		Accent:  lipgloss.Color("#a7c080"),
		Accent2: lipgloss.Color("#7fbbb3"),
		Low:     lipgloss.Color("#83c092"),
		Mid:     lipgloss.Color("#a7c080"),
		High:    lipgloss.Color("#dbbc7f"),
		Peak:    lipgloss.Color("#e67e80"),
	},
	{
		Name:    "solarized-dark",
		Fg:      lipgloss.Color("#93a1a1"),
		Muted:   lipgloss.Color("#586e75"),
		Border:  lipgloss.Color("#073642"),
		Accent:  lipgloss.Color("#2aa198"),
		Accent2: lipgloss.Color("#268bd2"),
		Low:     lipgloss.Color("#859900"),
		Mid:     lipgloss.Color("#2aa198"),
		High:    lipgloss.Color("#b58900"),
		Peak:    lipgloss.Color("#dc322f"),
	},
	{
		Name:    "solarized-light",
		Fg:      lipgloss.Color("#586e75"),
		Muted:   lipgloss.Color("#93a1a1"),
		Border:  lipgloss.Color("#eee8d5"),
		Accent:  lipgloss.Color("#268bd2"),
		Accent2: lipgloss.Color("#2aa198"),
		Low:     lipgloss.Color("#859900"),
		Mid:     lipgloss.Color("#268bd2"),
		High:    lipgloss.Color("#cb4b16"),
		Peak:    lipgloss.Color("#dc322f"),
	},
	{
		Name:    "one-dark",
		Fg:      lipgloss.Color("#abb2bf"),
		Muted:   lipgloss.Color("#5c6370"),
		Border:  lipgloss.Color("#2c323c"),
		Accent:  lipgloss.Color("#61afef"),
		Accent2: lipgloss.Color("#c678dd"),
		Low:     lipgloss.Color("#98c379"),
		Mid:     lipgloss.Color("#61afef"),
		High:    lipgloss.Color("#e5c07b"),
		Peak:    lipgloss.Color("#e06c75"),
	},
	{
		Name:    "monokai",
		Fg:      lipgloss.Color("#f8f8f2"),
		Muted:   lipgloss.Color("#75715e"),
		Border:  lipgloss.Color("#3e3d32"),
		Accent:  lipgloss.Color("#a6e22e"),
		Accent2: lipgloss.Color("#66d9ef"),
		Low:     lipgloss.Color("#a6e22e"),
		Mid:     lipgloss.Color("#66d9ef"),
		High:    lipgloss.Color("#fd971f"),
		Peak:    lipgloss.Color("#f92672"),
	},
	{
		Name:    "ayu-mirage",
		Fg:      lipgloss.Color("#cbccc6"),
		Muted:   lipgloss.Color("#707a8c"),
		Border:  lipgloss.Color("#232834"),
		Accent:  lipgloss.Color("#ffcc66"),
		Accent2: lipgloss.Color("#73d0ff"),
		Low:     lipgloss.Color("#bae67e"),
		Mid:     lipgloss.Color("#73d0ff"),
		High:    lipgloss.Color("#ffa759"),
		Peak:    lipgloss.Color("#f28779"),
	},
	{
		Name:    "github-dark",
		Fg:      lipgloss.Color("#c9d1d9"),
		Muted:   lipgloss.Color("#8b949e"),
		Border:  lipgloss.Color("#30363d"),
		Accent:  lipgloss.Color("#58a6ff"),
		Accent2: lipgloss.Color("#bc8cff"),
		Low:     lipgloss.Color("#3fb950"),
		Mid:     lipgloss.Color("#58a6ff"),
		High:    lipgloss.Color("#d29922"),
		Peak:    lipgloss.Color("#f85149"),
	},
	{
		Name:    "oxocarbon",
		Fg:      lipgloss.Color("#f2f4f8"),
		Muted:   lipgloss.Color("#6f6f6f"),
		Border:  lipgloss.Color("#262626"),
		Accent:  lipgloss.Color("#33b1ff"),
		Accent2: lipgloss.Color("#be95ff"),
		Low:     lipgloss.Color("#42be65"),
		Mid:     lipgloss.Color("#33b1ff"),
		High:    lipgloss.Color("#ff7eb6"),
		Peak:    lipgloss.Color("#ee5396"),
	},
	{
		Name:    "vesper",
		Fg:      lipgloss.Color("#ffffff"),
		Muted:   lipgloss.Color("#7e7e7e"),
		Border:  lipgloss.Color("#282828"),
		Accent:  lipgloss.Color("#ffc799"),
		Accent2: lipgloss.Color("#99ffe4"),
		Low:     lipgloss.Color("#99ffe4"),
		Mid:     lipgloss.Color("#ffc799"),
		High:    lipgloss.Color("#ff8080"),
		Peak:    lipgloss.Color("#ff5555"),
	},
	{
		Name:    "poimandres",
		Fg:      lipgloss.Color("#e4f0fb"),
		Muted:   lipgloss.Color("#767c9d"),
		Border:  lipgloss.Color("#252b37"),
		Accent:  lipgloss.Color("#5de4c7"),
		Accent2: lipgloss.Color("#add7ff"),
		Low:     lipgloss.Color("#5de4c7"),
		Mid:     lipgloss.Color("#89ddff"),
		High:    lipgloss.Color("#fffac2"),
		Peak:    lipgloss.Color("#d0679d"),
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
