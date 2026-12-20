package version

import (
	"strings"
	"testing"
)

func TestStringIncludesBuildMetadata(t *testing.T) {
	oldVersion, oldCommit, oldDate := Version, Commit, BuildDate
	t.Cleanup(func() { Version, Commit, BuildDate = oldVersion, oldCommit, oldDate })
	Version, Commit, BuildDate = "1.0.0", "deadbeef", "2026-01-01"
	got := String()
	for _, want := range []string{"1.0.0", "commit deadbeef", "built 2026-01-01"} {
		if !strings.Contains(got, want) {
			t.Fatalf("String()=%q missing %q", got, want)
		}
	}
	Version, Commit, BuildDate = "dev", "", ""
	if String() != "dev" {
		t.Fatalf("expected bare dev version, got %q", String())
	}
}
