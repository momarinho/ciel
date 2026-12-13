package modals

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/sidecar"
)

var (
	sparkLeftBits  = [4]uint8{0x40, 0x04, 0x02, 0x01}
	sparkRightBits = [4]uint8{0x80, 0x20, 0x10, 0x08}
)

// BrailleSparkline renders integer values into a single-row Unicode Braille sparkline.
func BrailleSparkline(values []int, width int) string {
	if width <= 0 {
		return ""
	}
	if len(values) == 0 {
		return strings.Repeat("⣀", width)
	}

	maxSamples := width * 2
	if len(values) > maxSamples {
		values = values[len(values)-maxSamples:]
	}

	maxVal := 1
	for _, v := range values {
		if v > maxVal {
			maxVal = v
		}
	}

	level := func(v int) int {
		if v <= 0 {
			return 0
		}
		l := (v * 3) / maxVal
		if l < 1 {
			l = 1
		}
		if l > 3 {
			l = 3
		}
		return l
	}

	var out strings.Builder
	cells := (len(values) + 1) / 2
	for i := 0; i < cells; i++ {
		var bits uint8
		l := level(values[i*2])
		for row := 0; row <= l; row++ {
			bits |= sparkLeftBits[row]
		}
		if i*2+1 < len(values) {
			r := level(values[i*2+1])
			for row := 0; row <= r; row++ {
				bits |= sparkRightBits[row]
			}
		}
		out.WriteRune(rune(0x2800 + int(bits)))
	}
	return out.String()
}

type TelemetryModal struct {
	Logs    []sidecar.TelemetryLog
	Loading bool
	Err     string
	Scroll  int
}

func NewTelemetryModal() *TelemetryModal {
	return &TelemetryModal{}
}

func (m *TelemetryModal) SetLogs(logs []sidecar.TelemetryLog, err error) {
	m.Loading = false
	if err != nil {
		m.Err = err.Error()
		return
	}
	m.Err = ""
	m.Logs = logs
	m.Scroll = 0
}

func (m *TelemetryModal) HandleKey(msg tea.KeyMsg) (closed bool, wantRefresh bool) {
	switch msg.String() {
	case "esc", "d":
		return true, false
	case "r":
		m.Loading = true
		return false, true
	case "up", "k":
		if m.Scroll > 0 {
			m.Scroll--
		}
	case "down", "j":
		if m.Scroll < len(m.Logs)-1 {
			m.Scroll++
		}
	}
	return false, false
}

func (m *TelemetryModal) View(w, h int, p Palette) string {
	accent := lipgloss.NewStyle().Foreground(p.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(p.Fg)
	muted := lipgloss.NewStyle().Foreground(p.Muted)
	peak := lipgloss.NewStyle().Foreground(p.Peak)

	passCnt, repCnt, totalLLM := 0, 0, 0
	latencies := make([]int, 0, len(m.Logs))
	for i := len(m.Logs) - 1; i >= 0; i-- {
		l := m.Logs[i]
		if l.GuardrailOK == 1 {
			passCnt++
		}
		if l.Repaired == 1 {
			repCnt++
		}
		totalLLM += l.LLMMS
		latencies = append(latencies, l.LLMMS)
	}

	stats := "no runs yet"
	if len(m.Logs) > 0 {
		stats = fmt.Sprintf("%d runs · pass %d%% · rep %d · avg %dms",
			len(m.Logs), passCnt*100/len(m.Logs), repCnt, totalLLM/len(m.Logs))
	}

	lines := []string{
		joinLR(accent.Render("TELEMETRY & GUARDRAILS"), muted.Render(stats), w),
		muted.Render("LLM ms ") + accent.Render(BrailleSparkline(latencies, min(24, max(8, w-10)))),
	}

	if h > 2 {
		switch {
		case m.Loading:
			lines = append(lines, muted.Render("Refreshing telemetry_logs..."))
		case m.Err != "":
			lines = append(lines, peak.Render("error: "+truncate(m.Err, max(8, w-8))))
		case len(m.Logs) == 0:
			lines = append(lines, muted.Render("No agent runs recorded yet. Press a to open AI Copilot."))
		default:
			lines = append(lines, muted.Render(truncate("TIER           MODEL         RET/LLM   TOK   GRD  RRF    QUERY", w)))
			avail := max(1, h-len(lines))
			maxScroll := max(0, len(m.Logs)-avail)
			if m.Scroll > maxScroll {
				m.Scroll = maxScroll
			}
			for i := 0; i < avail; i++ {
				idx := m.Scroll + i
				if idx >= len(m.Logs) {
					break
				}
				l := m.Logs[idx]
				grd := "OK"
				if l.GuardrailOK == 0 {
					grd = "FB"
				}
				row := fmt.Sprintf("%-14s %-13s %3d/%-4d %4d  %-3s  %.3f  %s",
					truncate(l.RouteTier, 14),
					truncate(l.ModelName, 13),
					l.RetrievalMS,
					l.LLMMS,
					l.TokensIn+l.TokensOut,
					grd,
					l.TopRRFScore,
					l.Query,
				)
				lines = append(lines, fg.Render(truncate(row, w)))
			}
		}
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}
