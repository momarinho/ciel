package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/config"
)

func (a *App) renderVisStudio(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	line := lipgloss.NewStyle().Foreground(a.theme.Border)

	l1, l2 := a.ensureStudioLayers()
	fields := a.studioFields()
	if a.studioCursor >= len(fields) {
		a.studioCursor = max(0, len(fields)-1)
	}
	right := fmt.Sprintf("%d/%d", max(1, a.studioCursor+1), len(fields))
	title := "Visualizer Studio · " + a.studioCfg.Name
	if a.frame.RMS < 0.015 && a.frame.Bass < 0.015 {
		title += " · demo"
	}
	header := sectionHeader(title, right, w, accent, muted, line)
	if a.studioEditing && a.studioCursor == -1 {
		return header + "\n" + accent.Render("Import Share Code (cielvis1:...): ") + fg.Render(truncate(a.studioInput, max(8, w-38))+"█")
	}

	var tabParts []string
	for i, name := range studioTabNames {
		label := name
		if i == 1 {
			label = "L1: " + l1.Style
		} else if i == 2 {
			label = "L2: " + l2.Style
		}
		if i == a.studioTab {
			tabParts = append(tabParts, accent.Render("["+label+"]"))
		} else {
			tabParts = append(tabParts, muted.Render(label))
		}
	}
	tabStrip := joinLR(strings.Join(tabParts, "  "), muted.Render("Tab / 1-3"), w)

	leftW := w
	rightW := 0
	split := w >= 78
	if split {
		rightW = clampInt(w/3, 24, 34)
		leftW = w - rightW - 3
	}

	avail := max(1, h-2)
	start := 0
	if a.studioCursor >= avail {
		start = a.studioCursor - avail + 1
	}
	leftLines := make([]string, 0, avail)
	for i := start; i < len(fields) && len(leftLines) < avail; i++ {
		f := fields[i]
		lbl := padRight(truncate(f.label, 14), 14)
		valAvail := max(8, leftW-18)
		val := f.value(a)
		if a.studioEditing && i == a.studioCursor {
			val = a.studioInput + "█"
		} else if f.kind != stText {
			val = "< " + truncate(val, max(4, valAvail-4)) + " >"
		} else {
			val = truncate(val, valAvail)
		}
		row := lbl + "  " + val
		if i == a.studioCursor {
			leftLines = append(leftLines, accent.Render("▸ "+truncate(row, max(8, leftW-2))))
		} else {
			leftLines = append(leftLines, fg.Render("  "+truncate(row, max(8, leftW-2))))
		}
	}

	if !split {
		lines := append([]string{header, tabStrip}, leftLines...)
		for len(lines) < h {
			lines = append(lines, "")
		}
		return strings.Join(lines[:h], "\n")
	}

	swatchW := min(14, max(6, rightW-10))
	gradBar := func(colors []string) string {
		styles := customGradientStyles(swatchW, colors, a.theme)
		var g strings.Builder
		for _, st := range styles {
			g.WriteString(st.Render("█"))
		}
		return g.String()
	}

	l1Name, l2Name := "L1", "L2"
	if a.studioCfg.Swap && l2.Style != "none" {
		l1Name, l2Name = "L2", "L1"
	}
	layoutDesc := l1Name + " full"
	if l2.Style != "none" && a.studioCfg.Layout != "single" {
		switch a.studioCfg.Layout {
		case "split-v":
			layoutDesc = fmt.Sprintf("[%s %d%% | %s %d%%]", l1Name, a.studioCfg.Split, l2Name, 100-a.studioCfg.Split)
		case "split-h":
			layoutDesc = fmt.Sprintf("%s %d%% / %s %d%%", l1Name, a.studioCfg.Split, l2Name, 100-a.studioCfg.Split)
		default:
			bm := a.studioCfg.Blend
			if bm == "" {
				bm = "over"
			}
			layoutDesc = fmt.Sprintf("%s %s %s", l2Name, bm, l1Name)
		}
	}

	slug := config.SanitizeVisSlug(a.studioCfg.Name)
	target := "~/.config/ciel/visualizers/" + slug + ".toml"
	rightLines := []string{
		sectionHeader("Composition", "", rightW, fg.Bold(true), muted, line),
		muted.Render("L1 ") + gradBar(l1.Colors) + " " + fg.Render(l1.Style),
		muted.Render("L2 ") + gradBar(l2.Colors) + " " + fg.Render(l2.Style),
		"",
		muted.Render("LAYOUT ") + fg.Render(truncate(layoutDesc, max(6, rightW-7))),
		muted.Render("FILE   ") + muted.Render(truncate(target, max(6, rightW-7))),
		"",
		muted.Render("r random · s save · Esc revert"),
		muted.Render("c copy share · i import code"),
	}
	return header + "\n" + tabStrip + "\n" + joinColumns(strings.Join(leftLines, "\n"), strings.Join(rightLines, "\n"), leftW, rightW, avail)
}
