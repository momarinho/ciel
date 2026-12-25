package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Player     PlayerConfig     `toml:"player"`
	Audio      AudioConfig      `toml:"audio"`
	Visualizer VisualizerConfig `toml:"visualizer"`
	Radio      RadioConfig      `toml:"radio"`
	Subsonic   SubsonicConfig   `toml:"subsonic"`
	Plugins    PluginsConfig    `toml:"plugins"`
	Scrobble   ScrobbleConfig   `toml:"scrobble"`
	YouTube    YouTubeConfig    `toml:"youtube"`
	Sidecar    SidecarConfig    `toml:"sidecar"`
	LLM        LLMConfig        `toml:"llm"`
	Sync       SyncConfig       `toml:"sync"`
}

type SyncConfig struct {
	OnStart bool `toml:"on_start"`
}

type PluginsConfig struct {
	Enabled bool `toml:"enabled"`
}

type SubsonicConfig struct {
	URL         string `toml:"url"`
	Username    string `toml:"username"`
	PasswordEnv string `toml:"password_env"`
}

type ScrobbleConfig struct {
	ListenBrainzEnabled  bool   `toml:"listenbrainz_enabled"`
	ListenBrainzTokenEnv string `toml:"listenbrainz_token_env"`
}

type AudioConfig struct {
	EQ           EQConfig        `toml:"eq"`
	Normalize    NormalizeConfig `toml:"normalize"`
	CrossfadeSec int             `toml:"crossfade_sec"` // 0 = off (gapless), 1..5 = seconds
}

type NormalizeConfig struct {
	Enabled  bool    `toml:"enabled"`
	Mode     string  `toml:"mode"` // track | album | rms
	PreampDB float64 `toml:"preamp_db"`
	Limiter  bool    `toml:"limiter"`
}

func DefaultNormalize() NormalizeConfig {
	return NormalizeConfig{
		Enabled:  false,
		Mode:     "track",
		PreampDB: 0.0,
		Limiter:  true,
	}
}

func (a *AudioConfig) NormalizeValues() {
	a.EQ.Normalize()
	if a.CrossfadeSec < 0 {
		a.CrossfadeSec = 0
	}
	if a.CrossfadeSec > 5 {
		a.CrossfadeSec = 5
	}
	if a.Normalize.PreampDB < -12 {
		a.Normalize.PreampDB = -12
	}
	if a.Normalize.PreampDB > 12 {
		a.Normalize.PreampDB = 12
	}
	switch strings.ToLower(strings.TrimSpace(a.Normalize.Mode)) {
	case "track", "album", "rms":
		a.Normalize.Mode = strings.ToLower(strings.TrimSpace(a.Normalize.Mode))
	default:
		a.Normalize.Mode = "track"
	}
}

type EQConfig struct {
	Enabled bool        `toml:"enabled"`
	Preset  string      `toml:"preset"`
	Bands   [10]float64 `toml:"bands"`
}

func DefaultEQ() EQConfig {
	return EQConfig{
		Enabled: false,
		Preset:  "flat",
	}
}

func (e *EQConfig) Normalize() {
	if strings.TrimSpace(e.Preset) == "" {
		e.Preset = "flat"
	}
	for i := range e.Bands {
		if e.Bands[i] < -12 {
			e.Bands[i] = -12
		}
		if e.Bands[i] > 12 {
			e.Bands[i] = 12
		}
	}
}

type RadioConfig struct {
	CustomServers []string `toml:"custom_servers"`
}

type VisualizerConfig struct {
	Mode           string            `toml:"mode"`        // arc-en-ciel | bebop | cava | hyperspace | drivers-high | scope | moon | rooftop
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
	Moon           MoonConfig        `toml:"moon"`
	Rooftop        RooftopConfig     `toml:"rooftop"`
}

type RooftopConfig struct {
	Charset   string  `toml:"charset"`    // auto | kitty | braille | hd | ascii | code | shade
	Palette   string  `toml:"palette"`    // ink | amber | cyan | theme
	ImagePath string  `toml:"image_path"` // optional local PNG/JPG frame (never bundled in repo)
	Clouds    bool    `toml:"clouds"`     // show dramatic billowing sky clouds
	Figure    bool    `toml:"figure"`     // show seated rooftop silhouette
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
	case "auto", "kitty", "braille", "hd", "ascii", "code", "shade":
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

type MoonConfig struct {
	Charset   string  `toml:"charset"`    // auto | kitty | braille | hd | ascii | code | shade
	Palette   string  `toml:"palette"`    // edgerunners | theme | cyan | mono
	ImagePath string  `toml:"image_path"` // optional local PNG/JPG frame (never bundled in repo)
	Figures   bool    `toml:"figures"`    // show both seated silhouettes
	Stars     bool    `toml:"stars"`      // show twinkling stars in deep space
	EarthSize float64 `toml:"earth_size"` // 0.6..1.4
	BeatPulse float64 `toml:"beat_pulse"` // 0.0..2.0
	Speed     float64 `toml:"speed"`      // 0.2..3.0
}

func DefaultMoon() MoonConfig {
	return MoonConfig{
		Charset:   "auto",
		Palette:   "edgerunners",
		Figures:   true,
		Stars:     true,
		EarthSize: 1.0,
		BeatPulse: 1.0,
		Speed:     1.0,
	}
}

func (m *MoonConfig) Normalize() {
	switch strings.ToLower(strings.TrimSpace(m.Charset)) {
	case "auto", "kitty", "braille", "hd", "ascii", "code", "shade":
		m.Charset = strings.ToLower(strings.TrimSpace(m.Charset))
	default:
		m.Charset = "auto"
	}
	switch strings.ToLower(strings.TrimSpace(m.Palette)) {
	case "edgerunners", "theme", "cyan", "mono":
		m.Palette = strings.ToLower(strings.TrimSpace(m.Palette))
	default:
		m.Palette = "edgerunners"
	}
	if m.EarthSize < 0.6 || m.EarthSize > 1.4 {
		m.EarthSize = 1.0
	}
	if m.BeatPulse < 0 {
		m.BeatPulse = 0
	}
	if m.BeatPulse > 2.0 {
		m.BeatPulse = 2.0
	}
	if m.Speed < 0.2 || m.Speed > 3.0 {
		m.Speed = 1.0
	}
}

type ArcEnCielConfig struct {
	BarWidth       int    `toml:"bar_width"`       // 1..4
	BarSpacing     int    `toml:"bar_spacing"`     // 0..3
	BarStyle       string `toml:"bar_style"`       // shade | cava | led | dot
	Orientation    string `toml:"orientation"`     // bottom | top | center | stereo-mirror
	Reverse        bool   `toml:"reverse"`         // invert bass/treble direction
	SmoothGradient bool   `toml:"smooth_gradient"` // smooth RGB gradient across height
	PeakHold       bool   `toml:"peak_hold"`
	PeakChar       string `toml:"peak_char"` // peak cap glyph
	Mirror         bool   `toml:"mirror"`
	Palette        string `toml:"palette"` // theme | prism | ocean | sunset | mono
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

type PlayerConfig struct {
	MusicDirs   []string `toml:"music_dirs"`
	Shuffle     bool     `toml:"shuffle"`
	Repeat      string   `toml:"repeat"` // off | one | all
	Theme       string   `toml:"theme"`
	FPS         int      `toml:"fps"`
	Volume      float64  `toml:"volume"` // 0.0..1.0
	Mouse       bool     `toml:"mouse"`
	AutoMonitor bool     `toml:"auto_monitor"` // automatically visualize system audio when idle/paused
	DefaultTab  string   `toml:"default_tab"`  // all | local | youtube | podcasts | radio | favorites | recent | music
}

func (p *PlayerConfig) Normalize() {
	switch strings.ToLower(strings.TrimSpace(p.Repeat)) {
	case "off", "one", "all":
		p.Repeat = strings.ToLower(strings.TrimSpace(p.Repeat))
	default:
		p.Repeat = "off"
	}
	if p.FPS < 15 || p.FPS > 120 {
		p.FPS = 60
	}
	if p.Volume < 0 {
		p.Volume = 0
	}
	if p.Volume > 1 {
		p.Volume = 1
	}
	switch strings.ToLower(strings.TrimSpace(p.DefaultTab)) {
	case "all", "local", "youtube", "podcasts", "radio", "favorites", "recent", "music":
		p.DefaultTab = strings.ToLower(strings.TrimSpace(p.DefaultTab))
	default:
		p.DefaultTab = "all"
	}
}

type YouTubeConfig struct {
	CookiesFrom string `toml:"cookies_from"`
}

type SidecarConfig struct {
	Enabled      bool   `toml:"enabled"`
	Host         string `toml:"host"`
	Port         int    `toml:"port"`
	WhisperModel string `toml:"whisper_model"`
}

type LLMConfig struct {
	Local LocalLLMConfig `toml:"local"`
	Cloud CloudLLMConfig `toml:"cloud"`
}

type LocalLLMConfig struct {
	BaseURL    string `toml:"base_url"`
	APIKey     string `toml:"api_key"`
	ChatModel  string `toml:"chat_model"`
	EmbedModel string `toml:"embed_model"`
	EmbedDims  int    `toml:"embed_dims"`
}

type CloudLLMConfig struct {
	Enabled   bool   `toml:"enabled"`
	BaseURL   string `toml:"base_url"`
	APIKeyEnv string `toml:"api_key_env"`
	ChatModel string `toml:"chat_model"`
}

func DefaultArcEnCiel() ArcEnCielConfig {
	return ArcEnCielConfig{
		BarWidth:       2,
		BarSpacing:     1,
		BarStyle:       "cava",
		Orientation:    "bottom",
		Reverse:        false,
		SmoothGradient: true,
		PeakHold:       true,
		PeakChar:       "▔",
		Mirror:         false,
		Palette:        "theme",
	}
}

func (a *ArcEnCielConfig) Normalize() {
	if a.BarWidth < 1 || a.BarWidth > 4 {
		a.BarWidth = 2
	}
	if a.BarSpacing < 0 || a.BarSpacing > 3 {
		a.BarSpacing = 1
	}
	switch strings.ToLower(strings.TrimSpace(a.BarStyle)) {
	case "shade", "cava", "led", "dot":
		a.BarStyle = strings.ToLower(strings.TrimSpace(a.BarStyle))
	case "half":
		a.BarStyle = "shade"
	default:
		a.BarStyle = "cava"
	}
	switch strings.ToLower(strings.TrimSpace(a.Orientation)) {
	case "bottom", "top", "center", "stereo-mirror":
		a.Orientation = strings.ToLower(strings.TrimSpace(a.Orientation))
	default:
		a.Orientation = "bottom"
	}
	if strings.TrimSpace(a.PeakChar) == "" {
		a.PeakChar = "▔"
	}
	switch strings.ToLower(strings.TrimSpace(a.Palette)) {
	case "theme", "prism", "ocean", "sunset", "mono":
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
		Moon:           DefaultMoon(),
		Rooftop:        DefaultRooftop(),
	}
}

func (v *VisualizerConfig) Normalize() {
	switch strings.ToLower(strings.TrimSpace(v.Mode)) {
	case "arc-en-ciel", "bebop", "cava", "hyperspace", "drivers-high", "scope", "moon", "rooftop":
		v.Mode = strings.ToLower(strings.TrimSpace(v.Mode))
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
	v.Moon.Normalize()
	v.Rooftop.Normalize()
}

func Default() Config {
	return Config{
		Player: PlayerConfig{
			MusicDirs:   []string{"~/Music"},
			Shuffle:     false,
			Repeat:      "off",
			Theme:       "ciel-dark",
			FPS:         60,
			Volume:      1.0,
			Mouse:       true,
			AutoMonitor: true,
			DefaultTab:  "all",
		},
		Audio: AudioConfig{
			EQ:           DefaultEQ(),
			Normalize:    DefaultNormalize(),
			CrossfadeSec: 0,
		},
		Visualizer: DefaultVisualizer(),
		Radio: RadioConfig{
			CustomServers: []string{},
		},
		Subsonic: SubsonicConfig{
			PasswordEnv: "CIEL_SUBSONIC_PASSWORD",
		},
		Plugins: PluginsConfig{
			Enabled: true,
		},
		Scrobble: ScrobbleConfig{
			ListenBrainzEnabled:  false,
			ListenBrainzTokenEnv: "CIEL_LISTENBRAINZ_TOKEN",
		},
		YouTube: YouTubeConfig{
			CookiesFrom: "",
		},
		Sidecar: SidecarConfig{
			Enabled:      true,
			Host:         "127.0.0.1",
			Port:         8421,
			WhisperModel: "base",
		},
		LLM: LLMConfig{
			Local: LocalLLMConfig{
				BaseURL:    "http://127.0.0.1:11434/v1",
				APIKey:     "ollama",
				ChatModel:  "qwen2.5:3b",
				EmbedModel: "nomic-embed-text",
				EmbedDims:  768,
			},
			Cloud: CloudLLMConfig{
				Enabled:   true,
				BaseURL:   "https://api.openai.com/v1",
				APIKeyEnv: "CIEL_CLOUD_API_KEY",
				ChatModel: "gpt-4o-mini",
			},
		},
		Sync: SyncConfig{OnStart: false},
	}
}

func ConfigPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("CIEL_CONFIG_PATH")); override != "" {
		return expandUserPath(override), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ciel", "config.toml"), nil
}

func ThemesDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ciel", "themes"), nil
}

func DBPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("CIEL_DB_PATH")); override != "" {
		return expandUserPath(override), nil
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "ciel", "library.db"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "ciel", "library.db"), nil
}

func expandUserPath(path string) string {
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func Load(path string) (Config, error) {
	cfg := Default()

	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if err := Save(path, cfg); err != nil {
			return cfg, err
		}
		cfg.expandPaths()
		return cfg, nil
	}

	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return cfg, err
	}
	cfg.Player.Normalize()
	cfg.Audio.NormalizeValues()
	cfg.Visualizer.Normalize()
	cfg.expandPaths()
	return cfg, nil
}

func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	canonical, err := encodeTOML(cfg)
	if err != nil {
		return err
	}
	data := canonical
	if existing, readErr := os.ReadFile(path); readErr == nil {
		merged, mergeErr := mergeTOML(string(existing), canonical)
		if mergeErr != nil {
			return mergeErr
		}
		data = []byte(merged)
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (c *Config) expandPaths() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	for i, dir := range c.Player.MusicDirs {
		if dir == "~" {
			c.Player.MusicDirs[i] = home
		} else if strings.HasPrefix(dir, "~/") {
			c.Player.MusicDirs[i] = filepath.Join(home, dir[2:])
		}
	}
}
