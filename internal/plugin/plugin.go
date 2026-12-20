package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

type Manifest struct {
	Name    string   `toml:"name"`
	Command []string `toml:"command"`
	Events  []string `toml:"events"`
	Dir     string   `toml:"-"`
}

type Event struct {
	Event       string `json:"event"` // on_track_change | on_play | on_pause | on_stop
	Title       string `json:"title,omitempty"`
	Artist      string `json:"artist,omitempty"`
	Album       string `json:"album,omitempty"`
	SourceType  string `json:"source_type,omitempty"`
	DurationSec int    `json:"duration_sec,omitempty"`
	Timestamp   int64  `json:"timestamp"`
}

type Manager struct {
	plugins []Manifest
	timeout time.Duration
}

func DefaultDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ciel", "plugins"), nil
}

// Load discovers valid plugins inside dir/<name>/plugin.toml.
func Load(dir string) *Manager {
	m := &Manager{timeout: 2 * time.Second}
	if strings.TrimSpace(dir) == "" {
		return m
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return m
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pDir := filepath.Join(dir, e.Name())
		manifestPath := filepath.Join(pDir, "plugin.toml")
		var mf Manifest
		if _, err := toml.DecodeFile(manifestPath, &mf); err != nil {
			continue
		}
		if len(mf.Command) == 0 || strings.TrimSpace(mf.Command[0]) == "" {
			continue
		}
		if strings.TrimSpace(mf.Name) == "" {
			mf.Name = e.Name()
		}
		mf.Dir = pDir
		m.plugins = append(m.plugins, mf)
	}
	return m
}

func (m *Manager) Count() int {
	if m == nil {
		return 0
	}
	return len(m.plugins)
}

// Dispatch invokes subscribed plugins asynchronously with a JSON line on stdin.
func (m *Manager) Dispatch(ev Event) {
	if m == nil || len(m.plugins) == 0 {
		return
	}
	if ev.Timestamp == 0 {
		ev.Timestamp = time.Now().Unix()
	}
	payload, err := json.Marshal(ev)
	if err != nil {
		return
	}
	line := append(payload, '\n')

	for _, p := range m.plugins {
		if len(p.Events) > 0 && !slices.Contains(p.Events, ev.Event) {
			continue
		}
		mf := p
		go m.runOne(mf, line)
	}
}

func (m *Manager) runOne(mf Manifest, stdinLine []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), m.timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, mf.Command[0], mf.Command[1:]...)
	cmd.Dir = mf.Dir
	cmd.Stdin = bytes.NewReader(stdinLine)
	_ = cmd.Run()
}
