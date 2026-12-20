package modals

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/provider"
)

type RadioView int

const (
	RadioViewCategories RadioView = iota
	RadioViewStations
	RadioViewTracks
)

type RadioAction int

const (
	RadioActionNone RadioAction = iota
	RadioActionClose
	RadioActionSearch
	RadioActionOpenCategory
	RadioActionOpenTracks
	RadioActionLoadPlaylist
	RadioActionPlay
	RadioActionSave
)

type RadioModal struct {
	ViewMode   RadioView
	Categories []provider.RadioCategory
	Stations   []provider.RadioStation
	Tracks     []provider.RadioStation

	Query       string
	Typing      bool
	Filter      string
	Filtering   bool
	Heading     string
	SelectedCat provider.RadioCategory
	SelectedSt  provider.RadioStation

	CatCursor int
	CatScroll int
	StCursor  int
	StScroll  int
	TrCursor  int
	TrScroll  int

	Loading bool
	Err     string
}

func NewRadioModal(cats []provider.RadioCategory) *RadioModal {
	return &RadioModal{
		ViewMode:   RadioViewCategories,
		Categories: cats,
	}
}

func (m *RadioModal) Open(cats []provider.RadioCategory) {
	m.Categories = cats
	m.ViewMode = RadioViewCategories
	m.Typing = false
	m.Filter = ""
	m.Filtering = false
	m.Err = ""
	m.Loading = false
	if m.CatCursor >= len(m.Categories) {
		m.CatCursor = 0
		m.CatScroll = 0
	}
}

func (m *RadioModal) SetStations(heading string, stations []provider.RadioStation, err error) {
	m.Loading = false
	m.Heading = heading
	m.Filter = ""
	m.Filtering = false
	if err != nil {
		m.Err = err.Error()
		m.Stations = nil
		m.ViewMode = RadioViewStations
		m.StCursor = 0
		m.StScroll = 0
		return
	}
	m.Err = ""
	m.Stations = stations
	m.ViewMode = RadioViewStations
	m.StCursor = 0
	m.StScroll = 0
}

func (m *RadioModal) SetTracks(heading string, tracks []provider.RadioStation, err error) {
	m.Loading = false
	m.Heading = heading
	m.Filter = ""
	m.Filtering = false
	if err != nil {
		m.Err = err.Error()
		m.Tracks = nil
		m.ViewMode = RadioViewTracks
		m.TrCursor = 0
		m.TrScroll = 0
		return
	}
	m.Err = ""
	m.Tracks = tracks
	m.ViewMode = RadioViewTracks
	m.TrCursor = 0
	m.TrScroll = 0
}

func (m *RadioModal) visibleStations() []provider.RadioStation {
	q := strings.ToLower(strings.TrimSpace(m.Filter))
	if q == "" {
		return m.Stations
	}
	var out []provider.RadioStation
	for _, st := range m.Stations {
		hay := strings.ToLower(st.Name + " " + st.Tags + " " + st.Country + " " + st.Description)
		if strings.Contains(hay, q) {
			out = append(out, st)
		}
	}
	return out
}

func (m *RadioModal) visibleTracks() []provider.RadioStation {
	q := strings.ToLower(strings.TrimSpace(m.Filter))
	if q == "" {
		return m.Tracks
	}
	var out []provider.RadioStation
	for _, tr := range m.Tracks {
		hay := strings.ToLower(tr.Name + " " + tr.Artist + " " + tr.Tags)
		if strings.Contains(hay, q) {
			out = append(out, tr)
		}
	}
	return out
}

func (m *RadioModal) ActiveStation() (provider.RadioStation, bool) {
	switch m.ViewMode {
	case RadioViewStations:
		list := m.visibleStations()
		if m.StCursor >= 0 && m.StCursor < len(list) {
			return list[m.StCursor], true
		}
	case RadioViewTracks:
		list := m.visibleTracks()
		if m.TrCursor >= 0 && m.TrCursor < len(list) {
			return list[m.TrCursor], true
		}
	}
	return provider.RadioStation{}, false
}

func (m *RadioModal) hasCustomServer() bool {
	for _, c := range m.Categories {
		if c.ServerURL != "" {
			return true
		}
	}
	return false
}

func (m *RadioModal) HandleKey(msg tea.KeyMsg) RadioAction {
	if m.Loading && msg.String() == "esc" {
		m.Loading = false
		if m.ViewMode != RadioViewCategories {
			m.ViewMode = RadioViewCategories
			return RadioActionNone
		}
		return RadioActionClose
	}

	switch m.ViewMode {
	case RadioViewCategories:
		return m.handleCategoriesKey(msg)
	case RadioViewStations:
		return m.handleStationsKey(msg)
	case RadioViewTracks:
		return m.handleTracksKey(msg)
	default:
		return RadioActionNone
	}
}

func (m *RadioModal) handleCategoriesKey(msg tea.KeyMsg) RadioAction {
	switch msg.String() {
	case "esc":
		if m.Typing || m.Query != "" {
			m.Typing = false
			m.Query = ""
			return RadioActionNone
		}
		return RadioActionClose
	case "/":
		m.Typing = true
		return RadioActionNone
	case "backspace":
		if len(m.Query) > 0 {
			r := []rune(m.Query)
			m.Query = string(r[:len(r)-1])
		}
		return RadioActionNone
	case "up", "k":
		if !m.Typing || msg.String() == "up" {
			if m.CatCursor > 0 {
				m.CatCursor--
			}
			return RadioActionNone
		}
	case "down", "j":
		if !m.Typing || msg.String() == "down" {
			if m.CatCursor < len(m.Categories)-1 {
				m.CatCursor++
			}
			return RadioActionNone
		}
	case "enter":
		if m.Typing && strings.TrimSpace(m.Query) != "" {
			m.Typing = false
			m.Loading = true
			m.Err = ""
			return RadioActionSearch
		}
		if len(m.Categories) > 0 && m.CatCursor < len(m.Categories) {
			m.SelectedCat = m.Categories[m.CatCursor]
			m.Loading = true
			m.Err = ""
			return RadioActionOpenCategory
		}
		return RadioActionNone
	}

	if m.Typing && len(msg.Runes) > 0 {
		m.Query += string(msg.Runes)
	}
	return RadioActionNone
}

func (m *RadioModal) handleStationsKey(msg tea.KeyMsg) RadioAction {
	list := m.visibleStations()
	switch msg.String() {
	case "esc":
		if m.Filtering || m.Filter != "" {
			m.Filtering = false
			m.Filter = ""
			m.StCursor = 0
			m.StScroll = 0
			return RadioActionNone
		}
		m.Err = ""
		m.ViewMode = RadioViewCategories
		return RadioActionNone
	case "/":
		m.Filtering = true
		return RadioActionNone
	case "backspace":
		if m.Filtering && len(m.Filter) > 0 {
			r := []rune(m.Filter)
			m.Filter = string(r[:len(r)-1])
			m.StCursor = 0
			m.StScroll = 0
			return RadioActionNone
		}
	case "up", "k":
		if !m.Filtering || msg.String() == "up" {
			if m.StCursor > 0 {
				m.StCursor--
			}
			return RadioActionNone
		}
	case "down", "j":
		if !m.Filtering || msg.String() == "down" {
			if m.StCursor < len(list)-1 {
				m.StCursor++
			}
			return RadioActionNone
		}
	case "s":
		if !m.Filtering {
			if st, ok := m.ActiveStation(); ok && (st.StreamURL != "" || (!st.IsLive && st.TrackCount > 0)) {
				return RadioActionSave
			}
			return RadioActionNone
		}
	case "L":
		if !m.Filtering {
			if st, ok := m.ActiveStation(); ok && !st.IsLive && st.ServerURL != "" && st.TrackCount > 0 {
				m.SelectedSt = st
				m.Loading = true
				m.Err = ""
				return RadioActionLoadPlaylist
			}
			return RadioActionNone
		}
	case "o", "right":
		if !m.Filtering {
			if st, ok := m.ActiveStation(); ok && !st.IsLive && st.ServerURL != "" && st.TrackCount > 0 {
				m.SelectedSt = st
				m.Loading = true
				m.Err = ""
				return RadioActionOpenTracks
			}
			return RadioActionNone
		}
	case "enter":
		if m.Filtering {
			m.Filtering = false
			return RadioActionNone
		}
		st, ok := m.ActiveStation()
		if !ok {
			return RadioActionNone
		}
		if !st.IsLive && st.ServerURL != "" && st.TrackCount > 0 {
			m.SelectedSt = st
			m.Loading = true
			m.Err = ""
			return RadioActionLoadPlaylist
		}
		if st.StreamURL != "" {
			return RadioActionPlay
		}
		return RadioActionNone
	}

	if m.Filtering && len(msg.Runes) > 0 {
		m.Filter += string(msg.Runes)
		m.StCursor = 0
		m.StScroll = 0
	}
	return RadioActionNone
}

func (m *RadioModal) handleTracksKey(msg tea.KeyMsg) RadioAction {
	list := m.visibleTracks()
	switch msg.String() {
	case "esc":
		if m.Filtering || m.Filter != "" {
			m.Filtering = false
			m.Filter = ""
			m.TrCursor = 0
			m.TrScroll = 0
			return RadioActionNone
		}
		m.Err = ""
		m.ViewMode = RadioViewStations
		return RadioActionNone
	case "/":
		m.Filtering = true
		return RadioActionNone
	case "backspace":
		if m.Filtering && len(m.Filter) > 0 {
			r := []rune(m.Filter)
			m.Filter = string(r[:len(r)-1])
			m.TrCursor = 0
			m.TrScroll = 0
			return RadioActionNone
		}
	case "up", "k":
		if !m.Filtering || msg.String() == "up" {
			if m.TrCursor > 0 {
				m.TrCursor--
			}
			return RadioActionNone
		}
	case "down", "j":
		if !m.Filtering || msg.String() == "down" {
			if m.TrCursor < len(list)-1 {
				m.TrCursor++
			}
			return RadioActionNone
		}
	case "s":
		if !m.Filtering {
			if _, ok := m.ActiveStation(); ok {
				return RadioActionSave
			}
			return RadioActionNone
		}
	case "L":
		if !m.Filtering && len(list) > 0 {
			return RadioActionLoadPlaylist
		}
	case "enter":
		if m.Filtering {
			m.Filtering = false
			return RadioActionNone
		}
		if _, ok := m.ActiveStation(); ok {
			return RadioActionPlay
		}
		return RadioActionNone
	}

	if m.Filtering && len(msg.Runes) > 0 {
		m.Filter += string(msg.Runes)
		m.TrCursor = 0
		m.TrScroll = 0
	}
	return RadioActionNone
}

func (m *RadioModal) View(w, h int, p Palette) string {
	accent := lipgloss.NewStyle().Foreground(p.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(p.Fg)
	muted := lipgloss.NewStyle().Foreground(p.Muted)
	peak := lipgloss.NewStyle().Foreground(p.Peak)

	lines := make([]string, 0, h)

	switch m.ViewMode {
	case RadioViewCategories:
		lines = append(lines, joinLR(accent.Render("RADIO / CATEGORIES"), muted.Render("/ search · Enter open · u URL"), w))
		if m.Typing || m.Query != "" {
			cursor := ""
			if m.Typing {
				cursor = "█"
			}
			lines = append(lines, fg.Render("search> "+truncate(m.Query, max(8, w-10))+cursor))
		}
		if m.Loading {
			lines = append(lines, muted.Render("Loading stations..."))
		} else {
			reserve := 0
			if !m.hasCustomServer() && h >= 5 {
				reserve = 1
			}
			avail := max(1, h-len(lines)-reserve)
			if m.CatCursor < m.CatScroll {
				m.CatScroll = m.CatCursor
			}
			if m.CatCursor >= m.CatScroll+avail {
				m.CatScroll = m.CatCursor - avail + 1
			}
			for i := 0; i < avail && m.CatScroll+i < len(m.Categories); i++ {
				idx := m.CatScroll + i
				c := m.Categories[idx]
				kindTag := "[LIVE]"
				if c.ServerURL != "" {
					kindTag = "[PLAYLISTS]"
				}
				left := fmt.Sprintf("  %-16s", truncate(c.Label, 16))
				right := kindTag + "  " + c.Desc
				if idx == m.CatCursor {
					left = fmt.Sprintf("▸ %-16s", truncate(c.Label, 16))
					lines = append(lines, joinLR(accent.Render(left), muted.Render(truncate(right, max(8, w-21))), w))
				} else {
					lines = append(lines, joinLR(fg.Render(left), muted.Render(truncate(right, max(8, w-21))), w))
				}
			}
			if reserve == 1 {
				for len(lines) < h-1 {
					lines = append(lines, "")
				}
				lines = append(lines, muted.Render(truncate("  Tip: add custom playlist servers in ~/.config/ciel/config.toml under [radio].custom_servers", w)))
			}
		}

	case RadioViewStations:
		list := m.visibleStations()
		right := muted.Render(fmt.Sprintf("%d stations · Enter load/play", len(list)))
		lines = append(lines, joinLR(accent.Render("RADIO / "+strings.ToUpper(truncate(m.Heading, 24))), right, w))
		if m.Filtering || m.Filter != "" {
			cursor := ""
			if m.Filtering {
				cursor = "█"
			}
			lines = append(lines, fg.Render("filter> "+truncate(m.Filter, max(8, w-10))+cursor))
		}
		switch {
		case m.Loading:
			lines = append(lines, muted.Render("Fetching stations..."))
		case m.Err != "":
			lines = append(lines, peak.Render("error: "+truncate(m.Err, max(8, w-8))))
		case len(list) == 0:
			lines = append(lines, muted.Render("No stations match. Esc clears filter / goes back."))
		default:
			avail := max(1, h-len(lines))
			if m.StCursor < m.StScroll {
				m.StScroll = m.StCursor
			}
			if m.StCursor >= m.StScroll+avail {
				m.StScroll = m.StCursor - avail + 1
			}
			for i := 0; i < avail && m.StScroll+i < len(list); i++ {
				idx := m.StScroll + i
				st := list[idx]
				meta := formatStationMeta(st)
				prefix := "  "
				if idx == m.StCursor {
					prefix = "▸ "
				}
				name := truncate(st.Name, max(8, w-len(meta)-4))
				if idx == m.StCursor {
					lines = append(lines, joinLR(accent.Render(prefix+name), muted.Render(meta), w))
				} else {
					lines = append(lines, joinLR(fg.Render(prefix+name), muted.Render(meta), w))
				}
			}
		}

	case RadioViewTracks:
		list := m.visibleTracks()
		right := muted.Render(fmt.Sprintf("%d tracks · L load all", len(list)))
		lines = append(lines, joinLR(accent.Render("RADIO / "+strings.ToUpper(truncate(m.Heading, 24))), right, w))
		if m.Filtering || m.Filter != "" {
			cursor := ""
			if m.Filtering {
				cursor = "█"
			}
			lines = append(lines, fg.Render("filter> "+truncate(m.Filter, max(8, w-10))+cursor))
		}
		switch {
		case m.Loading:
			lines = append(lines, muted.Render("Fetching tracks..."))
		case m.Err != "":
			lines = append(lines, peak.Render("error: "+truncate(m.Err, max(8, w-8))))
		case len(list) == 0:
			lines = append(lines, muted.Render("No tracks match. Esc clears filter / goes back."))
		default:
			avail := max(1, h-len(lines))
			if m.TrCursor < m.TrScroll {
				m.TrScroll = m.TrCursor
			}
			if m.TrCursor >= m.TrScroll+avail {
				m.TrScroll = m.TrCursor - avail + 1
			}
			for i := 0; i < avail && m.TrScroll+i < len(list); i++ {
				idx := m.TrScroll + i
				tr := list[idx]
				label := tr.Name
				if tr.Artist != "" {
					label = tr.Artist + " — " + tr.Name
				}
				dur := formatMMSS(tr.DurationSec)
				if tr.DurationSec <= 0 {
					dur = "TRK"
				}
				prefix := "  "
				if idx == m.TrCursor {
					prefix = "▸ "
				}
				left := prefix + truncate(label, max(8, w-len(dur)-4))
				if idx == m.TrCursor {
					lines = append(lines, joinLR(accent.Render(left), muted.Render(dur), w))
				} else {
					lines = append(lines, joinLR(fg.Render(left), muted.Render(dur), w))
				}
			}
		}
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}

func formatStationMeta(st provider.RadioStation) string {
	if !st.IsLive && st.TrackCount > 0 {
		return fmt.Sprintf("%d tracks", st.TrackCount)
	}
	var parts []string
	if st.Codec != "" && st.Bitrate > 0 {
		parts = append(parts, fmt.Sprintf("%s %dk", st.Codec, st.Bitrate))
	} else if st.Codec != "" {
		parts = append(parts, st.Codec)
	} else if st.Bitrate > 0 {
		parts = append(parts, fmt.Sprintf("%dk", st.Bitrate))
	}
	if st.Country != "" {
		parts = append(parts, st.Country)
	}
	if len(parts) == 0 && st.IsLive {
		return "LIVE"
	}
	return strings.Join(parts, " ")
}
