package tui

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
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

var studioTabNames = []string{"General", "Layer 1", "Layer 2"}

var studioL1Styles = []string{"bars", "wave", "dots", "blocks", "braille", "ascii", "shader", "stars"}
var studioL2Styles = []string{"none", "bars", "wave", "dots", "blocks", "braille", "ascii", "shader", "stars"}
var studioLayouts = []string{"overlay", "split-v", "split-h", "single"}

var studioGlyphPresets = []struct{ label, glyphs string }{
	{"Blocks", " ▁▂▃▄▅▆▇█"},
	{"Shade", " ░▒▓█"},
	{"ASCII", " .:-=+*#%@"},
	{"Minimal", " ·:+X#"},
	{"Binary", " .01"},
	{"Slash", ` .\/+*#`},
}

var studioColorPresets = []struct {
	label  string
	colors []string
}{
	{"Theme", nil},
	{"Synthwave", []string{"#05d9e8", "#7aa2f7", "#ff7edb", "#ff2a6d"}},
	{"Cyberpunk", []string{"#05d9e8", "#d1f7ff", "#f9c80e", "#ff2a6d"}},
	{"Matrix", []string{"#0e6b24", "#26a641", "#39d353", "#b7ffc8"}},
	{"Amber CRT", []string{"#996300", "#cc8800", "#ffb000", "#ffe082"}},
	{"Fire", []string{"#7f1d1d", "#ea580c", "#facc15", "#fef08a"}},
	{"Ocean", []string{"#0c4a6e", "#0284c7", "#38bdf8", "#e0f2fe"}},
	{"Mono", []string{"#475569", "#94a3b8", "#e2e8f0", "#ffffff"}},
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

func defaultGlyphsForStyle(style string) string {
	switch style {
	case "ascii", "shader":
		return " .:-=+*#%@"
	case "blocks":
		return " ░▒▓█"
	case "dots":
		return " ·●"
	default:
		return " ▁▂▃▄▅▆▇█"
	}
}

func (a *App) openVisStudio(existing *config.CustomVisConfig) {
	if a.overlay == OverlayVisPicker {
		a.studioPrevMode = a.visPickerPrev
		a.studioPrevCustomIdx = a.visPickerPrevIdx
	} else {
		a.studioPrevMode = a.vis.Mode
		a.studioPrevCustomIdx = a.vis.CustomIdx
	}
	a.vis.trailBuf = nil
	a.studioTab = 0
	a.studioCursor = 0
	a.studioEditing = false
	a.studioInput = ""

	if existing != nil {
		cp := *existing
		l1, l2, layout := cp.EffectiveLayers()
		cp.Layer1 = &l1
		cp.Layer2 = &l2
		cp.Layout = layout
		if cp.Split < 20 || cp.Split > 80 {
			cp.Split = 50
		}
		a.studioCfg = cp
	} else {
		l1 := config.VisLayerConfig{
			Style:    "stars",
			Glyphs:   " .:-=+*#%@",
			Colors:   []string{"#05d9e8", "#7aa2f7", "#ff7edb", "#ff2a6d"},
			BarWidth: 2,
			Gap:      1,
		}
		l2 := config.VisLayerConfig{
			Style:    "bars",
			Glyphs:   " ▁▂▃▄▅▆▇█",
			Colors:   []string{"#05d9e8", "#7aa2f7", "#ff7edb", "#ff2a6d"},
			Mirror:   true,
			PeakCap:  true,
			BarWidth: 2,
			Gap:      1,
		}
		a.studioCfg = config.CustomVisConfig{
			Name:      "My Visualizer",
			Slug:      "my-visualizer",
			Style:     "bars",
			Layout:    "overlay",
			Split:     50,
			Speed:     1.0,
			BeatBoost: 1.0,
			Layer1:    &l1,
			Layer2:    &l2,
		}
	}
	a.overlay = OverlayVisStudio
}

func (a *App) ensureStudioLayers() (*config.VisLayerConfig, *config.VisLayerConfig) {
	if a.studioCfg.Layer1 == nil || a.studioCfg.Layer2 == nil {
		l1, l2, layout := a.studioCfg.EffectiveLayers()
		a.studioCfg.Layer1 = &l1
		a.studioCfg.Layer2 = &l2
		a.studioCfg.Layout = layout
	}
	return a.studioCfg.Layer1, a.studioCfg.Layer2
}

func (a *App) studioFields() []studioField {
	l1, l2 := a.ensureStudioLayers()
	switch a.studioTab {
	case 1:
		return a.layerFields(l1, false)
	case 2:
		return a.layerFields(l2, true)
	default:
		return a.generalFields(l2)
	}
}

func (a *App) randomizeStudio() {
	l1, l2 := a.ensureStudioLayers()
	randLayer := func(l *config.VisLayerConfig, styles []string) {
		l.Style = styles[rand.IntN(len(styles))]
		l.Glyphs = defaultGlyphsForStyle(l.Style)
		if l.Style == "shader" {
			l.Shader = studioShaderPresets[rand.IntN(len(studioShaderPresets))].expr
		}
		cp := studioColorPresets[rand.IntN(len(studioColorPresets))]
		if cp.colors == nil {
			l.Colors = nil
		} else {
			l.Colors = append([]string(nil), cp.colors...)
		}
		l.Mirror = rand.IntN(2) == 1
		l.Invert = rand.IntN(4) == 0
		l.PeakCap = rand.IntN(2) == 1
		l.BarWidth = 1 + rand.IntN(3)
		l.Gap = rand.IntN(2)
	}
	randLayer(l1, studioL1Styles)
	randLayer(l2, studioL2Styles)
	if l2.Style == "none" {
		a.studioCfg.Layout = "single"
	} else {
		choices := []string{"overlay", "split-v", "split-h"}
		a.studioCfg.Layout = choices[rand.IntN(len(choices))]
		a.studioCfg.Split = 30 + rand.IntN(9)*5
	}
	a.studioCfg.Swap = rand.IntN(2) == 1
	a.studioCfg.BeatBoost = float64(4+rand.IntN(14)) / 10.0
	a.statusNotice = fmt.Sprintf("random: %s + %s (%s)", l1.Style, l2.Style, a.studioCfg.Layout)
}

func (a *App) saveStudioVisualizer() {
	l1, _ := a.ensureStudioLayers()
	dir := a.customVisDir
	if dir == "" {
		if d, err := config.CustomVisDir(); err == nil {
			dir, a.customVisDir = d, d
		}
	}
	if dir == "" {
		a.statusNotice = "studio error: config dir unavailable"
		return
	}
	a.studioCfg.Slug = config.SanitizeVisSlug(a.studioCfg.Name)
	a.studioCfg.Style = l1.Style
	a.studioCfg.Layers = nil
	if strings.TrimSpace(a.studioCfg.Description) == "" || strings.HasPrefix(a.studioCfg.Description, "custom ") {
		a.studioCfg.Description = "custom " + a.studioCfg.Layout + " visualizer"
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
	a.vis.trailBuf = nil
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
	if a.studioCursor >= len(fields) {
		a.studioCursor = max(0, len(fields)-1)
	}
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
				if cv, err := config.DecodeShareCode(a.studioInput); err != nil {
					a.statusNotice = err.Error()
				} else {
					l1, l2, layout := cv.EffectiveLayers()
					cv.Layer1, cv.Layer2, cv.Layout = &l1, &l2, layout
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
		if a.studioPrevCustomIdx >= 0 && a.studioPrevCustomIdx < len(a.vis.CustomPresets) {
			a.vis.CustomIdx = a.studioPrevCustomIdx
		} else {
			a.vis.CustomIdx = -1
		}
		a.vis.trailBuf = nil
		a.overlay = OverlayNone
	case "tab":
		a.studioTab = (a.studioTab + 1) % len(studioTabNames)
		a.studioCursor = 0
	case "shift+tab":
		a.studioTab = (a.studioTab - 1 + len(studioTabNames)) % len(studioTabNames)
		a.studioCursor = 0
	case "1":
		a.studioTab, a.studioCursor = 0, 0
	case "2":
		a.studioTab, a.studioCursor = 1, 0
	case "3":
		a.studioTab, a.studioCursor = 2, 0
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
