package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
)

type settingsField struct {
	label  string
	kind   settingsKind
	value  func(*App) string
	adjust func(*App, int)
	text   func(*App) string
	set    func(*App, string)
}

func (a *App) settingsFields() []settingsField {
	textField := func(label string, target func(*App) *string) settingsField {
		return settingsField{
			label: label,
			kind:  settingText,
			value: func(a *App) string { return *target(a) },
			text:  func(a *App) string { return *target(a) },
			set:   func(a *App, v string) { *target(a) = strings.TrimSpace(v) },
		}
	}
	boolField := func(label string, target func(*App) *bool) settingsField {
		return settingsField{
			label: label,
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
	choiceField := func(label string, target func(*App) *string, choices []string) settingsField {
		return settingsField{
			label: label,
			kind:  settingChoice,
			value: func(a *App) string { return *target(a) },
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
	floatField := func(label string, target func(*App) *float64, unit string, step, minV, maxV float64) settingsField {
		return settingsField{
			label: label,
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
	intField := func(label string, target func(*App) *int, unit string, step, minV, maxV int) settingsField {
		return settingsField{
			label: label,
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

	return []settingsField{
		textField("Subsonic URL", func(a *App) *string { return &a.cfg.Subsonic.URL }),
		textField("Subsonic username", func(a *App) *string { return &a.cfg.Subsonic.Username }),
		textField("Subsonic password env", func(a *App) *string { return &a.cfg.Subsonic.PasswordEnv }),
		textField("Jellyfin URL", func(a *App) *string { return &a.cfg.Jellyfin.URL }),
		textField("Jellyfin user ID", func(a *App) *string { return &a.cfg.Jellyfin.UserID }),
		textField("Jellyfin API key env", func(a *App) *string { return &a.cfg.Jellyfin.APIKeyEnv }),
		textField("Plex URL", func(a *App) *string { return &a.cfg.Plex.URL }),
		textField("Plex library ID", func(a *App) *string { return &a.cfg.Plex.LibraryID }),
		textField("Plex token env", func(a *App) *string { return &a.cfg.Plex.TokenEnv }),
		boolField("ListenBrainz enabled", func(a *App) *bool { return &a.cfg.Scrobble.ListenBrainzEnabled }),
		textField("ListenBrainz token env", func(a *App) *string { return &a.cfg.Scrobble.ListenBrainzTokenEnv }),
		boolField("Last.fm enabled", func(a *App) *bool { return &a.cfg.Scrobble.LastFMEnabled }),
		textField("Last.fm API key env", func(a *App) *string { return &a.cfg.Scrobble.LastFMAPIKeyEnv }),
		textField("Last.fm secret env", func(a *App) *string { return &a.cfg.Scrobble.LastFMSecretEnv }),
		textField("Last.fm session env", func(a *App) *string { return &a.cfg.Scrobble.LastFMSessionEnv }),
		boolField("Normalize enabled", func(a *App) *bool { return &a.cfg.Audio.Normalize.Enabled }),
		choiceField("Normalize mode", func(a *App) *string { return &a.cfg.Audio.Normalize.Mode }, []string{"track", "album", "rms"}),
		floatField("Normalize preamp", func(a *App) *float64 { return &a.cfg.Audio.Normalize.PreampDB }, "dB", 0.5, -12, 12),
		boolField("Normalize limiter", func(a *App) *bool { return &a.cfg.Audio.Normalize.Limiter }),
		intField("Crossfade seconds", func(a *App) *int { return &a.cfg.Audio.CrossfadeSec }, "s", 1, 0, 5),
		boolField("Plugins enabled", func(a *App) *bool { return &a.cfg.Plugins.Enabled }),
		boolField("Sync on start", func(a *App) *bool { return &a.cfg.Sync.OnStart }),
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
	if len(fields) == 0 {
		if msg.String() == "esc" || msg.String() == "," {
			a.overlay = OverlayNone
		}
		return a, nil
	}
	field := fields[a.settingsCursor]
	switch msg.String() {
	case "esc", ",":
		a.overlay = OverlayNone
	case "s":
		return a, a.saveSettings()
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
		} else if field.kind == settingText {
			a.settingsEditing = true
			a.settingsInput = field.text(a)
		}
	case "enter":
		if field.kind == settingText {
			a.settingsEditing = true
			a.settingsInput = field.text(a)
		} else if field.adjust != nil {
			field.adjust(a, 1)
		}
	}
	return a, nil
}

func (a *App) saveSettings() tea.Cmd {
	a.cfg.Audio.NormalizeValues()
	if a.opts.ConfigPath != "" {
		if err := config.Save(a.opts.ConfigPath, a.cfg); err != nil {
			a.statusNotice = "settings error: " + err.Error()
			return nil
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
	}
	a.reconfigureProviders()
	a.opts.Scrobbler = scrobble.New(scrobble.Config{
		ListenBrainzEnabled:  a.cfg.Scrobble.ListenBrainzEnabled,
		ListenBrainzTokenEnv: a.cfg.Scrobble.ListenBrainzTokenEnv,
		LastFMEnabled:        a.cfg.Scrobble.LastFMEnabled,
		LastFMAPIKeyEnv:      a.cfg.Scrobble.LastFMAPIKeyEnv,
		LastFMSecretEnv:      a.cfg.Scrobble.LastFMSecretEnv,
		LastFMSessionEnv:     a.cfg.Scrobble.LastFMSessionEnv,
	})
	if a.cfg.Plugins.Enabled {
		if dir, err := plugin.DefaultDir(); err == nil {
			a.opts.Plugins = plugin.Load(dir)
		}
	} else {
		a.opts.Plugins = nil
	}
	a.overlay = OverlayNone
	a.statusNotice = "settings saved; validating providers..."
	return a.validateProvidersCmd()
}

func (a *App) reconfigureProviders() {
	a.opts.Subsonic = provider.NewSubsonicProvider(provider.SubsonicConfig{
		URL:         a.cfg.Subsonic.URL,
		Username:    a.cfg.Subsonic.Username,
		PasswordEnv: a.cfg.Subsonic.PasswordEnv,
	})
	a.opts.Jellyfin = provider.NewJellyfinProvider(provider.JellyfinConfig{
		URL:       a.cfg.Jellyfin.URL,
		UserID:    a.cfg.Jellyfin.UserID,
		APIKeyEnv: a.cfg.Jellyfin.APIKeyEnv,
	})
	a.opts.Plex = provider.NewPlexProvider(provider.PlexConfig{
		URL:       a.cfg.Plex.URL,
		TokenEnv:  a.cfg.Plex.TokenEnv,
		LibraryID: a.cfg.Plex.LibraryID,
	})
	if a.opts.Resolver != nil {
		a.opts.Resolver.Subsonic = a.opts.Subsonic
		a.opts.Resolver.Jellyfin = a.opts.Jellyfin
		a.opts.Resolver.Plex = a.opts.Plex
	}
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
		check("jellyfin", a.opts.Jellyfin != nil && a.opts.Jellyfin.Configured(), func(ctx context.Context) error {
			return a.opts.Jellyfin.Ping(ctx)
		})
		check("plex", a.opts.Plex != nil && a.opts.Plex.Configured(), func(ctx context.Context) error {
			return a.opts.Plex.Ping(ctx)
		})
		if a.cfg.Scrobble.ListenBrainzEnabled && strings.TrimSpace(os.Getenv(a.cfg.Scrobble.ListenBrainzTokenEnv)) == "" {
			errs = append(errs, "listenbrainz: missing "+a.cfg.Scrobble.ListenBrainzTokenEnv)
		} else if a.cfg.Scrobble.ListenBrainzEnabled {
			okParts = append(okParts, "listenbrainz configured")
		}
		if a.cfg.Scrobble.LastFMEnabled {
			missing := false
			for _, env := range []string{a.cfg.Scrobble.LastFMAPIKeyEnv, a.cfg.Scrobble.LastFMSecretEnv, a.cfg.Scrobble.LastFMSessionEnv} {
				if strings.TrimSpace(os.Getenv(env)) == "" {
					errs = append(errs, "lastfm: missing "+env)
					missing = true
				}
			}
			if !missing {
				okParts = append(okParts, "lastfm configured")
			}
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
		syncOne("jellyfin", a.opts.Jellyfin != nil && a.opts.Jellyfin.Configured(), a.opts.Jellyfin)
		syncOne("plex", a.opts.Plex != nil && a.opts.Plex.Configured(), a.opts.Plex)
		if !anyConfigured {
			msg.empty = true
		}
		return msg
	}
}

func (a *App) renderSettings(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)

	fields := a.settingsFields()
	if a.settingsCursor >= len(fields) {
		a.settingsCursor = max(0, len(fields)-1)
	}
	lines := make([]string, 0, h)
	title := "SETTINGS  (↑↓ field · ←→ adjust · Enter edit · s save · Esc cancel)"
	lines = append(lines, accent.Render(truncate(title, w)))
	if a.settingsEditing && a.settingsCursor >= 0 && a.settingsCursor < len(fields) {
		lines = append(lines, fg.Render(fmt.Sprintf("%s: %s█", fields[a.settingsCursor].label, truncate(a.settingsInput, max(8, w-len(fields[a.settingsCursor].label)-6)))))
	}
	avail := max(1, h-len(lines))
	start := 0
	if a.settingsCursor >= avail {
		start = a.settingsCursor - avail + 1
	}
	for i := start; i < len(fields) && len(lines) < h; i++ {
		f := fields[i]
		row := fmt.Sprintf("%-24s  %s", f.label, f.value(a))
		if i == a.settingsCursor {
			lines = append(lines, accent.Render("▸ "+truncate(row, max(8, w-2))))
		} else {
			lines = append(lines, fg.Render("  "+truncate(row, max(8, w-2))))
		}
	}
	for len(lines) < h {
		lines = append(lines, muted.Render(""))
	}
	return strings.Join(lines[:h], "\n")
}
