package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/momarinho/ciel/internal/db"
)

func (a *App) fetchYouTubePlaylistMeta(ctx context.Context) ([]db.Playlist, map[string]bool) {
	if a.opts.Store == nil {
		return nil, nil
	}
	pls, err := a.opts.Store.ListYouTubePlaylists(ctx)
	if err != nil {
		pls = []db.Playlist{}
	} else if pls == nil {
		pls = []db.Playlist{}
	}
	grouped, err := a.opts.Store.ListPlaylistMediaIDsBySource(ctx, "youtube")
	if err != nil || grouped == nil {
		grouped = map[string]bool{}
	}
	return pls, grouped
}

func (a *App) isYouTubeIndexView() bool {
	if a.customPlaylistName != "" {
		return false
	}
	if a.sourceTab < 0 || a.sourceTab >= len(sourceTabs) {
		return false
	}
	return sourceTabs[a.sourceTab].sourceType == "youtube" && len(a.ytPlaylists) > 0
}

func (a *App) youtubeCollections() []ytCollection {
	if len(a.ytPlaylists) == 0 {
		return nil
	}
	cols := make([]ytCollection, 0, len(a.ytPlaylists)+2)
	for _, pl := range a.ytPlaylists {
		cols = append(cols, ytCollection{
			ID:    pl.ID,
			Name:  pl.Name,
			Count: pl.ItemCount,
			Kind:  "playlist",
		})
	}
	totalYT := 0
	ungrouped := 0
	for _, it := range a.library {
		if it.SourceType != "youtube" {
			continue
		}
		totalYT++
		if !a.ytGroupedIDs[it.ID] {
			ungrouped++
		}
	}
	if ungrouped > 0 {
		cols = append(cols, ytCollection{
			ID:    "__yt_ungrouped__",
			Name:  "Other YouTube (ungrouped)",
			Count: ungrouped,
			Kind:  "ungrouped",
		})
	}
	if len(cols) >= 2 && totalYT > 0 {
		cols = append(cols, ytCollection{
			ID:    "__yt_all__",
			Name:  "All YouTube",
			Count: totalYT,
			Kind:  "all",
		})
	}
	return cols
}

func (a *App) visibleYouTubeCollections() []ytCollection {
	cols := a.youtubeCollections()
	q := strings.ToLower(strings.TrimSpace(a.queueFilter))
	if q == "" {
		return cols
	}
	out := make([]ytCollection, 0, len(cols))
	for _, col := range cols {
		if strings.Contains(strings.ToLower(col.Name), q) {
			out = append(out, col)
		}
	}
	return out
}

func (a *App) openYouTubeCollection(col ytCollection) tea.Cmd {
	switch col.Kind {
	case "playlist":
		if a.opts.Store != nil {
			id := col.ID
			name := col.Name
			return func() tea.Msg {
				items, err := a.opts.Store.ListPlaylistItems(context.Background(), id)
				return playlistItemsLoadedMsg{id: id, name: name, items: items, err: err}
			}
		}
		// Fallback for unit tests running without a SQLite store.
		var items []db.MediaItem
		for _, it := range a.library {
			if it.SourceType == "youtube" && it.Album == col.Name {
				items = append(items, it)
			}
		}
		a.customPlaylistID = col.ID
		a.customPlaylistName = col.Name
		a.queueFilter = ""
		a.queueFiltering = false
		a.unshuffledItems = nil
		a.items = items
		a.syncPlayingIdx()
		if a.shuffle && len(a.items) > 1 {
			a.applyShuffleOrder(a.playingIdx)
		}
		a.cursor = 0
		a.scroll = 0
		a.statusNotice = fmt.Sprintf("playlist: %s (%d)", truncate(col.Name, 24), len(items))
		return nil

	case "ungrouped":
		var items []db.MediaItem
		for _, it := range a.library {
			if it.SourceType == "youtube" && !a.ytGroupedIDs[it.ID] {
				items = append(items, it)
			}
		}
		a.customPlaylistID = ""
		a.customPlaylistName = "Other YouTube"
		a.queueFilter = ""
		a.queueFiltering = false
		a.unshuffledItems = nil
		a.items = items
		a.syncPlayingIdx()
		if a.shuffle && len(a.items) > 1 {
			a.applyShuffleOrder(a.playingIdx)
		}
		a.cursor = 0
		a.scroll = 0
		a.statusNotice = fmt.Sprintf("Other YouTube (%d)", len(items))
		return nil

	case "all":
		var items []db.MediaItem
		for _, it := range a.library {
			if it.SourceType == "youtube" {
				items = append(items, it)
			}
		}
		a.customPlaylistID = ""
		a.customPlaylistName = "All YouTube"
		a.queueFilter = ""
		a.queueFiltering = false
		a.unshuffledItems = nil
		a.items = items
		a.syncPlayingIdx()
		if a.shuffle && len(a.items) > 1 {
			a.applyShuffleOrder(a.playingIdx)
		}
		a.cursor = 0
		a.scroll = 0
		a.statusNotice = fmt.Sprintf("All YouTube (%d)", len(items))
		return nil
	}
	return nil
}

func (a *App) renderYouTubeIndex(w, h int) string {
	accent := lipgloss.NewStyle().Foreground(a.theme.Accent).Bold(true)
	fg := lipgloss.NewStyle().Foreground(a.theme.Fg)
	muted := lipgloss.NewStyle().Foreground(a.theme.Muted)
	line := lipgloss.NewStyle().Foreground(a.theme.Border)

	cols := a.visibleYouTubeCollections()

	var parts []string
	for _, i := range a.visibleSourceTabs() {
		tab := sourceTabs[i]
		if i == a.sourceTab {
			parts = append(parts, accent.Render("["+tab.label+"]"))
		} else {
			parts = append(parts, muted.Render(tab.label))
		}
	}
	leftTab := strings.Join(parts, "  ")
	rightText := fmt.Sprintf("%d/%d playlists", min(a.ytCursor+1, len(cols)), len(cols))
	if len(cols) == 0 {
		rightText = "0 playlists"
	}
	rem := max(1, w-lipgloss.Width(leftTab)-len(rightText)-2)
	headerLines := []string{leftTab + " " + line.Render(strings.Repeat("─", rem)) + " " + muted.Render(rightText)}
	if a.queueFiltering || a.queueFilter != "" {
		cur := ""
		if a.queueFiltering {
			cur = "█"
		}
		headerLines = append(headerLines, fg.Render("filter> "+truncate(a.queueFilter, max(8, w-10))+cur))
	}

	listH := max(1, h-len(headerLines))
	if len(cols) == 0 {
		lines := make([]string, h)
		copy(lines, headerLines)
		if pos := len(headerLines); pos < h {
			lines[pos] = muted.Render("No YouTube playlists match filter. Press Esc to clear.")
		}
		return strings.Join(lines, "\n")
	}

	if a.ytCursor >= len(cols) {
		a.ytCursor = max(0, len(cols)-1)
	}
	if a.ytCursor < a.ytScroll {
		a.ytScroll = a.ytCursor
	}
	if a.ytCursor >= a.ytScroll+listH {
		a.ytScroll = a.ytCursor - listH + 1
	}

	lines := make([]string, 0, h)
	lines = append(lines, headerLines...)
	for row := 0; row < listH; row++ {
		vPos := a.ytScroll + row
		if vPos >= len(cols) {
			lines = append(lines, "")
			continue
		}
		col := cols[vPos]
		prefix := "  "
		if vPos == a.ytCursor {
			prefix = "> "
		}
		badge := "YT PL  "
		switch col.Kind {
		case "ungrouped":
			badge = "SINGLES"
		case "all":
			badge = "ALL YT "
		}
		unit := "tracks"
		if col.Count == 1 {
			unit = "track "
		}
		rightMeta := fmt.Sprintf(" %s  %3d %s", badge, col.Count, unit)
		avail := max(8, w-len(prefix)-len(rightMeta)-8)
		left := fmt.Sprintf("%s%02d. ▸ %s", prefix, vPos+1, truncate(col.Name, avail))
		if vPos == a.ytCursor {
			lines = append(lines, joinLR(accent.Render(left), muted.Render(rightMeta), w))
		} else {
			lines = append(lines, joinLR(fg.Render(left), muted.Render(rightMeta), w))
		}
	}
	return strings.Join(lines[:min(h, len(lines))], "\n")
}

func (a *App) handleYouTubeIndexFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		a.queueFiltering = false
		a.queueFilter = ""
		a.ytCursor = 0
		a.ytScroll = 0
	case "enter":
		a.queueFiltering = false
	case "backspace":
		if len(a.queueFilter) > 0 {
			r := []rune(a.queueFilter)
			a.queueFilter = string(r[:len(r)-1])
			a.ytCursor = 0
			a.ytScroll = 0
		}
	case "up":
		if a.ytCursor > 0 {
			a.ytCursor--
		}
	case "down":
		if cols := a.visibleYouTubeCollections(); a.ytCursor < len(cols)-1 {
			a.ytCursor++
		}
	default:
		if len(msg.Runes) > 0 {
			a.queueFilter += string(msg.Runes)
			a.ytCursor = 0
			a.ytScroll = 0
		}
	}
	return a, nil
}

func (a *App) handleYouTubeIndexKey(msg tea.KeyMsg) (tea.Model, tea.Cmd, bool) {
	cols := a.visibleYouTubeCollections()
	switch msg.String() {
	case "up", "k":
		if a.ytCursor > 0 {
			a.ytCursor--
		}
		return a, nil, true
	case "down", "j":
		if a.ytCursor < len(cols)-1 {
			a.ytCursor++
		}
		return a, nil, true
	case "enter":
		if len(cols) > 0 && a.ytCursor >= 0 && a.ytCursor < len(cols) {
			return a, a.openYouTubeCollection(cols[a.ytCursor]), true
		}
		return a, nil, true
	case "esc":
		if a.queueFilter != "" {
			a.queueFilter = ""
			a.ytCursor = 0
			a.ytScroll = 0
		}
		return a, nil, true
	case "f", "x", "delete", "A", "i", "0":
		return a, nil, true
	}
	return a, nil, false
}

func (a *App) handleYouTubeIndexMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	cols := a.visibleYouTubeCollections()
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if a.ytCursor > 0 {
			a.ytCursor--
		}
	case tea.MouseButtonWheelDown:
		if a.ytCursor < len(cols)-1 {
			a.ytCursor++
		}
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return a, nil
		}
		h := max(16, a.height)
		visH := a.visualizerHeight(h - 1)
		listStartY := 6 + visH
		if a.queueFiltering || a.queueFilter != "" {
			listStartY++
		}
		if msg.Y >= listStartY && msg.Y < h-1 {
			clicked := a.ytScroll + (msg.Y - listStartY)
			if clicked >= 0 && clicked < len(cols) {
				if clicked == a.ytCursor {
					return a, a.openYouTubeCollection(cols[clicked])
				}
				a.ytCursor = clicked
			}
		}
	}
	return a, nil
}
