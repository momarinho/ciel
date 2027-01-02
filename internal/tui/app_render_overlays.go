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
		th := list[idx]
		name := th.Name
		if name == "default" {
			name = "default - terminal colors"
		}
		swatch := lipgloss.NewStyle().Foreground(th.Accent).Render("▪") +
			lipgloss.NewStyle().Foreground(th.Accent2).Render("▪") +
			lipgloss.NewStyle().Foreground(th.Low).Render("▪") +
			lipgloss.NewStyle().Foreground(th.Peak).Render("▪")
		leftAvail := max(8, w-7)
		if idx == a.themeCursor {
			lines = append(lines, joinLR(accent.Render("> "+truncate(name, leftAvail)), swatch, w))
		} else {
			lines = append(lines, joinLR(fg.Render("  "+truncate(name, leftAvail)), swatch, w))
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
	keyStyle := lipgloss.NewStyle().Foreground(a.theme.Fg).Bold(true)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	row := func(key, desc string) string {
		return "  " + keyStyle.Render(padRight(key, 13)) + " " + muted.Render(desc)
	}

	return []string{
		accent.Render("Playback & Audio"),
		row("Enter", "Play selected track (auto-resumes ◑ saved position; opens YT playlist)"),
		row("0", "Restart selected track from 00:00 (clears ◑ resume point)"),
		row("Space", "Pause / resume playback"),
		row("n / >  N / <", "Next / previous track"),
		row("← / →", "Seek -/+ step (default 10s, configurable in ,) or click ━●─"),
		row("[ / ]", "Playback speed -0.25x / +0.25x (0.5x–2.0x)"),
		row("- / +  m", "Volume -5% / +5% · toggle mute"),
		row("e", "10-band equalizer (15 presets · p opens preset list · ±1 dB per band)"),
		row("s / z  r  S", "Shuffle queue · cycle repeat (off/all/one) · sleep timer"),
		row("q / Ctrl+C", "Quit Ciel (q asks confirmation · Ctrl+C quits immediately)"),
		"",
		accent.Render("Library, Playlists & YouTube Tab"),
		row("Tab / S-Tab", "Switch source tabs (All · Local · YouTube · Podcasts · Radio · Fav · Recent)"),
		row("[YouTube]", "Lists imported playlists separately (Enter open, Esc back to list)"),
		row("p", "Saved playlists (create, rename, save queue, import/export, delete)"),
		row("/", "Live filter current queue or YouTube playlist list"),
		row("f", "Toggle favorite (♥)"),
		row("A", "Add selected track to Play Next"),
		row("x / Del", "Remove selected track from active list"),
		row("K / J  H / G", "Reorder inside saved playlist: up/down · top (#1) / end"),
		row("Esc", "Clear filter, close modal, or return to library"),
		"",
		accent.Render("Visualizers, Layouts & Themes"),
		row("w / W", "Live-preview visualizer picker (+ [studio] *.toml) · W opens Studio"),
		row("v", "Cycle to next visualizer"),
		row("c", "Customize active visualizer settings live (←→ adjust, Enter save)"),
		row("V", "Toggle fullscreen visualizer (press i to show/hide bottom HUD)"),
		row("o", "Toggle right panel: Settings & Up Next ↔ Index & Telemetry (Cockpit)"),
		row("t / T", "Live theme picker (/ filter, Enter save) · cycle next theme"),
		row("M", "Toggle PipeWire/PulseAudio system audio monitor (● PC AUDIO)"),
		"",
		accent.Render("Applied AI (Python Sidecar)"),
		row("Ctrl+F", "Ciel Docs RAG (ask in PT/EN — LLM grounded in Ciel docs, offline fallback)"),
		row("l", "Synced karaoke lyrics / captions (auto-indexed for AI Copilot)"),
		row("a", "AI Copilot (analyzes your lyrics & podcasts with [MM:SS] citations)"),
		row("i", "Enqueue selected track for transcript/lyric indexing (live SSE progress)"),
		row("d", "AI telemetry, latency sparkline & guardrail pass rate"),
		"",
		accent.Render("Radio, Import & Sync"),
		row("g", "Radio Browser (/ search/filter, Enter play/load, o peek, s save)"),
		row("u", "Import URL (YouTube playlist/video, RSS podcast, .m3u/.pls, stream)"),
		row("R", "Scan local music_dirs from config.toml"),
		row("y", "Sync Navidrome / Subsonic servers"),
		row(",", "Categorized settings (Player · Audio · Sources · AI) · CLI: ciel setup"),
		"",
		accent.Render("Track & Queue Icons Legend"),
		row("▶", "Currently playing track"),
		row("◑", "Partially played (Enter resumes, 0 restarts from 00:00)"),
		row("✓", "Played"),
		row("♥\uFE0E", "Favorite track"),
		row("[IDX]", "Indexed for AI Copilot (auto-populated from cached lyrics or press i)"),
		row("[---]", "Not indexed yet (press i to ingest)"),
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
			lines = append(lines, lipgloss.NewStyle().MaxWidth(w).Render(rows[idx]))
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
