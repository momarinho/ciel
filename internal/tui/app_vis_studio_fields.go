package tui

import (
	"fmt"
	"strings"

	"github.com/momarinho/ciel/internal/config"
)

var studioFreqBands = []string{"full", "bass", "mid", "high"}

func (a *App) generalFields(l2 *config.VisLayerConfig) []studioField {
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
		{
			label: "Author", kind: stText,
			value: func(a *App) string {
				if strings.TrimSpace(a.studioCfg.Author) == "" {
					return "(empty)"
				}
				return a.studioCfg.Author
			},
			text: func(a *App) string { return a.studioCfg.Author },
			set:  func(a *App, v string) { a.studioCfg.Author = strings.TrimSpace(v) },
		},
		{
			label: "Layout", kind: stChoice,
			value: func(a *App) string { return a.studioCfg.Layout },
			adjust: func(a *App, dir int) {
				idx := 0
				for i, l := range studioLayouts {
					if l == a.studioCfg.Layout {
						idx = i
						break
					}
				}
				a.studioCfg.Layout = studioLayouts[(idx+dir+len(studioLayouts))%len(studioLayouts)]
			},
		},
	}
	if a.studioCfg.Layout == "split-v" || a.studioCfg.Layout == "split-h" {
		out = append(out,
			studioField{
				label: "Split %", kind: stInt,
				value: func(a *App) string { return fmt.Sprintf("%d%% / %d%%", a.studioCfg.Split, 100-a.studioCfg.Split) },
				adjust: func(a *App, dir int) {
					a.studioCfg.Split = clampInt(a.studioCfg.Split+dir*5, 20, 80)
				},
			},
			studioField{
				label: "Divider line", kind: stBool,
				value: func(a *App) string {
					if a.studioCfg.Divider {
						return "ON"
					}
					return "OFF"
				},
				adjust: func(a *App, _ int) { a.studioCfg.Divider = !a.studioCfg.Divider },
			},
		)
	}
	if a.studioCfg.Layout == "overlay" && l2.Style != "none" {
		blendModes := []string{"over", "add", "xor"}
		out = append(out, studioField{
			label: "Blend mode", kind: stChoice,
			value: func(a *App) string {
				if a.studioCfg.Blend == "" {
					return "over"
				}
				return a.studioCfg.Blend
			},
			adjust: func(a *App, dir int) {
				idx := 0
				for i, bm := range blendModes {
					if bm == a.studioCfg.Blend {
						idx = i
						break
					}
				}
				a.studioCfg.Blend = blendModes[(idx+dir+len(blendModes))%len(blendModes)]
			},
		})
	}
	if l2.Style != "none" && a.studioCfg.Layout != "single" {
		out = append(out, studioField{
			label: "Swap L1↔L2", kind: stBool,
			value: func(a *App) string {
				if a.studioCfg.Swap {
					return "ON"
				}
				return "OFF"
			},
			adjust: func(a *App, _ int) { a.studioCfg.Swap = !a.studioCfg.Swap },
		})
	}
	return append(out,
		studioField{
			label: "Global speed", kind: stFloat,
			value: func(a *App) string { return fmt.Sprintf("%.1fx", a.studioCfg.Speed) },
			adjust: func(a *App, dir int) {
				a.studioCfg.Speed = clampFloat(a.studioCfg.Speed+float64(dir)*0.2, 0.2, 3.0)
			},
		},
		studioField{
			label: "Beat boost", kind: stFloat,
			value: func(a *App) string { return fmt.Sprintf("%.1fx", a.studioCfg.BeatBoost) },
			adjust: func(a *App, dir int) {
				a.studioCfg.BeatBoost = clampFloat(a.studioCfg.BeatBoost+float64(dir)*0.2, 0.0, 2.5)
			},
		},
		studioField{
			label: "Trails", kind: stFloat,
			value: func(a *App) string {
				if a.studioCfg.Trail <= 0.01 {
					return "OFF"
				}
				return fmt.Sprintf("%d%%", int(a.studioCfg.Trail*100+0.5))
			},
			adjust: func(a *App, dir int) {
				v := a.studioCfg.Trail + float64(dir)*0.1
				if v < 0 {
					v = 0
				} else if v > 0.9 {
					v = 0.9
				}
				a.studioCfg.Trail = v
			},
		},
	)
}

func (a *App) layerFields(layer *config.VisLayerConfig, allowNone bool) []studioField {
	layer.Normalize(allowNone)
	styles := studioL1Styles
	if allowNone {
		styles = studioL2Styles
	}
	out := []studioField{
		{
			label: "Style", kind: stChoice,
			value: func(a *App) string { return layer.Style },
			adjust: func(a *App, dir int) {
				idx := 0
				for i, s := range styles {
					if s == layer.Style {
						idx = i
						break
					}
				}
				next := styles[(idx+dir+len(styles))%len(styles)]
				layer.Style = next
				layer.Glyphs = defaultGlyphsForStyle(next)
				if next == "shader" && strings.TrimSpace(layer.Shader) == "" {
					layer.Shader = studioShaderPresets[0].expr
				}
				if allowNone && next != "none" && a.studioCfg.Layout == "single" {
					a.studioCfg.Layout = "overlay"
				}
			},
		},
	}
	if layer.Style == "none" {
		return out
	}

	if layer.Style == "shader" {
		out = append(out, studioField{
			label: "Shader", kind: stChoice,
			value: func(a *App) string {
				for _, sp := range studioShaderPresets {
					if sp.expr == layer.Shader || (strings.TrimSpace(layer.Shader) == "" && sp.label == studioShaderPresets[0].label) {
						return sp.label
					}
				}
				return layer.Shader
			},
			adjust: func(a *App, dir int) {
				idx := 0
				for i, sp := range studioShaderPresets {
					if sp.expr == layer.Shader {
						idx = i
						break
					}
				}
				layer.Shader = studioShaderPresets[(idx+dir+len(studioShaderPresets))%len(studioShaderPresets)].expr
			},
			text: func(a *App) string { return layer.Shader },
			set:  func(a *App, v string) { layer.Shader = strings.TrimSpace(v) },
		})
	}

	switch layer.Style {
	case "bars", "blocks", "dots", "ascii", "shader":
		out = append(out, studioField{
			label: "Glyph ramp", kind: stChoice,
			value: func(a *App) string {
				for _, gp := range studioGlyphPresets {
					if gp.glyphs == layer.Glyphs {
						return gp.label + "  " + gp.glyphs
					}
				}
				return layer.Glyphs
			},
			adjust: func(a *App, dir int) {
				idx := 0
				for i, gp := range studioGlyphPresets {
					if gp.glyphs == layer.Glyphs {
						idx = i
						break
					}
				}
				layer.Glyphs = studioGlyphPresets[(idx+dir+len(studioGlyphPresets))%len(studioGlyphPresets)].glyphs
			},
			text: func(a *App) string { return layer.Glyphs },
			set: func(a *App, v string) {
				if len([]rune(v)) >= 2 {
					layer.Glyphs = v
				}
			},
		})
	}

	out = append(out,
		studioField{
			label: "Colors", kind: stChoice,
			value: func(a *App) string {
				joined := strings.Join(layer.Colors, ",")
				for _, cp := range studioColorPresets {
					if strings.Join(cp.colors, ",") == joined {
						return cp.label
					}
				}
				return joined
			},
			adjust: func(a *App, dir int) {
				joined, idx := strings.Join(layer.Colors, ","), 0
				for i, cp := range studioColorPresets {
					if strings.Join(cp.colors, ",") == joined {
						idx = i
						break
					}
				}
				next := studioColorPresets[(idx+dir+len(studioColorPresets))%len(studioColorPresets)]
				if next.colors == nil {
					layer.Colors = nil
				} else {
					layer.Colors = append([]string(nil), next.colors...)
				}
			},
			text: func(a *App) string { return strings.Join(layer.Colors, ", ") },
			set: func(a *App, v string) {
				var list []string
				for _, p := range strings.Split(v, ",") {
					if s := strings.TrimSpace(p); s != "" {
						list = append(list, s)
					}
				}
				layer.Colors = list
			},
		},
		studioField{
			label: "Freq band", kind: stChoice,
			value: func(a *App) string { return layer.FreqBand },
			adjust: func(a *App, dir int) {
				idx := 0
				for i, fb := range studioFreqBands {
					if fb == layer.FreqBand {
						idx = i
						break
					}
				}
				layer.FreqBand = studioFreqBands[(idx+dir+len(studioFreqBands))%len(studioFreqBands)]
			},
		},
		studioField{
			label: "Scale", kind: stFloat,
			value: func(a *App) string { return fmt.Sprintf("%.1fx", layer.Scale) },
			adjust: func(a *App, dir int) {
				layer.Scale = clampFloat(layer.Scale+float64(dir)*0.1, 0.3, 2.5)
			},
		},
		studioField{
			label: "Opacity", kind: stFloat,
			value: func(a *App) string { return fmt.Sprintf("%d%%", int(layer.Opacity*100+0.5)) },
			adjust: func(a *App, dir int) {
				layer.Opacity = clampFloat(layer.Opacity+float64(dir)*0.1, 0.2, 1.0)
			},
		},
		studioField{
			label: "Speed", kind: stFloat,
			value: func(a *App) string { return fmt.Sprintf("%.1fx", layer.Speed) },
			adjust: func(a *App, dir int) {
				layer.Speed = clampFloat(layer.Speed+float64(dir)*0.2, 0.2, 3.0)
			},
		},
	)

	switch layer.Style {
	case "stars", "shader", "ascii", "wave", "braille":
		out = append(out, studioField{
			label: "Density", kind: stFloat,
			value: func(a *App) string { return fmt.Sprintf("%.1fx", layer.Density) },
			adjust: func(a *App, dir int) {
				layer.Density = clampFloat(layer.Density+float64(dir)*0.2, 0.2, 2.0)
			},
		})
	}

	if layer.Style != "stars" {
		out = append(out,
			studioField{
				label: "Mirror", kind: stBool,
				value: func(a *App) string {
					if layer.Mirror {
						return "ON"
					}
					return "OFF"
				},
				adjust: func(a *App, _ int) { layer.Mirror = !layer.Mirror },
			},
			studioField{
				label: "Invert", kind: stBool,
				value: func(a *App) string {
					if layer.Invert {
						return "ON"
					}
					return "OFF"
				},
				adjust: func(a *App, _ int) { layer.Invert = !layer.Invert },
			},
			studioField{
				label: "Reverse freq", kind: stBool,
				value: func(a *App) string {
					if layer.Reverse {
						return "ON"
					}
					return "OFF"
				},
				adjust: func(a *App, _ int) { layer.Reverse = !layer.Reverse },
			},
		)
	}
	if (layer.Style == "bars" || layer.Style == "blocks") && !layer.Mirror {
		out = append(out, studioField{
			label: "Peak cap", kind: stBool,
			value: func(a *App) string {
				if layer.PeakCap {
					return "ON"
				}
				return "OFF"
			},
			adjust: func(a *App, _ int) { layer.PeakCap = !layer.PeakCap },
		})
	}
	if layer.Style == "bars" || layer.Style == "blocks" || layer.Style == "dots" {
		out = append(out,
			studioField{
				label: "Bar count", kind: stInt,
				value: func(a *App) string {
					if layer.BarCount == 0 {
						return "auto"
					}
					return fmt.Sprintf("%d", layer.BarCount)
				},
				adjust: func(a *App, dir int) {
					v := layer.BarCount + dir*4
					if v < 4 && dir < 0 {
						v = 0
					} else if v < 4 && dir > 0 {
						v = 4
					}
					if v > 96 {
						v = 96
					}
					layer.BarCount = v
				},
			},
			studioField{
				label: "Bar width", kind: stInt,
				value: func(a *App) string { return fmt.Sprintf("%d", layer.BarWidth) },
				adjust: func(a *App, dir int) {
					layer.BarWidth = clampInt(layer.BarWidth+dir, 1, 6)
				},
			},
			studioField{
				label: "Bar gap", kind: stInt,
				value: func(a *App) string { return fmt.Sprintf("%d", layer.Gap) },
				adjust: func(a *App, dir int) {
					layer.Gap = clampInt(layer.Gap+dir, 0, 4)
				},
			},
		)
	}
	if layer.Style == "bars" || layer.Style == "blocks" {
		out = append(out, studioField{
			label: "Bar fill", kind: stChoice,
			value: func(a *App) string { return layer.BarFill },
			adjust: func(a *App, _ int) {
				if layer.BarFill == "led" {
					layer.BarFill = "smooth"
				} else {
					layer.BarFill = "led"
				}
			},
		})
	}
	if layer.Style == "dots" {
		out = append(out, studioField{
			label: "Row gap", kind: stInt,
			value: func(a *App) string { return fmt.Sprintf("%d", layer.RowGap) },
			adjust: func(a *App, dir int) {
				layer.RowGap = clampInt(layer.RowGap+dir, 1, 2)
			},
		})
	}
	if layer.Style == "wave" || layer.Style == "braille" {
		out = append(out,
			studioField{
				label: "Thickness", kind: stInt,
				value: func(a *App) string { return fmt.Sprintf("%dpx", layer.Thickness) },
				adjust: func(a *App, dir int) {
					layer.Thickness = clampInt(layer.Thickness+dir, 1, 4)
				},
			},
			studioField{
				label: "Fill area", kind: stBool,
				value: func(a *App) string {
					if layer.FillArea {
						return "ON"
					}
					return "OFF"
				},
				adjust: func(a *App, _ int) { layer.FillArea = !layer.FillArea },
			},
			studioField{
				label: "Show axis", kind: stBool,
				value: func(a *App) string {
					if layer.ShowAxis {
						return "ON"
					}
					return "OFF"
				},
				adjust: func(a *App, _ int) { layer.ShowAxis = !layer.ShowAxis },
			},
		)
	}
	if layer.Style == "ascii" || layer.Style == "shader" {
		out = append(out,
			studioField{
				label: "Contrast", kind: stFloat,
				value: func(a *App) string { return fmt.Sprintf("%.1fx", layer.Contrast) },
				adjust: func(a *App, dir int) {
					layer.Contrast = clampFloat(layer.Contrast+float64(dir)*0.1, 0.5, 2.5)
				},
			},
			studioField{
				label: "Threshold", kind: stFloat,
				value: func(a *App) string { return fmt.Sprintf("%.2f", layer.Threshold) },
				adjust: func(a *App, dir int) {
					layer.Threshold = clampFloat(layer.Threshold+float64(dir)*0.05, 0.0, 0.6)
				},
			},
		)
	}
	if layer.Style == "ascii" {
		out = append(out, studioField{
			label: "Wave bend", kind: stFloat,
			value: func(a *App) string { return fmt.Sprintf("%.1fx", layer.WaveAmt) },
			adjust: func(a *App, dir int) {
				layer.WaveAmt = clampFloat(layer.WaveAmt+float64(dir)*0.2, 0.0, 2.0)
			},
		})
	}
	if layer.Style == "stars" {
		starSets := []string{"dots", "crosses", "sparks", "pixels", "ascii"}
		out = append(out,
			studioField{
				label: "Star style", kind: stChoice,
				value: func(a *App) string { return layer.StarSet },
				adjust: func(a *App, dir int) {
					idx := 0
					for i, s := range starSets {
						if s == layer.StarSet {
							idx = i
							break
						}
					}
					layer.StarSet = starSets[(idx+dir+len(starSets))%len(starSets)]
				},
			},
			studioField{
				label: "Warp zoom", kind: stFloat,
				value: func(a *App) string { return fmt.Sprintf("%.1fx", layer.Warp) },
				adjust: func(a *App, dir int) {
					layer.Warp = clampFloat(layer.Warp+float64(dir)*0.2, 0.2, 3.0)
				},
			},
		)
	}
	return out
}
