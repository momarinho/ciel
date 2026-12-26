package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/tui/modals"
)

func (a *App) visualizerHeight(innerH int) int {
	if a.vis.Mode == VisRooftop && innerH >= 18 {
		want := max(9, min(36, (innerH*45)/100))
		return min(want, max(5, innerH-11))
	}
	return max(5, min(9, innerH/3))
}

func (a *App) View() string {
	w := max(48, a.width)
	h := max(16, a.height)

	// Fullscreen visualizer mode with optional minimalist bottom HUD line.
	if a.fullscreen {
		if a.fullscreenHideHUD || h <= 2 {
			return a.vis.Render(a.frame, w, h, a.theme)
		}
		return a.vis.Render(a.frame, w, h-1, a.theme) + "\n" + a.renderFullscreenHUD(w)
	}

	innerW := w - 4 // Outer frame (2) + horizontal padding (2)
	innerH := h - 2 // Outer frame top/bottom (2)

	borderStyle := lipgloss.NewStyle().Foreground(a.theme.Border)
	hairline := borderStyle.Render(strings.Repeat("─", innerW))

	header := a.renderHeader(innerW)
	footer := a.renderFooter(innerW)

	// Visualizer height: clean unobstructed strip (taller for Rooftop in compact mode).
	visH := a.visualizerHeight(innerH)
	visBlock := a.vis.Render(a.frame, innerW, visH, a.theme)

	// Remaining height for body (header=3 lines, 3 hairlines=3, footer=1).
	bodyH := max(4, innerH-3-visH-3-1)

	var body string
	switch a.overlay {
	case OverlayThemes:
		body = a.renderThemePicker(innerW, bodyH)
	case OverlayVisConfig:
		body = a.renderVisConfig(innerW, bodyH)
	case OverlayAddURL:
		body = a.renderAddURL(innerW, bodyH)
	case OverlaySearch:
		body = a.searchModal.View(innerW, bodyH, a.modalPalette())
	case OverlayLyrics:
		posSec := 0
		if a.opts.Player != nil {
			posSec = int(a.opts.Player.Status().PositionSec)
		}
		body = a.lyricsModal.View(innerW, bodyH, posSec, a.modalPalette())
	case OverlayCopilot:
		body = a.copilotModal.View(innerW, bodyH, a.modalPalette())
	case OverlayTelemetry:
		body = a.telemetryModal.View(innerW, bodyH, a.modalPalette())
	case OverlayRadio:
		body = a.radioModal.View(innerW, bodyH, a.modalPalette())
	case OverlayHelp:
		body = a.renderHelp(innerW, bodyH)
	case OverlayEQ:
		body = a.eqModal.View(innerW, bodyH, a.modalPalette())
	case OverlayPlaylists:
		body = a.playlistsModal.View(innerW, bodyH, a.modalPalette())
	case OverlaySettings:
		body = a.renderSettings(innerW, bodyH)
	default:
		if a.layout == LayoutCockpit && innerW >= 72 {
			body = a.renderCockpitBody(innerW, bodyH)
		} else {
			body = a.renderQueue(innerW, bodyH)
		}
	}

	content := strings.Join([]string{
		header,
		hairline,
		visBlock,
		hairline,
		body,
		hairline,
		footer,
	}, "\n")

	frameStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(a.theme.Border).
		Padding(0, 1).
		Width(w - 2).
		Height(h - 2)

	return frameStyle.Render(content)
}

func (a *App) renderFullscreenHUD(w int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	peak := lipgloss.NewStyle().Foreground(a.theme.Peak)

	st := audio.Status{Speed: 1.0, Volume: 1.0}
	if a.opts.Player != nil {
		st = a.opts.Player.Status()
	}

	volStr := fmt.Sprintf("%d%%", int(st.Volume*100+0.5))
	if a.muted {
		volStr += " MUTE"
	}

	var right string
	if a.playingItem != nil && st.State != audio.StateMonitor {
		durStr := formatMMSS(a.playingItem.DurationSec)
		if provider.IsLiveRadioItem(*a.playingItem) {
			durStr = "LIVE"
		}
		rightParts := []string{
			fmt.Sprintf("%s / %s", formatMMSS(int(st.PositionSec)), durStr),
			volStr,
		}
		if a.shuffle {
			rightParts = append(rightParts, "SHF")
		}
		if a.repeat != "off" {
			rightParts = append(rightParts, "RPT:"+strings.ToUpper(a.repeat))
		}
		right = muted.Render(strings.Join(rightParts, " · ") + " ")
	} else {
		right = muted.Render(fmt.Sprintf("%s · %s ", a.vis.Mode, volStr))
	}

	avail := max(10, w-lipgloss.Width(right)-8)
	var left string
	switch {
	case st.State == audio.StateMonitor:
		left = " " + accent.Render("◉ PC AUDIO") + muted.Render(" · system output")
	case a.playingItem != nil:
		stateGlyph := muted.Render("■ ")
		switch st.State {
		case audio.StatePlaying:
			stateGlyph = accent.Render("▶ ")
		case audio.StatePaused:
			stateGlyph = muted.Render("⏸ ")
		}
		favBadge := ""
		if a.playingItem.IsFavorite {
			favBadge = peak.Render("♥ ")
		}
		label := a.playingItem.Title
		if a.playingItem.Artist != "" {
			label = a.playingItem.Artist + " — " + a.playingItem.Title
		}
		left = " " + stateGlyph + favBadge + fg.Render(truncate(label, avail))
	default:
		left = " " + muted.Render("♪ No track loaded")
	}

	return joinLR(left, right, w)
}

func (a *App) renderHeader(w int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	st := audio.Status{Speed: 1.0, Volume: 1.0}
	if a.opts.Player != nil {
		st = a.opts.Player.Status()
	}

	modeLabel := "compact"
	if a.layout == LayoutCockpit {
		modeLabel = "cockpit"
	}
	rightTop := muted.Render(fmt.Sprintf("%s · %s · %s", a.vis.Mode, modeLabel, a.theme.Name))
	line1 := joinLR(accent.Render("C I E L"), rightTop, w)

	var trackText string
	var dur int
	switch {
	case st.State == audio.StateMonitor:
		trackText = accent.Render("● PC AUDIO") + muted.Render("  bars follow system output · play a track to switch")
	case a.playingItem != nil:
		it := *a.playingItem
		dur = it.DurationSec
		badge := muted.Render("[" + strings.ToUpper(it.SourceType) + "] ")
		label := it.Title
		if it.Artist != "" {
			label = it.Artist + " - " + it.Title
		}
		suffix := ""
		if st.State == audio.StatePaused && a.cfg.Player.AutoMonitor && !a.autoMonitorOff {
			suffix = muted.Render("  · bars: PC audio")
		}
		trackText = badge + fg.Render(truncate(label, max(12, w-26-lipgloss.Width(suffix)))) + suffix
	default:
		trackText = muted.Render("♪ No track loaded  (R local · u URL · g radio)")
	}

	stateTag := muted.Render("■ Stopped")
	switch st.State {
	case audio.StatePlaying:
		stateTag = accent.Render("▶ Playing")
	case audio.StatePaused:
		stateTag = muted.Render("⏸ Paused")
	case audio.StateMonitor:
		stateTag = accent.Render("◎ Live")
	}
	line2 := joinLR(trackText, stateTag, w)

	posSec := int(st.PositionSec)
	durStr := formatMMSS(dur)
	if a.playingItem != nil && provider.IsLiveRadioItem(*a.playingItem) {
		durStr = "LIVE"
	}
	timeStr := fmt.Sprintf("%s / %s", formatMMSS(posSec), durStr)
	metaStr := fmt.Sprintf("  %3d%%  %.2gx", int(st.Volume*100+0.5), st.Speed)
	if a.muted {
		metaStr += "  MUTE"
	}
	if a.shuffle {
		metaStr += "  SHF"
	}
	if a.repeat != "off" {
		metaStr += "  RPT:" + strings.ToUpper(a.repeat)
	}
	if !a.sleepEndAt.IsZero() {
		mins := max(1, int(time.Until(a.sleepEndAt).Minutes()+0.5))
		metaStr += fmt.Sprintf("  SLP:%dm", mins)
	}
	if a.cfg.Audio.EQ.Enabled {
		metaStr += "  EQ"
	}

	barW := max(8, w-len(timeStr)-len(metaStr)-2)
	ratio := 0.0
	if dur > 0 {
		ratio = min(1.0, float64(posSec)/float64(dur))
	}
	filled := int(ratio * float64(barW))
	bar := accent.Render(strings.Repeat("━", filled)) +
		muted.Render(strings.Repeat("─", max(0, barW-filled)))

	metaStyled := muted.Render(fmt.Sprintf("  %3d%%  %.2gx", int(st.Volume*100+0.5), st.Speed))
	if a.muted {
		metaStyled += lipgloss.NewStyle().Foreground(a.theme.Peak).Render("  MUTE")
	}
	if a.shuffle {
		metaStyled += accent.Render("  SHF")
	}
	if a.repeat != "off" {
		metaStyled += accent.Render("  RPT:" + strings.ToUpper(a.repeat))
	}
	if !a.sleepEndAt.IsZero() {
		mins := max(1, int(time.Until(a.sleepEndAt).Minutes()+0.5))
		metaStyled += accent.Render(fmt.Sprintf("  SLP:%dm", mins))
	}
	if a.cfg.Audio.EQ.Enabled {
		metaStyled += accent.Render("  EQ")
	}
	line3 := muted.Render(timeStr) + " " + bar + metaStyled
	return strings.Join([]string{line1, line2, line3}, "\n")
}

func (a *App) renderCockpitBody(w, h int) string {
	leftW := max(26, w/3)
	rightW := w - leftW - 3 // 3 cols for " │ "

	leftLines := strings.Split(a.renderSidePanels(leftW, h), "\n")
	rightLines := strings.Split(a.renderQueue(rightW, h), "\n")
	sep := lipgloss.NewStyle().Foreground(a.theme.Border).Render(" │ ")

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
		out.WriteString(padRight(l, leftW) + sep + r)
	}
	return out.String()
}

func (a *App) renderSidePanels(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	border := lipgloss.NewStyle().Foreground(a.theme.Border)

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
		accent.Render("RAG / INGEST"),
		fmt.Sprintf("%s %s %d/%d", muted.Render("Music "), miniBar(musicIdx, musicTotal, barW, a.theme), musicIdx, musicTotal),
		fmt.Sprintf("%s %s %d/%d", muted.Render("Spoken"), miniBar(spokenIdx, spokenTotal, barW, a.theme), spokenIdx, spokenTotal),
		muted.Render(truncate(workerLine, w)),
		border.Render(strings.Repeat("─", w)),
		accent.Render("TELEMETRY"),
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
		lines = append(lines, border.Render(strings.Repeat("─", w)))
		artLines := strings.Split(a.artRendered, "\n")
		lines = append(lines, artLines...)
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}

func (a *App) visibleItemIndices() []int {
	q := strings.ToLower(strings.TrimSpace(a.queueFilter))
	out := make([]int, 0, len(a.items))
	for i, it := range a.items {
		if q == "" {
			out = append(out, i)
			continue
		}
		hay := strings.ToLower(it.Title + " " + it.Artist + " " + it.Album + " " + it.SourceType)
		if strings.Contains(hay, q) {
			out = append(out, i)
		}
	}
	return out
}

func (a *App) renderQueue(w, h int) string {
	if a.isYouTubeIndexView() {
		return a.renderYouTubeIndex(w, h)
	}
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	visIdx := a.visibleItemIndices()

	// Top line: active playlist / source tabs bar.
	var tabLine string
	nowTag := ""
	if a.playingIdx >= 0 && a.playingIdx < len(a.items) {
		nowTag = fmt.Sprintf(" · ▶ #%d", a.playingIdx+1)
	}
	if a.customPlaylistName != "" {
		shf := "[SHF:OFF]"
		if a.shuffle {
			shf = "[SHF:ON]"
		}
		rpt := "[RPT:" + strings.ToUpper(a.repeat) + "]"
		left := accent.Render("▸ "+truncate(a.customPlaylistName, max(8, w-52))) + "  " + muted.Render(shf+" "+rpt)
		navHint := "g radio · Esc lib"
		if a.customPlaylistID != "" {
			navHint = "K/J move · H top · Esc lib"
		}
		right := muted.Render(fmt.Sprintf("%d/%d%s · %s", min(a.cursor+1, len(visIdx)), len(visIdx), nowTag, navHint))
		tabLine = joinLR(left, right, w)
	} else {
		var parts []string
		for _, i := range a.visibleSourceTabs() {
			tab := sourceTabs[i]
			if i == a.sourceTab {
				parts = append(parts, accent.Render("["+tab.label+"]"))
			} else {
				parts = append(parts, muted.Render(tab.label))
			}
		}
		left := strings.Join(parts, "  ")
		right := muted.Render(fmt.Sprintf("%d/%d%s", min(a.cursor+1, len(visIdx)), len(visIdx), nowTag))
		if len(visIdx) == 0 {
			right = muted.Render("0 items")
		}
		tabLine = joinLR(left, right, w)
	}

	headerLines := []string{tabLine}
	if a.queueFiltering || a.queueFilter != "" {
		cur := ""
		if a.queueFiltering {
			cur = "█"
		}
		headerLines = append(headerLines, fg.Render("filter> "+truncate(a.queueFilter, max(8, w-10))+cur))
	}

	listH := max(1, h-len(headerLines))
	if len(visIdx) == 0 {
		lines := make([]string, h)
		copy(lines, headerLines)
		pos := len(headerLines)
		if pos < h {
			if a.queueFilter != "" {
				lines[pos] = muted.Render("No tracks match filter. Press Esc to clear.")
			} else if a.sourceTab == 0 {
				lines[pos] = muted.Render("Library is empty.")
			} else {
				lines[pos] = muted.Render("No items in " + sourceTabs[a.sourceTab].label + ". Press Tab to switch source.")
			}
		}
		if a.queueFilter == "" {
			if pos+2 < h {
				lines[pos+2] = fg.Render("  R") + muted.Render("  Scan local music_dirs from config.toml")
			}
			if pos+3 < h {
				lines[pos+3] = fg.Render("  u") + muted.Render("  Import YouTube, RSS podcast, or radio URL")
			}
			if pos+4 < h {
				lines[pos+4] = fg.Render("  g") + muted.Render("  Open Radio Browser (categories & playlists)")
			}
		}
		return strings.Join(lines, "\n")
	}

	// Keep cursor in viewport.
	if a.cursor >= len(visIdx) {
		a.cursor = max(0, len(visIdx)-1)
	}
	if a.cursor < a.scroll {
		a.scroll = a.cursor
	}
	if a.cursor >= a.scroll+listH {
		a.scroll = a.cursor - listH + 1
	}

	lines := make([]string, 0, h)
	lines = append(lines, headerLines...)
	for row := 0; row < listH; row++ {
		vPos := a.scroll + row
		if vPos >= len(visIdx) {
			lines = append(lines, "")
			continue
		}
		idx := visIdx[vPos]
		it := a.items[idx]
		prefix := "  "
		if idx == a.playingIdx {
			prefix = "▶ "
		} else if vPos == a.cursor {
			prefix = "> "
		}

		ragBadge := "[---]"
		if it.IndexedAt.Valid && it.IndexedAt.String != "" {
			ragBadge = "[RAG]"
		}
		src := strings.ToUpper(it.SourceType)
		if len(src) > 3 {
			src = src[:3]
		}
		dur := formatMMSS(it.DurationSec)
		if provider.IsLiveRadioItem(it) {
			dur = "LIVE "
		} else if it.SourceType == "radio" && it.DurationSec == 0 {
			dur = " TRK "
		}
		rightMeta := fmt.Sprintf(" %s %s %s", src, ragBadge, dur)

		title := it.Title
		if it.Artist != "" {
			title = it.Artist + " — " + it.Title
		}
		favMark := ""
		if it.IsFavorite {
			favMark = "♥ "
		}
		avail := max(8, w-len(prefix)-len(rightMeta)-len(favMark)-6)
		numFmt := "%02d"
		if len(a.items) >= 100 {
			numFmt = "%03d"
		}
		left := fmt.Sprintf("%s"+numFmt+". %s%s", prefix, idx+1, favMark, truncate(title, avail))

		if vPos == a.cursor && idx == a.playingIdx {
			lines = append(lines, joinLR(accent.Bold(true).Render(left), muted.Render(rightMeta), w))
		} else if vPos == a.cursor {
			lines = append(lines, joinLR(accent.Render(left), muted.Render(rightMeta), w))
		} else if idx == a.playingIdx {
			lines = append(lines, joinLR(accent.Render("▶ ")+fg.Bold(true).Render(strings.TrimPrefix(left, "▶ ")), muted.Render(rightMeta), w))
		} else {
			lines = append(lines, joinLR(fg.Render(left), muted.Render(rightMeta), w))
		}
	}
	return strings.Join(lines[:min(h, len(lines))], "\n")
}

func (a *App) renderFooter(w int) string {
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent)

	st := audio.Status{}
	if a.opts.Player != nil {
		st = a.opts.Player.Status()
	}

	var hints string
	switch a.overlay {
	case OverlayThemes:
		hints = "↑↓ preview · Enter apply · / filter · Esc cancel"
	case OverlayVisConfig:
		hints = "↑↓ field · ←→ adjust · Enter save · Esc revert"
	case OverlayAddURL:
		hints = "Enter import · Esc cancel"
	case OverlaySearch:
		hints = "Enter search/play · Tab filter · ↑↓ select · Esc close"
	case OverlayLyrics:
		hints = "↑↓ scroll · f follow · l/Esc close"
	case OverlayCopilot:
		hints = "Enter ask/jump · ↑↓ cite · Esc close"
	case OverlayTelemetry:
		hints = "r refresh · ↑↓ scroll · d/Esc close"
	case OverlayRadio:
		hints = "↑↓ nav · / filter · Enter load/play · o peek · s save · Esc back"
	case OverlayHelp:
		hints = "↑↓ scroll · ?/Esc/Enter close"
	case OverlayEQ:
		hints = "←→ band · ↑↓ ±1dB · p preset · ␣ on/off · r flat · Enter save · Esc revert"
	case OverlayPlaylists:
		hints = "Enter open · a add · A add queue · s save queue · r rename · n new · i import · w export · d delete"
	case OverlaySettings:
		hints = "↑↓ field · ←→ adjust · Enter edit · s save · Esc cancel"
	default:
		if a.queueFiltering {
			hints = "Type to filter · ↑↓ move · Enter keep · Esc clear"
		} else if a.isYouTubeIndexView() {
			hints = "↵ open playlist · / filter · u import · p playlists · Tab list · ? help · q quit"
		} else {
			isLive := a.playingItem != nil && provider.IsLiveRadioItem(*a.playingItem)
			switch st.State {
			case audio.StateMonitor:
				hints = "M stop mon · v/V vis · c cfg · t theme · ? help · q quit"
			case audio.StatePlaying:
				if isLive {
					hints = "␣ pause · m mute · g radio · -/+ vol · v/V vis · c cfg · ? help · q quit"
				} else {
					hints = "␣ pause · n/N skip · ←→ seek · s shf · r rpt · m mute · -/+ vol · / filter · ? help"
				}
			case audio.StatePaused:
				if isLive {
					hints = "␣ resume · m mute · g radio · -/+ vol · v/V vis · c cfg · ? help · q quit"
				} else {
					hints = "␣ resume · n/N skip · ←→ seek · s shf · r rpt · m mute · -/+ vol · / filter · ? help"
				}
			default:
				hints = "↵ play · Tab list · / filter · p playlists · g radio · v/V vis · c cfg · ? help · q quit"
			}
		}
	}

	if a.statusNotice != "" {
		return joinLR(muted.Render(truncate(hints, max(12, w-len(a.statusNotice)-2))), accent.Render(a.statusNotice), w)
	}
	return muted.Render(truncate(hints, w))
}
