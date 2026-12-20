package modals

import (
	"fmt"
	"math"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
)

type EQAction int

const (
	EQActionNone EQAction = iota
	EQActionChanged
	EQActionSave
	EQActionRevert
)

type EQModal struct {
	Enabled bool
	Preset  string
	Bands   [audio.EQBandCount]float64
	Cursor  int

	prevEnabled bool
	prevPreset  string
	prevBands   [audio.EQBandCount]float64
}

func NewEQModal(enabled bool, preset string, bands [audio.EQBandCount]float64) *EQModal {
	if preset == "" {
		preset = "flat"
	}
	return &EQModal{
		Enabled: enabled,
		Preset:  preset,
		Bands:   bands,
	}
}

func (m *EQModal) Open(enabled bool, preset string, bands [audio.EQBandCount]float64) {
	m.Enabled = enabled
	if preset == "" {
		preset = "flat"
	}
	m.Preset = preset
	m.Bands = bands
	m.prevEnabled = enabled
	m.prevPreset = preset
	m.prevBands = bands
}

func (m *EQModal) Revert() {
	m.Enabled = m.prevEnabled
	m.Preset = m.prevPreset
	m.Bands = m.prevBands
}

func (m *EQModal) HandleKey(msg tea.KeyMsg) EQAction {
	switch msg.String() {
	case "esc", "e":
		m.Revert()
		return EQActionRevert
	case "enter":
		return EQActionSave
	case "left", "h":
		if m.Cursor > 0 {
			m.Cursor--
		}
		return EQActionNone
	case "right", "l":
		if m.Cursor < audio.EQBandCount-1 {
			m.Cursor++
		}
		return EQActionNone
	case "up", "k":
		if m.Bands[m.Cursor] < 12 {
			m.Bands[m.Cursor] = math.Min(12, m.Bands[m.Cursor]+1)
			m.Enabled = true
			m.Preset = "custom"
		}
		return EQActionChanged
	case "down", "j":
		if m.Bands[m.Cursor] > -12 {
			m.Bands[m.Cursor] = math.Max(-12, m.Bands[m.Cursor]-1)
			m.Enabled = true
			m.Preset = "custom"
		}
		return EQActionChanged
	case " ", "o":
		m.Enabled = !m.Enabled
		return EQActionChanged
	case "r":
		m.Bands = [audio.EQBandCount]float64{}
		m.Preset = "flat"
		return EQActionChanged
	case "p", "tab":
		m.cyclePreset()
		return EQActionChanged
	}
	return EQActionNone
}

func (m *EQModal) cyclePreset() {
	idx := -1
	for i, p := range audio.EQPresets {
		if p.Name == m.Preset {
			idx = i
			break
		}
	}
	next := audio.EQPresets[(idx+1)%len(audio.EQPresets)]
	m.Preset = next.Name
	m.Bands = next.Bands
	m.Enabled = true
}

func (m *EQModal) View(w, h int, p Palette) string {
	accent := lipgloss.NewStyle().Foreground(p.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(p.Fg)
	muted := lipgloss.NewStyle().Foreground(p.Muted)

	stateStr := "OFF"
	if m.Enabled {
		stateStr = "ON"
	}
	right := fmt.Sprintf("[%s] preset: %s", stateStr, m.Preset)
	lines := make([]string, 0, h)
	lines = append(lines, joinLR(accent.Render("10-BAND EQUALIZER"), muted.Render(right), w))

	// Reserve 1 line for dB values, 1 for freq labels, 1 for title.
	sliderH := max(3, h-3)
	midRow := sliderH / 2
	colW := 5
	totalW := colW * audio.EQBandCount
	padL := strings.Repeat(" ", max(0, (w-totalW)/2))

	for row := 0; row < sliderH; row++ {
		var b strings.Builder
		b.WriteString(padL)
		for i := 0; i < audio.EQBandCount; i++ {
			gain := m.Bands[i]
			// Map +12 dB -> row 0, 0 dB -> midRow, -12 dB -> sliderH-1
			knobRow := int(math.Round((12.0 - gain) / 24.0 * float64(sliderH-1)))
			if knobRow < 0 {
				knobRow = 0
			}
			if knobRow >= sliderH {
				knobRow = sliderH - 1
			}

			isSel := i == m.Cursor
			var cell string
			switch {
			case row == knobRow:
				if isSel {
					cell = accent.Render(" ━━━ ")
				} else {
					cell = fg.Render(" ━━━ ")
				}
			case (row > knobRow && row <= midRow) || (row < knobRow && row >= midRow):
				if m.Enabled {
					cell = accent.Render("  ┃  ")
				} else {
					cell = muted.Render("  ┃  ")
				}
			case row == midRow:
				cell = muted.Render("  ─  ")
			default:
				cell = muted.Render("  │  ")
			}
			b.WriteString(cell)
		}
		lines = append(lines, b.String())
	}

	// dB readout row
	var dbRow strings.Builder
	dbRow.WriteString(padL)
	for i := 0; i < audio.EQBandCount; i++ {
		label := fmt.Sprintf("%+3.0f  ", m.Bands[i])
		if m.Bands[i] == 0 {
			label = "  0  "
		}
		if i == m.Cursor {
			dbRow.WriteString(accent.Render(label))
		} else {
			dbRow.WriteString(muted.Render(label))
		}
	}
	lines = append(lines, dbRow.String())

	// Frequency label row
	var freqRow strings.Builder
	freqRow.WriteString(padL)
	for i, lbl := range audio.EQBandLabels {
		padded := fmt.Sprintf(" %-4s", lbl)
		if i == m.Cursor {
			freqRow.WriteString(accent.Render(padded))
		} else {
			freqRow.WriteString(fg.Render(padded))
		}
	}
	lines = append(lines, freqRow.String())

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}
