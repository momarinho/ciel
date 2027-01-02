package modals

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/sidecar"
)

type SearchAction int

const (
	SearchActionNone SearchAction = iota
	SearchActionClose
	SearchActionRun
	SearchActionSelect
)

type SearchModal struct {
	Query        string
	LastQuery    string
	MediaKind    string // "" | "music" | "spoken"
	Results      []sidecar.SearchResult
	RetrievalMS  int
	Cursor       int
	Scroll       int
	ScrollLines  int
	manualScroll bool
	Loading      bool
	Err          string
}

func NewSearchModal() *SearchModal {
	return &SearchModal{}
}

func (m *SearchModal) Reset() {
	m.Err = ""
	m.Loading = false
}

func (m *SearchModal) SetResults(query string, resp sidecar.SearchResponse, err error) {
	m.Loading = false
	m.LastQuery = query
	if err != nil {
		m.Err = err.Error()
		m.Results = nil
		m.RetrievalMS = 0
		m.Cursor = 0
		m.Scroll = 0
		m.ScrollLines = 0
		m.manualScroll = false
		return
	}
	m.Err = ""
	m.Results = resp.Results
	m.RetrievalMS = resp.RetrievalMS
	m.Cursor = 0
	m.Scroll = 0
	m.ScrollLines = 0
	m.manualScroll = false
}

func (m *SearchModal) Selected() (sidecar.SearchResult, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.Results) {
		return sidecar.SearchResult{}, false
	}
	return m.Results[m.Cursor], true
}

func (m *SearchModal) HandleKey(msg tea.KeyMsg) SearchAction {
	switch msg.String() {
	case "esc":
		return SearchActionClose
	case "tab":
		switch m.MediaKind {
		case "":
			m.MediaKind = "music"
		case "music":
			m.MediaKind = "spoken"
		default:
			m.MediaKind = ""
		}
		if strings.TrimSpace(m.Query) != "" {
			m.Loading = true
			return SearchActionRun
		}
		return SearchActionNone
	case "up", "ctrl+p":
		if m.Cursor > 0 {
			m.Cursor--
			m.manualScroll = false
		}
		return SearchActionNone
	case "down", "ctrl+n":
		if m.Cursor < len(m.Results)-1 {
			m.Cursor++
			m.manualScroll = false
		}
		return SearchActionNone
	case "pgup":
		m.manualScroll = true
		m.ScrollLines = max(0, m.ScrollLines-4)
		return SearchActionNone
	case "pgdown":
		m.manualScroll = true
		m.ScrollLines += 4
		return SearchActionNone
	case "backspace":
		if len(m.Query) > 0 {
			r := []rune(m.Query)
			m.Query = string(r[:len(r)-1])
		}
		return SearchActionNone
	case "enter":
		if strings.TrimSpace(m.Query) == "" {
			return SearchActionNone
		}
		if m.Query != m.LastQuery || len(m.Results) == 0 {
			m.Loading = true
			return SearchActionRun
		}
		return SearchActionSelect
	default:
		if len(msg.Runes) > 0 {
			m.Query += string(msg.Runes)
		}
		return SearchActionNone
	}
}

func (m *SearchModal) View(w, h int, p Palette) string {
	accent := lipgloss.NewStyle().Foreground(p.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(p.Fg)
	muted := lipgloss.NewStyle().Foreground(p.Muted)
	peak := lipgloss.NewStyle().Foreground(p.Peak)

	filterLabel := "ALL"
	if m.MediaKind != "" {
		filterLabel = strings.ToUpper(m.MediaKind)
	}
	right := muted.Render("filter:" + filterLabel)
	if m.LastQuery != "" && !m.Loading && m.Err == "" {
		right = muted.Render(fmt.Sprintf("filter:%s · %d hits · %dms", filterLabel, len(m.Results), m.RetrievalMS))
	}

	lines := make([]string, 0, h)
	lines = append(lines, joinLR(accent.Render("HYBRID SEARCH"), right, w))
	lines = append(lines, fg.Render("> "+truncate(m.Query, max(8, w-4))+"█"))

	if h > 2 {
		switch {
		case m.Loading:
			lines = append(lines, muted.Render("Searching BM25 + sqlite-vec..."))
		case m.Err != "":
			lines = append(lines, peak.Render("error: "+truncate(m.Err, max(8, w-8))))
		case len(m.Results) == 0 && m.LastQuery != "":
			lines = append(lines, muted.Render("No matching chunks found."))
		case len(m.Results) == 0:
			lines = append(lines, muted.Render("Type a query and press Enter. Tab cycles ALL/MUSIC/SPOKEN."))
		default:
			availRows := max(1, h-2)
			var bodyLines []string
			selStart, selEnd := 0, 0
			for idx, r := range m.Results {
				prefix := "  "
				if idx == m.Cursor {
					prefix = "> "
					selStart = len(bodyLines)
				}
				label := r.Title
				if r.Artist != "" {
					label = r.Artist + " — " + r.Title
				}
				score := fmt.Sprintf("RRF:%.4f B#%d V#%d", r.RRFScore, r.BM25Rank, r.VecRank)
				left := fmt.Sprintf("%s[%s] %s", prefix, formatMMSS(r.StartSec), truncate(label, max(8, w-len(score)-12)))
				if idx == m.Cursor {
					bodyLines = append(bodyLines, joinLR(accent.Render(left), muted.Render(score), w))
					wrapped := wrapText(r.Snippet, max(12, w-4))
					if len(wrapped) == 0 {
						bodyLines = append(bodyLines, muted.Render("  "))
					} else {
						for _, wl := range wrapped {
							bodyLines = append(bodyLines, fg.Render("  "+wl))
						}
					}
					selEnd = len(bodyLines)
				} else {
					bodyLines = append(bodyLines, joinLR(fg.Render(left), muted.Render(score), w))
					bodyLines = append(bodyLines, muted.Render("  "+truncate(r.Snippet, max(8, w-4))))
				}
			}

			maxScroll := max(0, len(bodyLines)-availRows)
			if !m.manualScroll {
				if selStart < m.ScrollLines {
					m.ScrollLines = selStart
				}
				if selEnd > m.ScrollLines+availRows {
					m.ScrollLines = selEnd - availRows
				}
			}
			if m.ScrollLines < 0 {
				m.ScrollLines = 0
			}
			if m.ScrollLines > maxScroll {
				m.ScrollLines = maxScroll
			}
			end := min(len(bodyLines), m.ScrollLines+availRows)
			lines = append(lines, bodyLines[m.ScrollLines:end]...)
		}
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}
