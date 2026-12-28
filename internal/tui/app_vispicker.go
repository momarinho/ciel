package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (a *App) openVisPicker() {
	a.visPickerPrev = a.vis.Mode
	a.visPickerFilter = ""
	a.visPickerTyping = false
	a.visPickerCursor = int(a.vis.Mode)
	a.overlay = OverlayVisPicker
}

func (a *App) filteredVisModes() []VisMode {
	all := make([]VisMode, 0, visModeCount)
	q := strings.ToLower(strings.TrimSpace(a.visPickerFilter))
	for m := VisMode(0); m < visModeCount; m++ {
		if q == "" || strings.Contains(strings.ToLower(m.String()+" "+m.Slug()+" "+visModeDesc(m)), q) {
			all = append(all, m)
		}
	}
	return all
}

func (a *App) handleVisPickerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	list := a.filteredVisModes()
	switch msg.String() {
	case "esc":
		a.vis.Mode = a.visPickerPrev
		a.overlay = OverlayNone
		return a, nil
	case "enter":
		if len(list) > 0 && a.visPickerCursor < len(list) {
			a.vis.Mode = list[a.visPickerCursor]
			a.cfg.Visualizer.Mode = a.vis.Mode.Slug()
			a.persistPlayerState()
			a.statusNotice = "visualizer: " + a.vis.Mode.String()
		}
		a.overlay = OverlayNone
		return a, nil
	case "/":
		a.visPickerTyping = true
		return a, nil
	case "up", "k":
		if !a.visPickerTyping || msg.String() == "up" {
			if a.visPickerCursor > 0 {
				a.visPickerCursor--
				if len(list) > 0 {
					a.vis.Mode = list[a.visPickerCursor]
				}
			}
			return a, nil
		}
	case "down", "j":
		if !a.visPickerTyping || msg.String() == "down" {
			if a.visPickerCursor < len(list)-1 {
				a.visPickerCursor++
				if len(list) > 0 {
					a.vis.Mode = list[a.visPickerCursor]
				}
			}
			return a, nil
		}
	case "backspace":
		if len(a.visPickerFilter) > 0 {
			r := []rune(a.visPickerFilter)
			a.visPickerFilter = string(r[:len(r)-1])
			a.visPickerCursor = 0
			if nl := a.filteredVisModes(); len(nl) > 0 {
				a.vis.Mode = nl[0]
			}
		}
		return a, nil
	}

	if a.visPickerTyping && len(msg.Runes) > 0 {
		a.visPickerFilter += string(msg.Runes)
		a.visPickerCursor = 0
		if nl := a.filteredVisModes(); len(nl) > 0 {
			a.vis.Mode = nl[0]
		}
	}
	return a, nil
}
