package tui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// RenderImageHalfBlock renders an image into a truecolor Unicode half-block (▀) mosaic.
// Every terminal row represents 2 vertical pixels (fg=top, bg=bottom).
func RenderImageHalfBlock(img image.Image, cols, rows int) string {
	if img == nil || cols < 2 || rows < 1 {
		return ""
	}
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return ""
	}

	pxH := rows * 2
	var out strings.Builder
	for r := 0; r < rows; r++ {
		if r > 0 {
			out.WriteByte('\n')
		}
		for c := 0; c < cols; c++ {
			sx := bounds.Min.X + c*srcW/cols
			syTop := bounds.Min.Y + (r*2)*srcH/pxH
			syBot := bounds.Min.Y + (r*2+1)*srcH/pxH
			if syBot >= bounds.Max.Y {
				syBot = bounds.Max.Y - 1
			}

			r1, g1, b1, _ := img.At(sx, syTop).RGBA()
			r2, g2, b2, _ := img.At(sx, syBot).RGBA()

			fg := lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", r1>>8, g1>>8, b1>>8))
			bg := lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", r2>>8, g2>>8, b2>>8))
			out.WriteString(lipgloss.NewStyle().Foreground(fg).Background(bg).Render("▀"))
		}
	}
	return out.String()
}

// KittyGraphicsSequence encodes a PNG payload using the Kitty graphics protocol.
func KittyGraphicsSequence(pngData []byte, cols, rows int) string {
	if len(pngData) == 0 {
		return ""
	}
	enc := base64.StdEncoding.EncodeToString(pngData)
	const chunkSize = 4096
	var out strings.Builder
	for i := 0; i < len(enc); i += chunkSize {
		end := min(len(enc), i+chunkSize)
		more := 0
		if end < len(enc) {
			more = 1
		}
		if i == 0 {
			fmt.Fprintf(&out, "\x1b_Ga=T,f=100,c=%d,r=%d,m=%d;%s\x1b\\", cols, rows, more, enc[i:end])
		} else {
			fmt.Fprintf(&out, "\x1b_Gm=%d;%s\x1b\\", more, enc[i:end])
		}
	}
	return out.String()
}

// LoadLocalAlbumArt checks sibling cover files and falls back to ffmpeg embedded artwork.
func LoadLocalAlbumArt(audioPath string) (image.Image, error) {
	if audioPath == "" {
		return nil, os.ErrNotExist
	}
	dir := filepath.Dir(audioPath)
	candidates := []string{"cover.jpg", "cover.png", "folder.jpg", "folder.png", "album.jpg", "album.png"}
	for _, name := range candidates {
		p := filepath.Join(dir, name)
		if data, err := os.ReadFile(p); err == nil {
			if img, _, dErr := image.Decode(bytes.NewReader(data)); dErr == nil {
				return img, nil
			}
		}
	}

	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, err
	}
	cmd := exec.Command("ffmpeg",
		"-nostdin", "-hide_banner", "-loglevel", "error",
		"-i", audioPath, "-an", "-vcodec", "png", "-frames:v", "1", "-f", "image2pipe", "pipe:1",
	)
	data, err := cmd.Output()
	if err != nil || len(data) == 0 {
		return nil, os.ErrNotExist
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}
