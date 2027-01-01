package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/provider"
)

type miniPillSpan struct {
	action string // "mute" | "eq" | "speed" | "shuffle" | "repeat"
	startX int    // 0-based terminal column inclusive
	endX   int    // 0-based terminal column exclusive
}

func (a *App) renderMini(w, h int) string {
	if w < 24 {
		w = 24
	}
	if h < 6 {
		h = 6
	}
	innerW := max(16, w-4)

	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	danger := lipgloss.NewStyle().Foreground(a.theme.Peak).Bold(true)

	stateStr := "■"
	isMonitor := false
	posSec := 0
	posSecF := 0.0
	vol := a.cfg.Player.Volume
	speed := 1.0
	if a.opts.Player != nil {
		st := a.opts.Player.Status()
		posSecF = st.PositionSec
		posSec = int(st.PositionSec)
		vol = st.Volume
		if st.Speed > 0 {
			speed = st.Speed
		}
		switch st.State {
		case audio.StatePlaying:
			stateStr = "▶"
		case audio.StatePaused:
			stateStr = "❚❚"
		case audio.StateMonitor:
			stateStr = "◉"
			isMonitor = true
		}
	}

	title := "Nothing playing"
	artist := ""
	sourceTag := ""
	favGlyph := ""
	durSec := 0
	isLive := false
	if isMonitor {
		title = "PC AUDIO"
		artist = "system output"
		isLive = true
	} else if a.playingItem != nil {
		title = a.playingItem.Title
		artist = a.playingItem.Artist
		sourceTag = strings.ToUpper(a.playingItem.SourceType)
		durSec = a.playingItem.DurationSec
		isLive = provider.IsLiveRadioItem(*a.playingItem)
		if a.playingItem.IsFavorite {
			favGlyph = "♥"
		}
	}

	timeStr := fmt.Sprintf("%s / %s", miniFmtTime(posSec), miniFmtTime(durSec))
	if isMonitor {
		timeStr = "LIVE"
	} else if isLive {
		timeStr = miniFmtTime(posSec) + " / LIVE"
	}

	// Row 1: Brand + state + source + favorite + active mini vis | time
	leftParts := []string{accent.Render("CIEL"), fg.Render(stateStr)}
	if sourceTag != "" {
		leftParts = append(leftParts, muted.Render(sourceTag))
	}
	if favGlyph != "" {
		leftParts = append(leftParts, danger.Render(favGlyph))
	}
	leftParts = append(leftParts, muted.Render("["+a.vis.MiniVisSlug()+"]"))
	leftTop := strings.Join(leftParts, " ")
	rightTop := muted.Render(timeStr)
	padTop := max(1, innerW-lipgloss.Width(leftTop)-lipgloss.Width(rightTop))
	rowTop := leftTop + strings.Repeat(" ", padTop) + rightTop

	// Row 2: Title — Artist
	trackLine := fg.Bold(true).Render(truncate(title, innerW))
	if artist != "" {
		avail := innerW - lipgloss.Width(title) - 3
		if avail >= 8 {
			trackLine = fg.Bold(true).Render(title) + muted.Render(" — "+truncate(artist, avail))
		}
	}

	// Control pills line: VOL · EQ · SPD · SHF · RPT
	volLabel := fmt.Sprintf("VOL %d%%", int(vol*100+0.5))
	if a.muted {
		volLabel = "VOL MUTE"
	}
	eqLabel := "EQ off"
	if a.eqModal.Enabled {
		preset := a.eqModal.Preset
		if preset == "" {
			preset = "custom"
		}
		eqLabel = "EQ " + preset
	}
	shfLabel := "SHF off"
	if a.shuffle {
		shfLabel = "SHF on"
	}
	rpt := a.repeat
	if rpt == "" {
		rpt = "off"
	}
	rptLabel := "RPT " + rpt
	spdLabel := miniFmtSpeed(speed)
	eqRendered := muted.Render(eqLabel)
	if a.eqModal.Enabled {
		eqRendered = accent.Render(eqLabel)
	}
	pillDefs := []struct {
		action string
		label  string
		styled string
	}{
		{"mute", volLabel, muted.Render(volLabel)},
		{"eq", eqLabel, eqRendered},
		{"speed", spdLabel, muted.Render(spdLabel)},
		{"shuffle", shfLabel, muted.Render(shfLabel)},
		{"repeat", rptLabel, muted.Render(rptLabel)},
	}
	parts := make([]string, len(pillDefs))
	plainLabels := make([]string, len(pillDefs))
	for i, pd := range pillDefs {
		parts[i] = pd.styled
		plainLabels[i] = pd.label
	}
	sep := muted.Render(" · ")
	plainJoin := strings.Join(plainLabels, " · ")
	var rowPills string
	a.miniPillSpans = a.miniPillSpans[:0]
	if lipgloss.Width(plainJoin) <= innerW {
		rowPills = strings.Join(parts, sep)
		col := 2 // matches left Padding(0, 2)
		for _, pd := range pillDefs {
			pw := lipgloss.Width(pd.label)
			a.miniPillSpans = append(a.miniPillSpans, miniPillSpan{
				action: pd.action,
				startX: col,
				endX:   col + pw,
			})
			col += pw + 3 // " · "
		}
	} else {
		rowPills = muted.Render(truncate(plainJoin, innerW))
	}

	// Optional live synced lyric line
	lyric := ""
	if !isMonitor {
		if a.remoteClient {
			lyric = strings.TrimSpace(a.miniLyric)
		} else {
			lyric = strings.TrimSpace(a.activeLyricText(posSecF))
		}
	}

	// Footer line (or quit confirmation)
	var rowFooter string
	if a.confirmQuit {
		rowFooter = a.renderQuitPrompt(innerW)
	} else if a.statusNotice != "" {
		rowFooter = accent.Render(truncate(a.statusNotice, innerW))
	} else if a.remoteClient {
		rowFooter = muted.Render(truncate("space play · n/N · ←/→ · v vis · e eq · Z full · q detach · Q stop", innerW))
	} else {
		rowFooter = muted.Render(truncate("space play · n/N · ←/→ · v vis · e eq · [/] spd · Z full · q quit", innerW))
	}

	// Calculate space for visualizer, optional lyric & Up Next lines:
	// fixed = top(1) + track(1) + seek(1) + pills(1) + footer(1) = 5 lines.
	extra := max(0, h-5-1) // keep 1-line breathing margin
	showLyric := lyric != "" && extra >= 3
	if showLyric {
		extra--
	}
	upNextCount := 0
	if extra >= 5 {
		upNextCount = min(3, extra-3)
	}
	visH := max(2, min(7, extra-upNextCount))
	if extra < 2 {
		visH = max(1, extra)
	}

	visBlock := a.vis.RenderMini(a.frame, innerW, visH, a.theme)
	seekBlock := a.renderSeekBar(innerW)
	visLines := strings.Count(visBlock, "\n") + 1

	lines := []string{rowTop, trackLine, visBlock, seekBlock}
	a.miniSeekY = 2 + visLines
	if showLyric {
		lines = append(lines, accent.Render("♪ ")+muted.Render(truncate(lyric, max(8, innerW-2))))
	}
	a.miniPillsY = len(lines)
	lines = append(lines, rowPills)
	a.miniUpNextY = len(lines)
	a.miniUpNextCount = upNextCount
	if upNextCount > 0 {
		up := a.upcomingTracks(upNextCount)
		a.miniUpNextCount = len(up)
		for _, it := range up {
			label := it.Title
			if it.Artist != "" {
				label = it.Artist + " — " + it.Title
			}
			lines = append(lines, muted.Render("▸ "+truncate(label, max(8, innerW-2))))
		}
	}
	lines = append(lines, rowFooter)

	content := strings.Join(lines, "\n")
	return lipgloss.NewStyle().Padding(0, 2).Render(content)
}

func miniFmtTime(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

func miniFmtSpeed(speed float64) string {
	s := fmt.Sprintf("%.2f", speed)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s + "x"
}
