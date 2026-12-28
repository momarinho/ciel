package tui

import (
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/config"
)

// ToolCheck represents the availability of an external CLI tool used by Ciel.
type ToolCheck struct {
	Name     string
	Found    bool
	Required bool
	Hint     string
}

func DetectSystemTools() []ToolCheck {
	specs := []struct {
		name     string
		required bool
		hint     string
	}{
		{"ffmpeg", true, "audio decoding & streaming"},
		{"ffprobe", true, "local metadata & ReplayGain"},
		{"yt-dlp", false, "YouTube playback & VTT captions"},
		{"parec", false, "system audio monitor (M)"},
		{"uv", false, "optional Python AI sidecar"},
		{"ollama", false, "optional local LLM & embeddings"},
		{"notify-send", false, "optional desktop notifications"},
	}
	out := make([]ToolCheck, 0, len(specs))
	for _, s := range specs {
		_, err := exec.LookPath(s.name)
		out = append(out, ToolCheck{
			Name:     s.name,
			Found:    err == nil,
			Required: s.required,
			Hint:     s.hint,
		})
	}
	return out
}

type setupCategory struct {
	group string
	id    string
	label string
}

var setupCategories = []setupCategory{
	{group: "Essentials", id: "appearance", label: "Appearance & Theme"},
	{group: "Essentials", id: "startup", label: "Startup & Folders"},
	{group: "Essentials", id: "tools", label: "System & Tools"},
	{group: "Sources", id: "youtube", label: "YouTube"},
	{group: "Sources", id: "subsonic", label: "Navidrome / Subsonic"},
	{group: "Sources", id: "radio", label: "Radio Servers"},
	{group: "Applied AI", id: "sidecar", label: "Sidecar & Whisper"},
	{group: "Applied AI", id: "llm", label: "Local / Cloud LLM"},
}

type setupFieldKind int

const (
	setupText setupFieldKind = iota
	setupList
	setupBool
	setupChoice
)

type setupField struct {
	label  string
	kind   setupFieldKind
	value  func(*SetupModel) string
	adjust func(*SetupModel, int)
	text   func(*SetupModel) string
	set    func(*SetupModel, string)
}

// SetupModel is the standalone interactive `ciel setup` Bubble Tea model.
type SetupModel struct {
	ConfigPath   string
	Config       config.Config
	Themes       []Theme
	Theme        Theme
	Tools        []ToolCheck
	LaunchPlayer bool

	catCursor   int
	inDetail    bool
	fieldCursor int
	editing     bool
	editInput   string
	status      string
	width       int
	height      int
}

// NewSetupModel constructs a setup wizard loaded with the current config and themes.
func NewSetupModel(cfgPath string, cfg config.Config, themesDir string) *SetupModel {
	themes := LoadThemeList(themesDir)
	return &SetupModel{
		ConfigPath: cfgPath,
		Config:     cfg,
		Themes:     themes,
		Theme:      findTheme(themes, cfg.Player.Theme),
		Tools:      DetectSystemTools(),
		width:      100,
		height:     28,
	}
}

func (m *SetupModel) Init() tea.Cmd { return nil }

func (m *SetupModel) readyToolCount() (ready, total int) {
	for _, t := range m.Tools {
		total++
		if t.Found {
			ready++
		}
	}
	return ready, total
}

func (m *SetupModel) configuredSourceCount() int {
	n := 0
	if strings.TrimSpace(m.Config.Subsonic.URL) != "" {
		n++
	}
	if strings.TrimSpace(m.Config.YouTube.CookiesFrom) != "" {
		n++
	}
	if len(m.Config.Radio.CustomServers) > 0 {
		n++
	}
	if m.Config.Sidecar.Enabled {
		n++
	}
	return n
}

func (m *SetupModel) saveConfig() {
	m.Config.Player.Normalize()
	m.Config.Audio.NormalizeValues()
	m.Config.Sidecar.Normalize()
	if m.ConfigPath == "" {
		m.status = "no config path"
		return
	}
	if err := config.Save(m.ConfigPath, m.Config); err != nil {
		m.status = "save error: " + err.Error()
		return
	}
	m.status = "saved " + m.ConfigPath
}

func (m *SetupModel) fieldsForCategory(id string) []setupField {
	textF := func(label string, target func(*SetupModel) *string) setupField {
		return setupField{
			label: label, kind: setupText,
			value: func(m *SetupModel) string { return *target(m) },
			text:  func(m *SetupModel) string { return *target(m) },
			set:   func(m *SetupModel, v string) { *target(m) = strings.TrimSpace(v) },
		}
	}
	listF := func(label string, target func(*SetupModel) *[]string) setupField {
		return setupField{
			label: label, kind: setupList,
			value: func(m *SetupModel) string { return strings.Join(*target(m), ", ") },
			text:  func(m *SetupModel) string { return strings.Join(*target(m), ", ") },
			set: func(m *SetupModel, v string) {
				var out []string
				for _, p := range strings.Split(v, ",") {
					if s := strings.TrimSpace(p); s != "" {
						out = append(out, s)
					}
				}
				*target(m) = out
			},
		}
	}
	boolF := func(label string, target func(*SetupModel) *bool) setupField {
		return setupField{
			label: label, kind: setupBool,
			value: func(m *SetupModel) string {
				if *target(m) {
					return "ON"
				}
				return "OFF"
			},
			adjust: func(m *SetupModel, _ int) { *target(m) = !*target(m) },
		}
	}
	choiceF := func(label string, target func(*SetupModel) *string, choices []string, emptyLabel string) setupField {
		return setupField{
			label: label, kind: setupChoice,
			value: func(m *SetupModel) string {
				if *target(m) == "" && emptyLabel != "" {
					return emptyLabel
				}
				return *target(m)
			},
			adjust: func(m *SetupModel, dir int) {
				cur := strings.ToLower(strings.TrimSpace(*target(m)))
				idx := 0
				for i, c := range choices {
					if strings.EqualFold(c, cur) {
						idx = i
						break
					}
				}
				step := 1
				if dir < 0 {
					step = -1
				}
				*target(m) = choices[(idx+step+len(choices))%len(choices)]
			},
		}
	}

	switch id {
	case "appearance":
		visChoices := make([]string, 0, visModeCount)
		for vm := VisMode(0); vm < visModeCount; vm++ {
			visChoices = append(visChoices, vm.Slug())
		}
		return []setupField{
			{
				label: "Theme", kind: setupChoice,
				value: func(m *SetupModel) string { return m.Config.Player.Theme },
				adjust: func(m *SetupModel, dir int) {
					if len(m.Themes) == 0 {
						return
					}
					step := 1
					if dir < 0 {
						step = -1
					}
					idx := findThemeIndex(m.Themes, m.Config.Player.Theme)
					idx = (idx + step + len(m.Themes)) % len(m.Themes)
					m.Theme = m.Themes[idx]
					m.Config.Player.Theme = m.Theme.Name
				},
			},
			choiceF("Visualizer", func(m *SetupModel) *string { return &m.Config.Visualizer.Mode }, visChoices, ""),
		}
	case "startup":
		return []setupField{
			listF("Music dirs", func(m *SetupModel) *[]string { return &m.Config.Player.MusicDirs }),
			choiceF("Default tab", func(m *SetupModel) *string { return &m.Config.Player.DefaultTab }, []string{"all", "local", "youtube", "podcasts", "radio", "favorites", "recent", "music"}, ""),
			choiceF("Default layout", func(m *SetupModel) *string { return &m.Config.Player.DefaultLayout }, []string{"compact", "cockpit"}, ""),
			boolF("Auto monitor", func(m *SetupModel) *bool { return &m.Config.Player.AutoMonitor }),
			choiceF("Auto resume", func(m *SetupModel) *string { return &m.Config.Player.AutoResume }, []string{"all", "spoken", "off"}, ""),
		}
	case "youtube":
		return []setupField{
			choiceF("Cookies from", func(m *SetupModel) *string { return &m.Config.YouTube.CookiesFrom }, []string{"", "firefox", "chromium", "brave", "chrome", "edge", "safari", "vivaldi", "opera"}, "none"),
		}
	case "subsonic":
		return []setupField{
			textF("Server URL", func(m *SetupModel) *string { return &m.Config.Subsonic.URL }),
			textF("Username", func(m *SetupModel) *string { return &m.Config.Subsonic.Username }),
			textF("Password env", func(m *SetupModel) *string { return &m.Config.Subsonic.PasswordEnv }),
			boolF("Sync on start", func(m *SetupModel) *bool { return &m.Config.Sync.OnStart }),
		}
	case "radio":
		return []setupField{
			listF("Custom servers", func(m *SetupModel) *[]string { return &m.Config.Radio.CustomServers }),
		}
	case "sidecar":
		return []setupField{
			boolF("Sidecar enabled", func(m *SetupModel) *bool { return &m.Config.Sidecar.Enabled }),
			choiceF("Whisper model", func(m *SetupModel) *string { return &m.Config.Sidecar.WhisperModel }, []string{"tiny", "base", "small", "medium"}, ""),
		}
	case "llm":
		return []setupField{
			textF("Local LLM URL", func(m *SetupModel) *string { return &m.Config.LLM.Local.BaseURL }),
			textF("Local chat model", func(m *SetupModel) *string { return &m.Config.LLM.Local.ChatModel }),
			boolF("Cloud fallback", func(m *SetupModel) *bool { return &m.Config.LLM.Cloud.Enabled }),
			textF("Cloud model", func(m *SetupModel) *string { return &m.Config.LLM.Cloud.ChatModel }),
			textF("API key env", func(m *SetupModel) *string { return &m.Config.LLM.Cloud.APIKeyEnv }),
		}
	default:
		return nil
	}
}

func (m *SetupModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tea.KeyMsg:
		if m.editing {
			switch msg.String() {
			case "esc":
				m.editing = false
				m.editInput = ""
			case "enter":
				fields := m.fieldsForCategory(setupCategories[m.catCursor].id)
				if m.fieldCursor >= 0 && m.fieldCursor < len(fields) && fields[m.fieldCursor].set != nil {
					fields[m.fieldCursor].set(m, m.editInput)
					m.saveConfig()
				}
				m.editing = false
				m.editInput = ""
			case "backspace":
				if r := []rune(m.editInput); len(r) > 0 {
					m.editInput = string(r[:len(r)-1])
				}
			default:
				if len(msg.Runes) > 0 {
					m.editInput += string(msg.Runes)
				}
			}
			return m, nil
		}

		switch msg.String() {
		case "ctrl+c", "q":
			m.saveConfig()
			return m, tea.Quit
		case "p":
			m.saveConfig()
			m.LaunchPlayer = true
			return m, tea.Quit
		case "s":
			m.saveConfig()
			return m, nil
		case "esc":
			if m.inDetail {
				m.inDetail = false
				return m, nil
			}
			m.saveConfig()
			return m, tea.Quit
		case "up", "k":
			if m.inDetail {
				if m.fieldCursor > 0 {
					m.fieldCursor--
				}
			} else if m.catCursor > 0 {
				m.catCursor--
				m.fieldCursor = 0
			}
		case "down", "j":
			if m.inDetail {
				fields := m.fieldsForCategory(setupCategories[m.catCursor].id)
				if m.fieldCursor < len(fields)-1 {
					m.fieldCursor++
				}
			} else if m.catCursor < len(setupCategories)-1 {
				m.catCursor++
				m.fieldCursor = 0
			}
		case "right", "l":
			if !m.inDetail {
				if len(m.fieldsForCategory(setupCategories[m.catCursor].id)) > 0 {
					m.inDetail = true
					m.fieldCursor = 0
				}
			} else {
				fields := m.fieldsForCategory(setupCategories[m.catCursor].id)
				if m.fieldCursor < len(fields) && fields[m.fieldCursor].adjust != nil {
					fields[m.fieldCursor].adjust(m, 1)
					m.saveConfig()
				}
			}
		case "left", "h":
			if m.inDetail {
				fields := m.fieldsForCategory(setupCategories[m.catCursor].id)
				if m.fieldCursor < len(fields) && fields[m.fieldCursor].adjust != nil {
					fields[m.fieldCursor].adjust(m, -1)
					m.saveConfig()
				} else {
					m.inDetail = false
				}
			}
		case "enter", " ":
			fields := m.fieldsForCategory(setupCategories[m.catCursor].id)
			if len(fields) == 0 {
				return m, nil
			}
			if !m.inDetail {
				m.inDetail = true
				m.fieldCursor = 0
				return m, nil
			}
			f := fields[m.fieldCursor]
			if f.adjust != nil {
				f.adjust(m, 1)
				m.saveConfig()
			} else if f.kind == setupText || f.kind == setupList {
				m.editing = true
				m.editInput = f.text(m)
			}
		}
	}
	return m, nil
}

func envIsSet(name string) bool {
	return strings.TrimSpace(name) != "" && strings.TrimSpace(os.Getenv(name)) != ""
}
