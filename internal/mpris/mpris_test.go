package mpris

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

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

func TestPlayerHandlerSeekPositionAndActions(t *testing.T) {
	srv := &Server{}
	var seekDelta, posSec int
	var action Action
	srv.SetSeekHandler(func(delta int) { seekDelta = delta })
	srv.SetPositionHandler(func(pos int) { posSec = pos })
	p := playerHandler{srv: srv, onAction: func(a Action) { action = a }}

	if err := p.Seek(seekOffset(2_500_000_000)); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if seekDelta != 2500 {
		t.Fatalf("expected 2500s seek delta, got %d", seekDelta)
	}
	if err := p.SetPosition(dbus.ObjectPath("/"), 3_000_000_000); err != nil {
		t.Fatalf("SetPosition: %v", err)
	}
	if posSec != 3000 {
		t.Fatalf("expected position 3000s, got %d", posSec)
	}
	if err := p.SetPosition(dbus.ObjectPath("/"), -5); err != nil {
		t.Fatalf("SetPosition negative: %v", err)
	}
	if posSec != 0 {
		t.Fatalf("expected negative position clamped to 0, got %d", posSec)
	}
	p.PlayPause()
	if action != ActionPlayPause {
		t.Fatalf("expected PlayPause action, got %v", action)
	}
	p.Play()
	if action != ActionPlay {
		t.Fatalf("expected Play action, got %v", action)
	}
	p.Pause()
	if action != ActionPause {
		t.Fatalf("expected Pause action, got %v", action)
	}
	p.Stop()
	if action != ActionStop {
		t.Fatalf("expected Stop action, got %v", action)
	}
}
