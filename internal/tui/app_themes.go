package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/config"
)

func (a *App) openThemePicker() {
	a.prevTheme = a.theme
	a.themeFilter = ""
	a.themeTyping = false
	a.themeCursor = findThemeIndex(a.themes, a.theme.Name)
	a.overlay = OverlayThemes
}

func (a *App) filteredThemes() []Theme {
	if a.themeFilter == "" {
		return a.themes
	}
	q := strings.ToLower(a.themeFilter)
	var out []Theme
	for _, t := range a.themes {
		if strings.Contains(strings.ToLower(t.Name), q) {
			out = append(out, t)
		}
	}
	return out
}

func (a *App) handleThemeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	list := a.filteredThemes()
	switch msg.String() {
	case "esc":
		a.theme = a.prevTheme
		a.overlay = OverlayNone
		return a, nil
	case "enter":
		if len(list) > 0 && a.themeCursor < len(list) {
			a.theme = list[a.themeCursor]
			a.cfg.Player.Theme = a.theme.Name
			if a.opts.ConfigPath != "" {
				_ = config.Save(a.opts.ConfigPath, a.cfg)
			}
			a.statusNotice = "theme applied: " + a.theme.Name
		}
		a.overlay = OverlayNone
		return a, nil
	case "/":
		a.themeTyping = true
		return a, nil
	case "up", "k":
		if !a.themeTyping || msg.String() == "up" {
			if a.themeCursor > 0 {
				a.themeCursor--
				a.theme = list[a.themeCursor]
			}
			return a, nil
		}
	case "down", "j":
		if !a.themeTyping || msg.String() == "down" {
			if a.themeCursor < len(list)-1 {
				a.themeCursor++
				a.theme = list[a.themeCursor]
			}
			return a, nil
		}
	case "backspace":
		if len(a.themeFilter) > 0 {
			r := []rune(a.themeFilter)
			a.themeFilter = string(r[:len(r)-1])
			a.themeCursor = 0
			if nl := a.filteredThemes(); len(nl) > 0 {
				a.theme = nl[0]
			}
		}
		return a, nil
	}

	if a.themeTyping && len(msg.Runes) > 0 {
		a.themeFilter += string(msg.Runes)
		a.themeCursor = 0
		if nl := a.filteredThemes(); len(nl) > 0 {
			a.theme = nl[0]
		}
	}
	return a, nil
}
