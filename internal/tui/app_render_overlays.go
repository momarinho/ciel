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

	list := a.filteredThemes()
	header := fmt.Sprintf("Themes %d/%d", min(a.themeCursor+1, len(list)), len(list))
	if a.themeFilter != "" || a.themeTyping {
		header += "   / " + a.themeFilter + "█"
	}

	lines := []string{muted.Render(header)}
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

func (a *App) renderHelp(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	rows := []string{
		accent.Render("KEYBOARD SHORTCUTS") + muted.Render("  (press ?, Esc, or Enter to close)"),
		"",
		accent.Render("Playback"),
		fg.Render("  Enter play   Space pause/resume   n/> next   N/< prev   ←/→ seek"),
		fg.Render("  s/z shuffle  r repeat   -/+ vol   m mute   e EQ   [/] spd   S sleep"),
		"",
		accent.Render("Playlists & Radio"),
		fg.Render("  Tab/S-Tab tabs   p playlists   f fav   / filter   A next   x remove   K/J/H/G reorder"),
		fg.Render("  g radio browser (/ filter, Enter load/play, o peek, s save)"),
		fg.Render("  u import URL (YouTube/RSS/.m3u/.pls/stream)   R scan local dirs"),
		fg.Render("  y sync servers   , settings"),
		"",
		accent.Render("Visuals, Themes & AI"),
		fg.Render("  v cycle vis   V fullscreen   c vis config   t/T theme   M monitor"),
		fg.Render("  o compact/cockpit   Ctrl+F RAG   l lyrics   a AI   i ingest   d stats"),
	}

	lines := make([]string, 0, h)
	for i := 0; i < len(rows) && i < h; i++ {
		lines = append(lines, truncate(rows[i], w))
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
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
