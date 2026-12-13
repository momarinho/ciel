package modals

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/sidecar"
)

type LyricsModal struct {
	MediaID      string
	Title        string
	Artist       string
	Chunks       []sidecar.Chunk
	Loading      bool
	Err          string
	Scroll       int
	ManualScroll bool
}

func NewLyricsModal() *LyricsModal {
	return &LyricsModal{}
}

func (m *LyricsModal) SetTrack(mediaID, title, artist string) {
	m.MediaID = mediaID
	m.Title = title
	m.Artist = artist
	m.Chunks = nil
	m.Loading = true
	m.Err = ""
	m.Scroll = 0
	m.ManualScroll = false
}

func (m *LyricsModal) SetChunks(mediaID string, chunks []sidecar.Chunk, err error) {
	if mediaID != m.MediaID {
		return
	}
	m.Loading = false
	if err != nil {
		m.Err = err.Error()
		m.Chunks = nil
		return
	}
	m.Err = ""
	m.Chunks = chunks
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

func (m *LyricsModal) HandleKey(msg tea.KeyMsg) (closed bool) {
	switch msg.String() {
	case "esc", "l":
		return true
	case "up", "k":
		if m.Scroll > 0 {
			m.Scroll--
		}
		m.ManualScroll = true
	case "down", "j":
		m.Scroll++
		m.ManualScroll = true
	case "f", "g":
		m.ManualScroll = false
	}
	return false
}

func (m *LyricsModal) View(w, h int, posSec int, p Palette) string {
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
	modeTag := "[FOLLOW]"
	if m.ManualScroll {
		modeTag = "[SCROLL]"
	}
	header := joinLR(
		accent.Render("LYRICS / TRANSCRIPT · "+truncate(title, max(10, w-34))),
		muted.Render(modeTag),
		w,
	)

	lines := []string{header}
	bodyH := max(1, h-1)

	switch {
	case m.Loading:
		lines = append(lines, muted.Render("Loading chunks from sidecar..."))
	case m.Err != "":
		lines = append(lines, peak.Render("error: "+truncate(m.Err, max(8, w-8))))
	case len(m.Chunks) == 0:
		lines = append(lines, muted.Render("No indexed lyrics/transcript yet. Press i on a track to ingest."))
	default:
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

		for i := 0; i < bodyH; i++ {
			li := m.Scroll + i
			if li >= len(all) {
				break
			}
			rl := all[li]
			switch {
			case rl.text == "":
				lines = append(lines, "")
			case rl.state == 0:
				lines = append(lines, accent.Render(rl.text))
			case rl.state < 0:
				lines = append(lines, muted.Render(rl.text))
			default:
				lines = append(lines, fg.Render(rl.text))
			}
		}
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}
