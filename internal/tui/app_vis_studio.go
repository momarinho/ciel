package tui

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

// studioDemoFrame synthesizes a smooth musical FFT/waveform preview signal
// so users can design visualizers in Studio even when playback is stopped.
func studioDemoFrame(phase float64, w int) audio.Frame {
	n := max(32, w/2)
	bars := make([]float64, n)
	peaks := make([]float64, n)
	wave := make([]float64, max(64, w))
	beat := 0.5 + 0.5*math.Sin(phase*5.2)
	beat = beat * beat
	for i := 0; i < n; i++ {
		u := float64(i) / float64(max(1, n-1))
		bassTilt := 1.0 - u*0.45
		env := 0.35 + 0.45*(0.5+0.5*math.Sin(u*11.0-phase*4.0)) + 0.28*beat*(1.0-u*0.7)
		val := clampUnit(env * bassTilt)
		bars[i] = val
		peaks[i] = clampUnit(val + 0.08)
	}
	for i := range wave {
		u := float64(i) / float64(max(1, len(wave)-1))
		wave[i] = clampFloat(math.Sin(u*18.0-phase*6.0)*(0.45+0.35*beat)+math.Sin(u*43.0+phase*3.0)*0.18, -1, 1)
	}
	return audio.Frame{
		Bars:  bars,
		Peaks: peaks,
		Wave:  wave,
		Bass:  clampUnit(0.35 + beat*0.55),
		RMS:   clampUnit(0.32 + beat*0.32),
	}
}

type studioGlyphPreset struct {
	label  string
	glyphs string
}

var studioGlyphPresets = []studioGlyphPreset{
	{label: "Blocks", glyphs: " ▁▂▃▄▅▆▇█"},
	{label: "Shade", glyphs: " ░▒▓█"},
	{label: "ASCII", glyphs: " .:-=+*#%@"},
	{label: "Minimal", glyphs: " ·:+X#"},
	{label: "Binary", glyphs: " .01"},
	{label: "Slash", glyphs: ` .\/+*#`},
}

type studioColorPreset struct {
	label  string
	colors []string
}

var studioColorPresets = []studioColorPreset{
	{label: "Theme", colors: nil},
	{label: "Synthwave", colors: []string{"#05d9e8", "#7aa2f7", "#ff7edb", "#ff2a6d"}},
	{label: "Cyberpunk", colors: []string{"#05d9e8", "#d1f7ff", "#f9c80e", "#ff2a6d"}},
	{label: "Matrix", colors: []string{"#0e6b24", "#26a641", "#39d353", "#b7ffc8"}},
	{label: "Amber CRT", colors: []string{"#996300", "#cc8800", "#ffb000", "#ffe082"}},
	{label: "Fire", colors: []string{"#7f1d1d", "#ea580c", "#facc15", "#fef08a"}},
	{label: "Ocean", colors: []string{"#0c4a6e", "#0284c7", "#38bdf8", "#e0f2fe"}},
	{label: "Mono", colors: []string{"#475569", "#94a3b8", "#e2e8f0", "#ffffff"}},
}

var studioStyles = []string{"shader", "ascii", "bars", "mirror", "wave", "dots", "blocks", "braille", "stars"}

var studioLayerCombos = []struct {
	label  string
	layers []string
}{
	{label: "None (single)", layers: nil},
	{label: "stars + wave", layers: []string{"stars", "wave"}},
	{label: "stars + mirror", layers: []string{"stars", "mirror"}},
	{label: "stars + shader", layers: []string{"stars", "shader"}},
	{label: "shader + bars", layers: []string{"shader", "bars"}},
	{label: "shader + wave", layers: []string{"shader", "wave"}},
	{label: "wave + dots", layers: []string{"wave", "dots"}},
}

type studioFieldKind int

const (
	stText studioFieldKind = iota
	stChoice
	stBool
	stInt
	stFloat
)

type studioField struct {
	label  string
	kind   studioFieldKind
	value  func(*App) string
	adjust func(*App, int)
	text   func(*App) string
	set    func(*App, string)
}

func (a *App) openVisStudio(existing *config.CustomVisConfig) {
	a.studioPrevMode = a.vis.Mode
	a.studioPrevCustomIdx = a.vis.CustomIdx
	a.studioCursor = 0
	a.studioEditing = false
	a.studioInput = ""
	if existing != nil {
		cp := *existing
		if existing.Colors != nil {
			cp.Colors = append([]string(nil), existing.Colors...)
		}
		a.studioCfg = cp
	} else {
		a.studioCfg = config.CustomVisConfig{
			Name:        "My Visualizer",
			Slug:        "my-visualizer",
			Author:      "",
			Description: "custom ascii visualizer",
			Style:       "ascii",
			Glyphs:      " .:-=+*#%@",
			Colors:      []string{"#05d9e8", "#7aa2f7", "#ff7edb", "#ff2a6d"},
			Mirror:      true,
			PeakCap:     true,
			BarWidth:    2,
			Gap:         1,
			Speed:       1.0,
			BeatBoost:   1.0,
		}
	}
	a.overlay = OverlayVisStudio
}

func (a *App) studioUsesAny(styles ...string) bool {
	if len(a.studioCfg.Layers) > 0 {
		for _, l := range a.studioCfg.Layers {
			for _, want := range styles {
				if l == want {
					return true
				}
			}
		}
		return false
	}
	for _, want := range styles {
		if a.studioCfg.Style == want {
			return true
		}
	}
	return false
}

func (a *App) studioFields() []studioField {
	textF := func(label string, get func(*App) *string) studioField {
		return studioField{
			label: label, kind: stText,
			value: func(a *App) string {
				if strings.TrimSpace(*get(a)) == "" {
					return "(empty)"
				}
				return *get(a)
			},
			text: func(a *App) string { return *get(a) },
			set:  func(a *App, v string) { *get(a) = v },
		}
	}
	boolF := func(label string, get func(*App) *bool) studioField {
		return studioField{
			label: label, kind: stBool,
			value: func(a *App) string {
				if *get(a) {
					return "ON"
				}
				return "OFF"
			},
			adjust: func(a *App, _ int) { *get(a) = !*get(a) },
		}
	}
	intF := func(label string, get func(*App) *int, minV, maxV int) studioField {
		return studioField{
			label: label, kind: stInt,
			value: func(a *App) string { return fmt.Sprintf("%d", *get(a)) },
			adjust: func(a *App, dir int) {
				v := *get(a) + dir
				if v < minV {
					v = minV
				}
				if v > maxV {
					v = maxV
				}
				*get(a) = v
			},
		}
	}
	floatF := func(label string, get func(*App) *float64, step, minV, maxV float64) studioField {
		return studioField{
			label: label, kind: stFloat,
			value: func(a *App) string { return fmt.Sprintf("%.1fx", *get(a)) },
			adjust: func(a *App, dir int) {
				v := *get(a) + float64(dir)*step
				if v < minV {
					v = minV
				}
				if v > maxV {
					v = maxV
				}
				*get(a) = v
			},
		}
	}

	out := []studioField{
		{
			label: "Name", kind: stText,
			value: func(a *App) string { return a.studioCfg.Name },
			text:  func(a *App) string { return a.studioCfg.Name },
			set: func(a *App, v string) {
				if v = strings.TrimSpace(v); v != "" {
					a.studioCfg.Name, a.studioCfg.Slug = v, config.SanitizeVisSlug(v)
				}
			},
		},
		textF("Author", func(a *App) *string { return &a.studioCfg.Author }),
		{
			label: "Style", kind: stChoice,
			value: func(a *App) string { return a.studioCfg.Style },
			adjust: func(a *App, dir int) {
				idx := 0
				for i, s := range studioStyles {
					if s == a.studioCfg.Style {
						idx = i
						break
					}
				}
				next := studioStyles[(idx+dir+len(studioStyles))%len(studioStyles)]
				a.studioCfg.Style = next
				switch next {
				case "ascii", "shader":
					a.studioCfg.Glyphs = " .:-=+*#%@"
				case "blocks":
					a.studioCfg.Glyphs = " ░▒▓█"
				case "dots":
					a.studioCfg.Glyphs = " ·●"
				case "bars", "mirror":
					a.studioCfg.Glyphs = " ▁▂▃▄▅▆▇█"
				}
			},
		},
		{
			label: "Layers", kind: stChoice,
			value: func(a *App) string {
				if len(a.studioCfg.Layers) == 0 {
					return "None (single)"
				}
				return strings.Join(a.studioCfg.Layers, " + ")
			},
			adjust: func(a *App, dir int) {
				cur, idx := strings.Join(a.studioCfg.Layers, "+"), 0
				for i, lc := range studioLayerCombos {
					if strings.Join(lc.layers, "+") == cur {
						idx = i
						break
					}
				}
				next := studioLayerCombos[(idx+dir+len(studioLayerCombos))%len(studioLayerCombos)]
				if next.layers == nil {
					a.studioCfg.Layers = nil
				} else {
					a.studioCfg.Layers = append([]string(nil), next.layers...)
				}
			},
			text: func(a *App) string { return strings.Join(a.studioCfg.Layers, ", ") },
			set: func(a *App, v string) {
				var list []string
				for _, p := range strings.Split(v, ",") {
					if s := strings.TrimSpace(p); s != "" {
						list = append(list, s)
					}
				}
				a.studioCfg.Layers = list
			},
		},
	}
	if a.studioUsesAny("shader") {
		out = append(out, studioField{
			label: "Shader", kind: stChoice,
			value: func(a *App) string {
				for _, sp := range studioShaderPresets {
					if sp.expr == a.studioCfg.Shader || (strings.TrimSpace(a.studioCfg.Shader) == "" && sp.label == studioShaderPresets[0].label) {
						return sp.label
					}
				}
				return a.studioCfg.Shader
			},
			adjust: func(a *App, dir int) {
				idx := 0
				for i, sp := range studioShaderPresets {
					if sp.expr == a.studioCfg.Shader {
						idx = i
						break
					}
				}
				a.studioCfg.Shader = studioShaderPresets[(idx+dir+len(studioShaderPresets))%len(studioShaderPresets)].expr
			},
			text: func(a *App) string { return a.studioCfg.Shader },
			set:  func(a *App, v string) { a.studioCfg.Shader = strings.TrimSpace(v) },
		})
	}
	if a.studioUsesAny("bars", "mirror", "blocks", "dots", "ascii", "shader") {
		out = append(out, studioField{
			label: "Glyph ramp", kind: stChoice,
			value: func(a *App) string {
				for _, gp := range studioGlyphPresets {
					if gp.glyphs == a.studioCfg.Glyphs {
						return gp.label + "  " + gp.glyphs
					}
				}
				return a.studioCfg.Glyphs
			},
			adjust: func(a *App, dir int) {
				idx := 0
				for i, gp := range studioGlyphPresets {
					if gp.glyphs == a.studioCfg.Glyphs {
						idx = i
						break
					}
				}
				a.studioCfg.Glyphs = studioGlyphPresets[(idx+dir+len(studioGlyphPresets))%len(studioGlyphPresets)].glyphs
			},
			text: func(a *App) string { return a.studioCfg.Glyphs },
			set: func(a *App, v string) {
				if len([]rune(v)) >= 2 {
					a.studioCfg.Glyphs = v
				}
			},
		})
	}
	out = append(out, studioField{
		label: "Colors", kind: stChoice,
		value: func(a *App) string {
			joined := strings.Join(a.studioCfg.Colors, ",")
			for _, cp := range studioColorPresets {
				if strings.Join(cp.colors, ",") == joined {
					return cp.label
				}
			}
			return joined
		},
		adjust: func(a *App, dir int) {
			joined, idx := strings.Join(a.studioCfg.Colors, ","), 0
			for i, cp := range studioColorPresets {
				if strings.Join(cp.colors, ",") == joined {
					idx = i
					break
				}
			}
			next := studioColorPresets[(idx+dir+len(studioColorPresets))%len(studioColorPresets)]
			if next.colors == nil {
				a.studioCfg.Colors = nil
			} else {
				a.studioCfg.Colors = append([]string(nil), next.colors...)
			}
		},
		text: func(a *App) string { return strings.Join(a.studioCfg.Colors, ", ") },
		set: func(a *App, v string) {
			var list []string
			for _, p := range strings.Split(v, ",") {
				if s := strings.TrimSpace(p); s != "" {
					list = append(list, s)
				}
			}
			a.studioCfg.Colors = list
		},
	})
	if a.studioUsesAny("bars", "mirror", "blocks", "dots", "ascii", "shader", "wave", "braille") {
		out = append(out, boolF("Mirror", func(a *App) *bool { return &a.studioCfg.Mirror }))
		out = append(out, boolF("Invert", func(a *App) *bool { return &a.studioCfg.Invert }))
	}
	if a.studioUsesAny("bars", "blocks") && !a.studioCfg.Mirror {
		out = append(out, boolF("Peak cap", func(a *App) *bool { return &a.studioCfg.PeakCap }))
	}
	if a.studioUsesAny("bars", "mirror", "blocks", "dots") {
		out = append(out, intF("Bar width", func(a *App) *int { return &a.studioCfg.BarWidth }, 1, 6))
		out = append(out, intF("Bar gap", func(a *App) *int { return &a.studioCfg.Gap }, 0, 4))
	}
	return append(out,
		floatF("Speed", func(a *App) *float64 { return &a.studioCfg.Speed }, 0.2, 0.2, 3.0),
		floatF("Beat boost", func(a *App) *float64 { return &a.studioCfg.BeatBoost }, 0.2, 0.0, 2.5),
	)
}

func (a *App) randomizeStudio() {
	style := studioStyles[rand.IntN(len(studioStyles))]
	a.studioCfg.Style = style
	switch style {
	case "ascii":
		choices := []string{" .:-=+*#%@", " ·:+X#", " .01", ` .\/+*#`}
		a.studioCfg.Glyphs = choices[rand.IntN(len(choices))]
	case "blocks":
		a.studioCfg.Glyphs = " ░▒▓█"
	case "dots":
		choices := []string{" ·●", " ·•", " .oO", " .*"}
		a.studioCfg.Glyphs = choices[rand.IntN(len(choices))]
	default:
		choices := []string{" ▁▂▃▄▅▆▇█", " ░▒▓█"}
		a.studioCfg.Glyphs = choices[rand.IntN(len(choices))]
	}
	cp := studioColorPresets[rand.IntN(len(studioColorPresets))]
	if cp.colors == nil {
		a.studioCfg.Colors = nil
	} else {
		a.studioCfg.Colors = append([]string(nil), cp.colors...)
	}
	a.studioCfg.Mirror = rand.IntN(2) == 1
	a.studioCfg.Invert = rand.IntN(4) == 0
	a.studioCfg.PeakCap = rand.IntN(2) == 1
	a.studioCfg.BarWidth = 1 + rand.IntN(3)
	a.studioCfg.Gap = rand.IntN(2)
	a.studioCfg.BeatBoost = float64(4+rand.IntN(14)) / 10.0
	a.statusNotice = "randomized: " + a.studioCfg.Style
}

func (a *App) saveStudioVisualizer() {
	dir := a.customVisDir
	if dir == "" {
		if d, err := config.CustomVisDir(); err == nil {
			dir = d
			a.customVisDir = d
		}
	}
	if dir == "" {
		a.statusNotice = "studio error: config dir unavailable"
		return
	}
	a.studioCfg.Slug = config.SanitizeVisSlug(a.studioCfg.Name)
	if strings.TrimSpace(a.studioCfg.Description) == "" || strings.HasPrefix(a.studioCfg.Description, "custom ") {
		a.studioCfg.Description = "custom " + a.studioCfg.Style + " visualizer"
	}
	path, err := config.SaveCustomVisualizer(dir, a.studioCfg)
	if err != nil {
		a.statusNotice = "studio error: " + err.Error()
		return
	}
	if presets, err := config.LoadCustomVisualizers(dir); err == nil {
		a.vis.CustomPresets = presets
	}
	a.customVisCount, a.customVisModTime = config.CustomVisFingerprint(dir)
	slug := "custom:" + a.studioCfg.Slug
	a.vis.SetModeSlug(slug)
	a.cfg.Visualizer.Mode = slug
	a.persistPlayerState()
	a.overlay = OverlayNone
	a.statusNotice = "saved " + filepath.Base(path)
}

func copyTextToClipboard(text string) bool {
	for _, cmdArgs := range [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}} {
		if path, err := exec.LookPath(cmdArgs[0]); err == nil {
			cmd := exec.Command(path, cmdArgs[1:]...)
			cmd.Stdin = strings.NewReader(text)
			if cmd.Run() == nil {
				return true
			}
		}
	}
	return false
}

func (a *App) handleVisStudioKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	fields := a.studioFields()
	if a.studioEditing {
		switch msg.String() {
		case "esc":
			if a.studioCursor < 0 {
				a.studioCursor = 0
			}
			a.studioEditing = false
			a.studioInput = ""
		case "enter":
			if a.studioCursor == -1 {
				// Importing a cielvis1:... share code.
				if cv, err := config.DecodeShareCode(a.studioInput); err != nil {
					a.statusNotice = err.Error()
				} else {
					a.studioCfg = cv
					a.statusNotice = "imported: " + cv.Name
				}
				a.studioCursor = 0
			} else if a.studioCursor >= 0 && a.studioCursor < len(fields) && fields[a.studioCursor].set != nil {
				fields[a.studioCursor].set(a, a.studioInput)
			}
			a.studioEditing = false
			a.studioInput = ""
		case "backspace":
			if r := []rune(a.studioInput); len(r) > 0 {
				a.studioInput = string(r[:len(r)-1])
			}
		default:
			if len(msg.Runes) > 0 {
				a.studioInput += string(msg.Runes)
			}
		}
		return a, nil
	}

	switch msg.String() {
	case "esc", "W":
		a.vis.Mode = a.studioPrevMode
		a.vis.CustomIdx = a.studioPrevCustomIdx
		a.overlay = OverlayNone
	case "s":
		a.saveStudioVisualizer()
	case "r":
		a.randomizeStudio()
	case "c":
		if code, err := config.EncodeShareCode(a.studioCfg); err != nil {
			a.statusNotice = "share error: " + err.Error()
		} else if copyTextToClipboard(code) {
			a.statusNotice = "share code copied (cielvis1:...)"
		} else {
			a.statusNotice = truncate(code, 38)
		}
	case "i":
		a.studioEditing = true
		a.studioCursor = -1
		a.studioInput = ""
		a.statusNotice = "paste cielvis1:... and press Enter"
	case "up", "k":
		if a.studioCursor > 0 {
			a.studioCursor--
		}
	case "down", "j":
		if a.studioCursor < len(fields)-1 {
			a.studioCursor++
		}
	case "left", "h":
		if f := fields[a.studioCursor]; f.adjust != nil {
			f.adjust(a, -1)
		}
	case "right", "l", " ":
		if f := fields[a.studioCursor]; f.adjust != nil {
			f.adjust(a, 1)
		} else if f.text != nil {
			a.studioEditing = true
			a.studioInput = f.text(a)
		}
	case "enter":
		if f := fields[a.studioCursor]; f.text != nil {
			a.studioEditing = true
			a.studioInput = f.text(a)
		} else if f.adjust != nil {
			f.adjust(a, 1)
		}
	}
	return a, nil
}

func (a *App) renderVisStudio(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	line := lipgloss.NewStyle().Foreground(a.theme.Border)

	fields := a.studioFields()
	if a.studioCursor >= len(fields) {
		a.studioCursor = max(0, len(fields)-1)
	}
	right := fmt.Sprintf("%d/%d", max(1, a.studioCursor+1), len(fields))
	title := "Visualizer Studio · " + a.studioCfg.Name
	if a.frame.RMS < 0.015 && a.frame.Bass < 0.015 {
		title += " · demo preview"
	}
	header := sectionHeader(title, right, w, accent, muted, line)
	if a.studioEditing && a.studioCursor == -1 {
		return header + "\n" + accent.Render("Import Share Code (cielvis1:...): ") + fg.Render(truncate(a.studioInput, max(8, w-38))+"█")
	}

	leftW := w
	rightW := 0
	split := w >= 78
	if split {
		rightW = clampInt(w/3, 24, 34)
		leftW = w - rightW - 3
	}

	avail := max(1, h-1)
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
		lines := append([]string{header}, leftLines...)
		for len(lines) < h {
			lines = append(lines, "")
		}
		return strings.Join(lines[:h], "\n")
	}

	// Right column: live gradient bar + active ASCII ramp + save target.
	styles := customGradientStyles(min(18, max(8, rightW-4)), a.studioCfg.Colors, a.theme)
	var grad strings.Builder
	for _, st := range styles {
		grad.WriteString(st.Render("█"))
	}
	slug := config.SanitizeVisSlug(a.studioCfg.Name)
	target := "~/.config/ciel/visualizers/" + slug + ".toml"
	rightLines := []string{
		sectionHeader("Palette", "", rightW, fg.Bold(true), muted, line),
		grad.String(),
		"",
		muted.Render("STYLE  ") + fg.Render(a.studioCfg.Style),
		muted.Render("GLYPHS ") + fg.Render(truncate(a.studioCfg.Glyphs, max(6, rightW-7))),
		muted.Render("FILE   ") + muted.Render(truncate(target, max(6, rightW-7))),
		"",
		muted.Render("r random · s save · Esc revert"),
		muted.Render("c copy share · i import code"),
	}
	return header + "\n" + joinColumns(strings.Join(leftLines, "\n"), strings.Join(rightLines, "\n"), leftW, rightW, avail)
}
