package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/tui/modals"
)

func (a *App) renderThemePicker(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	line := lipgloss.NewStyle().Foreground(a.theme.Border)

	list := a.filteredThemes()
	title := "Themes"
	if a.themeFilter != "" || a.themeTyping {
		title += "  / " + a.themeFilter + "█"
	}
	right := fmt.Sprintf("%d/%d", min(a.themeCursor+1, len(list)), len(list))
	lines := []string{sectionHeader(title, right, w, accent, muted, line)}
	visRows := max(1, h-1)
	start := 0
	if a.themeCursor >= visRows {
		start = a.themeCursor - visRows + 1
	}

	for i := 0; i < visRows; i++ {
		idx := start + i
		if idx >= len(list) {
			lines = append(lines, "")
			continue
		}
		name := list[idx].Name
		if name == "default" {
			name = "default - terminal colors"
		}
		if idx == a.themeCursor {
			lines = append(lines, accent.Render("> "+truncate(name, w-2)))
		} else {
			lines = append(lines, fg.Render("  "+truncate(name, w-2)))
		}
	}
	return strings.Join(lines[:h], "\n")
}

func (a *App) renderVisConfig(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	fields := a.activeVisConfigFields()
	if a.visCursor >= len(fields) {
		a.visCursor = 0
	}

	lines := make([]string, 0, h)
	title := "VISUALIZER CONFIG · " + strings.ToUpper(a.vis.Mode.String()) + "  (←/→ adjust · Enter save · Esc revert)"
	lines = append(lines, accent.Render(truncate(title, w)))

	avail := max(1, h-1)
	start := 0
	if a.visCursor >= avail {
		start = a.visCursor - avail + 1
	}

	for i := start; i < len(fields) && len(lines) < h; i++ {
		f := fields[i]
		val := f.value(a.cfg.Visualizer, a.vis.Mode)
		row := fmt.Sprintf("%-16s  < %s >", f.label, val)
		if i == a.visCursor {
			lines = append(lines, accent.Render("▸ "+truncate(row, max(8, w-2))))
		} else {
			lines = append(lines, fg.Render("  "+truncate(row, max(8, w-2))))
		}
	}

	for len(lines) < h {
		if len(lines) == h-1 && a.vis.Mode == VisCava && len(a.cfg.Visualizer.Gradient) == 0 {
			lines = append(lines, muted.Render(truncate("  gradient: theme (Low → Mid → High → Peak) · override via config.toml", w)))
		} else {
			lines = append(lines, "")
		}
	}
	return strings.Join(lines[:h], "\n")
}

func (a *App) renderAddURL(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	lines := make([]string, h)
	lines[0] = accent.Render("Import YouTube, RSS Podcast, Radio Stream (.m3u/.m3u8/.pls) or Audio URL")
	if h > 2 {
		lines[2] = fg.Render("> " + truncate(a.urlInput, max(10, w-4)) + "█")
	}
	if h > 4 {
		lines[4] = muted.Render("Enter: import into SQLite library   Esc: cancel")
	}
	return strings.Join(lines, "\n")
}

func (a *App) helpLines() []string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)

	return []string{
		accent.Render("Playback"),
		fg.Render("  Enter play   Space pause/resume   n/> next   N/< prev"),
		fg.Render("  ←/→ seek     [/] speed   -/+ vol   m mute   e EQ"),
		fg.Render("  s/z shuffle  r repeat   S sleep   q quit"),
		"",
		accent.Render("Playlists & Queue"),
		fg.Render("  Tab/S-Tab tabs   p playlists   f favorite   / filter"),
		fg.Render("  A play next   x remove   Esc clear filter / back to lib"),
		fg.Render("  K/J move up/down   H move to #1 (top)   G move to end"),
		"",
		accent.Render("Radio, Import & Sync"),
		fg.Render("  g radio browser (/ filter, Enter load/play, o peek, s save)"),
		fg.Render("  u import URL (YouTube/RSS/.m3u/.pls/stream)"),
		fg.Render("  R scan local dirs   y sync servers   , settings"),
		"",
		accent.Render("Visuals, Themes & AI"),
		fg.Render("  v cycle vis   w vis picker   V fullscreen (i HUD)   c cfg   M mon"),
		fg.Render("  t theme picker   T cycle theme   o compact/cockpit"),
		fg.Render("  Ctrl+F RAG   l lyrics   a AI copilot   i ingest   d stats"),
	}
}

func (a *App) renderHelp(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	line := lipgloss.NewStyle().Foreground(a.theme.Border)

	rows := a.helpLines()
	viewH := max(1, h-1)
	maxScroll := max(0, len(rows)-viewH)
	if a.helpScroll > maxScroll {
		a.helpScroll = maxScroll
	}
	if a.helpScroll < 0 {
		a.helpScroll = 0
	}

	headerRight := "?/Esc/Enter close"
	if maxScroll > 0 {
		first := a.helpScroll + 1
		last := min(len(rows), a.helpScroll+viewH)
		headerRight = fmt.Sprintf("↑↓ scroll · %d-%d/%d", first, last, len(rows))
	}
	header := sectionHeader("KEYBOARD SHORTCUTS", headerRight, w, accent, muted, line)

	lines := make([]string, 0, h)
	lines = append(lines, header)
	for i := 0; i < viewH; i++ {
		idx := a.helpScroll + i
		if idx < len(rows) {
			lines = append(lines, truncate(rows[idx], w))
		} else {
			lines = append(lines, "")
		}
	}
	return strings.Join(lines[:min(h, len(lines))], "\n")
}

func (a *App) modalPalette() modals.Palette {
	return modals.Palette{
		Fg:      a.theme.Fg,
		Muted:   a.theme.Muted,
		Border:  a.theme.Border,
		Accent:  a.theme.Accent,
		Accent2: a.theme.Accent2,
		Peak:    a.theme.Peak,
	}
}

// --- Helpers ---
