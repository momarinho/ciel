package modals

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/sidecar"
)

type CopilotAction int

const (
	CopilotActionNone CopilotAction = iota
	CopilotActionClose
	CopilotActionSubmit
	CopilotActionJumpCitation
)

type CopilotModal struct {
	Input          string
	LastPrompt     string
	Loading        bool
	Err            string
	LastResponse   *sidecar.AgentCommandResponse
	ExecutionNote  string
	CitationCursor int
	Scroll         int
	followCitation bool
}

func NewCopilotModal() *CopilotModal {
	return &CopilotModal{}
}

func (m *CopilotModal) Reset() {
	m.Err = ""
	m.Loading = false
}

func (m *CopilotModal) SetResult(prompt string, resp sidecar.AgentCommandResponse, note string, err error) {
	m.Loading = false
	m.LastPrompt = prompt
	m.CitationCursor = 0
	m.Scroll = 0
	m.followCitation = false
	if err != nil {
		m.Err = err.Error()
		m.LastResponse = nil
		m.ExecutionNote = ""
		return
	}
	m.Err = ""
	r := resp
	m.LastResponse = &r
	m.ExecutionNote = note
}

func (m *CopilotModal) SelectedCitation() (sidecar.Citation, bool) {
	if m.LastResponse == nil || len(m.LastResponse.Action.Citations) == 0 {
		return sidecar.Citation{}, false
	}
	if m.CitationCursor < 0 || m.CitationCursor >= len(m.LastResponse.Action.Citations) {
		return sidecar.Citation{}, false
	}
	return m.LastResponse.Action.Citations[m.CitationCursor], true
}

func (m *CopilotModal) HandleKey(msg tea.KeyMsg) CopilotAction {
	switch msg.String() {
	case "esc":
		return CopilotActionClose
	case "up", "ctrl+p":
		if m.CitationCursor > 0 {
			m.CitationCursor--
		}
		m.followCitation = true
		return CopilotActionNone
	case "down", "ctrl+n":
		if m.LastResponse != nil && m.CitationCursor < len(m.LastResponse.Action.Citations)-1 {
			m.CitationCursor++
		}
		m.followCitation = true
		return CopilotActionNone
	case "pgup":
		m.followCitation = false
		m.Scroll = max(0, m.Scroll-4)
		return CopilotActionNone
	case "pgdown":
		m.followCitation = false
		m.Scroll += 4
		return CopilotActionNone
	case "backspace":
		if len(m.Input) > 0 {
			r := []rune(m.Input)
			m.Input = string(r[:len(r)-1])
		}
		return CopilotActionNone
	case "enter":
		trimmed := strings.TrimSpace(m.Input)
		if (trimmed != "" && m.Input != m.LastPrompt) || m.LastResponse == nil {
			if trimmed == "" {
				return CopilotActionNone
			}
			m.Loading = true
			return CopilotActionSubmit
		}
		if _, ok := m.SelectedCitation(); ok {
			return CopilotActionJumpCitation
		}
		if trimmed != "" {
			m.Loading = true
			return CopilotActionSubmit
		}
		return CopilotActionNone
	default:
		if len(msg.Runes) > 0 {
			m.Input += string(msg.Runes)
		}
		return CopilotActionNone
	}
}

func (m *CopilotModal) View(w, h int, p Palette) string {
	accent := lipgloss.NewStyle().Foreground(p.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(p.Fg)
	muted := lipgloss.NewStyle().Foreground(p.Muted)
	peak := lipgloss.NewStyle().Foreground(p.Peak)

	right := muted.Render("local → repair → cloud")
	if m.LastResponse != nil && !m.Loading && m.Err == "" {
		tel := m.LastResponse.Telemetry
		right = muted.Render(fmt.Sprintf("%s · %s · %dms/%dms", tel.RouteTier, tel.ModelName, tel.RetrievalMS, tel.LLMMS))
	}

	lines := make([]string, 0, h)
	lines = append(lines, joinLR(accent.Render("AI COPILOT"), right, w))
	lines = append(lines, fg.Render("> "+truncate(m.Input, max(8, w-4))+"█"))

	if h > 2 {
		switch {
		case m.Loading:
			lines = append(lines, muted.Render("Thinking with Hybrid Search + guardrails..."))
		case m.Err != "":
			lines = append(lines, peak.Render("error: "+truncate(m.Err, max(8, w-8))))
		case m.LastResponse == nil:
			lines = append(lines, muted.Render("Ask to queue tracks, jump to a topic/timestamp, or summarize a segment."))
		default:
			availRows := max(1, h-2)
			var bodyLines []string
			if m.ExecutionNote != "" {
				bodyLines = append(bodyLines, accent.Render("✓ "+truncate(m.ExecutionNote, max(8, w-4))))
			}
			if m.LastResponse.Error != "" {
				bodyLines = append(bodyLines, peak.Render("! "+truncate(m.LastResponse.Error, max(8, w-4))))
			}
			act := m.LastResponse.Action
			if act.Summary != "" {
				for _, wl := range wrapText(act.Summary, max(16, w-2)) {
					bodyLines = append(bodyLines, fg.Render(wl))
				}
			}
			selStart, selEnd := 0, 0
			for i, cit := range act.Citations {
				if i == m.CitationCursor {
					selStart = len(bodyLines)
					full := fmt.Sprintf("> [%s-%s] %s", formatMMSS(cit.StartSec), formatMMSS(cit.EndSec), cit.Quote)
					wrapped := wrapText(full, max(16, w-2))
					for wi, wl := range wrapped {
						if wi > 0 {
							wl = "  " + wl
						}
						bodyLines = append(bodyLines, accent.Render(wl))
					}
					selEnd = len(bodyLines)
				} else {
					line := fmt.Sprintf("  [%s-%s] %s", formatMMSS(cit.StartSec), formatMMSS(cit.EndSec), cit.Quote)
					bodyLines = append(bodyLines, muted.Render(truncate(line, w)))
				}
			}

			maxScroll := max(0, len(bodyLines)-availRows)
			if m.followCitation && selEnd > selStart {
				if selStart < m.Scroll {
					m.Scroll = selStart
				}
				if selEnd > m.Scroll+availRows {
					m.Scroll = selEnd - availRows
				}
			}
			if m.Scroll < 0 {
				m.Scroll = 0
			}
			if m.Scroll > maxScroll {
				m.Scroll = maxScroll
			}
			end := min(len(bodyLines), m.Scroll+availRows)
			lines = append(lines, bodyLines[m.Scroll:end]...)
		}
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}

func wrapText(text string, width int) []string {
	if width <= 0 {
		return []string{text}
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	var out []string
	cur := words[0]
	for _, w := range words[1:] {
		if len([]rune(cur))+1+len([]rune(w)) <= width {
			cur += " " + w
		} else {
			out = append(out, cur)
			cur = w
		}
	}
	return append(out, cur)
}
