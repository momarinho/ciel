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

// SearchModal implements ASK CIEL (Ctrl+F): a clean multi-turn local RAG chat
// over Ciel's documentation and live session state (zero LLM, zero API calls).
type SearchModal struct {
	Query        string
	LastQuery    string
	MediaKind    string // kept for compatibility with callers
	Turns        []ChatTurn
	ShowSources  bool
	Results      []sidecar.SearchResult // legacy compatibility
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

// SubmitLocalRAG answers the current query using pure-Go retrieval over Ciel's
// docs and live session state, appending a turn to the conversation history.
func (m *SearchModal) SubmitLocalRAG(snap SessionSnapshot) {
	q := strings.TrimSpace(m.Query)
	if q == "" {
		return
	}
	turn := AnswerCielQuestion(q, snap)
	m.Turns = append(m.Turns, turn)
	m.LastQuery = q
	m.Query = ""
	m.Loading = false
	m.Err = ""
	m.manualScroll = false
}

// SetResults is kept for legacy media search callers/tests.
func (m *SearchModal) SetResults(query string, resp sidecar.SearchResponse, err error) {
	m.Loading = false
	m.LastQuery = query
	if err != nil {
		m.Err = err.Error()
		m.Results = nil
		m.RetrievalMS = 0
		return
	}
	m.Err = ""
	m.Results = resp.Results
	m.RetrievalMS = resp.RetrievalMS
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
	case "ctrl+l":
		m.Turns = nil
		m.Query = ""
		m.ScrollLines = 0
		m.manualScroll = false
		return SearchActionNone
	case "ctrl+s":
		m.ShowSources = !m.ShowSources
		return SearchActionNone
	case "up", "pgup":
		m.manualScroll = true
		step := 2
		if msg.String() == "pgup" {
			step = 5
		}
		m.ScrollLines = max(0, m.ScrollLines-step)
		return SearchActionNone
	case "down", "pgdown":
		m.manualScroll = true
		step := 2
		if msg.String() == "pgdown" {
			step = 5
		}
		m.ScrollLines += step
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
		return SearchActionRun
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

	right := muted.Render("local RAG · no LLM")
	if len(m.Turns) > 0 {
		right = muted.Render(fmt.Sprintf("%d turns · local RAG · no LLM", len(m.Turns)))
	}

	lines := make([]string, 0, h)
	lines = append(lines, joinLR(accent.Render("ASK CIEL"), right, w))
	lines = append(lines, fg.Render("> "+truncate(m.Query, max(8, w-4))+"█"))

	if h > 2 {
		availRows := max(1, h-2)
		switch {
		case m.Err != "":
			lines = append(lines, peak.Render("error: "+truncate(m.Err, max(8, w-8))))
		case len(m.Turns) == 0:
			lines = append(lines, muted.Render("Ask anything about Ciel (shortcuts, EQ, Studio, daemon, config, or your active session)."))
			if h > 4 {
				lines = append(lines, muted.Render("Examples: \"como uso o equalizador power-metal?\" · \"qual tema estou usando?\" · \"how does the daemon work?\""))
			}
		default:
			var bodyLines []string
			for ti, t := range m.Turns {
				if ti > 0 {
					bodyLines = append(bodyLines, "")
				}
				userLabel := "you > "
				botLabel := "ciel > "
				if t.IsPT {
					userLabel = "você > "
				}
				qWrapped := wrapText(userLabel+t.Question, max(16, w-2))
				for _, wl := range qWrapped {
					bodyLines = append(bodyLines, muted.Render(wl))
				}
				aWrapped := wrapText(botLabel+t.Answer, max(16, w-2))
				for i, wl := range aWrapped {
					if i > 0 {
						wl = "  " + wl
					}
					bodyLines = append(bodyLines, fg.Render(wl))
				}
				if len(t.Sources) > 0 {
					names := make([]string, len(t.Sources))
					for i, s := range t.Sources {
						names[i] = s.Title
					}
					srcPrefix := "  sources: "
					if t.IsPT {
						srcPrefix = "  fontes: "
					}
					bodyLines = append(bodyLines, accent.Render(truncate(fmt.Sprintf("%s%s · %dms", srcPrefix, strings.Join(names, ", "), t.ElapsedMS), w)))
					if m.ShowSources && ti == len(m.Turns)-1 {
						for _, s := range t.Sources {
							for _, wl := range wrapText("["+s.Category+"] "+s.Summary, max(14, w-4)) {
								bodyLines = append(bodyLines, muted.Render("    "+wl))
							}
						}
					}
				}
			}

			maxScroll := max(0, len(bodyLines)-availRows)
			if !m.manualScroll {
				m.ScrollLines = maxScroll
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
