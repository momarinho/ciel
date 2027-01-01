package tui

import (
	"os"
	"strings"
	"testing"
)

func TestHyprMiniWindowLifecycle(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", tmp)

	origEnv, origLook, origRun, origAnc := hyprEnv, hyprLookPath, hyprRun, hyprAncestors
	defer func() {
		hyprEnv, hyprLookPath, hyprRun, hyprAncestors = origEnv, origLook, origRun, origAnc
	}()

	var calls []string
	hyprEnv = func() string { return "sig-test" }
	hyprLookPath = func(string) (string, error) { return "/usr/bin/hyprctl", nil }
	hyprAncestors = func() []int { return []int{999, 500} }
	hyprRun = func(args ...string) ([]byte, error) {
		calls = append(calls, strings.Join(args, " "))
		if len(args) >= 1 && args[0] == "clients" {
			return []byte(`[
				{"address":"0xaaa","floating":false,"at":[0,0],"size":[1920,1080],"class":"zen","title":"Browser","pid":123},
				{"address":"0xbbb","floating":true,"at":[120,80],"size":[1100,720],"class":"org.omarchy.ciel","title":"ciel","pid":500}
			]`), nil
		}
		return []byte("ok"), nil
	}

	// Disabled or outside Hyprland is a complete no-op.
	ApplyMiniWindow(true, false)
	if len(calls) != 0 {
		t.Fatalf("expected no hyprctl calls when disabled, got %v", calls)
	}

	// Enter mini: saves floating geometry and shrinks to 640x270 centered.
	ApplyMiniWindow(true, true)
	st, err := loadHyprState()
	if err != nil {
		t.Fatalf("expected saved hypr state: %v", err)
	}
	if st.Address != "0xbbb" || !st.Floating || st.W != 1100 || st.H != 720 || st.X != 120 || st.Y != 80 {
		t.Fatalf("unexpected saved state: %+v", st)
	}
	if !strings.Contains(strings.Join(calls, "\n"), "x = 640, y = 270") {
		t.Fatalf("expected resize to 640x270 in calls: %v", calls)
	}

	// Restore mini: restores exact floating size & position and clears state file.
	calls = nil
	ApplyMiniWindow(false, true)
	joined := strings.Join(calls, "\n")
	if !strings.Contains(joined, "x = 1100, y = 720") || !strings.Contains(joined, "x = 120, y = 80") {
		t.Fatalf("expected restore of floating geometry in calls: %v", calls)
	}
	if _, err := os.Stat(hyprStatePath()); !os.IsNotExist(err) {
		t.Fatalf("expected state file removed after restore")
	}
}

func TestBuildRestoreMiniLuaTiled(t *testing.T) {
	lua := buildRestoreMiniLua(hyprWinState{Address: "0xccc", Floating: false})
	if !strings.Contains(lua, `action = "off"`) || !strings.Contains(lua, "0xccc") {
		t.Fatalf("expected tiled restore lua, got %s", lua)
	}
}
