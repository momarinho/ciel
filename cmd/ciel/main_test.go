package main

import (
	"strings"
	"testing"

	"github.com/momarinho/ciel/internal/version"
)

func TestVersionLine(t *testing.T) {
	oldVersion, oldCommit, oldDate := version.Version, version.Commit, version.BuildDate
	t.Cleanup(func() {
		version.Version, version.Commit, version.BuildDate = oldVersion, oldCommit, oldDate
	})
	version.Version, version.Commit, version.BuildDate = "1.2.3", "abc123", "2026-01-02T03:04:05Z"
	got := versionLine()
	for _, want := range []string{"ciel 1.2.3", "abc123", "2026-01-02T03:04:05Z"} {
		if !strings.Contains(got, want) {
			t.Fatalf("versionLine() = %q, missing %q", got, want)
		}
	}
}

func TestParseCtlArgs(t *testing.T) {
	cmd, arg, err := parseCtlArgs([]string{"seek", "90"})
	if err != nil || cmd != "seek" || arg != "90" {
		t.Fatalf("unexpected parse: cmd=%q arg=%q err=%v", cmd, arg, err)
	}
	cmd, arg, err = parseCtlArgs([]string{"status"})
	if err != nil || cmd != "status" || arg != "" {
		t.Fatalf("unexpected parse without arg: cmd=%q arg=%q err=%v", cmd, arg, err)
	}
	if _, _, err := parseCtlArgs(nil); err == nil {
		t.Fatalf("expected usage error with no ctl command")
	}
}

func TestSyncRequested(t *testing.T) {
	if !syncRequested(true, false) || !syncRequested(false, true) || !syncRequested(true, true) {
		t.Fatalf("expected flag or config to request sync")
	}
	if syncRequested(false, false) {
		t.Fatalf("expected no sync without flag or config")
	}
}
