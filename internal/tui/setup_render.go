package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m *SetupModel) categoryBadge(id string) string {
	switch id {
	case "appearance":
		return m.Config.Player.Theme
	case "startup":
		return m.Config.Player.DefaultLayout
	case "tools":
		ready, total := m.readyToolCount()
		return fmt.Sprintf("%d/%d ready", ready, total)
	case "youtube":
		if strings.TrimSpace(m.Config.YouTube.CookiesFrom) != "" {
			return m.Config.YouTube.CookiesFrom
		}
		return "ready"
	case "subsonic":
		if strings.TrimSpace(m.Config.Subsonic.URL) != "" {
			return "●"
		}
		return "○"
	case "radio":
		if n := len(m.Config.Radio.CustomServers); n > 0 {
			return fmt.Sprintf("%d custom", n)
		}
		return "built-in"
	case "sidecar":
		if m.Config.Sidecar.Enabled {
			return m.Config.Sidecar.WhisperModel
		}
		return "off"
	case "llm":
		if m.Config.LLM.Cloud.Enabled && envIsSet(m.Config.LLM.Cloud.APIKeyEnv) {
			return "cloud+local"
		}
		return m.Config.LLM.Local.ChatModel
	default:
		return ""
	}
}

func (m *SetupModel) View() string {
	w := max(60, m.width)
	h := max(18, m.height)
	innerW := w - 4
	innerH := h - 2

	accent := lipgloss.NewStyle().Foreground(m.Theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(m.Theme.Fg)
	muted := lipgloss.NewStyle().Foreground(m.Theme.Muted)
	line := lipgloss.NewStyle().Foreground(m.Theme.Border)
	okStyle := lipgloss.NewStyle().Foreground(m.Theme.Low).Bold(true)
	warnStyle := lipgloss.NewStyle().Foreground(m.Theme.Peak)

	ready, total := m.readyToolCount()
	topLeft := accent.Render("CIEL SETUP") + muted.Render("  Workspace & providers")
	topRight := okStyle.Render("● ") + muted.Render(fmt.Sprintf("%d configured · %d/%d tools ready", m.configuredSourceCount(), ready, total))
	header := joinLR(topLeft, topRight, innerW)
	sep := line.Render(strings.Repeat("─", innerW))

	bodyH := max(8, innerH-4)
	leftW := clampInt(innerW/3+4, 28, 38)
	rightW := max(24, innerW-leftW-3)

	leftLines := make([]string, 0, bodyH)
	lastGroup := ""
	for i, cat := range setupCategories {
		if cat.group != lastGroup {
			lastGroup = cat.group
			leftLines = append(leftLines, sectionHeader(cat.group, "", leftW, muted, muted, line))
		}
		badge := m.categoryBadge(cat.id)
		badgeStr := truncate(badge, 14)
		nameAvail := max(8, leftW-len(badgeStr)-4)
		if i == m.catCursor {
			prefix := "▸ "
			if m.inDetail {
				prefix = "· "
			}
			leftLines = append(leftLines, joinLR(accent.Render(prefix+truncate(cat.label, nameAvail)), muted.Render(badgeStr), leftW))
		} else {
			leftLines = append(leftLines, joinLR(fg.Render("  "+truncate(cat.label, nameAvail)), muted.Render(badgeStr), leftW))
		}
	}
	for len(leftLines) < bodyH-1 {
		leftLines = append(leftLines, "")
	}
	leftLines = append(leftLines, muted.Render(truncate(m.ConfigPath, leftW)))

	cat := setupCategories[m.catCursor]
	rightLines := []string{
		sectionHeader(cat.label, "", rightW, accent, muted, line),
		"",
	}
	if cat.id == "tools" {
		for _, t := range m.Tools {
			mark := warnStyle.Render("✗ ")
			if t.Found {
				mark = okStyle.Render("✓ ")
			}
			rightLines = append(rightLines, mark+fg.Render(padRight(t.Name, 13))+muted.Render(truncate(t.Hint, max(8, rightW-15))))
		}
	} else {
		fields := m.fieldsForCategory(cat.id)
		for i, f := range fields {
			val := f.value(m)
			if m.editing && i == m.fieldCursor {
				val = m.editInput + "█"
			} else if val == "" {
				val = "(empty)"
			} else if f.kind == setupChoice || f.kind == setupBool {
				val = "< " + val + " >"
			}
			lbl := padRight(truncate(f.label, 18), 18)
			valAvail := max(8, rightW-22)
			if m.inDetail && i == m.fieldCursor {
				rightLines = append(rightLines, accent.Render("▸ "+lbl)+fg.Bold(true).Render(truncate(val, valAvail)))
			} else {
				rightLines = append(rightLines, muted.Render("  "+lbl)+fg.Render(truncate(val, valAvail)))
			}
		}

		// Category-specific extras
		rightLines = append(rightLines, "")
		switch cat.id {
		case "appearance":
			swatch := lipgloss.NewStyle().Foreground(m.Theme.Accent).Render("██") + " " + muted.Render("accent  ") +
				lipgloss.NewStyle().Foreground(m.Theme.Low).Render("██") + " " + muted.Render("low  ") +
				lipgloss.NewStyle().Foreground(m.Theme.High).Render("██") + " " + muted.Render("high  ") +
				lipgloss.NewStyle().Foreground(m.Theme.Peak).Render("██") + " " + muted.Render("peak")
			rightLines = append(rightLines, swatch)
			rightLines = append(rightLines, "")
			rightLines = append(rightLines, muted.Render("Custom visualizers: ~/.config/ciel/visualizers/*.toml"))
		case "radio":
			rightLines = append(rightLines, muted.Render("Built-in open Radio Browser API needs no account."))
		case "youtube":
			rightLines = append(rightLines, muted.Render("Cookies are optional (only needed for private playlists)."))
		case "llm":
			envStatus := "not set"
			if envIsSet(m.Config.LLM.Cloud.APIKeyEnv) {
				envStatus = "set ✓"
			}
			rightLines = append(rightLines, muted.Render(fmt.Sprintf("Env %s: %s", m.Config.LLM.Cloud.APIKeyEnv, envStatus)))
		}
	}

	body := joinColumns(strings.Join(leftLines, "\n"), strings.Join(rightLines, "\n"), leftW, rightW, bodyH)

	keyStyle := lipgloss.NewStyle().Foreground(m.Theme.Fg).Bold(true)
	hintPair := func(k, l string) string { return footerHint(k, l, keyStyle, muted) }
	hints := strings.Join([]string{
		hintPair("↑↓", "move"),
		hintPair("Enter/→", "edit"),
		hintPair("s", "save"),
		hintPair("p", "open player"),
		hintPair("Esc", "back/quit"),
		hintPair("q", "quit"),
	}, muted.Render(" · "))
	if m.status != "" {
		hints = joinLR(lipgloss.NewStyle().MaxWidth(max(12, innerW-len(m.status)-2)).Render(hints), accent.Render(truncate(m.status, 36)), innerW)
	}

	content := strings.Join([]string{header, sep, body, hints}, "\n")
	return lipgloss.NewStyle().Padding(1, 2, 0, 2).Width(w).Height(h).Render(content)
}
