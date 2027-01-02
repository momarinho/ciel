package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
	"github.com/momarinho/ciel/internal/plugin"
	"github.com/momarinho/ciel/internal/provider"
	"github.com/momarinho/ciel/internal/scrobble"
)

type settingsKind int

const (
	settingText settingsKind = iota
	settingBool
	settingChoice
	settingFloat
	settingInt
	settingList
)

var settingsTabNames = []string{"Player", "Audio", "Sources", "AI"}

type settingsField struct {
	label  string
	hint   string
	kind   settingsKind
	value  func(*App) string
	adjust func(*App, int)
	text   func(*App) string
	set    func(*App, string)
}

func cloneConfig(cfg config.Config) config.Config {
	cp := cfg
	if cfg.Player.MusicDirs != nil {
		cp.Player.MusicDirs = append([]string(nil), cfg.Player.MusicDirs...)
	}
	if cfg.Radio.CustomServers != nil {
		cp.Radio.CustomServers = append([]string(nil), cfg.Radio.CustomServers...)
	}
	if cfg.Visualizer.Gradient != nil {
		cp.Visualizer.Gradient = append([]string(nil), cfg.Visualizer.Gradient...)
	}
	return cp
}

func (a *App) openSettings() {
	a.prevSettingsCfg = cloneConfig(a.cfg)
	a.prevSettingsTheme = a.theme
	a.settingsTab = 0
	a.settingsCursor = 0
	a.settingsEditing = false
	a.settingsInput = ""
	a.overlay = OverlaySettings
}

func (a *App) revertSettings() {
	a.cfg = cloneConfig(a.prevSettingsCfg)
	a.theme = a.prevSettingsTheme
	a.settingsEditing = false
	a.settingsInput = ""
	a.overlay = OverlayNone
	a.statusNotice = "settings reverted"
}

func (a *App) settingsFields() []settingsField {
	return a.settingsFieldsForTab(a.settingsTab)
}

func (a *App) settingsFieldsForTab(tab int) []settingsField {
	textField := func(label, hint string, target func(*App) *string) settingsField {
		return settingsField{
			label: label,
			hint:  hint,
			kind:  settingText,
			value: func(a *App) string { return *target(a) },
			text:  func(a *App) string { return *target(a) },
			set:   func(a *App, v string) { *target(a) = strings.TrimSpace(v) },
		}
	}
	listField := func(label, hint string, target func(*App) *[]string) settingsField {
		return settingsField{
			label: label,
			hint:  hint,
			kind:  settingList,
			value: func(a *App) string { return strings.Join(*target(a), ", ") },
			text:  func(a *App) string { return strings.Join(*target(a), ", ") },
			set: func(a *App, v string) {
				parts := strings.Split(v, ",")
				out := make([]string, 0, len(parts))
				for _, p := range parts {
					if s := strings.TrimSpace(p); s != "" {
						out = append(out, s)
					}
				}
				*target(a) = out
			},
		}
	}
	boolField := func(label, hint string, target func(*App) *bool) settingsField {
		return settingsField{
			label: label,
			hint:  hint,
			kind:  settingBool,
			value: func(a *App) string {
				if *target(a) {
					return "ON"
				}
				return "OFF"
			},
			adjust: func(a *App, _ int) { *target(a) = !*target(a) },
		}
	}
	choiceField := func(label, hint string, target func(*App) *string, choices []string, displayEmpty string) settingsField {
		return settingsField{
			label: label,
			hint:  hint,
			kind:  settingChoice,
			value: func(a *App) string {
				v := *target(a)
				if v == "" && displayEmpty != "" {
					return displayEmpty
				}
				return v
			},
			adjust: func(a *App, dir int) {
				if dir >= 0 {
					dir = 1
				} else {
					dir = -1
				}
				cur := strings.ToLower(strings.TrimSpace(*target(a)))
				idx := 0
				for i, choice := range choices {
					if strings.EqualFold(choice, cur) {
						idx = i
						break
					}
				}
				idx = (idx + dir + len(choices)) % len(choices)
				*target(a) = choices[idx]
			},
		}
	}
	intChoiceField := func(label, hint string, target func(*App) *int, choices []int, unit string) settingsField {
		return settingsField{
			label: label,
			hint:  hint,
			kind:  settingChoice,
			value: func(a *App) string { return fmt.Sprintf("%d%s", *target(a), unit) },
			adjust: func(a *App, dir int) {
				if dir >= 0 {
					dir = 1
				} else {
					dir = -1
				}
				cur := *target(a)
				idx := 0
				for i, choice := range choices {
					if choice == cur {
						idx = i
						break
					}
				}
				idx = (idx + dir + len(choices)) % len(choices)
				*target(a) = choices[idx]
			},
		}
	}
	floatField := func(label, hint string, target func(*App) *float64, unit string, step, minV, maxV float64) settingsField {
		return settingsField{
			label: label,
			hint:  hint,
			kind:  settingFloat,
			value: func(a *App) string { return fmt.Sprintf("%+.1f %s", *target(a), unit) },
			adjust: func(a *App, dir int) {
				v := *target(a) + float64(dir)*step
				if v < minV {
					v = minV
				}
				if v > maxV {
					v = maxV
				}
				*target(a) = v
			},
		}
	}
	intField := func(label, hint string, target func(*App) *int, unit string, step, minV, maxV int) settingsField {
		return settingsField{
			label: label,
			hint:  hint,
			kind:  settingInt,
			value: func(a *App) string { return fmt.Sprintf("%d%s", *target(a), unit) },
			adjust: func(a *App, dir int) {
				v := *target(a) + dir*step
				if v < minV {
					v = minV
				}
				if v > maxV {
					v = maxV
				}
				*target(a) = v
			},
		}
	}

	switch tab {
	case 1: // Audio
		return []settingsField{
			boolField("Normalize enabled", "apply ReplayGain / RMS volume normalization", func(a *App) *bool { return &a.cfg.Audio.Normalize.Enabled }),
			choiceField("Normalize mode", "normalization gain source (track, album, or rms)", func(a *App) *string { return &a.cfg.Audio.Normalize.Mode }, []string{"track", "album", "rms"}, ""),
			floatField("Normalize preamp", "base gain offset applied before limiting", func(a *App) *float64 { return &a.cfg.Audio.Normalize.PreampDB }, "dB", 0.5, -12, 12),
			boolField("Normalize limiter", "soft-limit peaks to prevent clipping", func(a *App) *bool { return &a.cfg.Audio.Normalize.Limiter }),
			intField("Crossfade seconds", "0 = gapless", func(a *App) *int { return &a.cfg.Audio.CrossfadeSec }, "s", 1, 0, 5),
		}
	case 2: // Sources
		return []settingsField{
			listField("Local music dirs", "comma-separated folders scanned with R", func(a *App) *[]string { return &a.cfg.Player.MusicDirs }),
			choiceField("YouTube cookies", "browser cookies for private YouTube playlists", func(a *App) *string { return &a.cfg.YouTube.CookiesFrom }, []string{"", "firefox", "chromium", "brave", "chrome", "edge", "safari", "vivaldi", "opera"}, "none"),
			listField("Custom radio servers", "comma-separated custom radio server URLs", func(a *App) *[]string { return &a.cfg.Radio.CustomServers }),
			textField("Subsonic URL", "Navidrome / Subsonic server base URL", func(a *App) *string { return &a.cfg.Subsonic.URL }),
			textField("Subsonic username", "account username for Subsonic API", func(a *App) *string { return &a.cfg.Subsonic.Username }),
			textField("Subsonic password env", "env var holding the Subsonic password", func(a *App) *string { return &a.cfg.Subsonic.PasswordEnv }),
			boolField("ListenBrainz enabled", "submit plays and now-playing to ListenBrainz", func(a *App) *bool { return &a.cfg.Scrobble.ListenBrainzEnabled }),
			textField("ListenBrainz token env", "env var holding the ListenBrainz token", func(a *App) *string { return &a.cfg.Scrobble.ListenBrainzTokenEnv }),
			boolField("Plugins enabled", "load user plugins from ~/.config/ciel/plugins", func(a *App) *bool { return &a.cfg.Plugins.Enabled }),
			boolField("Sync on start", "sync Subsonic playlists automatically at launch", func(a *App) *bool { return &a.cfg.Sync.OnStart }),
		}
	case 3: // AI
		return []settingsField{
			boolField("Sidecar enabled", "Python Search/Copilot sidecar (takes effect on restart)", func(a *App) *bool { return &a.cfg.Sidecar.Enabled }),
			choiceField("Whisper model", "transcription model for podcasts/audio", func(a *App) *string { return &a.cfg.Sidecar.WhisperModel }, []string{"tiny", "base", "small", "medium"}, ""),
			textField("Local LLM URL", "OpenAI-compatible endpoint, e.g. Ollama", func(a *App) *string { return &a.cfg.LLM.Local.BaseURL }),
			textField("Local chat model", "local model used by AI Copilot", func(a *App) *string { return &a.cfg.LLM.Local.ChatModel }),
			textField("Local embed model", "local embedding model for hybrid search", func(a *App) *string { return &a.cfg.LLM.Local.EmbedModel }),
			boolField("Cloud LLM enabled", "fallback to cloud LLM when local is unavailable", func(a *App) *bool { return &a.cfg.LLM.Cloud.Enabled }),
			textField("Cloud LLM URL", "OpenAI-compatible cloud API endpoint", func(a *App) *string { return &a.cfg.LLM.Cloud.BaseURL }),
			textField("Cloud chat model", "cloud model name for Copilot fallback", func(a *App) *string { return &a.cfg.LLM.Cloud.ChatModel }),
			textField("Cloud API key env", "env var holding the cloud API key", func(a *App) *string { return &a.cfg.LLM.Cloud.APIKeyEnv }),
		}
	default: // Player
		return []settingsField{
			{
				label: "Theme",
				hint:  "live color palette preview (press t for searchable picker)",
				kind:  settingChoice,
				value: func(a *App) string { return a.cfg.Player.Theme },
				adjust: func(a *App, dir int) {
					if len(a.themes) == 0 {
						return
					}
					if dir >= 0 {
						dir = 1
					} else {
						dir = -1
					}
					idx := findThemeIndex(a.themes, a.cfg.Player.Theme)
					idx = (idx + dir + len(a.themes)) % len(a.themes)
					a.theme = a.themes[idx]
					a.cfg.Player.Theme = a.theme.Name
				},
			},
			choiceField("Default tab", "initial library tab opened at launch", func(a *App) *string { return &a.cfg.Player.DefaultTab }, []string{"all", "local", "youtube", "podcasts", "radio", "favorites", "recent", "music"}, ""),
			choiceField("Default layout", "initial view mode (toggle anytime with o)", func(a *App) *string { return &a.cfg.Player.DefaultLayout }, []string{"compact", "cockpit"}, ""),
			boolField("Show right panel", "show Settings & Up Next sidebar in wide compact mode", func(a *App) *bool { return &a.cfg.Player.ShowRightPanel }),
			boolField("Fullscreen HUD", "show minimalist track bar at bottom in V fullscreen", func(a *App) *bool { return &a.cfg.Player.FullscreenHUD }),
			choiceField("Auto resume", "resume ◑ saved position on Enter (0 always restarts)", func(a *App) *string { return &a.cfg.Player.AutoResume }, []string{"all", "spoken", "off"}, ""),
			intChoiceField("Seek step", "seconds jumped on ← / →", func(a *App) *int { return &a.cfg.Player.SeekStepSec }, []int{5, 10, 15, 30}, "s"),
			boolField("Auto monitor (PC audio)", "visualize system audio automatically when idle/paused", func(a *App) *bool { return &a.cfg.Player.AutoMonitor }),
			intChoiceField("FPS", "visualizer frame rate (30 saves battery/SSH, 60 default)", func(a *App) *int { return &a.cfg.Player.FPS }, []int{30, 60, 90, 120}, ""),
			boolField("Mouse support", "enable mouse clicks/scroll (takes effect on restart)", func(a *App) *bool { return &a.cfg.Player.Mouse }),
		}
	}
}

func (a *App) handleSettingsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	fields := a.settingsFields()
	if a.settingsCursor >= len(fields) {
		a.settingsCursor = max(0, len(fields)-1)
	}
	if a.settingsEditing {
		switch msg.String() {
		case "esc":
			a.settingsEditing = false
			a.settingsInput = ""
		case "enter":
			if a.settingsCursor >= 0 && a.settingsCursor < len(fields) && fields[a.settingsCursor].set != nil {
				fields[a.settingsCursor].set(a, a.settingsInput)
			}
			a.settingsEditing = false
			a.settingsInput = ""
		case "backspace":
			r := []rune(a.settingsInput)
			if len(r) > 0 {
				a.settingsInput = string(r[:len(r)-1])
			}
		default:
			if len(msg.Runes) > 0 {
				a.settingsInput += string(msg.Runes)
			}
		}
		return a, nil
	}
	switch msg.String() {
	case "esc", ",":
		a.revertSettings()
		return a, nil
	case "s":
		return a, a.saveSettings()
	case "tab":
		a.settingsTab = (a.settingsTab + 1) % len(settingsTabNames)
		a.settingsCursor = 0
		return a, nil
	case "shift+tab":
		a.settingsTab = (a.settingsTab - 1 + len(settingsTabNames)) % len(settingsTabNames)
		a.settingsCursor = 0
		return a, nil
	case "1":
		a.settingsTab, a.settingsCursor = 0, 0
		return a, nil
	case "2":
		a.settingsTab, a.settingsCursor = 1, 0
		return a, nil
	case "3":
		a.settingsTab, a.settingsCursor = 2, 0
		return a, nil
	case "4":
		a.settingsTab, a.settingsCursor = 3, 0
		return a, nil
	}
	if len(fields) == 0 {
		return a, nil
	}
	field := fields[a.settingsCursor]
	isEditable := field.kind == settingText || field.kind == settingList
	switch msg.String() {
	case "up", "k":
		if a.settingsCursor > 0 {
			a.settingsCursor--
		}
	case "down", "j":
		if a.settingsCursor < len(fields)-1 {
			a.settingsCursor++
		}
	case "left", "h":
		if field.adjust != nil {
			field.adjust(a, -1)
		}
	case "right", "l", " ":
		if field.adjust != nil {
			field.adjust(a, 1)
		} else if isEditable {
			a.settingsEditing = true
			a.settingsInput = field.text(a)
		}
	case "enter":
		if isEditable {
			a.settingsEditing = true
			a.settingsInput = field.text(a)
		} else if field.adjust != nil {
			field.adjust(a, 1)
		}
	}
	return a, nil
}

func (a *App) saveSettings() tea.Cmd {
	a.cfg.Player.Normalize()
	a.cfg.Audio.NormalizeValues()
	a.cfg.Sidecar.Normalize()
	if a.opts.ConfigPath != "" {
		if err := config.Save(a.opts.ConfigPath, a.cfg); err != nil {
			a.statusNotice = "settings error: " + err.Error()
			return nil
		}
	}
	a.fps = a.cfg.Player.FPS
	a.theme = findTheme(a.themes, a.cfg.Player.Theme)
	a.fullscreenHideHUD = !a.cfg.Player.FullscreenHUD
	if a.cfg.Player.DefaultLayout != a.prevSettingsCfg.Player.DefaultLayout {
		if a.cfg.Player.DefaultLayout == "cockpit" {
			a.layout = LayoutCockpit
		} else {
			a.layout = LayoutCompact
		}
	}
	if a.opts.Player != nil {
		a.opts.Player.SetNormalize(audio.NormalizeConfig{
			Enabled:  a.cfg.Audio.Normalize.Enabled,
			Mode:     a.cfg.Audio.Normalize.Mode,
			PreampDB: a.cfg.Audio.Normalize.PreampDB,
			Limiter:  a.cfg.Audio.Normalize.Limiter,
		})
		a.opts.Player.SetCrossfade(a.cfg.Audio.CrossfadeSec)
		if yt, ok := a.opts.Player.(interface{ SetYouTubeCookies(string) }); ok {
			yt.SetYouTubeCookies(a.cfg.YouTube.CookiesFrom)
		}
		if am, ok := a.opts.Player.(interface{ SetAutoMonitor(bool) }); ok {
			am.SetAutoMonitor(a.cfg.Player.AutoMonitor)
		}
		a.autoMonitorOff = !a.cfg.Player.AutoMonitor
	}
	a.reconfigureProviders()
	a.opts.Scrobbler = scrobble.New(scrobble.Config{
		ListenBrainzEnabled:  a.cfg.Scrobble.ListenBrainzEnabled,
		ListenBrainzTokenEnv: a.cfg.Scrobble.ListenBrainzTokenEnv,
	})
	if a.cfg.Plugins.Enabled {
		if dir, err := plugin.DefaultDir(); err == nil {
			a.opts.Plugins = plugin.Load(dir)
		}
	} else {
		a.opts.Plugins = nil
	}
	needsRestart := a.cfg.Player.Mouse != a.prevSettingsCfg.Player.Mouse ||
		a.cfg.Sidecar.Enabled != a.prevSettingsCfg.Sidecar.Enabled
	a.overlay = OverlayNone
	if needsRestart {
		a.statusNotice = "settings saved (restart for mouse/sidecar)"
	} else {
		a.statusNotice = "settings saved; validating providers..."
	}
	return a.validateProvidersCmd()
}

func (a *App) reconfigureProviders() {
	a.opts.Subsonic = provider.NewSubsonicProvider(provider.SubsonicConfig{
		URL:         a.cfg.Subsonic.URL,
		Username:    a.cfg.Subsonic.Username,
		PasswordEnv: a.cfg.Subsonic.PasswordEnv,
	})
	if a.opts.Resolver != nil {
		a.opts.Resolver.Subsonic = a.opts.Subsonic
		if a.opts.Resolver.YouTube != nil {
			a.opts.Resolver.YouTube.CookiesFrom = strings.TrimSpace(a.cfg.YouTube.CookiesFrom)
		}
	}
	a.opts.Radio = provider.NewRadioProvider(a.cfg.Radio.CustomServers)
}

func (a *App) validateProvidersCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var okParts, errs []string
		check := func(name string, configured bool, ping func(context.Context) error) {
			if !configured {
				return
			}
			if err := ping(ctx); err != nil {
				errs = append(errs, name+": "+err.Error())
				return
			}
			okParts = append(okParts, name+" ok")
		}
		check("subsonic", a.opts.Subsonic != nil && a.opts.Subsonic.Configured(), func(ctx context.Context) error {
			return a.opts.Subsonic.Ping(ctx)
		})
		if a.cfg.Scrobble.ListenBrainzEnabled && strings.TrimSpace(os.Getenv(a.cfg.Scrobble.ListenBrainzTokenEnv)) == "" {
			errs = append(errs, "listenbrainz: missing "+a.cfg.Scrobble.ListenBrainzTokenEnv)
		} else if a.cfg.Scrobble.ListenBrainzEnabled {
			okParts = append(okParts, "listenbrainz configured")
		}
		return settingsValidatedMsg{summary: strings.Join(okParts, " · "), errors: errs}
	}
}

func (a *App) syncServersCmd() tea.Cmd {
	return func() tea.Msg {
		if a.opts.Store == nil {
			return syncServersMsg{errors: []string{"database unavailable"}}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		var msg syncServersMsg
		anyConfigured := false
		syncOne := func(prefix string, configured bool, source provider.PlaylistSource) {
			if !configured {
				return
			}
			anyConfigured = true
			res, err := provider.SyncPlaylists(ctx, a.opts.Store, source, prefix)
			msg.playlists += res.Playlists
			msg.tracks += res.Tracks
			if err != nil {
				msg.errors = append(msg.errors, prefix+": "+err.Error())
			}
		}
		syncOne("subsonic", a.opts.Subsonic != nil && a.opts.Subsonic.Configured(), a.opts.Subsonic)
		if !anyConfigured {
			msg.empty = true
		}
		return msg
	}
}
