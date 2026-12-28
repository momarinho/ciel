package modals

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
)

const (
	eqPresetMenuTTL  = 4500 * time.Millisecond
	eqPresetSideW    = 18
	eqPresetMinSplit = 74
)

type EQAction int

const (
	EQActionNone EQAction = iota
	EQActionChanged
	EQActionSave
	EQActionRevert
)

type EQModal struct {
	Enabled         bool
	Preset          string
	Bands           [audio.EQBandCount]float64
	Cursor          int
	PresetMenuOpen  bool
	PresetMenuUntil time.Time
	PresetCursor    int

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
	m.PresetMenuOpen = false
	m.PresetCursor = m.findPresetIndex(preset)
}

func (m *EQModal) Revert() {
	m.Enabled = m.prevEnabled
	m.Preset = m.prevPreset
	m.Bands = m.prevBands
	m.PresetMenuOpen = false
}

func (m *EQModal) findPresetIndex(name string) int {
	for i, p := range audio.EQPresets {
		if p.Name == name {
			return i
		}
	}
	return 0
}

func (m *EQModal) ShowPresetMenu() {
	m.PresetMenuOpen = true
	m.PresetMenuUntil = time.Now().Add(eqPresetMenuTTL)
	for i, p := range audio.EQPresets {
		if p.Name == m.Preset {
			m.PresetCursor = i
			return
		}
	}
}

func (m *EQModal) ExpirePresetMenu(now time.Time) {
	if m.PresetMenuOpen && !m.PresetMenuUntil.IsZero() && now.After(m.PresetMenuUntil) {
		m.PresetMenuOpen = false
	}
}

func (m *EQModal) HandleKey(msg tea.KeyMsg) EQAction {
	switch msg.String() {
	case "esc", "e":
		m.Revert()
		return EQActionRevert
	case "enter":
		return EQActionSave
	case "left", "h":
		m.PresetMenuOpen = false
		if m.Cursor > 0 {
			m.Cursor--
		}
		return EQActionNone
	case "right", "l":
		m.PresetMenuOpen = false
		if m.Cursor < audio.EQBandCount-1 {
			m.Cursor++
		}
		return EQActionNone
	case "up", "k":
		if m.PresetMenuOpen {
			m.applyPresetAt(m.PresetCursor - 1)
			return EQActionChanged
		}
		if m.Bands[m.Cursor] < 12 {
			m.Bands[m.Cursor] = math.Min(12, m.Bands[m.Cursor]+1)
			m.Enabled = true
			m.Preset = "custom"
		}
		return EQActionChanged
	case "down", "j":
		if m.PresetMenuOpen {
			m.applyPresetAt(m.PresetCursor + 1)
			return EQActionChanged
		}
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

func (m *EQModal) presetScrollStart(visRows int) int {
	if visRows <= 0 {
		return 0
	}
	start := 0
	if m.PresetCursor >= visRows {
		start = m.PresetCursor - visRows + 1
	}
	maxStart := max(0, len(audio.EQPresets)-visRows)
	if start > maxStart {
		start = maxStart
	}
	return start
}

func (m *EQModal) HandleMouse(msg tea.MouseMsg, x0, y0, w, h int) EQAction {
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return EQActionNone
	}
	// Clicking the top-right "[ON] preset: ..." badge toggles the preset list.
	if msg.Y == y0 && msg.X >= x0+max(0, w-28) && msg.X < x0+w {
		if m.PresetMenuOpen {
			m.PresetMenuOpen = false
		} else {
			m.ShowPresetMenu()
		}
		return EQActionNone
	}
	if !m.PresetMenuOpen || w < eqPresetMinSplit {
		return EQActionNone
	}
	sideX0 := x0 + w - eqPresetSideW
	if msg.X < sideX0 || msg.X >= x0+w {
		return EQActionNone
	}
	// Preset rows start at y0 + 2 (title row + "Presets" header row).
	listStartY := y0 + 2
	visRows := max(1, h-2)
	if msg.Y >= listStartY && msg.Y < listStartY+visRows {
		idx := m.presetScrollStart(visRows) + (msg.Y - listStartY)
		if idx >= 0 && idx < len(audio.EQPresets) {
			m.applyPresetAt(idx)
			return EQActionChanged
		}
	}
	return EQActionNone
}

func (m *EQModal) applyPresetAt(idx int) {
	n := len(audio.EQPresets)
	if n == 0 {
		return
	}
	idx = (idx%n + n) % n
	next := audio.EQPresets[idx]
	m.PresetCursor = idx
	m.Preset = next.Name
	m.Bands = next.Bands
	m.Enabled = true
	m.PresetMenuOpen = true
	m.PresetMenuUntil = time.Now().Add(eqPresetMenuTTL)
}

func (m *EQModal) cyclePreset() {
	idx := -1
	for i, p := range audio.EQPresets {
		if p.Name == m.Preset {
			idx = i
			break
		}
	}
	m.applyPresetAt(idx + 1)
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
	showSide := m.PresetMenuOpen && w >= eqPresetMinSplit
	eqW := w
	if showSide {
		eqW = w - eqPresetSideW - 2
	}
	sliderH := max(3, h-3)
	midRow := sliderH / 2
	colW := 5
	totalW := colW * audio.EQBandCount
	padL := strings.Repeat(" ", max(0, (eqW-totalW)/2))

	eqLines := make([]string, 0, h-1)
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
		eqLines = append(eqLines, b.String())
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
	eqLines = append(eqLines, dbRow.String())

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
	eqLines = append(eqLines, freqRow.String())

	if !showSide {
		lines = append(lines, eqLines...)
	} else {
		visRows := max(1, h-2)
		start := m.presetScrollStart(visRows)
		sideLines := make([]string, 0, h-1)
		sideLines = append(sideLines, accent.Render("Presets"))
		for i := 0; i < visRows; i++ {
			idx := start + i
			if idx >= len(audio.EQPresets) {
				sideLines = append(sideLines, "")
				continue
			}
			name := audio.EQPresets[idx].Name
			if idx == m.PresetCursor || name == m.Preset {
				sideLines = append(sideLines, accent.Render("▸ "+truncate(name, eqPresetSideW-2)))
			} else {
				sideLines = append(sideLines, muted.Render("  "+truncate(name, eqPresetSideW-2)))
			}
		}
		for i := 0; i < h-1; i++ {
			left := ""
			if i < len(eqLines) {
				left = eqLines[i]
			}
			right := ""
			if i < len(sideLines) {
				right = sideLines[i]
			}
			lines = append(lines, joinLR(left, lipgloss.NewStyle().Width(eqPresetSideW).Render(right), w))
		}
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}
