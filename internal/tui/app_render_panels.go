package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/db"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/tui/modals"
)

const twoColGutter = "   "

var eqGlyphs = []rune("▁▂▃▄▅▆▇█")

func twoColumnWidths(innerW int) (leftW, rightW int, ok bool) {
	if innerW < 96 {
		return innerW, 0, false
	}
	rightW = clampInt(innerW/3, 28, 34)
	leftW = innerW - rightW - len(twoColGutter)
	if leftW < 52 {
		return innerW, 0, false
	}
	return leftW, rightW, true
}

func joinColumns(leftBlock, rightBlock string, leftW, rightW, h int) string {
	leftLines := strings.Split(leftBlock, "\n")
	rightLines := strings.Split(rightBlock, "\n")
	var out strings.Builder
	for i := 0; i < h; i++ {
		if i > 0 {
			out.WriteByte('\n')
		}
		l := ""
		if i < len(leftLines) {
			l = leftLines[i]
		}
		r := ""
		if i < len(rightLines) {
			r = rightLines[i]
		}
		out.WriteString(padRight(l, leftW) + twoColGutter + padRight(r, rightW))
	}
	return out.String()
}

// renderSeekBar draws a full-width "━━━●────" scrub bar beneath the visualizer.
func (a *App) renderSeekBar(w int) string {
	if w <= 0 {
		return ""
	}
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent)
	head := lipgloss.NewStyle().Foreground(a.theme.Peak).Bold(true)
	track := lipgloss.NewStyle().Foreground(a.theme.Border)

	st := audio.Status{}
	if a.opts.Player != nil {
		st = a.opts.Player.Status()
	}

	dur := 0
	isLive := false
	if a.playingItem != nil && st.State != audio.StateMonitor {
		dur = a.playingItem.DurationSec
		isLive = provider.IsLiveRadioItem(*a.playingItem)
	}
	if isLive {
		return accent.Render(strings.Repeat("━", max(0, w-1))) + head.Render("●")
	}

	ratio := 0.0
	if dur > 0 {
		ratio = clampFloat(st.PositionSec/float64(dur), 0, 1)
	}
	pos := 0
	if dur > 0 {
		pos = clampInt(int(ratio*float64(w-1)+0.5), 0, w-1)
	}
	return accent.Render(strings.Repeat("━", pos)) +
		head.Render("●") +
		track.Render(strings.Repeat("─", max(0, w-pos-1)))
}

func (a *App) renderWideBody(w, h int) string {
	leftW, rightW, ok := twoColumnWidths(w)
	if !ok {
		return a.renderQueue(w, h)
	}
	left := a.renderQueue(leftW, h)
	var right string
	if a.layout == LayoutCockpit {
		right = a.renderSidePanels(rightW, h)
	} else {
		right = a.renderControlsPane(rightW, h)
	}
	return joinColumns(left, right, leftW, rightW, h)
}

func (a *App) renderCockpitBody(w, h int) string {
	leftW := max(26, w/3)
	rightW := w - leftW - len(twoColGutter)
	left := a.renderSidePanels(leftW, h)
	right := a.renderQueue(rightW, h)
	return joinColumns(left, right, leftW, rightW, h)
}

func (a *App) renderControlsPane(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	line := lipgloss.NewStyle().Foreground(a.theme.Border)

	st := audio.Status{Speed: 1.0, Volume: a.cfg.Player.Volume}
	if a.opts.Player != nil {
		st = a.opts.Player.Status()
	}

	srcName := sourceTabs[a.sourceTab].label
	if a.customPlaylistName != "" {
		srcName = a.customPlaylistName
	}

	volPct := int(st.Volume*100 + 0.5)
	volText := fmt.Sprintf("%3d%%", volPct)
	if a.muted {
		volText = "MUTE"
	}
	volBarW := max(6, w-10)
	volRow := muted.Render("VOL ") + miniBar(volPct, 100, volBarW, a.theme) + " " + fg.Render(volText)

	eqPreset := a.cfg.Audio.EQ.Preset
	if eqPreset == "" {
		eqPreset = "flat"
	}
	eqTag := eqPreset
	if !a.cfg.Audio.EQ.Enabled {
		eqTag = eqPreset + " (off)"
	}

	// Compact 10-band mini EQ bars using block elements.
	var eqBars strings.Builder
	for i, db := range a.cfg.Audio.EQ.Bands {
		if i > 0 {
			eqBars.WriteByte(' ')
		}
		norm := clampFloat((db+12.0)/24.0, 0, 1)
		gIdx := clampInt(int(norm*float64(len(eqGlyphs)-1)+0.5), 0, len(eqGlyphs)-1)
		glyph := string(eqGlyphs[gIdx])
		if a.cfg.Audio.EQ.Enabled {
			eqBars.WriteString(accent.Render(glyph))
		} else {
			eqBars.WriteString(muted.Render(glyph))
		}
	}

	shfLabel := "Off"
	if a.shuffle {
		shfLabel = accent.Render("On")
	}
	rptLabel := strings.ToUpper(a.repeat[:1]) + a.repeat[1:]
	if a.repeat != "off" {
		rptLabel = accent.Render(rptLabel)
	}
	spdLabel := fmt.Sprintf("%.2gx", st.Speed)

	lines := []string{
		sectionHeader("Settings", "", w, fg.Bold(true), muted, line),
		muted.Render("SRC ") + fg.Render(truncate(srcName, max(8, w-4))),
		volRow,
		muted.Render("EQ  ") + fg.Render(truncate(eqTag, max(8, w-4))),
		"    " + eqBars.String(),
		"    " + muted.Render("31  125 500 2k  16k"),
		muted.Render("SHF ") + shfLabel,
		muted.Render("RPT ") + rptLabel,
		muted.Render("SPD ") + fg.Render(spdLabel),
	}

	if !a.sleepEndAt.IsZero() && len(lines)+1 < h {
		mins := max(1, int(time.Until(a.sleepEndAt).Minutes()+0.5))
		lines = append(lines, muted.Render("SLP ")+accent.Render(fmt.Sprintf("%dm", mins)))
	}

	if len(lines)+2 < h {
		lines = append(lines, sectionHeader("Up Next", "", w, fg.Bold(true), muted, line))
		up := a.upcomingTracks(max(1, h-len(lines)))
		if len(up) == 0 {
			lines = append(lines, muted.Render("  Queue end"))
		} else {
			for i, it := range up {
				label := it.Title
				if it.Artist != "" {
					label = it.Artist + " - " + it.Title
				}
				row := fmt.Sprintf("%02d %s", i+1, truncate(label, max(8, w-3)))
				lines = append(lines, muted.Render(row))
			}
		}
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}

func (a *App) upcomingTracks(limit int) []db.MediaItem {
	if limit <= 0 || len(a.items) == 0 {
		return nil
	}
	out := make([]db.MediaItem, 0, limit)
	seen := make(map[string]bool)

	for _, id := range a.playNextIDs {
		if len(out) >= limit {
			return out
		}
		for _, it := range a.items {
			if it.ID == id {
				out = append(out, it)
				seen[id] = true
				break
			}
		}
	}

	start := a.playingIdx + 1
	if a.playingIdx < 0 {
		start = a.cursor + 1
	}
	for i := start; i < len(a.items) && len(out) < limit; i++ {
		if seen[a.items[i].ID] {
			continue
		}
		out = append(out, a.items[i])
	}
	if a.repeat == "all" {
		for i := 0; i < start && i < len(a.items) && len(out) < limit; i++ {
			if i == a.playingIdx || seen[a.items[i].ID] {
				continue
			}
			out = append(out, a.items[i])
		}
	}
	return out
}

func (a *App) renderSidePanels(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	line := lipgloss.NewStyle().Foreground(a.theme.Border)

	musicTotal, musicIdx, spokenTotal, spokenIdx := 0, 0, 0, 0
	for _, it := range a.items {
		if it.MediaKind == "spoken" {
			spokenTotal++
			if it.IndexedAt.Valid && it.IndexedAt.String != "" {
				spokenIdx++
			}
		} else {
			musicTotal++
			if it.IndexedAt.Valid && it.IndexedAt.String != "" {
				musicIdx++
			}
		}
	}

	workerLine := "Sidecar: offline"
	if a.sidecarOnline {
		mode := "bm25"
		if a.ollamaOnline {
			mode = "ollama"
		}
		if a.activeStage != "" {
			workerLine = fmt.Sprintf("Sidecar: %s (%s · q:%d)", a.activeStage, mode, a.pendingJobs)
		} else {
			workerLine = fmt.Sprintf("Sidecar: online (%s · q:%d)", mode, a.pendingJobs)
		}
	}

	routerLine := "Router: standby"
	sparkLine := "LLM ms: " + modals.BrailleSparkline(nil, min(12, max(6, w-10)))
	if len(a.telemetryLogs) > 0 {
		latest := a.telemetryLogs[0]
		pass := 0
		lats := make([]int, 0, len(a.telemetryLogs))
		for i := len(a.telemetryLogs) - 1; i >= 0; i-- {
			l := a.telemetryLogs[i]
			if l.GuardrailOK == 1 {
				pass++
			}
			lats = append(lats, l.LLMMS)
		}
		routerLine = fmt.Sprintf("Router: %s (%d%%)", latest.RouteTier, pass*100/len(a.telemetryLogs))
		sparkLine = "LLM ms: " + modals.BrailleSparkline(lats, min(12, max(6, w-10)))
	}

	barW := max(8, w-14)
	lines := []string{
		sectionHeader("INDEX / INGEST", "", w, accent, muted, line),
		fmt.Sprintf("%s %s %d/%d", muted.Render("Music "), miniBar(musicIdx, musicTotal, barW, a.theme), musicIdx, musicTotal),
		fmt.Sprintf("%s %s %d/%d", muted.Render("Spoken"), miniBar(spokenIdx, spokenTotal, barW, a.theme), spokenIdx, spokenTotal),
		muted.Render(truncate(workerLine, w)),
		sectionHeader("TELEMETRY", "", w, accent, muted, line),
		fg.Render(truncate(routerLine, w)),
		accent.Render(truncate(sparkLine, w)),
		fg.Render("Engine: ") + muted.Render("ffmpeg s16le 44.1kHz"),
	}
	if a.opts.Player != nil {
		st := a.opts.Player.Status()
		lines = append(lines, fmt.Sprintf("%s %s %d%%",
			muted.Render("Buffer"),
			miniBar(int(st.BufferFill*100), 100, barW, a.theme),
			int(st.BufferFill*100),
		))
	}

	if a.artRendered != "" && h >= 14 {
		lines = append(lines, line.Render(strings.Repeat("─", w)))
		artLines := strings.Split(a.artRendered, "\n")
		lines = append(lines, artLines...)
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}

func visModeDesc(m VisMode) string {
	switch m {
	case VisArcEnCiel:
		return "3D wireframe city flyover"
	case VisBebop:
		return "smooth stereo Braille waves"
	case VisCava:
		return "8-level LED/block spectrum"
	case VisHyperspace:
		return "radial starfield warp"
	case VisDriversHigh:
		return "retro sun & perspective highway"
	case VisPodcastScope:
		return "high-contrast waveform scope"
	case VisRooftop:
		return "monochrome rooftop scene"
	default:
		return ""
	}
}

func (a *App) renderVisPicker(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	line := lipgloss.NewStyle().Foreground(a.theme.Border)

	list := a.filteredVisEntries()
	title := "Visualizers"
	if a.visPickerFilter != "" || a.visPickerTyping {
		title += "  / " + a.visPickerFilter + "█"
	}
	right := fmt.Sprintf("%d/%d", min(a.visPickerCursor+1, len(list)), len(list))
	if len(list) == 0 {
		right = "0/0"
	}

	lines := []string{sectionHeader(title, right, w, accent, muted, line)}
	visRows := max(1, h-1)
	start := 0
	if a.visPickerCursor >= visRows {
		start = a.visPickerCursor - visRows + 1
	}

	for i := 0; i < visRows; i++ {
		idx := start + i
		if idx >= len(list) {
			lines = append(lines, "")
			continue
		}
		e := list[idx]
		name := padRight(truncate(e.name, 16), 16)
		desc := e.desc
		if e.isCustom {
			desc = "[studio] " + desc
		}
		if idx == a.visPickerCursor {
			row := accent.Render("▸ "+name) + "  " + muted.Render(truncate(desc, max(8, w-21)))
			lines = append(lines, row)
		} else {
			row := fg.Render("  "+name) + "  " + muted.Render(truncate(desc, max(8, w-21)))
			lines = append(lines, row)
		}
	}
	return strings.Join(lines[:h], "\n")
}
