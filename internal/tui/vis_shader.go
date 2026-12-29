package tui

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/momarinho/ciel/internal/audio"
	"github.com/momarinho/ciel/internal/config"
)

// ShaderEnv holds per-cell variables exposed to pure-Go shader expressions.
type ShaderEnv struct {
	X, Y   float64 // [-1, 1] centered coords
	U, V   float64 // [0, 1] normalized coords
	T      float64 // phase/time
	Bar    float64 // FFT magnitude at U [0, 1]
	Wave   float64 // waveform sample at U [-1, 1]
	Bass   float64 // [0, 1]
	Mid    float64 // [0, 1]
	Treble float64 // [0, 1]
	RMS    float64 // [0, 1]
}

type shaderExpr interface {
	eval(env *ShaderEnv) float64
}

type sConst struct{ val float64 }

func (e sConst) eval(*ShaderEnv) float64 { return e.val }

type sVar struct{ name string }

func (e sVar) eval(env *ShaderEnv) float64 {
	switch e.name {
	case "x":
		return env.X
	case "y":
		return env.Y
	case "u":
		return env.U
	case "v":
		return env.V
	case "t":
		return env.T
	case "bar":
		return env.Bar
	case "wave":
		return env.Wave
	case "bass":
		return env.Bass
	case "mid":
		return env.Mid
	case "treble", "high":
		return env.Treble
	case "rms":
		return env.RMS
	case "pi":
		return math.Pi
	default:
		return 0
	}
}

type sNeg struct{ a shaderExpr }

func (e sNeg) eval(env *ShaderEnv) float64 { return -e.a.eval(env) }

type sBin struct {
	op   byte
	l, r shaderExpr
}

func (e sBin) eval(env *ShaderEnv) float64 {
	lv, rv := e.l.eval(env), e.r.eval(env)
	switch e.op {
	case '+':
		return lv + rv
	case '-':
		return lv - rv
	case '*':
		return lv * rv
	case '/':
		if math.Abs(rv) < 1e-9 {
			return 0
		}
		return lv / rv
	case '^':
		return math.Pow(lv, rv)
	default:
		return 0
	}
}

type sCall struct {
	name string
	args []shaderExpr
}

func (e sCall) eval(env *ShaderEnv) float64 {
	arg := func(i int) float64 {
		if i < len(e.args) {
			return e.args[i].eval(env)
		}
		return 0
	}
	switch e.name {
	case "sin":
		return math.Sin(arg(0))
	case "cos":
		return math.Cos(arg(0))
	case "tan":
		return math.Tan(arg(0))
	case "abs":
		return math.Abs(arg(0))
	case "sqrt":
		if v := arg(0); v > 0 {
			return math.Sqrt(v)
		}
		return 0
	case "floor":
		return math.Floor(arg(0))
	case "fract":
		v := arg(0)
		return v - math.Floor(v)
	case "min":
		return math.Min(arg(0), arg(1))
	case "max":
		return math.Max(arg(0), arg(1))
	case "pow":
		return math.Pow(arg(0), arg(1))
	case "clamp":
		return clampFloat(arg(0), arg(1), arg(2))
	case "dist":
		return math.Hypot(arg(0), arg(1))
	case "atan2":
		return math.Atan2(arg(0), arg(1))
	default:
		return 0
	}
}

// --- Recursive-descent parser ---

type shaderParser struct {
	src string
	pos int
}

func (p *shaderParser) skipWS() {
	for p.pos < len(p.src) && unicode.IsSpace(rune(p.src[p.pos])) {
		p.pos++
	}
}

func (p *shaderParser) peek() byte {
	p.skipWS()
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func (p *shaderParser) parseExpr() (shaderExpr, error) {
	return p.parseAdd()
}

func (p *shaderParser) parseAdd() (shaderExpr, error) {
	left, err := p.parseMul()
	if err != nil {
		return nil, err
	}
	for {
		ch := p.peek()
		if ch != '+' && ch != '-' {
			break
		}
		p.pos++
		right, err := p.parseMul()
		if err != nil {
			return nil, err
		}
		left = sBin{op: ch, l: left, r: right}
	}
	return left, nil
}

func (p *shaderParser) parseMul() (shaderExpr, error) {
	left, err := p.parsePow()
	if err != nil {
		return nil, err
	}
	for {
		ch := p.peek()
		if ch != '*' && ch != '/' {
			break
		}
		p.pos++
		right, err := p.parsePow()
		if err != nil {
			return nil, err
		}
		left = sBin{op: ch, l: left, r: right}
	}
	return left, nil
}

func (p *shaderParser) parsePow() (shaderExpr, error) {
	base, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	if p.peek() == '^' {
		p.pos++
		exp, err := p.parsePow()
		if err != nil {
			return nil, err
		}
		return sBin{op: '^', l: base, r: exp}, nil
	}
	return base, nil
}

func (p *shaderParser) parseUnary() (shaderExpr, error) {
	ch := p.peek()
	if ch == '-' {
		p.pos++
		sub, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return sNeg{a: sub}, nil
	}
	if ch == '+' {
		p.pos++
		return p.parseUnary()
	}
	return p.parsePrimary()
}

func (p *shaderParser) parsePrimary() (shaderExpr, error) {
	p.skipWS()
	if p.pos >= len(p.src) {
		return nil, fmt.Errorf("unexpected end of expression")
	}
	ch := p.src[p.pos]
	if ch == '(' {
		p.pos++
		inner, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if p.peek() != ')' {
			return nil, fmt.Errorf("missing ')'")
		}
		p.pos++
		return inner, nil
	}
	if (ch >= '0' && ch <= '9') || ch == '.' {
		start := p.pos
		for p.pos < len(p.src) && ((p.src[p.pos] >= '0' && p.src[p.pos] <= '9') || p.src[p.pos] == '.') {
			p.pos++
		}
		var val float64
		if _, err := fmt.Sscanf(p.src[start:p.pos], "%f", &val); err != nil {
			return nil, fmt.Errorf("invalid number %q", p.src[start:p.pos])
		}
		return sConst{val: val}, nil
	}
	if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' {
		start := p.pos
		for p.pos < len(p.src) {
			c := p.src[p.pos]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
				p.pos++
			} else {
				break
			}
		}
		ident := strings.ToLower(p.src[start:p.pos])
		if p.peek() == '(' {
			p.pos++
			var args []shaderExpr
			if p.peek() != ')' {
				for {
					a, err := p.parseExpr()
					if err != nil {
						return nil, err
					}
					args = append(args, a)
					if p.peek() == ',' {
						p.pos++
						continue
					}
					break
				}
			}
			if p.peek() != ')' {
				return nil, fmt.Errorf("missing ')' in %s()", ident)
			}
			p.pos++
			return sCall{name: ident, args: args}, nil
		}
		return sVar{name: ident}, nil
	}
	return nil, fmt.Errorf("unexpected char %q", ch)
}

// CompileShader parses a safe math expression into a fast evaluator.
func CompileShader(raw string) (shaderExpr, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = "sin(dist(x,y)*9 - t*4) * (0.45 + bass)"
	}
	p := &shaderParser{src: raw}
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	p.skipWS()
	if p.pos < len(p.src) {
		return nil, fmt.Errorf("unexpected trailing %q", p.src[p.pos:])
	}
	return expr, nil
}

// Built-in starter shader formulas for the Studio.
var studioShaderPresets = []struct {
	label string
	expr  string
}{
	{label: "Ripple", expr: "sin(dist(x,y)*9 - t*4) * (0.45 + bass)"},
	{label: "Tunnel", expr: "sin(1/(dist(x,y)+0.18)*3 - t*5) * (0.4 + rms)"},
	{label: "Plasma", expr: "(sin(x*5 + t*2) + sin(y*4 - t*1.5) + bar) * 0.45"},
	{label: "EQ Field", expr: "bar - abs(y) + sin(x*8 + t*3) * bass * 0.35"},
	{label: "Wave Halo", expr: "1 - abs(abs(y) - abs(wave)*0.9 - bass*0.25)*4"},
}

func (v *Visualizer) renderCustomShader(cv config.CustomVisConfig, f audio.Frame, w, h int, t Theme) string {
	expr, err := CompileShader(cv.Shader)
	if err != nil {
		return strings.Repeat(" ", max(0, w)) + "\nshader error: " + err.Error()
	}
	ramp := []rune(" .:-=+*#%@")
	if custom := []rune(cv.Glyphs); len(custom) >= 2 {
		ramp = custom
	}
	styles := customGradientStyles(h, cv.Colors, t)

	var midSum float64
	midCount := 0
	var hiSum float64
	hiCount := 0
	for i, b := range f.Bars {
		r := float64(i) / float64(max(1, len(f.Bars)))
		if r >= 0.25 && r <= 0.65 {
			midSum += b
			midCount++
		} else if r > 0.65 {
			hiSum += b
			hiCount++
		}
	}
	midE := 0.0
	if midCount > 0 {
		midE = midSum / float64(midCount)
	}
	hiE := 0.0
	if hiCount > 0 {
		hiE = hiSum / float64(hiCount)
	}

	env := ShaderEnv{
		T:      v.phase * cv.Speed * 2.0,
		Bass:   f.Bass * (0.5 + cv.BeatBoost*0.5),
		Mid:    midE,
		Treble: hiE,
		RMS:    f.RMS,
	}

	density := cv.Density
	if density <= 0 {
		density = 1.0
	}
	lines := make([]string, h)
	for row := 0; row < h; row++ {
		var b strings.Builder
		effRow := row
		if cv.Invert {
			effRow = h - 1 - row
		}
		vNorm := float64(effRow) / float64(max(1, h-1))
		y := (vNorm*2.0 - 1.0) * density
		if cv.Mirror {
			y = math.Abs(y)
		}
		env.V = vNorm
		env.Y = y
		for col := 0; col < w; col++ {
			uNorm := float64(col) / float64(max(1, w-1))
			env.U = uNorm
			env.X = (uNorm*2.0 - 1.0) * density
			env.Bar = 0
			if len(f.Bars) > 0 {
				bi := clampInt(int(uNorm*float64(len(f.Bars)-1)+0.5), 0, len(f.Bars)-1)
				env.Bar = f.Bars[bi]
			}
			env.Wave = 0
			if len(f.Wave) > 0 {
				wi := clampInt(int(uNorm*float64(len(f.Wave)-1)+0.5), 0, len(f.Wave)-1)
				env.Wave = f.Wave[wi]
			}

			val := expr.eval(&env)
			if math.IsNaN(val) || math.IsInf(val, 0) {
				val = 0
			}
			val = clampUnit(val)
			if val <= cv.Threshold {
				b.WriteByte(' ')
				continue
			}
			contrast := cv.Contrast
			if contrast <= 0 {
				contrast = 1.0
			}
			val = clampUnit(math.Pow(val, 1.0/contrast))
			gIdx := clampInt(int(val*float64(len(ramp)-1)+0.5), 0, len(ramp)-1)
			if gIdx == 0 || val < 0.04 {
				b.WriteByte(' ')
				continue
			}
			cIdx := clampInt(int(val*float64(h-1)+0.5), 0, h-1)
			b.WriteString(styles[cIdx].Render(string(ramp[gIdx])))
		}
		lines[row] = b.String()
	}
	return strings.Join(lines, "\n")
}
