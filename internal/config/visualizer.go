package config

import "strings"

type VisualizerConfig struct {
	Mode           string            `toml:"mode"`        // arc-en-ciel | bebop | cava | hyperspace | drivers-high | scope | rooftop
	BarStyle       string            `toml:"bar_style"`   // cava | led | block | dot
	Bars           int               `toml:"bars"`        // 0 = auto
	BarWidth       int               `toml:"bar_width"`   // 1..6
	BarSpacing     int               `toml:"bar_spacing"` // 0..4
	Orientation    string            `toml:"orientation"` // bottom | top | center | stereo-mirror
	Reverse        bool              `toml:"reverse"`
	Gradient       []string          `toml:"gradient"` // empty = interpolate active theme Low -> Mid -> High -> Peak
	PeakHold       bool              `toml:"peak_hold"`
	PeakChar       string            `toml:"peak_char"`
	Monstercat     bool              `toml:"monstercat"`
	Gravity        float64           `toml:"gravity"`
	NoiseReduction float64           `toml:"noise_reduction"`
	Sensitivity    float64           `toml:"sensitivity"`
	ArcEnCiel      ArcEnCielConfig   `toml:"arc_en_ciel"`
	Bebop          BebopConfig       `toml:"bebop"`
	Hyperspace     HyperspaceConfig  `toml:"hyperspace"`
	DriversHigh    DriversHighConfig `toml:"drivers_high"`
	Scope          ScopeConfig       `toml:"scope"`
	Rooftop        RooftopConfig     `toml:"rooftop"`
}

type RooftopConfig struct {
	Charset   string  `toml:"charset"`    // auto | braille
	Palette   string  `toml:"palette"`    // ink | amber | cyan | theme
	ImagePath string  `toml:"image_path"` // optional local PNG/JPG frame (never bundled in repo)
	Clouds    bool    `toml:"clouds"`     // subtle audio-reactive breathing/sway on sky clouds
	Figure    bool    `toml:"figure"`     // show seated rooftop silhouette + animated cigarette smoke
	BeatPulse float64 `toml:"beat_pulse"` // 0.0..2.0
	Speed     float64 `toml:"speed"`      // 0.2..3.0
}

func DefaultRooftop() RooftopConfig {
	return RooftopConfig{
		Charset:   "auto",
		Palette:   "ink",
		Clouds:    true,
		Figure:    true,
		BeatPulse: 1.0,
		Speed:     1.0,
	}
}

func (r *RooftopConfig) Normalize() {
	switch strings.ToLower(strings.TrimSpace(r.Charset)) {
	case "auto", "braille":
		r.Charset = strings.ToLower(strings.TrimSpace(r.Charset))
	default:
		r.Charset = "auto"
	}
	switch strings.ToLower(strings.TrimSpace(r.Palette)) {
	case "ink", "amber", "cyan", "theme":
		r.Palette = strings.ToLower(strings.TrimSpace(r.Palette))
	default:
		r.Palette = "ink"
	}
	if r.BeatPulse < 0 {
		r.BeatPulse = 0
	}
	if r.BeatPulse > 2.0 {
		r.BeatPulse = 2.0
	}
	if r.Speed < 0.2 || r.Speed > 3.0 {
		r.Speed = 1.0
	}
}

type ArcEnCielConfig struct {
	Style     string  `toml:"style"`      // glass | wireframe | neon
	Camera    string  `toml:"camera"`     // canyon | cruise | orbit
	Density   int     `toml:"density"`    // 4..10
	Speed     float64 `toml:"speed"`      // 0.2..3.0
	Height    float64 `toml:"height"`     // 0.4..2.0
	BeatPulse float64 `toml:"beat_pulse"` // 0.0..2.0
	Grid      bool    `toml:"grid"`       // street ground grid
	Stars     bool    `toml:"stars"`      // starry night sky
	Palette   string  `toml:"palette"`    // theme | prism | cyber | emerald | amber | mono
}

type BebopConfig struct {
	WaveCount int     `toml:"wave_count"` // 1..3
	Style     string  `toml:"style"`      // line | filled | dotted
	Source    string  `toml:"source"`     // spectrum | wave | blend
	Amplitude float64 `toml:"amplitude"`  // 0.4..1.6
	Speed     float64 `toml:"speed"`      // 0.2..3.0
	BeatPulse float64 `toml:"beat_pulse"` // 0.0..2.0
	Thickness bool    `toml:"thickness"`
	Mirror    bool    `toml:"mirror"`
	Palette   string  `toml:"palette"` // theme | noir | amber | ocean | mono
}

type HyperspaceConfig struct {
	Stars     int     `toml:"stars"`      // 24..160
	Trail     float64 `toml:"trail"`      // 0.5..3.0
	Speed     float64 `toml:"speed"`      // 0.2..3.0
	BeatPulse float64 `toml:"beat_pulse"` // 0.0..2.0
	Spin      float64 `toml:"spin"`       // 0.0..2.0
	CoreGlow  bool    `toml:"core_glow"`
	Direction string  `toml:"direction"` // forward | reverse
	Palette   string  `toml:"palette"`   // theme | cyan | amber | crimson | mono
}

type ScopeConfig struct {
	Style     string  `toml:"style"` // line | mirror | bars | dots
	Gain      float64 `toml:"gain"`  // 0.4..2.5
	Baseline  bool    `toml:"baseline"`
	Grid      bool    `toml:"grid"`
	Smooth    bool    `toml:"smooth"`
	Stereo    bool    `toml:"stereo"`
	Thickness bool    `toml:"thickness"`
	Palette   string  `toml:"palette"` // theme | phosphor | amber | cyan | mono
}

type DriversHighConfig struct {
	SunStyle    string  `toml:"sun_style"` // striped | solid | ring | off
	Skyline     string  `toml:"skyline"`   // eq | mountains | off
	Palette     string  `toml:"palette"`   // theme | outrun | synth | emerald | mono
	Stars       bool    `toml:"stars"`
	Horizon     float64 `toml:"horizon"`      // 0.20..0.60
	Speed       float64 `toml:"speed"`        // 0.2..3.0
	GridDensity int     `toml:"grid_density"` // 4..12
	RoadLanes   int     `toml:"road_lanes"`   // 2..8
	BeatPulse   float64 `toml:"beat_pulse"`   // 0.0..2.0
}

func DefaultArcEnCiel() ArcEnCielConfig {
	return ArcEnCielConfig{
		Style:     "glass",
		Camera:    "canyon",
		Density:   6,
		Speed:     1.0,
		Height:    1.0,
		BeatPulse: 1.0,
		Grid:      true,
		Stars:     true,
		Palette:   "theme",
	}
}

func (a *ArcEnCielConfig) Normalize() {
	switch strings.ToLower(strings.TrimSpace(a.Style)) {
	case "glass", "wireframe", "neon":
		a.Style = strings.ToLower(strings.TrimSpace(a.Style))
	default:
		a.Style = "glass"
	}
	switch strings.ToLower(strings.TrimSpace(a.Camera)) {
	case "canyon", "cruise", "orbit":
		a.Camera = strings.ToLower(strings.TrimSpace(a.Camera))
	default:
		a.Camera = "canyon"
	}
	if a.Density < 4 || a.Density > 10 {
		a.Density = 6
	}
	if a.Speed < 0.2 || a.Speed > 3.0 {
		a.Speed = 1.0
	}
	if a.Height < 0.4 || a.Height > 2.0 {
		a.Height = 1.0
	}
	if a.BeatPulse < 0 {
		a.BeatPulse = 1.0
	}
	if a.BeatPulse > 2.0 {
		a.BeatPulse = 2.0
	}
	switch strings.ToLower(strings.TrimSpace(a.Palette)) {
	case "theme", "prism", "cyber", "emerald", "amber", "mono":
		a.Palette = strings.ToLower(strings.TrimSpace(a.Palette))
	default:
		a.Palette = "theme"
	}
}

func DefaultBebop() BebopConfig {
	return BebopConfig{
		WaveCount: 3,
		Style:     "line",
		Source:    "spectrum",
		Amplitude: 1.0,
		Speed:     1.0,
		BeatPulse: 1.0,
		Thickness: false,
		Mirror:    false,
		Palette:   "theme",
	}
}

func (b *BebopConfig) Normalize() {
	if b.WaveCount < 1 || b.WaveCount > 3 {
		b.WaveCount = 3
	}
	switch strings.ToLower(strings.TrimSpace(b.Style)) {
	case "line", "filled", "dotted":
		b.Style = strings.ToLower(strings.TrimSpace(b.Style))
	default:
		b.Style = "line"
	}
	switch strings.ToLower(strings.TrimSpace(b.Source)) {
	case "spectrum", "wave", "blend":
		b.Source = strings.ToLower(strings.TrimSpace(b.Source))
	default:
		b.Source = "spectrum"
	}
	if b.Amplitude < 0.4 || b.Amplitude > 1.6 {
		b.Amplitude = 1.0
	}
	if b.Speed < 0.2 || b.Speed > 3.0 {
		b.Speed = 1.0
	}
	if b.BeatPulse < 0 {
		b.BeatPulse = 0
	}
	if b.BeatPulse > 2.0 {
		b.BeatPulse = 2.0
	}
	switch strings.ToLower(strings.TrimSpace(b.Palette)) {
	case "theme", "noir", "amber", "ocean", "mono":
		b.Palette = strings.ToLower(strings.TrimSpace(b.Palette))
	default:
		b.Palette = "theme"
	}
}

func DefaultHyperspace() HyperspaceConfig {
	return HyperspaceConfig{
		Stars:     72,
		Trail:     1.0,
		Speed:     1.0,
		BeatPulse: 1.0,
		Spin:      0.0,
		CoreGlow:  false,
		Direction: "forward",
		Palette:   "theme",
	}
}

func (h *HyperspaceConfig) Normalize() {
	if h.Stars < 24 || h.Stars > 160 {
		h.Stars = 72
	}
	if h.Trail < 0.5 || h.Trail > 3.0 {
		h.Trail = 1.0
	}
	if h.Speed < 0.2 || h.Speed > 3.0 {
		h.Speed = 1.0
	}
	if h.BeatPulse < 0 || h.BeatPulse > 2.0 {
		h.BeatPulse = 1.0
	}
	if h.Spin < 0 {
		h.Spin = 0
	}
	if h.Spin > 2.0 {
		h.Spin = 2.0
	}
	switch strings.ToLower(strings.TrimSpace(h.Direction)) {
	case "forward", "reverse":
		h.Direction = strings.ToLower(strings.TrimSpace(h.Direction))
	default:
		h.Direction = "forward"
	}
	switch strings.ToLower(strings.TrimSpace(h.Palette)) {
	case "theme", "cyan", "amber", "crimson", "mono":
		h.Palette = strings.ToLower(strings.TrimSpace(h.Palette))
	default:
		h.Palette = "theme"
	}
}

func DefaultScope() ScopeConfig {
	return ScopeConfig{
		Style:     "line",
		Gain:      1.0,
		Baseline:  true,
		Grid:      false,
		Smooth:    false,
		Stereo:    false,
		Thickness: false,
		Palette:   "theme",
	}
}

func (s *ScopeConfig) Normalize() {
	switch strings.ToLower(strings.TrimSpace(s.Style)) {
	case "line", "mirror", "bars", "dots":
		s.Style = strings.ToLower(strings.TrimSpace(s.Style))
	default:
		s.Style = "line"
	}
	if s.Gain < 0.4 || s.Gain > 2.5 {
		s.Gain = 1.0
	}
	switch strings.ToLower(strings.TrimSpace(s.Palette)) {
	case "theme", "phosphor", "amber", "cyan", "mono":
		s.Palette = strings.ToLower(strings.TrimSpace(s.Palette))
	default:
		s.Palette = "theme"
	}
}

func DefaultDriversHigh() DriversHighConfig {
	return DriversHighConfig{
		SunStyle:    "striped",
		Skyline:     "eq",
		Palette:     "theme",
		Stars:       true,
		Horizon:     0.35,
		Speed:       1.0,
		GridDensity: 6,
		RoadLanes:   4,
		BeatPulse:   1.0,
	}
}

func (d *DriversHighConfig) Normalize() {
	switch strings.ToLower(strings.TrimSpace(d.SunStyle)) {
	case "striped", "solid", "ring", "off":
		d.SunStyle = strings.ToLower(strings.TrimSpace(d.SunStyle))
	default:
		d.SunStyle = "striped"
	}

	switch strings.ToLower(strings.TrimSpace(d.Skyline)) {
	case "eq", "mountains", "off":
		d.Skyline = strings.ToLower(strings.TrimSpace(d.Skyline))
	default:
		d.Skyline = "eq"
	}

	switch strings.ToLower(strings.TrimSpace(d.Palette)) {
	case "theme", "outrun", "synth", "emerald", "mono":
		d.Palette = strings.ToLower(strings.TrimSpace(d.Palette))
	default:
		d.Palette = "theme"
	}

	if d.Horizon < 0.20 || d.Horizon > 0.60 {
		d.Horizon = 0.35
	}
	if d.Speed < 0.2 || d.Speed > 3.0 {
		d.Speed = 1.0
	}
	if d.GridDensity < 4 {
		d.GridDensity = 6
	}
	if d.GridDensity > 12 {
		d.GridDensity = 12
	}
	if d.RoadLanes < 2 {
		d.RoadLanes = 4
	}
	if d.RoadLanes > 8 {
		d.RoadLanes = 8
	}
	if d.BeatPulse < 0 {
		d.BeatPulse = 0
	}
	if d.BeatPulse > 2.0 {
		d.BeatPulse = 2.0
	}
}

func DefaultVisualizer() VisualizerConfig {
	return VisualizerConfig{
		Mode:           "arc-en-ciel",
		BarStyle:       "cava",
		Bars:           0,
		BarWidth:       2,
		BarSpacing:     1,
		Orientation:    "bottom",
		Reverse:        false,
		Gradient:       []string{},
		PeakHold:       true,
		PeakChar:       "▔",
		Monstercat:     true,
		Gravity:        1.0,
		NoiseReduction: 0.77,
		Sensitivity:    1.0,
		ArcEnCiel:      DefaultArcEnCiel(),
		Bebop:          DefaultBebop(),
		Hyperspace:     DefaultHyperspace(),
		DriversHigh:    DefaultDriversHigh(),
		Scope:          DefaultScope(),
		Rooftop:        DefaultRooftop(),
	}
}

func (v *VisualizerConfig) Normalize() {
	m := strings.ToLower(strings.TrimSpace(v.Mode))
	switch {
	case m == "arc-en-ciel" || m == "bebop" || m == "cava" || m == "hyperspace" || m == "drivers-high" || m == "scope" || m == "rooftop":
		v.Mode = m
	case strings.HasPrefix(m, "custom:") && len(m) > len("custom:"):
		v.Mode = "custom:" + SanitizeVisSlug(strings.TrimPrefix(m, "custom:"))
	default:
		v.Mode = "arc-en-ciel"
	}

	switch strings.ToLower(strings.TrimSpace(v.BarStyle)) {
	case "cava", "led", "block", "dot":
		v.BarStyle = strings.ToLower(strings.TrimSpace(v.BarStyle))
	default:
		v.BarStyle = "cava"
	}

	switch strings.ToLower(strings.TrimSpace(v.Orientation)) {
	case "bottom", "top", "center", "stereo-mirror":
		v.Orientation = strings.ToLower(strings.TrimSpace(v.Orientation))
	default:
		v.Orientation = "bottom"
	}

	if v.Bars < 0 {
		v.Bars = 0
	}
	if v.Bars > 256 {
		v.Bars = 256
	}
	if v.BarWidth < 1 {
		v.BarWidth = 1
	}
	if v.BarWidth > 6 {
		v.BarWidth = 6
	}
	if v.BarSpacing < 0 {
		v.BarSpacing = 0
	}
	if v.BarSpacing > 4 {
		v.BarSpacing = 4
	}
	if strings.TrimSpace(v.PeakChar) == "" {
		v.PeakChar = "▔"
	}
	if v.Gravity < 0.2 {
		v.Gravity = 0.2
	}
	if v.Gravity > 3.0 {
		v.Gravity = 3.0
	}
	if v.NoiseReduction < 0 {
		v.NoiseReduction = 0
	}
	if v.NoiseReduction > 0.95 {
		v.NoiseReduction = 0.95
	}
	if v.Sensitivity < 0.2 {
		v.Sensitivity = 0.2
	}
	if v.Sensitivity > 3.0 {
		v.Sensitivity = 3.0
	}
	if v.Gradient == nil {
		v.Gradient = []string{}
	}
	v.ArcEnCiel.Normalize()
	v.Bebop.Normalize()
	v.Hyperspace.Normalize()
	v.DriversHigh.Normalize()
	v.Scope.Normalize()
	v.Rooftop.Normalize()
}
