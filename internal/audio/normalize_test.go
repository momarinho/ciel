package audio

import (
	"math"
	"testing"
)

func TestNormalizerPreampGainAndBypass(t *testing.T) {
	n := NewNormalizer()
	orig := makeStereoSinePCM(440, 0.2, 1024)
	origRMS := pcmRMS(orig)

	// Disabled normalizer is a strict no-op.
	bypass := append([]byte(nil), orig...)
	n.ProcessPCM(bypass)
	if pcmRMS(bypass) != origRMS {
		t.Fatalf("expected disabled normalizer to be no-op")
	}

	// Track mode with +6 dB gain boosts RMS cleanly.
	n.SetConfig(NormalizeConfig{Enabled: true, Mode: "album", PreampDB: 6.0, Limiter: true})
	boosted := append([]byte(nil), orig...)
	n.ProcessPCM(boosted)
	if got := pcmRMS(boosted); got <= origRMS*1.5 {
		t.Fatalf("expected +6dB gain boost: orig=%.4f boosted=%.4f", origRMS, got)
	}

	db, ok := ParseReplayGainDB("-6.50 dB")
	if !ok || math.Abs(db+6.5) > 1e-6 {
		t.Fatalf("unexpected ParseReplayGainDB result: db=%v ok=%v", db, ok)
	}
	if _, ok := ParseReplayGainDB("bad"); ok {
		t.Fatalf("expected invalid ReplayGain string to return ok=false")
	}
}

func TestMixCrossfadePCMEqualPower(t *testing.T) {
	outPCM := makeStereoSinePCM(440, 0.5, 256)
	inPCM := makeStereoSinePCM(880, 0.5, 256)

	start := append([]byte(nil), outPCM...)
	mixCrossfadePCM(start, inPCM, 0.0)
	if math.Abs(pcmRMS(start)-pcmRMS(outPCM)) > 0.01 {
		t.Fatalf("expected t=0 to match outgoing PCM")
	}

	end := append([]byte(nil), outPCM...)
	mixCrossfadePCM(end, inPCM, 1.0)
	if math.Abs(pcmRMS(end)-pcmRMS(inPCM)) > 0.01 {
		t.Fatalf("expected t=1 to match incoming PCM")
	}

	mid := append([]byte(nil), outPCM...)
	mixCrossfadePCM(mid, inPCM, 0.5)
	if pcmRMS(mid) <= 0.25 {
		t.Fatalf("expected equal-power midpoint energy preserved, got %.4f", pcmRMS(mid))
	}
}

func TestNormalizerReplayGainTrackAlbumAndFallbacks(t *testing.T) {
	orig := makeStereoSinePCM(440, 0.25, 1024)
	origRMS := pcmRMS(orig)

	process := func(n *Normalizer) float64 {
		out := append([]byte(nil), orig...)
		n.ProcessPCM(out)
		return pcmRMS(out)
	}

	n := NewNormalizer()
	n.SetConfig(NormalizeConfig{Enabled: true, Mode: "track", Limiter: false})
	n.SetReplayGain(ReplayGain{TrackDB: -6, HasTrack: true, AlbumDB: 6, HasAlbum: true})
	if got, want := process(n), origRMS*math.Pow(10, -6.0/20.0); math.Abs(got-want) > origRMS*0.02 {
		t.Fatalf("track mode gain mismatch: got %.4f want %.4f", got, want)
	}

	n.SetConfig(NormalizeConfig{Enabled: true, Mode: "album", Limiter: false})
	if got, want := process(n), origRMS*math.Pow(10, 6.0/20.0); math.Abs(got-want) > origRMS*0.02 {
		t.Fatalf("album mode gain mismatch: got %.4f want %.4f", got, want)
	}

	// Album mode falls back to the track gain when album gain is absent.
	n.SetReplayGain(ReplayGain{TrackDB: -6, HasTrack: true})
	if got, want := process(n), origRMS*math.Pow(10, -6.0/20.0); math.Abs(got-want) > origRMS*0.02 {
		t.Fatalf("album->track fallback mismatch: got %.4f want %.4f", got, want)
	}

	// With no metadata, track/album modes use the gentle RMS AGC fallback.
	n.SetReplayGain(ReplayGain{})
	if got := process(n); math.Abs(got-origRMS) < 0.005 {
		t.Fatalf("expected RMS fallback to level a quiet signal, got %.4f", got)
	}
}
