package version

import "strings"

// Build metadata is injected through -ldflags -X at build time.
var (
	Version   = "dev"
	Commit    = ""
	BuildDate = ""
)

// String returns a human-readable build identifier.
func String() string {
	parts := []string{Version}
	if commit := strings.TrimSpace(Commit); commit != "" {
		parts = append(parts, "commit "+commit)
	}
	if date := strings.TrimSpace(BuildDate); date != "" {
		parts = append(parts, "built "+date)
	}
	return strings.Join(parts, " · ")
}
