package modals

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/db"
)

type PlaylistAction int

const (
	PlaylistActionNone PlaylistAction = iota
	PlaylistActionClose
	PlaylistActionOpen
	PlaylistActionAddCurrent
	PlaylistActionAddQueue
	PlaylistActionCreate
	PlaylistActionSaveQueue
	PlaylistActionRename
	PlaylistActionDelete
	PlaylistActionImportFile
	PlaylistActionExportFile
)

type playlistPrompt int

const (
	plPromptNone playlistPrompt = iota
	plPromptCreate
	plPromptRename
	plPromptSaveQueue
	plPromptImport
	plPromptExport
)

type PlaylistsModal struct {
	Playlists     []db.Playlist
	Cursor        int
	Scroll        int
	Prompt        playlistPrompt
	Input         string
	Err           string
	ConfirmDelete bool
}

func NewPlaylistsModal() *PlaylistsModal {
	return &PlaylistsModal{}
}

func (m *PlaylistsModal) Open(pls []db.Playlist) {
	m.Playlists = pls
	m.Prompt = plPromptNone
	m.Input = ""
	m.Err = ""
	m.ConfirmDelete = false
	if m.Cursor >= len(m.Playlists) {
		m.Cursor = max(0, len(m.Playlists)-1)
		m.Scroll = 0
	}
}

func (m *PlaylistsModal) SetPlaylists(pls []db.Playlist, err error) {
	m.Playlists = pls
	if err != nil {
		m.Err = err.Error()
	} else {
		m.Err = ""
	}
	if m.Cursor >= len(m.Playlists) {
		m.Cursor = max(0, len(m.Playlists)-1)
		m.Scroll = 0
	}
}

func (m *PlaylistsModal) Selected() (db.Playlist, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.Playlists) {
		return db.Playlist{}, false
	}
	return m.Playlists[m.Cursor], true
}

func (m *PlaylistsModal) HandleKey(msg tea.KeyMsg) PlaylistAction {
	if m.ConfirmDelete {
		switch msg.String() {
		case "y", "Y":
			m.ConfirmDelete = false
			return PlaylistActionDelete
		case "n", "N", "esc":
			m.ConfirmDelete = false
		}
		return PlaylistActionNone
	}
	if m.Prompt != plPromptNone {
		switch msg.String() {
		case "esc":
			m.Prompt = plPromptNone
			m.Input = ""
			return PlaylistActionNone
		case "backspace":
			if len(m.Input) > 0 {
				r := []rune(m.Input)
				m.Input = string(r[:len(r)-1])
			}
			return PlaylistActionNone
		case "enter":
			if strings.TrimSpace(m.Input) == "" {
				m.Prompt = plPromptNone
				return PlaylistActionNone
			}
			p := m.Prompt
			m.Prompt = plPromptNone
			switch p {
			case plPromptCreate:
				return PlaylistActionCreate
			case plPromptRename:
				return PlaylistActionRename
			case plPromptSaveQueue:
				return PlaylistActionSaveQueue
			case plPromptImport:
				return PlaylistActionImportFile
			case plPromptExport:
				return PlaylistActionExportFile
			}
			return PlaylistActionNone
		default:
			if len(msg.Runes) > 0 {
				m.Input += string(msg.Runes)
			}
			return PlaylistActionNone
		}
	}

	switch msg.String() {
	case "esc", "p", "P":
		return PlaylistActionClose
	case "up", "k":
		if m.Cursor > 0 {
			m.Cursor--
		}
	case "down", "j":
		if m.Cursor < len(m.Playlists)-1 {
			m.Cursor++
		}
	case "enter":
		if _, ok := m.Selected(); ok {
			return PlaylistActionOpen
		}
	case "a":
		if _, ok := m.Selected(); ok {
			return PlaylistActionAddCurrent
		}
	case "A":
		if _, ok := m.Selected(); ok {
			return PlaylistActionAddQueue
		}
	case "n":
		m.Prompt = plPromptCreate
		m.Input = ""
	case "r":
		if pl, ok := m.Selected(); ok {
			m.Prompt = plPromptRename
			m.Input = pl.Name
		}
	case "s":
		m.Prompt = plPromptSaveQueue
		m.Input = "Queue"
	case "i":
		m.Prompt = plPromptImport
		m.Input = ""
	case "w":
		m.Prompt = plPromptExport
		m.Input = "~/playlist.m3u"
	case "d", "x":
		if _, ok := m.Selected(); ok {
			m.ConfirmDelete = true
		}
	}
	return PlaylistActionNone
}

func (m *PlaylistsModal) View(w, h int, p Palette) string {
	accent := lipgloss.NewStyle().Foreground(p.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(p.Fg)
	muted := lipgloss.NewStyle().Foreground(p.Muted)
	peak := lipgloss.NewStyle().Foreground(p.Peak)

	lines := make([]string, 0, h)
	lines = append(lines, joinLR(accent.Render("PLAYLISTS"), muted.Render(fmt.Sprintf("%d saved", len(m.Playlists))), w))

	if m.Prompt != plPromptNone {
		lbl := "new name> "
		switch m.Prompt {
		case plPromptRename:
			lbl = "rename playlist> "
		case plPromptSaveQueue:
			lbl = "save queue as> "
		case plPromptImport:
			lbl = "import .m3u/.pls> "
		case plPromptExport:
			lbl = "export .m3u> "
		}
		lines = append(lines, fg.Render(lbl+truncate(m.Input, max(8, w-len(lbl)-2))+"█"))
	} else if m.ConfirmDelete {
		if pl, ok := m.Selected(); ok {
			lines = append(lines, peak.Render("delete playlist "+truncate(pl.Name, max(8, w-24))+"? (y/N)"))
		}
	} else if m.Err != "" {
		lines = append(lines, peak.Render("error: "+truncate(m.Err, max(8, w-8))))
	}

	if len(m.Playlists) == 0 && m.Prompt == plPromptNone {
		lines = append(lines, muted.Render("No saved playlists. Press n to create or i to import .m3u/.pls."))
	} else {
		avail := max(1, h-len(lines))
		if m.Cursor < m.Scroll {
			m.Scroll = m.Cursor
		}
		if m.Cursor >= m.Scroll+avail {
			m.Scroll = m.Cursor - avail + 1
		}
		for i := 0; i < avail && m.Scroll+i < len(m.Playlists); i++ {
			idx := m.Scroll + i
			pl := m.Playlists[idx]
			meta := fmt.Sprintf("%d tracks", pl.ItemCount)
			prefix := "  "
			if idx == m.Cursor {
				prefix = "▸ "
				lines = append(lines, joinLR(accent.Render(prefix+truncate(pl.Name, max(8, w-len(meta)-4))), muted.Render(meta), w))
			} else {
				lines = append(lines, joinLR(fg.Render(prefix+truncate(pl.Name, max(8, w-len(meta)-4))), muted.Render(meta), w))
			}
		}
	}

	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines[:h], "\n")
}
