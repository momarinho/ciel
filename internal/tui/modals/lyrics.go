package modals

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/sidecar"
)

type LyricsAction int

const (
	LyricsActionNone LyricsAction = iota
	LyricsActionClose
	LyricsActionSeek
	LyricsActionRefresh
)

type LyricsModal struct {
	MediaID      string
	Title        string
	Artist       string
	Lines        []provider.LyricLine
	Source       string
	Synced       bool
	Chunks       []sidecar.Chunk
	ShowChunks   bool
	Loading      bool
	Err          string
	Scroll       int
	Cursor       int
	ManualScroll bool
	SeekTarget   int
}

func NewLyricsModal() *LyricsModal {
	return &LyricsModal{}
}

func (m *LyricsModal) SetTrack(mediaID, title, artist string) {
	m.MediaID = mediaID
	m.Title = title
	m.Artist = artist
	m.Lines = nil
	m.Source = ""
	m.Synced = false
	m.Chunks = nil
	m.ShowChunks = false
	m.Loading = true
	m.Err = ""
	m.Scroll = 0
	m.Cursor = 0
	m.ManualScroll = false
	m.SeekTarget = 0
}

func (m *LyricsModal) SetLyrics(mediaID string, data provider.LyricsData, err error) {
	if mediaID != m.MediaID {
		return
	}
	m.Loading = false
	if err != nil {
		if len(m.Chunks) == 0 {
			m.Err = err.Error()
		}
		m.Lines = nil
		m.Source = ""
		m.Synced = false
		return
	}
	m.Err = ""
	m.Lines = data.Lines
	m.Source = data.Source
	m.Synced = data.Synced
	m.ShowChunks = false
	m.Cursor = 0
}

func (m *LyricsModal) SetChunks(mediaID string, chunks []sidecar.Chunk, err error) {
	if mediaID != m.MediaID {
		return
	}
	if len(m.Lines) == 0 {
		m.Loading = false
	}
	if err != nil {
		if len(m.Lines) == 0 && m.Err == "" {
			m.Err = err.Error()
		}
		m.Chunks = nil
		return
	}
	if len(chunks) > 0 {
		m.Err = ""
	}
	m.Chunks = chunks
	if len(m.Lines) == 0 && len(chunks) > 0 {
		m.ShowChunks = true
	}
}

func (m *LyricsModal) ActiveLineIndex(posSec float64) int {
	if len(m.Lines) == 0 || !m.Synced {
		return -1
	}
	active := -1
	for i, l := range m.Lines {
		if l.Timed && l.TimeSec <= posSec+0.15 {
			active = i
		} else if l.Timed && l.TimeSec > posSec+0.15 {
			break
		}
	}
	return active
}

func (m *LyricsModal) ActiveChunkIndex(posSec int) int {
	if len(m.Chunks) == 0 {
		return -1
	}
	for i, ch := range m.Chunks {
		if ch.StartSec <= posSec && posSec <= ch.EndSec {
			return i
		}
	}
	last := -1
	for i, ch := range m.Chunks {
		if ch.StartSec > 0 && ch.StartSec <= posSec {
			last = i
		}
	}
	return last
}

// HandleKey processes keys in the Lyrics / Transcript overlay.
func (m *LyricsModal) HandleKey(msg tea.KeyMsg) LyricsAction {
	switch msg.String() {
	case "esc", "l":
		return LyricsActionClose
	case "r":
		return LyricsActionRefresh
	case "tab":
		if len(m.Lines) > 0 && len(m.Chunks) > 0 {
			m.ShowChunks = !m.ShowChunks
			m.Scroll = 0
			m.Cursor = 0
			m.ManualScroll = false
		}
	case "up", "k":
		if m.Cursor > 0 {
			m.Cursor--
		}
		if m.Scroll > 0 && m.Cursor < m.Scroll {
			m.Scroll = m.Cursor
		} else if m.ShowChunks && m.Scroll > 0 {
			m.Scroll--
		}
		m.ManualScroll = true
	case "down", "j":
		if !m.ShowChunks && len(m.Lines) > 0 {
			if m.Cursor < len(m.Lines)-1 {
				m.Cursor++
			}
		} else {
			m.Scroll++
		}
		m.ManualScroll = true
	case "f", "g":
		m.ManualScroll = false
	case "enter":
		if !m.ShowChunks && m.Cursor >= 0 && m.Cursor < len(m.Lines) && m.Lines[m.Cursor].Timed {
			m.SeekTarget = int(m.Lines[m.Cursor].TimeSec)
			m.ManualScroll = false
			return LyricsActionSeek
		}
	}
	return LyricsActionNone
}

func (m *LyricsModal) View(w, h int, posSec int, p Palette) string {
	return m.ViewPrecise(w, h, float64(posSec), p)
}

func (m *LyricsModal) ViewPrecise(w, h int, posSec float64, p Palette) string {
	accent := lipgloss.NewStyle().Foreground(p.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(p.Fg)
	muted := lipgloss.NewStyle().Foreground(p.Muted)
	peak := lipgloss.NewStyle().Foreground(p.Peak)

	title := m.Title
	if m.Artist != "" {
		title = m.Artist + " — " + m.Title
	}
	if title == "" {
		title = "No track selected"
	}

	var badges []string
	if m.ShowChunks && len(m.Chunks) > 0 {
		badges = append(badges, "INDEX")
	} else if m.Source != "" {
		if m.Synced {
			badges = append(badges, m.Source+"·sync")
		} else {
			badges = append(badges, m.Source)
		}
	}
	if m.ManualScroll {
		badges = append(badges, "SCROLL")
	} else {
		badges = append(badges, "FOLLOW")
	}
	right := "[" + strings.Join(badges, " · ") + "]"
	header := joinLR(
		accent.Render("LYRICS · "+truncate(title, max(10, w-len(right)-14))),
		muted.Render(right),
		w,
	)

	lines := []string{header}
	bodyH := max(1, h-1)

	useChunks := m.ShowChunks || (len(m.Lines) == 0 && len(m.Chunks) > 0)

	switch {
	case m.Loading && len(m.Lines) == 0 && len(m.Chunks) == 0:
		lines = append(lines, muted.Render("Fetching synced lyrics / captions..."))
	case useChunks && len(m.Chunks) > 0:
		lines = append(lines, m.renderChunks(w, bodyH, int(posSec), accent, fg, muted)...)
	case len(m.Lines) > 0:
		lines = append(lines, m.renderLines(w, bodyH, posSec, accent, fg, muted)...)
	case m.Err != "":
		lines = append(lines, peak.Render("no lyrics: "+truncate(m.Err, max(8, w-12))))
		lines = append(lines, muted.Render("Press r to retry, or i to run local Whisper ingestion."))
	default:
		lines = append(lines, muted.Render("No lyrics yet. Press r to fetch or i to ingest."))
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}

func (m *LyricsModal) renderLines(w, bodyH int, posSec float64, accent, fg, muted lipgloss.Style) []string {
	activeIdx := m.ActiveLineIndex(posSec)
	if !m.ManualScroll && activeIdx >= 0 {
		m.Cursor = activeIdx
		m.Scroll = max(0, activeIdx-bodyH/2)
	}
	if m.ManualScroll {
		if m.Cursor < m.Scroll {
			m.Scroll = m.Cursor
		} else if m.Cursor >= m.Scroll+bodyH {
			m.Scroll = m.Cursor - bodyH + 1
		}
	}
	maxScroll := max(0, len(m.Lines)-bodyH)
	if m.Scroll > maxScroll {
		m.Scroll = maxScroll
	}

	out := make([]string, 0, bodyH)
	for i := 0; i < bodyH; i++ {
		idx := m.Scroll + i
		if idx >= len(m.Lines) {
			break
		}
		l := m.Lines[idx]
		prefix := "  "
		if m.ManualScroll && idx == m.Cursor {
			prefix = "▸ "
		} else if idx == activeIdx {
			prefix = "▸ "
		}
		ts := ""
		if l.Timed {
			ts = fmt.Sprintf("[%s] ", formatMMSS(int(l.TimeSec)))
		}
		text := truncate(prefix+ts+l.Text, max(8, w-2))

		switch {
		case idx == activeIdx:
			out = append(out, accent.Render(text))
		case m.ManualScroll && idx == m.Cursor:
			out = append(out, fg.Bold(true).Render(text))
		case activeIdx >= 0 && idx < activeIdx:
			out = append(out, muted.Render(text))
		default:
			out = append(out, fg.Render(text))
		}
	}
	return out
}

func (m *LyricsModal) renderChunks(w, bodyH, posSec int, accent, fg, muted lipgloss.Style) []string {
	activeIdx := m.ActiveChunkIndex(posSec)
	type renderedLine struct {
		text  string
		state int // -1 past, 0 active, 1 upcoming
	}
	var all []renderedLine
	activeLine := 0

	for idx, ch := range m.Chunks {
		state := 1
		if activeIdx >= 0 {
			if idx < activeIdx {
				state = -1
			} else if idx == activeIdx {
				state = 0
				activeLine = len(all)
			}
		}
		ts := fmt.Sprintf("[%s] ", formatMMSS(ch.StartSec))
		subLines := strings.Split(strings.TrimSpace(ch.Content), "\n")
		for j, sl := range subLines {
			prefix := ts
			if j > 0 {
				prefix = strings.Repeat(" ", len(ts))
			}
			all = append(all, renderedLine{
				text:  truncate(prefix+strings.TrimSpace(sl), max(8, w-2)),
				state: state,
			})
		}
		all = append(all, renderedLine{text: "", state: 1})
	}

	if !m.ManualScroll && activeIdx >= 0 {
		m.Scroll = max(0, activeLine-bodyH/3)
	}
	maxScroll := max(0, len(all)-bodyH)
	if m.Scroll > maxScroll {
		m.Scroll = maxScroll
	}

	out := make([]string, 0, bodyH)
	for i := 0; i < bodyH; i++ {
		li := m.Scroll + i
		if li >= len(all) {
			break
		}
		rl := all[li]
		switch {
		case rl.text == "":
			out = append(out, "")
		case rl.state == 0:
			out = append(out, accent.Render(rl.text))
		case rl.state < 0:
			out = append(out, muted.Render(rl.text))
		default:
			out = append(out, fg.Render(rl.text))
		}
	}
	return out
}
