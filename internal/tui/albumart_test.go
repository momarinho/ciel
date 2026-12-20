package tui

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestRenderImageHalfBlockAndKittySequence(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			if y < 4 {
				img.Set(x, y, color.RGBA{255, 0, 0, 255})
			} else {
				img.Set(x, y, color.RGBA{0, 0, 255, 255})
			}
		}
	}

	out := RenderImageHalfBlock(img, 8, 4)
	lines := strings.Split(out, "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 rows, got %d", len(lines))
	}
	if !strings.Contains(out, "▀") {
		t.Fatalf("expected half-block char in output")
	}

	seq := KittyGraphicsSequence([]byte("fake-png"), 8, 4)
	if !strings.HasPrefix(seq, "\x1b_Ga=T,f=100,c=8,r=4,m=0;") || !strings.HasSuffix(seq, "\x1b\\") {
		t.Fatalf("unexpected kitty sequence: %q", seq)
	}
}
