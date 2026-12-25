package tui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// supportsKittyGraphics reports whether the active terminal supports
// Kitty graphics protocol Unicode placeholders (Ghostty, Kitty, WezTerm).
func supportsKittyGraphics() bool {
	if os.Getenv("CIEL_NO_KITTY") != "" {
		return false
	}
	tp := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	term := strings.ToLower(os.Getenv("TERM"))
	if tp == "ghostty" || term == "xterm-ghostty" {
		return true
	}
	if os.Getenv("KITTY_WINDOW_ID") != "" || term == "xterm-kitty" {
		return true
	}
	if tp == "wezterm" {
		return true
	}
	return false
}

// Official first 128 combining marks from kovidgoyal/kitty gen/rowcolumn-diacritics.txt.
var kittyDiacritics = [128]rune{
	0x0305, 0x030D, 0x030E, 0x0310, 0x0312, 0x033D, 0x033E, 0x033F, 0x0346, 0x034A, 0x034B, 0x034C,
	0x0350, 0x0351, 0x0352, 0x0357, 0x035B, 0x0363, 0x0364, 0x0365, 0x0366, 0x0367, 0x0368, 0x0369,
	0x036A, 0x036B, 0x036C, 0x036D, 0x036E, 0x036F, 0x0483, 0x0484, 0x0485, 0x0486, 0x0487, 0x0592,
	0x0593, 0x0594, 0x0595, 0x0597, 0x0598, 0x0599, 0x059C, 0x059D, 0x059E, 0x059F, 0x05A0, 0x05A1,
	0x05A8, 0x05A9, 0x05AB, 0x05AC, 0x05AF, 0x05C4, 0x0610, 0x0611, 0x0612, 0x0613, 0x0614, 0x0615,
	0x0616, 0x0617, 0x0657, 0x0658, 0x0659, 0x065A, 0x065B, 0x065D, 0x065E, 0x06D6, 0x06D7, 0x06D8,
	0x06D9, 0x06DA, 0x06DB, 0x06DC, 0x06DF, 0x06E0, 0x06E1, 0x06E2, 0x06E4, 0x06E7, 0x06E8, 0x06EB,
	0x06EC, 0x0730, 0x0732, 0x0733, 0x0735, 0x0736, 0x073A, 0x073D, 0x073F, 0x0740, 0x0741, 0x0743,
	0x0745, 0x0747, 0x0749, 0x074A, 0x07EB, 0x07EC, 0x07ED, 0x07EE, 0x07EF, 0x07F0, 0x07F1, 0x07F3,
	0x0816, 0x0817, 0x0818, 0x0819, 0x081B, 0x081C, 0x081D, 0x081E, 0x081F, 0x0820, 0x0821, 0x0822,
	0x0823, 0x0825, 0x0826, 0x0827, 0x0829, 0x082A, 0x082B, 0x082C,
}

// Compact 3x5 bitmap glyphs rendered inside 4x6 cells for razor-sharp micro-ASCII.
var microGlyphs3x5 = map[rune][5]uint8{
	' ':  {0b000, 0b000, 0b000, 0b000, 0b000},
	'.':  {0b000, 0b000, 0b000, 0b000, 0b010},
	',':  {0b000, 0b000, 0b000, 0b010, 0b100},
	':':  {0b000, 0b010, 0b000, 0b010, 0b000},
	'-':  {0b000, 0b000, 0b111, 0b000, 0b000},
	'=':  {0b000, 0b111, 0b000, 0b111, 0b000},
	'+':  {0b000, 0b010, 0b111, 0b010, 0b000},
	'*':  {0b101, 0b010, 0b111, 0b010, 0b101},
	'#':  {0b101, 0b111, 0b101, 0b111, 0b101},
	'%':  {0b101, 0b001, 0b010, 0b100, 0b101},
	'@':  {0b111, 0b101, 0b111, 0b101, 0b111},
	'|':  {0b010, 0b010, 0b010, 0b010, 0b010},
	'/':  {0b001, 0b001, 0b010, 0b100, 0b100},
	'\\': {0b100, 0b100, 0b010, 0b001, 0b001},
}

// renderCanvasToMicroASCIIImage converts a pixelCanvas into a high-DPI NRGBA
// image made of crisp 3x5 monospace ASCII glyphs inside 4x6 pixel cells.
func renderCanvasToMicroASCIIImage(cv *pixelCanvas, ramp []rune, useSobel bool, sobelThresh, ditherAmt float64, bg rgb, starMask []bool) *image.NRGBA {
	const cellW, cellH = 4, 6
	imgW, imgH := cv.w*cellW, cv.h*cellH
	img := image.NewNRGBA(image.Rect(0, 0, imgW, imgH))

	// Fill solid dark background once.
	pix := img.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i] = bg.r
		pix[i+1] = bg.g
		pix[i+2] = bg.b
		pix[i+3] = 255
	}

	n := cv.w * cv.h
	chars := make([]rune, n)
	lumCopy := make([]float64, n)
	for i := 0; i < n; i++ {
		if !cv.lit[i] {
			chars[i] = ' '
			continue
		}
		if starMask == nil || !starMask[i] {
			lumCopy[i] = cv.lum[i]
		}
		row, col := i/cv.w, i%cv.w
		d := bayerOffset(row, col, ditherAmt)
		chars[i] = sampleRamp(ramp, clampUnit(cv.lum[i]+d))
	}
	if useSobel {
		applySobelEdges(lumCopy, chars, cv.w, cv.h, sobelThresh)
	}

	stride := img.Stride
	for row := 0; row < cv.h; row++ {
		baseY := row * cellH
		for col := 0; col < cv.w; col++ {
			idx := row*cv.w + col
			ch := chars[idx]
			if ch == ' ' {
				continue
			}
			glyph, ok := microGlyphs3x5[ch]
			if !ok {
				glyph = microGlyphs3x5['#']
			}
			fg := cv.rgb[idx]
			baseX := col * cellW
			for gy := 0; gy < 5; gy++ {
				bits := glyph[gy]
				if bits == 0 {
					continue
				}
				yOff := (baseY + gy) * stride
				for gx := 0; gx < 3; gx++ {
					if bits&(1<<(2-gx)) != 0 {
						off := yOff + (baseX+gx)*4
						pix[off] = fg.r
						pix[off+1] = fg.g
						pix[off+2] = fg.b
						pix[off+3] = 255
					}
				}
			}
		}
	}
	return img
}

func kittyPlaceholderGrid(w, h int, imgID uint32, uploadPrefix string) string {
	var out strings.Builder
	out.Grow(len(uploadPrefix) + h*(w*5+32))

	const ph = "\U0010EEEE"
	rest := strings.Repeat(ph, max(0, w-1))
	idCol := fmt.Sprintf("\x1b[38;2;0;0;%dm", imgID&0xff)

	maxRows := min(h, len(kittyDiacritics))
	for r := 0; r < h; r++ {
		if r > 0 {
			out.WriteByte('\n')
		}
		if r == 0 && uploadPrefix != "" {
			out.WriteString(uploadPrefix)
		}
		diacIdx := r
		if diacIdx >= maxRows {
			diacIdx = maxRows - 1
		}
		out.WriteString(idCol)
		out.WriteString(ph)
		out.WriteRune(kittyDiacritics[diacIdx])
		out.WriteRune(kittyDiacritics[0])
		out.WriteString(rest)
		out.WriteString("\x1b[0m")
	}
	return out.String()
}

func encodeKittyVirtualPNG(pngData []byte, imgID uint32, cols, rows int) string {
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
			fmt.Fprintf(&out, "\x1b_Ga=T,f=100,i=%d,U=1,c=%d,r=%d,q=2,m=%d;%s\x1b\\", imgID, cols, rows, more, enc[i:end])
		} else {
			fmt.Fprintf(&out, "\x1b_Gm=%d;%s\x1b\\", more, enc[i:end])
		}
	}
	return out.String()
}

// renderKittyCached throttles PNG encoding/upload to ~12 FPS and ping-pongs
// two virtual placement IDs (42 <-> 43) so Ghostty updates smoothly without flicker.
func renderKittyCached(v *Visualizer, img *image.NRGBA, w, h int, key string) string {
	v.kittyTick++
	needUpload := v.kittyFrame == "" || v.kittyKey != key || v.kittyTick%5 == 0
	if !needUpload {
		return v.kittyFrame
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return ""
	}
	if v.kittySlot == 42 {
		v.kittySlot = 43
	} else {
		v.kittySlot = 42
	}
	upload := encodeKittyVirtualPNG(buf.Bytes(), v.kittySlot, w, h)
	v.kittyKey = key
	v.kittyFrame = kittyPlaceholderGrid(w, h, v.kittySlot, upload)
	return v.kittyFrame
}

// --- Cached local art image loader ---

type artCacheEntry struct {
	modTime time.Time
	size    int64
	img     *image.NRGBA
}

var (
	artCacheMu sync.Mutex
	artCache   = make(map[string]artCacheEntry)
)

func expandArtPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func loadCachedArtImage(path string) *image.NRGBA {
	full := expandArtPath(path)
	if full == "" {
		return nil
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return nil
	}

	artCacheMu.Lock()
	if ent, ok := artCache[full]; ok && ent.modTime.Equal(info.ModTime()) && ent.size == info.Size() {
		artCacheMu.Unlock()
		return ent.img
	}
	artCacheMu.Unlock()

	data, err := os.ReadFile(full)
	if err != nil {
		return nil
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := decoded.Bounds()
	nrgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(nrgba, nrgba.Bounds(), decoded, b.Min, draw.Src)

	artCacheMu.Lock()
	artCache[full] = artCacheEntry{modTime: info.ModTime(), size: info.Size(), img: nrgba}
	artCacheMu.Unlock()
	return nrgba
}
