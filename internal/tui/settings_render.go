package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (a *App) renderSettings(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	line := lipgloss.NewStyle().Foreground(a.theme.Border)

	fields := a.settingsFields()
	if a.settingsCursor >= len(fields) {
		a.settingsCursor = max(0, len(fields)-1)
	}

	right := "0/0"
	if len(fields) > 0 {
		right = fmt.Sprintf("%d/%d", a.settingsCursor+1, len(fields))
	}
	header := sectionHeader("Settings", right, w, accent, muted, line)

	var tabParts []string
	for i, name := range settingsTabNames {
		if i == a.settingsTab {
			tabParts = append(tabParts, accent.Render("["+name+"]"))
		} else {
			tabParts = append(tabParts, muted.Render(name))
		}
	}
	tabStrip := joinLR(strings.Join(tabParts, "  "), muted.Render("Tab / 1-4"), w)

	lines := make([]string, 0, h)
	lines = append(lines, header, tabStrip)

	hasHintLine := h >= 6 && len(fields) > 0 && fields[a.settingsCursor].hint != ""
	reserve := 0
	if hasHintLine {
		reserve = 1
	}
	avail := max(1, h-len(lines)-reserve)

	start := 0
	if a.settingsCursor >= avail {
		start = a.settingsCursor - avail + 1
	}
	for i := start; i < len(fields) && len(lines) < h-reserve; i++ {
		f := fields[i]
		label := padRight(truncate(f.label, 24), 24)
		valAvail := max(8, w-29)

		var formatted string
		switch {
		case a.settingsEditing && i == a.settingsCursor:
			formatted = truncate(a.settingsInput, valAvail) + "█"
		case f.kind == settingText || f.kind == settingList:
			v := f.value(a)
			if v == "" {
				formatted = "(empty)"
			} else {
				formatted = truncate(v, valAvail)
			}
		default:
			formatted = "< " + truncate(f.value(a), max(4, valAvail-4)) + " >"
		}

		row := label + "  " + formatted
		if i == a.settingsCursor {
			lines = append(lines, accent.Render("▸ "+truncate(row, max(8, w-2))))
		} else if (f.kind == settingText || f.kind == settingList) && f.value(a) == "" {
			lines = append(lines, fg.Render("  "+label+"  ")+muted.Render("(empty)"))
		} else {
			lines = append(lines, fg.Render("  "+truncate(row, max(8, w-2))))
		}
	}

	for len(lines) < h-reserve {
		lines = append(lines, "")
	}
	if hasHintLine && len(lines) < h {
		lines = append(lines, muted.Render("  "+truncate(fields[a.settingsCursor].hint, max(8, w-2))))
	}
	return strings.Join(lines[:min(h, len(lines))], "\n")
}
