package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	miniWinWidth  = 640
	miniWinHeight = 270
)

type hyprClient struct {
	Address  string `json:"address"`
	Floating bool   `json:"floating"`
	At       [2]int `json:"at"`
	Size     [2]int `json:"size"`
	Class    string `json:"class"`
	Title    string `json:"title"`
	PID      int    `json:"pid"`
}

type hyprWinState struct {
	Address  string `json:"address"`
	Floating bool   `json:"floating"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	W        int    `json:"w"`
	H        int    `json:"h"`
}

var (
	hyprEnv       = func() string { return os.Getenv("HYPRLAND_INSTANCE_SIGNATURE") }
	hyprLookPath  = exec.LookPath
	hyprRun       = defaultHyprRun
	hyprAncestors = processAncestors
)

func defaultHyprRun(args ...string) ([]byte, error) {
	return exec.Command("hyprctl", args...).Output()
}

func hyprStatePath() string {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "ciel-win-state.json")
}

// ApplyMiniWindow shrinks the Ciel terminal window to a centered floating
// mini-player on Hyprland (saving prior geometry), or restores it when mini is false.
// It is a safe no-op when disabled, outside Hyprland, or when hyprctl is unavailable.
func ApplyMiniWindow(mini bool, enabled bool) {
	if !enabled || hyprEnv() == "" {
		return
	}
	if _, err := hyprLookPath("hyprctl"); err != nil {
		return
	}
	if mini {
		enterMiniWindow()
	} else {
		restoreMiniWindow()
	}
}

func (a *App) miniWindowCmd(mini bool) tea.Cmd {
	enabled := a.cfg.Player.MiniResizeWindow
	if !enabled || hyprEnv() == "" {
		return nil
	}
	return func() tea.Msg {
		ApplyMiniWindow(mini, true)
		return nil
	}
}

func enterMiniWindow() {
	// Don't overwrite a previously saved full-window state if already shrunk.
	if st, err := loadHyprState(); err == nil && st.Address != "" {
		if cur, ok := findCielHyprWindow(); ok && cur.Address == st.Address {
			applyHyprLua(buildEnterMiniLua(cur.Address))
			return
		}
	}
	cur, ok := findCielHyprWindow()
	if !ok || cur.Address == "" {
		return
	}
	st := hyprWinState{
		Address:  cur.Address,
		Floating: cur.Floating,
		X:        cur.At[0],
		Y:        cur.At[1],
		W:        cur.Size[0],
		H:        cur.Size[1],
	}
	saveHyprState(st)
	applyHyprLua(buildEnterMiniLua(cur.Address))
}

func restoreMiniWindow() {
	st, err := loadHyprState()
	if err != nil || st.Address == "" {
		return
	}
	_ = os.Remove(hyprStatePath())
	applyHyprLua(buildRestoreMiniLua(st))
}

func findCielHyprWindow() (hyprClient, bool) {
	if out, err := hyprRun("clients", "-j"); err == nil {
		var clients []hyprClient
		if json.Unmarshal(out, &clients) == nil {
			anc := hyprAncestors()
			bestIdx := -1
			bestDepth := len(anc) + 1
			for i, c := range clients {
				for depth, pid := range anc {
					if c.PID == pid && depth < bestDepth {
						bestIdx = i
						bestDepth = depth
					}
				}
			}
			if bestIdx >= 0 {
				return clients[bestIdx], true
			}
		}
	}
	if out, err := hyprRun("activewindow", "-j"); err == nil {
		var aw hyprClient
		if json.Unmarshal(out, &aw) == nil && aw.Address != "" {
			label := strings.ToLower(aw.Class + " " + aw.Title)
			if strings.Contains(label, "ciel") {
				return aw, true
			}
		}
	}
	return hyprClient{}, false
}

func processAncestors() []int {
	var pids []int
	pid := os.Getpid()
	for i := 0; i < 12 && pid > 1; i++ {
		pids = append(pids, pid)
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			break
		}
		// PPID is field 4 after the closing ')' of comm.
		closeIdx := strings.LastIndexByte(string(data), ')')
		if closeIdx < 0 || closeIdx+2 >= len(data) {
			break
		}
		fields := strings.Fields(string(data[closeIdx+2:]))
		if len(fields) < 2 {
			break
		}
		ppid, err := strconv.Atoi(fields[1])
		if err != nil || ppid <= 1 || ppid == pid {
			break
		}
		pid = ppid
	}
	return pids
}

func buildEnterMiniLua(addr string) string {
	return fmt.Sprintf(
		`for _, w in ipairs(hl.get_windows() or {}) do if w.address == %q then hl.dispatch(hl.dsp.window.float({ action = "on", window = w })) hl.dispatch(hl.dsp.window.resize({ x = %d, y = %d, relative = false, window = w })) hl.dispatch(hl.dsp.window.center({ window = w })) break end end`,
		addr, miniWinWidth, miniWinHeight,
	)
}

func buildRestoreMiniLua(st hyprWinState) string {
	if st.Floating && st.W > 0 && st.H > 0 {
		return fmt.Sprintf(
			`for _, w in ipairs(hl.get_windows() or {}) do if w.address == %q then hl.dispatch(hl.dsp.window.float({ action = "on", window = w })) hl.dispatch(hl.dsp.window.resize({ x = %d, y = %d, relative = false, window = w })) hl.dispatch(hl.dsp.window.move({ x = %d, y = %d, relative = false, window = w })) break end end`,
			st.Address, st.W, st.H, st.X, st.Y,
		)
	}
	return fmt.Sprintf(
		`for _, w in ipairs(hl.get_windows() or {}) do if w.address == %q then hl.dispatch(hl.dsp.window.float({ action = "off", window = w })) break end end`,
		st.Address,
	)
}

func applyHyprLua(script string) {
	_, _ = hyprRun("eval", script)
}

func saveHyprState(st hyprWinState) {
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	_ = os.WriteFile(hyprStatePath(), b, 0o600)
}

func loadHyprState() (hyprWinState, error) {
	var st hyprWinState
	b, err := os.ReadFile(hyprStatePath())
	if err != nil {
		return st, err
	}
	err = json.Unmarshal(b, &st)
	return st, err
}
