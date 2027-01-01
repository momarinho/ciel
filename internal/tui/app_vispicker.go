package tui

import (
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/config"
)

type visPickerEntry struct {
	name      string
	slug      string
	desc      string
	isCustom  bool
	builtIn   VisMode
	customIdx int
}

func (a *App) openVisPicker() {
	a.visPickerPrev = a.vis.Mode
	a.visPickerPrevIdx = a.vis.CustomIdx
	a.visPickerFilter = ""
	a.visPickerTyping = false
	if a.vis.CustomIdx >= 0 && a.vis.CustomIdx < len(a.vis.CustomPresets) {
		a.visPickerCursor = int(visModeCount) + a.vis.CustomIdx
	} else {
		a.visPickerCursor = int(a.vis.Mode)
	}
	a.overlay = OverlayVisPicker
}

func (a *App) applyVisPickerEntry(e visPickerEntry) {
	if e.isCustom {
		a.vis.CustomIdx = e.customIdx
	} else {
		a.vis.CustomIdx = -1
		a.vis.Mode = e.builtIn
	}
}

func (a *App) filteredVisEntries() []visPickerEntry {
	all := make([]visPickerEntry, 0, int(visModeCount)+len(a.vis.CustomPresets))
	q := strings.ToLower(strings.TrimSpace(a.visPickerFilter))
	for m := VisMode(0); m < visModeCount; m++ {
		desc := visModeDesc(m)
		if q == "" || strings.Contains(strings.ToLower(m.String()+" "+m.Slug()+" "+desc), q) {
			all = append(all, visPickerEntry{name: m.String(), slug: m.Slug(), desc: desc, builtIn: m})
		}
	}
	for i, c := range a.vis.CustomPresets {
		desc := c.Description
		if c.Author != "" {
			desc = desc + " · by " + c.Author
		}
		if q == "" || strings.Contains(strings.ToLower(c.Name+" "+c.Slug+" "+desc+" custom studio"), q) {
			all = append(all, visPickerEntry{name: c.Name, slug: "custom:" + c.Slug, desc: desc, isCustom: true, customIdx: i})
		}
	}
	return all
}

func (a *App) filteredVisModes() []VisMode {
	var out []VisMode
	for _, e := range a.filteredVisEntries() {
		if !e.isCustom {
			out = append(out, e.builtIn)
		}
	}
	return out
}

func (a *App) handleVisPickerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	list := a.filteredVisEntries()
	switch msg.String() {
	case "esc":
		a.vis.Mode = a.visPickerPrev
		a.vis.CustomIdx = a.visPickerPrevIdx
		a.overlay = OverlayNone
		return a, nil
	case "enter":
		if len(list) > 0 && a.visPickerCursor < len(list) {
			e := list[a.visPickerCursor]
			a.applyVisPickerEntry(e)
			a.cfg.Visualizer.Mode = e.slug
			a.persistPlayerState()
			a.statusNotice = "visualizer: " + e.name
		}
		a.overlay = OverlayNone
		return a, nil
	case "/":
		a.visPickerTyping = true
		return a, nil
	case "n":
		if !a.visPickerTyping {
			a.openVisStudio(nil)
			return a, nil
		}
	case "e":
		if !a.visPickerTyping && len(list) > 0 && a.visPickerCursor < len(list) && list[a.visPickerCursor].isCustom {
			cp := a.vis.CustomPresets[list[a.visPickerCursor].customIdx]
			a.openVisStudio(&cp)
			return a, nil
		}
	case "d", "x":
		if !a.visPickerTyping && len(list) > 0 && a.visPickerCursor < len(list) && list[a.visPickerCursor].isCustom {
			deletedIdx := list[a.visPickerCursor].customIdx
			cp := a.vis.CustomPresets[deletedIdx]
			if cp.FilePath != "" {
				if err := os.Remove(cp.FilePath); err != nil && !os.IsNotExist(err) {
					a.statusNotice = "delete error: " + err.Error()
					return a, nil
				}
			}
			if a.customVisDir != "" {
				if presets, err := config.LoadCustomVisualizers(a.customVisDir); err == nil {
					a.vis.CustomPresets = presets
				}
				a.customVisCount, a.customVisModTime = config.CustomVisFingerprint(a.customVisDir)
			} else if deletedIdx >= 0 && deletedIdx < len(a.vis.CustomPresets) {
				a.vis.CustomPresets = append(a.vis.CustomPresets[:deletedIdx], a.vis.CustomPresets[deletedIdx+1:]...)
			}
			if a.visPickerPrevIdx == deletedIdx {
				a.visPickerPrevIdx = -1
			} else if a.visPickerPrevIdx > deletedIdx {
				a.visPickerPrevIdx--
			}
			if a.cfg.Visualizer.Mode == "custom:"+cp.Slug {
				a.cfg.Visualizer.Mode = a.vis.Mode.Slug()
				a.persistPlayerState()
			}
			nl := a.filteredVisEntries()
			if a.visPickerCursor >= len(nl) {
				a.visPickerCursor = max(0, len(nl)-1)
			}
			if len(nl) > 0 {
				a.applyVisPickerEntry(nl[a.visPickerCursor])
			} else {
				a.vis.CustomIdx = -1
			}
			a.vis.trailBuf = nil
			a.statusNotice = "deleted preset: " + cp.Name
			return a, nil
		}
	case "up", "k":
		if !a.visPickerTyping || msg.String() == "up" {
			if a.visPickerCursor > 0 {
				a.visPickerCursor--
				if len(list) > 0 {
					a.applyVisPickerEntry(list[a.visPickerCursor])
				}
			}
			return a, nil
		}
	case "down", "j":
		if !a.visPickerTyping || msg.String() == "down" {
			if a.visPickerCursor < len(list)-1 {
				a.visPickerCursor++
				if len(list) > 0 {
					a.applyVisPickerEntry(list[a.visPickerCursor])
				}
			}
			return a, nil
		}
	case "backspace":
		if len(a.visPickerFilter) > 0 {
			r := []rune(a.visPickerFilter)
			a.visPickerFilter = string(r[:len(r)-1])
			a.visPickerCursor = 0
			if nl := a.filteredVisEntries(); len(nl) > 0 {
				a.applyVisPickerEntry(nl[0])
			}
		}
		return a, nil
	}

	if a.visPickerTyping && len(msg.Runes) > 0 {
		a.visPickerFilter += string(msg.Runes)
		a.visPickerCursor = 0
		if nl := a.filteredVisEntries(); len(nl) > 0 {
			a.applyVisPickerEntry(nl[0])
		}
	}
	return a, nil
}
