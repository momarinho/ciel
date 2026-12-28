package provider

import (
	"strings"
	"testing"
)

func TestCleanLyricsQuery(t *testing.T) {
	title, artist := CleanLyricsQuery("Angra - Carry On (Official Music Video) [HD]", "")
	if artist != "Angra" || title != "Carry On" {
		t.Fatalf("unexpected cleaned query: artist=%q title=%q", artist, title)
	}
	title2, artist2 := CleanLyricsQuery("Separate Ways (Remastered 2023)", "Andre Matos - Topic")
	if artist2 != "Andre Matos" || title2 != "Separate Ways" {
		t.Fatalf("unexpected topic query: artist=%q title=%q", artist2, title2)
	}
}

func TestParseAndFormatLRC(t *testing.T) {
	raw := `
[ti:Test]
[00:12.50]First line
[00:05.00][01:05.25]Chorus
`
	lines := ParseLRC(raw)
	if len(lines) != 3 {
		t.Fatalf("expected 3 timed lines, got %d: %+v", len(lines), lines)
	}
	if lines[0].Text != "Chorus" || lines[0].TimeSec != 5.0 {
		t.Fatalf("expected sorted chorus first, got %+v", lines[0])
	}
	if lines[1].Text != "First line" || lines[1].TimeSec != 12.5 {
		t.Fatalf("unexpected second line: %+v", lines[1])
	}
	formatted := FormatLRC(lines)
	if !strings.Contains(formatted, "[00:05.00]Chorus") || !strings.Contains(formatted, "[01:05.25]Chorus") {
		t.Fatalf("unexpected formatted LRC:\n%s", formatted)
	}
}

func TestParseVTTDeduplicatesRollingCaptions(t *testing.T) {
	vtt := `WEBVTT

00:00:01.000 --> 00:00:03.000
<c>Hello world</c>

00:00:03.000 --> 00:00:05.000
Hello world
Second sentence here
`
	lines := ParseVTT(vtt)
	if len(lines) != 2 {
		t.Fatalf("expected 2 deduplicated cues, got %d: %+v", len(lines), lines)
	}
	if lines[0].Text != "Hello world" || lines[1].Text != "Second sentence here" {
		t.Fatalf("unexpected parsed VTT lines: %+v", lines)
	}
}
