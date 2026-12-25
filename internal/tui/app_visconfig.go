package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

type visConfigField struct {
	label string
	value func(c config.VisualizerConfig, mode VisMode) string
	step  func(c *config.VisualizerConfig, mode *VisMode, dir int)
}

var visBarStyles = []string{"cava", "led", "block", "dot"}
var visOrientations = []string{"bottom", "top", "center", "stereo-mirror"}

var visConfigFields = []visConfigField{
	{
		label: "Mode",
		value: func(_ config.VisualizerConfig, mode VisMode) string { return mode.String() },
		step: func(c *config.VisualizerConfig, mode *VisMode, dir int) {
			next := (int(*mode) + dir + int(visModeCount)) % int(visModeCount)
			*mode = VisMode(next)
			c.Mode = mode.Slug()
		},
	},
	{
		label: "Bar Style",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.BarStyle },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.BarStyle = cycleString(visBarStyles, c.BarStyle, dir)
		},
	},
	{
		label: "Orientation",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Orientation },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Orientation = cycleString(visOrientations, c.Orientation, dir)
		},
	},
	{
		label: "Bar Width",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.BarWidth) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.BarWidth = clampInt(c.BarWidth+dir, 1, 6)
		},
	},
	{
		label: "Bar Spacing",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.BarSpacing) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.BarSpacing = clampInt(c.BarSpacing+dir, 0, 4)
		},
	},
	{
		label: "Bars (0=auto)",
		value: func(c config.VisualizerConfig, _ VisMode) string {
			if c.Bars == 0 {
				return "auto"
			}
			return fmt.Sprintf("%d", c.Bars)
		},
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bars = clampInt(c.Bars+dir*4, 0, 128)
		},
	},
	{
		label: "Reverse",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Reverse) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Reverse = !c.Reverse },
	},
	{
		label: "Peak Hold",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.PeakHold) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.PeakHold = !c.PeakHold },
	},
	{
		label: "Monstercat",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Monstercat) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Monstercat = !c.Monstercat },
	},
	{
		label: "Sensitivity",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Sensitivity) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Sensitivity = round2(clampFloat(c.Sensitivity+float64(dir)*0.1, 0.2, 3.0))
		},
	},
	{
		label: "Gravity",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Gravity) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Gravity = round2(clampFloat(c.Gravity+float64(dir)*0.1, 0.2, 3.0))
		},
	},
	{
		label: "Noise Reduction",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.2f", c.NoiseReduction) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.NoiseReduction = round2(clampFloat(c.NoiseReduction+float64(dir)*0.05, 0.0, 0.95))
		},
	},
}

var driversHighSunStyles = []string{"striped", "solid", "ring", "off"}
var driversHighSkylines = []string{"eq", "mountains", "off"}
var driversHighPalettes = []string{"theme", "outrun", "synth", "emerald", "mono"}

var driversHighConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Sun Style",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.DriversHigh.SunStyle },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.SunStyle = cycleString(driversHighSunStyles, c.DriversHigh.SunStyle, dir)
		},
	},
	{
		label: "Skyline",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.DriversHigh.Skyline },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.Skyline = cycleString(driversHighSkylines, c.DriversHigh.Skyline, dir)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.DriversHigh.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.Palette = cycleString(driversHighPalettes, c.DriversHigh.Palette, dir)
		},
	},
	{
		label: "Stars",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.DriversHigh.Stars) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.DriversHigh.Stars = !c.DriversHigh.Stars },
	},
	{
		label: "Horizon",
		value: func(c config.VisualizerConfig, _ VisMode) string {
			return fmt.Sprintf("%d%%", int(c.DriversHigh.Horizon*100+0.5))
		},
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.Horizon = round2(clampFloat(c.DriversHigh.Horizon+float64(dir)*0.05, 0.20, 0.60))
		},
	},
	{
		label: "Speed",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.DriversHigh.Speed) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.Speed = round2(clampFloat(c.DriversHigh.Speed+float64(dir)*0.2, 0.2, 3.0))
		},
	},
	{
		label: "Grid Density",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.DriversHigh.GridDensity) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.GridDensity = clampInt(c.DriversHigh.GridDensity+dir, 4, 12)
		},
	},
	{
		label: "Road Lanes",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.DriversHigh.RoadLanes) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.RoadLanes = clampInt(c.DriversHigh.RoadLanes+dir, 2, 8)
		},
	},
	{
		label: "Beat Pulse",
		value: func(c config.VisualizerConfig, _ VisMode) string {
			return fmt.Sprintf("%.1fx", c.DriversHigh.BeatPulse)
		},
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.DriversHigh.BeatPulse = round2(clampFloat(c.DriversHigh.BeatPulse+float64(dir)*0.2, 0.0, 2.0))
		},
	},
}

var arcEnCielBarStyles = []string{"shade", "cava", "led", "dot"}
var arcEnCielPeakChars = []string{"▔", "━", "─", "▀", "▪"}
var arcEnCielPalettes = []string{"theme", "prism", "ocean", "sunset", "mono"}

var arcEnCielConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Bar Style",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.ArcEnCiel.BarStyle },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.BarStyle = cycleString(arcEnCielBarStyles, c.ArcEnCiel.BarStyle, dir)
		},
	},
	{
		label: "Orientation",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.ArcEnCiel.Orientation },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.Orientation = cycleString(visOrientations, c.ArcEnCiel.Orientation, dir)
			c.ArcEnCiel.Mirror = c.ArcEnCiel.Orientation == "center"
		},
	},
	{
		label: "Bar Width",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.ArcEnCiel.BarWidth) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.BarWidth = clampInt(c.ArcEnCiel.BarWidth+dir, 1, 4)
		},
	},
	{
		label: "Bar Spacing",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.ArcEnCiel.BarSpacing) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.BarSpacing = clampInt(c.ArcEnCiel.BarSpacing+dir, 0, 3)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.ArcEnCiel.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.Palette = cycleString(arcEnCielPalettes, c.ArcEnCiel.Palette, dir)
		},
	},
	{
		label: "Smooth Gradient",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.ArcEnCiel.SmoothGradient) },
		step: func(c *config.VisualizerConfig, _ *VisMode, _ int) {
			c.ArcEnCiel.SmoothGradient = !c.ArcEnCiel.SmoothGradient
		},
	},
	{
		label: "Reverse",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.ArcEnCiel.Reverse) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.ArcEnCiel.Reverse = !c.ArcEnCiel.Reverse },
	},
	{
		label: "Peak Hold",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.ArcEnCiel.PeakHold) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.ArcEnCiel.PeakHold = !c.ArcEnCiel.PeakHold },
	},
	{
		label: "Peak Char",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.ArcEnCiel.PeakChar },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.ArcEnCiel.PeakChar = cycleString(arcEnCielPeakChars, c.ArcEnCiel.PeakChar, dir)
		},
	},
	visConfigFields[8],  // Monstercat (shared FFT)
	visConfigFields[9],  // Sensitivity (shared FFT)
	visConfigFields[10], // Gravity (shared FFT)
	visConfigFields[11], // Noise Reduction (shared FFT)
}

var bebopStyles = []string{"line", "filled", "dotted"}
var bebopSources = []string{"spectrum", "wave", "blend"}
var bebopPalettes = []string{"theme", "noir", "amber", "ocean", "mono"}

var bebopConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Source",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Bebop.Source },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bebop.Source = cycleString(bebopSources, c.Bebop.Source, dir)
		},
	},
	{
		label: "Wave Count",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.Bebop.WaveCount) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bebop.WaveCount = clampInt(c.Bebop.WaveCount+dir, 1, 3)
		},
	},
	{
		label: "Style",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Bebop.Style },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bebop.Style = cycleString(bebopStyles, c.Bebop.Style, dir)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Bebop.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bebop.Palette = cycleString(bebopPalettes, c.Bebop.Palette, dir)
		},
	},
	{
		label: "Thickness",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Bebop.Thickness) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Bebop.Thickness = !c.Bebop.Thickness },
	},
	{
		label: "Mirror",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Bebop.Mirror) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Bebop.Mirror = !c.Bebop.Mirror },
	},
	{
		label: "Amplitude",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Bebop.Amplitude) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bebop.Amplitude = round2(clampFloat(c.Bebop.Amplitude+float64(dir)*0.1, 0.4, 1.6))
		},
	},
	{
		label: "Speed",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Bebop.Speed) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bebop.Speed = round2(clampFloat(c.Bebop.Speed+float64(dir)*0.2, 0.2, 3.0))
		},
	},
	{
		label: "Beat Pulse",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Bebop.BeatPulse) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Bebop.BeatPulse = round2(clampFloat(c.Bebop.BeatPulse+float64(dir)*0.2, 0.0, 2.0))
		},
	},
	visConfigFields[9],  // Sensitivity (shared FFT)
	visConfigFields[11], // Noise Reduction (shared FFT)
}

var hyperspaceDirections = []string{"forward", "reverse"}
var hyperspacePalettes = []string{"theme", "cyan", "amber", "crimson", "mono"}

var hyperspaceConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Stars",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%d", c.Hyperspace.Stars) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Stars = clampInt(c.Hyperspace.Stars+dir*12, 24, 160)
		},
	},
	{
		label: "Direction",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Hyperspace.Direction },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Direction = cycleString(hyperspaceDirections, c.Hyperspace.Direction, dir)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Hyperspace.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Palette = cycleString(hyperspacePalettes, c.Hyperspace.Palette, dir)
		},
	},
	{
		label: "Trail",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Hyperspace.Trail) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Trail = round2(clampFloat(c.Hyperspace.Trail+float64(dir)*0.25, 0.5, 3.0))
		},
	},
	{
		label: "Spin",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Hyperspace.Spin) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Spin = round2(clampFloat(c.Hyperspace.Spin+float64(dir)*0.2, 0.0, 2.0))
		},
	},
	{
		label: "Core Glow",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Hyperspace.CoreGlow) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Hyperspace.CoreGlow = !c.Hyperspace.CoreGlow },
	},
	{
		label: "Speed",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Hyperspace.Speed) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.Speed = round2(clampFloat(c.Hyperspace.Speed+float64(dir)*0.2, 0.2, 3.0))
		},
	},
	{
		label: "Beat Pulse",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Hyperspace.BeatPulse) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Hyperspace.BeatPulse = round2(clampFloat(c.Hyperspace.BeatPulse+float64(dir)*0.2, 0.0, 2.0))
		},
	},
	visConfigFields[9],  // Sensitivity (shared FFT)
	visConfigFields[11], // Noise Reduction (shared FFT)
}

var scopeStyles = []string{"line", "mirror", "bars", "dots"}
var scopePalettes = []string{"theme", "phosphor", "amber", "cyan", "mono"}

var scopeConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Style",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Scope.Style },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Scope.Style = cycleString(scopeStyles, c.Scope.Style, dir)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Scope.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Scope.Palette = cycleString(scopePalettes, c.Scope.Palette, dir)
		},
	},
	{
		label: "Gain",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Scope.Gain) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Scope.Gain = round2(clampFloat(c.Scope.Gain+float64(dir)*0.1, 0.4, 2.5))
		},
	},
	{
		label: "Baseline",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Scope.Baseline) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Scope.Baseline = !c.Scope.Baseline },
	},
	{
		label: "Grid",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Scope.Grid) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Scope.Grid = !c.Scope.Grid },
	},
	{
		label: "Smooth",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Scope.Smooth) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Scope.Smooth = !c.Scope.Smooth },
	},
	{
		label: "Stereo",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Scope.Stereo) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Scope.Stereo = !c.Scope.Stereo },
	},
	{
		label: "Thickness",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Scope.Thickness) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Scope.Thickness = !c.Scope.Thickness },
	},
}

var moonCharsets = []string{"auto", "kitty", "braille", "hd", "ascii", "code", "shade"}
var moonPalettes = []string{"edgerunners", "theme", "cyan", "mono"}

var moonConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Charset",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Moon.Charset },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Moon.Charset = cycleString(moonCharsets, c.Moon.Charset, dir)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Moon.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Moon.Palette = cycleString(moonPalettes, c.Moon.Palette, dir)
		},
	},
	{
		label: "Figures",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Moon.Figures) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Moon.Figures = !c.Moon.Figures },
	},
	{
		label: "Stars",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Moon.Stars) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Moon.Stars = !c.Moon.Stars },
	},
	{
		label: "Earth Size",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Moon.EarthSize) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Moon.EarthSize = round2(clampFloat(c.Moon.EarthSize+float64(dir)*0.1, 0.6, 1.4))
		},
	},
	{
		label: "Beat Pulse",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Moon.BeatPulse) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Moon.BeatPulse = round2(clampFloat(c.Moon.BeatPulse+float64(dir)*0.2, 0.0, 2.0))
		},
	},
	{
		label: "Speed",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Moon.Speed) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Moon.Speed = round2(clampFloat(c.Moon.Speed+float64(dir)*0.2, 0.2, 3.0))
		},
	},
	visConfigFields[9],  // Sensitivity (shared FFT)
	visConfigFields[11], // Noise Reduction (shared FFT)
}

var rooftopPalettes = []string{"ink", "amber", "cyan", "theme"}

var rooftopConfigFields = []visConfigField{
	visConfigFields[0], // Mode
	{
		label: "Charset",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Rooftop.Charset },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Rooftop.Charset = cycleString(moonCharsets, c.Rooftop.Charset, dir)
		},
	},
	{
		label: "Palette",
		value: func(c config.VisualizerConfig, _ VisMode) string { return c.Rooftop.Palette },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Rooftop.Palette = cycleString(rooftopPalettes, c.Rooftop.Palette, dir)
		},
	},
	{
		label: "Clouds",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Rooftop.Clouds) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Rooftop.Clouds = !c.Rooftop.Clouds },
	},
	{
		label: "Figure",
		value: func(c config.VisualizerConfig, _ VisMode) string { return boolOnOff(c.Rooftop.Figure) },
		step:  func(c *config.VisualizerConfig, _ *VisMode, _ int) { c.Rooftop.Figure = !c.Rooftop.Figure },
	},
	{
		label: "Beat Pulse",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Rooftop.BeatPulse) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Rooftop.BeatPulse = round2(clampFloat(c.Rooftop.BeatPulse+float64(dir)*0.2, 0.0, 2.0))
		},
	},
	{
		label: "Speed",
		value: func(c config.VisualizerConfig, _ VisMode) string { return fmt.Sprintf("%.1fx", c.Rooftop.Speed) },
		step: func(c *config.VisualizerConfig, _ *VisMode, dir int) {
			c.Rooftop.Speed = round2(clampFloat(c.Rooftop.Speed+float64(dir)*0.2, 0.2, 3.0))
		},
	},
	visConfigFields[9],  // Sensitivity (shared FFT)
	visConfigFields[11], // Noise Reduction (shared FFT)
}

func (a *App) activeVisConfigFields() []visConfigField {
	switch a.vis.Mode {
	case VisArcEnCiel:
		return arcEnCielConfigFields
	case VisBebop:
		return bebopConfigFields
	case VisHyperspace:
		return hyperspaceConfigFields
	case VisDriversHigh:
		return driversHighConfigFields
	case VisPodcastScope:
		return scopeConfigFields
	case VisMoon:
		return moonConfigFields
	case VisRooftop:
		return rooftopConfigFields
	default:
		return visConfigFields
	}
}

func (a *App) openVisConfig() {
	a.cfg.Visualizer.Normalize()
	a.prevVisCfg = a.cfg.Visualizer
	a.prevVisMode = a.vis.Mode
	a.visCursor = 0
	a.overlay = OverlayVisConfig
}

func (a *App) applyVisConfig() {
	a.cfg.Visualizer.Normalize()
	a.vis.SetCavaConfig(a.cfg.Visualizer)
	a.analyzer.SetConfig(audio.AnalyzerConfig{
		NoiseReduction: a.cfg.Visualizer.NoiseReduction,
		Gravity:        a.cfg.Visualizer.Gravity,
		Sensitivity:    a.cfg.Visualizer.Sensitivity,
		Monstercat:     a.cfg.Visualizer.Monstercat,
	})
}

func (a *App) handleVisConfigKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	fields := a.activeVisConfigFields()
	if a.visCursor >= len(fields) {
		a.visCursor = 0
	}
	switch msg.String() {
	case "esc", "c":
		a.cfg.Visualizer = a.prevVisCfg
		a.vis.Mode = a.prevVisMode
		a.applyVisConfig()
		a.overlay = OverlayNone
		return a, nil
	case "enter":
		a.cfg.Visualizer.Mode = a.vis.Mode.Slug()
		a.applyVisConfig()
		if a.opts.ConfigPath != "" {
			_ = config.Save(a.opts.ConfigPath, a.cfg)
		}
		a.statusNotice = "visualizer config saved"
		a.overlay = OverlayNone
		return a, nil
	case "up", "k":
		if a.visCursor > 0 {
			a.visCursor--
		}
		return a, nil
	case "down", "j":
		if a.visCursor < len(fields)-1 {
			a.visCursor++
		}
		return a, nil
	case "left", "h":
		fields[a.visCursor].step(&a.cfg.Visualizer, &a.vis.Mode, -1)
		a.applyVisConfig()
		return a, nil
	case "right", "l", " ":
		fields[a.visCursor].step(&a.cfg.Visualizer, &a.vis.Mode, 1)
		a.applyVisConfig()
		return a, nil
	}
	return a, nil
}
