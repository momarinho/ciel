package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func formatMMSS(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}

func truncate(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	if maxRunes == 1 {
		return "…"
	}
	return string(r[:maxRunes-1]) + "…"
}

func joinLR(left, right string, width int) string {
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	gap := width - lw - rw
	if gap < 1 {
		return left + " " + right
	}
	return left + strings.Repeat(" ", gap) + right
}

func padRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func miniBar(val, total, w int, t Theme) string {
	filled := 0
	if total > 0 && val > 0 {
		filled = min(w, val*w/total)
	}
	return lipgloss.NewStyle().Foreground(t.Accent).Render(strings.Repeat("█", filled)) +
		lipgloss.NewStyle().Foreground(t.Border).Render(strings.Repeat("░", max(0, w-filled)))
}

func cycleString(options []string, current string, dir int) string {
	idx := 0
	for i, s := range options {
		if s == current {
			idx = i
			break
		}
	}
	next := (idx + dir + len(options)) % len(options)
	return options[next]
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round2(v float64) float64 {
	if v < 0 {
		return float64(int(v*100-0.5)) / 100
	}
	return float64(int(v*100+0.5)) / 100
}

func boolOnOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// marquee smoothly scrolls long single-line text after an initial hold window.
func marquee(s string, maxRunes int, tick int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	step := tick / 12 // ~200ms per cell at 60 FPS
	const hold = 8
	sep := []rune("   ·   ")
	loop := make([]rune, 0, len(r)+len(sep)+len(r))
	loop = append(loop, r...)
	loop = append(loop, sep...)
	cycleLen := len(loop)
	offset := 0
	if step > hold {
		offset = (step - hold) % cycleLen
	}
	loop = append(loop, r...)
	end := min(len(loop), offset+maxRunes)
	return string(loop[offset:end])
}

// sectionHeader renders a clean borderless section rule: "─ Title ──── right".
func sectionHeader(title, right string, width int, titleStyle, rightStyle, lineStyle lipgloss.Style) string {
	left := lineStyle.Render("─ ") + titleStyle.Render(title) + lineStyle.Render(" ")
	if right == "" {
		rem := max(0, width-lipgloss.Width(left))
		return left + lineStyle.Render(strings.Repeat("─", rem))
	}
	rightPart := lineStyle.Render(" ") + rightStyle.Render(right)
	rem := max(1, width-lipgloss.Width(left)-lipgloss.Width(rightPart))
	return left + lineStyle.Render(strings.Repeat("─", rem)) + rightPart
}

func footerHint(key, label string, keyStyle, mutedStyle lipgloss.Style) string {
	if label == "" {
		return keyStyle.Render(key)
	}
	return keyStyle.Render(key) + " " + mutedStyle.Render(label)
}
