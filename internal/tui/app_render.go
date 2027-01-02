package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/provider"
)

func (a *App) visualizerHeight(innerH int) int {
	return max(6, min(11, (innerH*36)/100))
}

func (a *App) View() string {
	w := max(48, a.width)
	h := max(16, a.height)

	// Fullscreen visualizer mode with optional minimalist bottom HUD line.
	a.vis.Fullscreen = a.fullscreen
	if a.fullscreen {
		if a.confirmQuit && h > 2 {
			return a.vis.Render(a.frame, w, h-1, a.theme) + "\n" + a.renderQuitPrompt(w)
		}
		if a.fullscreenHideHUD || h <= 2 {
			return a.vis.Render(a.frame, w, h, a.theme)
		}
		return a.vis.Render(a.frame, w, h-1, a.theme) + "\n" + a.renderFullscreenHUD(w)
	}

	// Compact standalone mini-player mode (`ciel --mini` or `z`).
	// Modals (EQ, Copilot, Hybrid search, themes) temporarily use the full overlay.
	if a.mini && a.overlay == OverlayNone {
		return a.renderMini(w, h)
	}

	innerW := w - 4 // Clean 2-col horizontal breathing margin (borderless)
	innerH := h - 1 // 1-line top margin

	header := a.renderHeader(innerW)
	seekBar := a.renderSeekBar(innerW)
	footer := a.renderFooter(innerW)

	visH := a.visualizerHeight(innerH)
	var visBlock string
	if a.overlay == OverlayVisStudio {
		if a.frame.RMS < 0.015 && a.frame.Bass < 0.015 {
			a.vis.phase += 0.008
			visBlock = a.vis.renderCustom(a.studioCfg, studioDemoFrame(a.vis.phase, innerW), innerW, visH, a.theme)
		} else {
			a.vis.phase += 0.008 + a.frame.RMS*0.22
			visBlock = a.vis.renderCustom(a.studioCfg, a.frame, innerW, visH, a.theme)
		}
	} else {
		visBlock = a.vis.Render(a.frame, innerW, visH, a.theme)
	}

	// Remaining height: header(3) + visH + seekBar(1) + footer(1).
	bodyH := max(4, innerH-3-visH-1-1)

	var body string
	switch a.overlay {
	case OverlayThemes:
		body = a.renderThemePicker(innerW, bodyH)
	case OverlayVisConfig:
		body = a.renderVisConfig(innerW, bodyH)
	case OverlayVisPicker:
		body = a.renderVisPicker(innerW, bodyH)
	case OverlayVisStudio:
		body = a.renderVisStudio(innerW, bodyH)
	case OverlayAddURL:
		body = a.renderAddURL(innerW, bodyH)
	case OverlaySearch:
		body = a.searchModal.View(innerW, bodyH, a.modalPalette())
	case OverlayLyrics:
		posSec := 0.0
		if a.opts.Player != nil {
			posSec = a.opts.Player.Status().PositionSec
		}
		body = a.lyricsModal.ViewPrecise(innerW, bodyH, posSec, a.modalPalette())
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
		if _, _, wide := twoColumnWidths(innerW); wide && (a.cfg.Player.ShowRightPanel || a.layout == LayoutCockpit) {
			body = a.renderWideBody(innerW, bodyH)
		} else if a.layout == LayoutCockpit && innerW >= 72 {
			body = a.renderCockpitBody(innerW, bodyH)
		} else {
			body = a.renderQueue(innerW, bodyH)
		}
	}

	content := strings.Join([]string{
		header,
		visBlock,
		seekBar,
		body,
		footer,
	}, "\n")

	return lipgloss.NewStyle().
		Padding(1, 2, 0, 2).
		Width(w).
		Height(h).
		Render(content)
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
		right = muted.Render(fmt.Sprintf("%s · %s ", a.vis.ModeLabel(), volStr))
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
			favBadge = peak.Render("♥\uFE0E ")
		}
		label := a.playingItem.Title
		if a.playingItem.Artist != "" {
			label = a.playingItem.Artist + " — " + a.playingItem.Title
		}
		if lyric := a.activeLyricText(st.PositionSec); lyric != "" && avail > 32 {
			maxTitle := max(14, avail/2-2)
			maxLyric := max(14, avail-maxTitle-5)
			left = " " + stateGlyph + favBadge + fg.Render(truncate(label, maxTitle)) +
				muted.Render(" · ") + accent.Render("♪ "+truncate(lyric, maxLyric))
		} else {
			left = " " + stateGlyph + favBadge + fg.Render(truncate(label, avail))
		}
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

	modeTag := "compact"
	if a.layout == LayoutCockpit {
		modeTag = "cockpit"
	}
	visBadge := a.vis.ModeLabel()
	if a.overlay == OverlayVisStudio {
		visBadge = "Studio: " + a.studioCfg.Name
	}
	rightTop := muted.Render(fmt.Sprintf("[%s] · %s · %s", visBadge, modeTag, a.theme.Name))
	line1 := joinLR(accent.Render("C I E L"), rightTop, w)

	var trackText string
	var dur int
	subLeft := ""
	switch {
	case st.State == audio.StateMonitor:
		trackText = accent.Render("● PC AUDIO") + muted.Render("  bars follow system output · play a track to switch")
		subLeft = muted.Render("live system tap · M to stop")
	case a.playingItem != nil:
		it := *a.playingItem
		dur = it.DurationSec
		badge := muted.Render("[" + strings.ToUpper(it.SourceType) + "] ")
		label := it.Title
		if it.Artist != "" {
			label = it.Artist + " · " + it.Title
		}
		avail := max(12, w-lipgloss.Width(badge)-16)
		shownLabel := marquee(label, avail, a.tickCount)
		trackText = badge + fg.Bold(true).Render(shownLabel)
		var meta []string
		if it.Album != "" {
			meta = append(meta, truncate(it.Album, max(8, w/3)))
		}
		if st.State == audio.StatePaused && a.cfg.Player.AutoMonitor && !a.autoMonitorOff {
			meta = append(meta, "bars: PC audio")
		}
		if a.cfg.Audio.EQ.Enabled {
			meta = append(meta, "EQ:"+a.cfg.Audio.EQ.Preset)
		}
		if a.shuffle {
			meta = append(meta, "SHF")
		}
		if a.repeat != "off" {
			meta = append(meta, "RPT:"+strings.ToUpper(a.repeat))
		}
		if !a.sleepEndAt.IsZero() {
			mins := max(1, int(time.Until(a.sleepEndAt).Minutes()+0.5))
			meta = append(meta, fmt.Sprintf("SLP:%dm", mins))
		}
		if len(meta) > 0 {
			subLeft = muted.Render(strings.Join(meta, " · "))
		}
	default:
		trackText = muted.Render("♪ No track loaded  (R local · u URL · g radio)")
		subLeft = muted.Render(fmt.Sprintf("%d%%  %.2gx", int(st.Volume*100+0.5), st.Speed))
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
	timeStr := muted.Render(fmt.Sprintf("%s / %s", formatMMSS(posSec), durStr))
	if a.muted {
		timeStr = lipgloss.NewStyle().Foreground(a.theme.Peak).Render("MUTE") + "  " + timeStr
	}
	line3 := joinLR(subLeft, timeStr, w)
	return strings.Join([]string{line1, line2, line3}, "\n")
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
	line := lipgloss.NewStyle().Foreground(a.theme.Border)

	visIdx := a.visibleItemIndices()

	nowTag := ""
	if a.playingIdx >= 0 && a.playingIdx < len(a.items) {
		nowTag = fmt.Sprintf(" · ▶ #%d", a.playingIdx+1)
	}
	var tabLine string
	if a.customPlaylistName != "" {
		right := fmt.Sprintf("%d/%d%s", min(a.cursor+1, len(visIdx)), len(visIdx), nowTag)
		if a.customPlaylistID != "" {
			right += " · K/J move · Esc lib"
		} else {
			right += " · Esc lib"
		}
		tabLine = sectionHeader(truncate(a.customPlaylistName, max(8, w-len(right)-6)), right, w, accent, muted, line)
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
		leftTabs := strings.Join(parts, "  ")
		right := fmt.Sprintf("%d/%d%s", min(a.cursor+1, len(visIdx)), len(visIdx), nowTag)
		if len(visIdx) == 0 {
			right = "0 items"
		}
		rem := max(1, w-lipgloss.Width(leftTabs)-len(right)-2)
		tabLine = leftTabs + " " + line.Render(strings.Repeat("─", rem)) + " " + muted.Render(right)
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

	if a.cursor >= len(visIdx) {
		a.cursor = max(0, len(visIdx)-1)
	}
	if a.cursor < a.scroll {
		a.scroll = a.cursor
	}
	if a.cursor >= a.scroll+listH {
		a.scroll = a.cursor - listH + 1
	}

	numFmt := "%02d."
	numW := 3
	if len(a.items) >= 100 {
		numFmt = "%03d."
		numW = 4
	}
	alignedCols := w >= 66
	artistColW := 0
	if alignedCols {
		artistColW = clampInt(w/4, 14, 22)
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

		// Compact episode/track status markers
		epMark := ""
		if a.shouldResumeItem(it) {
			epMark = "◑ "
		} else if it.PlayCount > 0 {
			epMark = "✓ "
		}
		favMark := ""
		if it.IsFavorite {
			favMark = "♥\uFE0E "
		}

		idxBadge := "[---]"
		if it.IndexedAt.Valid && it.IndexedAt.String != "" {
			idxBadge = "[IDX]"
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
		rightMeta := fmt.Sprintf(" %s %s %s", src, idxBadge, dur)

		var leftText string
		numStr := fmt.Sprintf(numFmt, idx+1)
		if alignedCols && it.Artist != "" {
			artistStr := padRight(truncate(it.Artist, artistColW), artistColW)
			titleAvail := max(8, w-len(prefix)-numW-1-artistColW-2-len(rightMeta)-lipgloss.Width(epMark)-lipgloss.Width(favMark)-2)
			titleStr := truncate(it.Title, titleAvail)
			leftText = fmt.Sprintf("%s%s %s  %s%s%s", prefix, numStr, artistStr, epMark, favMark, titleStr)
		} else {
			title := it.Title
			if it.Artist != "" {
				title = it.Artist + " — " + it.Title
			}
			avail := max(8, w-len(prefix)-numW-1-len(rightMeta)-lipgloss.Width(epMark)-lipgloss.Width(favMark)-2)
			leftText = fmt.Sprintf("%s%s %s%s%s", prefix, numStr, epMark, favMark, truncate(title, avail))
		}

		if vPos == a.cursor && idx == a.playingIdx {
			lines = append(lines, joinLR(accent.Render(leftText), muted.Render(rightMeta), w))
		} else if vPos == a.cursor {
			lines = append(lines, joinLR(accent.Render(leftText), muted.Render(rightMeta), w))
		} else if idx == a.playingIdx {
			lines = append(lines, joinLR(accent.Render("▶ ")+fg.Bold(true).Render(strings.TrimPrefix(leftText, "▶ ")), muted.Render(rightMeta), w))
		} else {
			lines = append(lines, joinLR(fg.Render(leftText), muted.Render(rightMeta), w))
		}
	}
	return strings.Join(lines[:min(h, len(lines))], "\n")
}

func (a *App) renderQuitPrompt(w int) string {
	peak := lipgloss.NewStyle().Foreground(a.theme.Peak).Bold(true)
	keyStyle := lipgloss.NewStyle().Foreground(a.theme.Fg).Bold(true)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	prompt := peak.Render("Quit Ciel?") + "  " +
		footerHint("q/y/↵", "confirm", keyStyle, muted) +
		muted.Render(" · ") +
		footerHint("Esc/n", "cancel", keyStyle, muted)
	return lipgloss.NewStyle().MaxWidth(w).Render(prompt)
}

func (a *App) renderFooter(w int) string {
	if a.confirmQuit {
		return a.renderQuitPrompt(w)
	}
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	keyStyle := lipgloss.NewStyle().Foreground(a.theme.Fg).Bold(true)
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent)

	st := audio.Status{}
	if a.opts.Player != nil {
		st = a.opts.Player.Status()
	}

	h := func(k, label string) string { return footerHint(k, label, keyStyle, muted) }
	joinH := func(pairs ...string) string { return strings.Join(pairs, muted.Render(" · ")) }

	var hints string
	switch a.overlay {
	case OverlayThemes:
		hints = joinH(h("↑↓", "preview"), h("Enter", "apply"), h("/", "filter"), h("Esc", "cancel"))
	case OverlayVisConfig:
		hints = joinH(h("↑↓", "field"), h("←→", "adjust"), h("Enter", "save"), h("Esc", "revert"))
	case OverlayVisPicker:
		hints = joinH(h("↑↓", "preview"), h("n", "new"), h("e", "edit"), h("d", "del"), h("/", "filter"), h("Enter", "save"), h("Esc", "cancel"))
	case OverlayVisStudio:
		hints = joinH(h("Tab/1-3", "layer"), h("↑↓", "field"), h("←→", "adjust"), h("Enter", "edit"), h("r", "random"), h("c/i", "share"), h("s", "save"), h("Esc", "revert"))
	case OverlayAddURL:
		hints = joinH(h("Enter", "import"), h("Esc", "cancel"))
	case OverlaySearch:
		hints = joinH(h("Enter", "search/play"), h("Tab", "filter"), h("↑↓", "select"), h("PgUp/Dn", "scroll"), h("Esc", "close"))
	case OverlayLyrics:
		hints = joinH(h("↑↓", "scroll"), h("Enter", "seek"), h("r", "refresh"), h("Tab", "chunks"), h("f", "follow"), h("l/Esc", "close"))
	case OverlayCopilot:
		hints = joinH(h("Enter", "ask/jump"), h("↑↓", "cite"), h("PgUp/Dn", "scroll"), h("Esc", "close"))
	case OverlayTelemetry:
		hints = joinH(h("r", "refresh"), h("↑↓", "scroll"), h("d/Esc", "close"))
	case OverlayRadio:
		hints = joinH(h("↑↓", "nav"), h("/", "filter"), h("Enter", "load/play"), h("o", "peek"), h("s", "save"), h("Esc", "back"))
	case OverlayHelp:
		hints = joinH(h("↑↓", "scroll"), h("?/Esc/Enter", "close"))
	case OverlayEQ:
		hints = joinH(h("←→", "band"), h("↑↓", "±1dB"), h("p", "preset"), h("␣", "on/off"), h("r", "flat"), h("Enter", "save"), h("Esc", "revert"))
	case OverlayPlaylists:
		hints = joinH(h("Enter", "open"), h("a", "add"), h("A", "add queue"), h("s", "save"), h("r", "rename"), h("n", "new"), h("d", "delete"))
	case OverlaySettings:
		hints = joinH(h("Tab/1-4", "section"), h("↑↓", "field"), h("←→", "adjust"), h("Enter", "edit"), h("s", "save"), h("Esc", "revert"))
	default:
		if a.queueFiltering {
			hints = joinH(h("Type", "filter"), h("↑↓", "move"), h("Enter", "keep"), h("Esc", "clear"))
		} else if a.isYouTubeIndexView() {
			hints = joinH(h("↵", "open playlist"), h("/", "filter"), h("u", "import"), h("p", "playlists"), h("Tab", "list"), h("?", "help"), h("q", "quit"))
		} else {
			isLive := a.playingItem != nil && provider.IsLiveRadioItem(*a.playingItem)
			switch st.State {
			case audio.StateMonitor:
				hints = joinH(h("M", "stop mon"), h("v/w/V", "vis"), h("c", "cfg"), h("t", "theme"), h("?", "help"), h("q", "quit"))
			case audio.StatePlaying:
				if isLive {
					hints = joinH(h("␣", "pause"), h("m", "mute"), h("g", "radio"), h("-/+", "vol"), h("v/w/V", "vis"), h("?", "help"), h("q", "quit"))
				} else {
					hints = joinH(h("␣", "pause"), h("n/N", "skip"), h("←→", "seek"), h("s", "shf"), h("r", "rpt"), h("m", "mute"), h("w", "vis"), h("/", "filter"), h("?", "help"))
				}
			case audio.StatePaused:
				if isLive {
					hints = joinH(h("␣", "resume"), h("m", "mute"), h("g", "radio"), h("-/+", "vol"), h("v/w/V", "vis"), h("?", "help"), h("q", "quit"))
				} else {
					hints = joinH(h("␣", "resume"), h("n/N", "skip"), h("←→", "seek"), h("s", "shf"), h("r", "rpt"), h("m", "mute"), h("w", "vis"), h("/", "filter"), h("?", "help"))
				}
			default:
				hints = joinH(h("↵", "play"), h("Tab", "list"), h("/", "filter"), h("p", "playlists"), h("g", "radio"), h("w/V", "vis"), h("c", "cfg"), h("?", "help"), h("q", "quit"))
			}
		}
	}

	if a.statusNotice != "" {
		noticeW := lipgloss.Width(a.statusNotice)
		leftMax := max(12, w-noticeW-2)
		return joinLR(lipgloss.NewStyle().MaxWidth(leftMax).Render(hints), accent.Render(a.statusNotice), w)
	}
	return lipgloss.NewStyle().MaxWidth(w).Render(hints)
}
