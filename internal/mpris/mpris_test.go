package mpris

import "testing"

func TestLoopStatusConversionsAndSafeTrackID(t *testing.T) {
	if got := LoopStatusFromRepeat("one"); got != "Track" {
		t.Fatalf("expected Track, got %q", got)
	}
	if got := LoopStatusFromRepeat("all"); got != "Playlist" {
		t.Fatalf("expected Playlist, got %q", got)
	}
	if got := LoopStatusFromRepeat("off"); got != "None" {
		t.Fatalf("expected None, got %q", got)
	}
	if got := RepeatFromLoopStatus("Track"); got != "one" {
		t.Fatalf("expected one, got %q", got)
	}
	if got := RepeatFromLoopStatus("Playlist"); got != "all" {
		t.Fatalf("expected all, got %q", got)
	}
	if got := RepeatFromLoopStatus("None"); got != "off" {
		t.Fatalf("expected off, got %q", got)
	}
	if got := safeTrackID("yt:abc-123"); got != "yt_abc_123" {
		t.Fatalf("expected yt_abc_123, got %q", got)
	}
	if got := safeTrackID(""); got != "none" {
		t.Fatalf("expected none, got %q", got)
	}
}
