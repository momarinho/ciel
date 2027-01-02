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
	Category     string // "" | KEYS | AUDIO | VISUAL | CFG | AI | CLI
	MediaKind    string // kept for compatibility with callers
	DocResults   []DocEntry
	Results      []sidecar.SearchResult
	RetrievalMS  int
	Answer       string
	AnswerMeta   string
	AnswerErr    string
	Cursor       int
	Scroll       int
	ScrollLines  int
	followCursor bool
	Loading      bool
	Err          string
}

func NewSearchModal() *SearchModal {
	return &SearchModal{DocResults: SearchCielDocs("", "")}
}

func (m *SearchModal) Reset() {
	m.Err = ""
	m.Loading = false
	m.RunDocSearch()
}

// RunDocSearch retrieves matching Ciel docs synchronously (offline, <1ms).
func (m *SearchModal) RunDocSearch() {
	m.Loading = false
	m.Err = ""
	m.LastQuery = m.Query
	// If the user edits the query after receiving an answer, keep retrieval live.
	if m.Query == "" {
		m.Answer = ""
		m.AnswerMeta = ""
		m.AnswerErr = ""
	}
	m.DocResults = SearchCielDocs(m.Query, m.Category)
	m.Cursor = 0
	m.Scroll = 0
	m.ScrollLines = 0
	m.followCursor = false
}

// SetDocAnswer stores the LLM-generated RAG answer grounded in retrieved Ciel docs.
func (m *SearchModal) SetDocAnswer(question string, resp sidecar.DocsAskResponse, err error) {
	m.Loading = false
	m.LastQuery = question
	m.ScrollLines = 0
	m.followCursor = false
	if err != nil {
		m.Answer = ""
		m.AnswerMeta = ""
		m.AnswerErr = err.Error()
		return
	}
	m.AnswerErr = ""
	m.Answer = strings.TrimSpace(resp.Answer)
	if resp.RouteTier != "" && resp.ModelName != "" {
		m.AnswerMeta = fmt.Sprintf("%s · %s · %dms", resp.RouteTier, resp.ModelName, resp.LLMMS)
	} else {
		m.AnswerMeta = fmt.Sprintf("%dms", resp.LLMMS)
	}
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
		m.followCursor = false
		return
	}
	m.Err = ""
	m.Results = resp.Results
	m.RetrievalMS = resp.RetrievalMS
	m.Cursor = 0
	m.Scroll = 0
	m.ScrollLines = 0
	m.followCursor = false
}

func (m *SearchModal) Selected() (sidecar.SearchResult, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.Results) {
		return sidecar.SearchResult{}, false
	}
	return m.Results[m.Cursor], true
}

func (m *SearchModal) SelectedDoc() (DocEntry, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.DocResults) {
		return DocEntry{}, false
	}
	return m.DocResults[m.Cursor], true
}

func (m *SearchModal) HandleKey(msg tea.KeyMsg) SearchAction {
	switch msg.String() {
	case "esc":
		return SearchActionClose
	case "tab":
		idx := 0
		for i, c := range docCategories {
			if c == m.Category {
				idx = i
				break
			}
		}
		m.Category = docCategories[(idx+1)%len(docCategories)]
		m.RunDocSearch()
		return SearchActionNone
	case "up", "ctrl+p":
		if m.Cursor > 0 {
			m.Cursor--
		}
		m.followCursor = true
		return SearchActionNone
	case "down", "ctrl+n":
		limit := len(m.DocResults)
		if len(m.Results) > 0 && len(m.DocResults) == 0 {
			limit = len(m.Results)
		}
		if m.Cursor < limit-1 {
			m.Cursor++
		}
		m.followCursor = true
		return SearchActionNone
	case "pgup":
		m.followCursor = false
		m.ScrollLines = max(0, m.ScrollLines-4)
		return SearchActionNone
	case "pgdown":
		m.followCursor = false
		m.ScrollLines += 4
		return SearchActionNone
	case "backspace":
		if len(m.Query) > 0 {
			r := []rune(m.Query)
			m.Query = string(r[:len(r)-1])
			m.Answer = ""
			m.AnswerMeta = ""
			m.AnswerErr = ""
			m.RunDocSearch()
		}
		return SearchActionNone
	case "enter":
		if strings.TrimSpace(m.Query) == "" {
			return SearchActionNone
		}
		m.Loading = true
		m.Answer = ""
		m.AnswerErr = ""
		m.AnswerMeta = ""
		m.DocResults = SearchCielDocs(m.Query, m.Category)
		return SearchActionRun
	default:
		if len(msg.Runes) > 0 {
			m.Query += string(msg.Runes)
			m.Answer = ""
			m.AnswerMeta = ""
			m.AnswerErr = ""
			m.RunDocSearch()
		}
		return SearchActionNone
	}
}

func (m *SearchModal) View(w, h int, p Palette) string {
	accent := lipgloss.NewStyle().Foreground(p.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(p.Fg)
	muted := lipgloss.NewStyle().Foreground(p.Muted)
	peak := lipgloss.NewStyle().Foreground(p.Peak)

	catLabel := "ALL"
	if m.Category != "" {
		catLabel = m.Category
	}
	right := muted.Render(fmt.Sprintf("cat:%s · %d src", catLabel, len(m.DocResults)))
	if m.AnswerMeta != "" && !m.Loading {
		right = muted.Render(m.AnswerMeta)
	} else if m.Loading {
		right = muted.Render("generating answer...")
	} else if len(m.Results) > 0 && len(m.DocResults) == 0 {
		right = muted.Render(fmt.Sprintf("%d hits · %dms", len(m.Results), m.RetrievalMS))
	}

	lines := make([]string, 0, h)
	lines = append(lines, joinLR(accent.Render("CIEL DOCS RAG"), right, w))
	lines = append(lines, fg.Render("> "+truncate(m.Query, max(8, w-4))+"█"))

	if h > 2 {
		switch {
		case m.Loading:
			lines = append(lines, muted.Render("Retrieving Ciel docs + generating answer..."))
		case m.Err != "":
			lines = append(lines, peak.Render("error: "+truncate(m.Err, max(8, w-8))))
		case m.Answer != "" || m.AnswerErr != "" || len(m.DocResults) > 0:
			m.appendDocLines(&lines, w, h, accent, fg, muted, peak)
		case len(m.Results) > 0:
			m.appendMediaLines(&lines, w, h, accent, fg, muted)
		default:
			lines = append(lines, muted.Render("Ask anything about Ciel (PT or EN) and press Enter."))
		}
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}

func (m *SearchModal) appendDocLines(lines *[]string, w, h int, accent, fg, muted, peak lipgloss.Style) {
	availRows := max(1, h-2)
	var bodyLines []string
	if m.Answer != "" {
		bodyLines = append(bodyLines, accent.Render("◆ AI ANSWER"))
		for _, wl := range wrapText(m.Answer, max(16, w-2)) {
			bodyLines = append(bodyLines, fg.Render(wl))
		}
		if len(m.DocResults) > 0 {
			bodyLines = append(bodyLines, "")
			bodyLines = append(bodyLines, muted.Render("Sources:"))
		}
	} else if m.AnswerErr != "" {
		bodyLines = append(bodyLines, peak.Render("! "+truncate(m.AnswerErr, max(12, w-4))))
	}
	selStart, selEnd := 0, 0
	for idx, d := range m.DocResults {
		badge := "[" + d.Category + "]"
		prefix := "  "
		if idx == m.Cursor {
			prefix = "> "
			selStart = len(bodyLines)
		}
		left := prefix + truncate(d.Title, max(8, w-len(badge)-6))
		if m.Answer != "" {
			// Compact cited source cards underneath the AI answer.
			if idx == m.Cursor {
				bodyLines = append(bodyLines, joinLR(accent.Render(left), muted.Render(badge), w))
				for _, wl := range wrapText(d.Summary, max(12, w-4)) {
					bodyLines = append(bodyLines, muted.Render("  "+wl))
				}
				selEnd = len(bodyLines)
			} else {
				bodyLines = append(bodyLines, joinLR(muted.Render(left), muted.Render(badge), w))
			}
			continue
		}
		if idx == m.Cursor {
			bodyLines = append(bodyLines, joinLR(accent.Render(left), muted.Render(badge), w))
			for _, wl := range wrapText(d.Summary, max(12, w-4)) {
				bodyLines = append(bodyLines, fg.Render("  "+wl))
			}
			selEnd = len(bodyLines)
		} else {
			bodyLines = append(bodyLines, joinLR(fg.Render(left), muted.Render(badge), w))
			bodyLines = append(bodyLines, muted.Render("  "+truncate(d.Summary, max(8, w-4))))
		}
	}
	*lines = append(*lines, m.sliceScroll(bodyLines, availRows, selStart, selEnd)...)
}

func (m *SearchModal) appendMediaLines(lines *[]string, w, h int, accent, fg, muted lipgloss.Style) {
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
			for _, wl := range wrapText(r.Snippet, max(12, w-4)) {
				bodyLines = append(bodyLines, fg.Render("  "+wl))
			}
			selEnd = len(bodyLines)
		} else {
			bodyLines = append(bodyLines, joinLR(fg.Render(left), muted.Render(score), w))
			bodyLines = append(bodyLines, muted.Render("  "+truncate(r.Snippet, max(8, w-4))))
		}
	}
	*lines = append(*lines, m.sliceScroll(bodyLines, availRows, selStart, selEnd)...)
}

func (m *SearchModal) sliceScroll(bodyLines []string, availRows, selStart, selEnd int) []string {
	maxScroll := max(0, len(bodyLines)-availRows)
	if m.followCursor {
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
	return bodyLines[m.ScrollLines:end]
}
