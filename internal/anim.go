package internal

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// --- Built-in 5-row Unicode Block Font for ::banner ---

var bannerGlyphs = map[rune][5]string{
	'A': {"▄▀█", "█▀█", "█▀█", "█ █", "▀ ▀"},
	'B': {"█▀▄", "█▄▀", "█▀▄", "█▄▀", "▀▀ "},
	'C': {"▄▀▀", "█  ", "█  ", "█  ", "▀▄▄"},
	'D': {"█▀▄", "█ █", "█ █", "█ █", "▀▀ "},
	'E': {"█▀▀", "█▄ ", "█▀ ", "█▄▄", "▀▀▀"},
	'F': {"█▀▀", "█▄ ", "█▀ ", "█  ", "▀  "},
	'G': {"▄▀▀", "█  ", "█▀█", "█ █", "▀▄▀"},
	'H': {"█ █", "█▄█", "█▀█", "█ █", "▀ ▀"},
	'I': {"▀█▀", " █ ", " █ ", " █ ", "▄█▄"},
	'J': {"  █", "  █", "  █", "█ █", "▀▄▀"},
	'K': {"█ █", "█▄▀", "█▀▄", "█ █", "▀ ▀"},
	'L': {"█  ", "█  ", "█  ", "█▄▄", "▀▀▀"},
	'M': {"█▄ ▄█", "█ █ █", "█   █", "█   █", "▀   ▀"},
	'N': {"█▄ █", "█▀██", "█ ██", "█ ▀█", "▀  ▀"},
	'O': {"▄▀▄", "█ █", "█ █", "█ █", "▀▄▀"},
	'P': {"█▀▄", "█▄▀", "█▀ ", "█  ", "▀  "},
	'Q': {"▄▀▄", "█ █", "█ █", "█▄▀", "▀ ▀▄"},
	'R': {"█▀▄", "█▄▀", "█▀▄", "█ █", "▀ ▀"},
	'S': {"▄▀▀", "▀▄ ", " ▀▄", "▄▄▀", "▀▀ "},
	'T': {"▀█▀", " █ ", " █ ", " █ ", " ▀ "},
	'U': {"█ █", "█ █", "█ █", "█▄█", "▀▀▀"},
	'V': {"█ █", "█ █", "█ █", "▀▄▀", " ▀ "},
	'W': {"█   █", "█   █", "█ █ █", "██▄██", "▀   ▀"},
	'X': {"█ █", "▀▄▀", " █ ", "▄▀▄", "▀ ▀"},
	'Y': {"█ █", "▀▄▀", " █ ", " █ ", " ▀ "},
	'Z': {"▀▀█", " ▄▀", "▄▀ ", "█▄▄", "▀▀▀"},
	'0': {"▄▀▄", "█▄█", "█ █", "█ █", "▀▄▀"},
	'1': {"▄█ ", " █ ", " █ ", " █ ", "▄█▄"},
	'2': {"▀▀▄", " ▄▀", "▄▀ ", "█▄▄", "▀▀▀"},
	'3': {"▀▀▄", " ▄▀", " ▀▄", "▄▄▀", "▀▀ "},
	'4': {"█ █", "█▄█", "▀▀█", "  █", "  ▀"},
	'5': {"█▀▀", "█▄ ", "  █", "▄▄▀", "▀▀ "},
	'6': {"▄▀▀", "█▄ ", "█▀▄", "█▄█", "▀▄▀"},
	'7': {"▀▀█", "  █", " ▄▀", " █ ", " ▀ "},
	'8': {"▄▀▄", "▀▄▀", "▄▀▄", "█ █", "▀▄▀"},
	'9': {"▄▀▄", "█▄█", "▀▀█", "▄▄▀", "▀▀ "},
	' ': {"  ", "  ", "  ", "  ", "  "},
	'-': {"   ", "   ", "▀▀▀", "   ", "   "},
	'_': {"   ", "   ", "   ", "   ", "▀▀▀"},
	'!': {"█", "█", "█", " ", "▀"},
	'.': {" ", " ", " ", " ", "▀"},
	':': {" ", "▀", " ", "▀", " "},
	'/': {"  ▄", " ▄▀", "▄▀ ", "█  ", "▀  "},
	'+': {"   ", " █ ", "▀█▀", " █ ", "   "},
	'?': {"▀▀▄", " ▄▀", " █ ", "   ", " ▀ "},
	'>': {"▀▄ ", " ▀▄", " ▄▀", "▄▀ ", "   "},
	'<': {" ▄▀", "▄▀ ", "▀▄ ", " ▀▄", "   "},
}

// RenderASCIIBannerRows renders text into 5 plain-text Unicode block-art rows.
func RenderASCIIBannerRows(text string) []string {
	upper := strings.ToUpper(strings.TrimSpace(text))
	if upper == "" {
		return nil
	}
	var rows [5]strings.Builder
	for i, r := range upper {
		g, ok := bannerGlyphs[r]
		if !ok {
			g = bannerGlyphs[' ']
		}
		if i > 0 {
			for row := 0; row < 5; row++ {
				rows[row].WriteByte(' ')
			}
		}
		for row := 0; row < 5; row++ {
			rows[row].WriteString(g[row])
		}
	}
	return []string{rows[0].String(), rows[1].String(), rows[2].String(), rows[3].String(), rows[4].String()}
}

// RenderASCIIBanner renders a styled 5-row ASCII art banner, falling back to a bold
// heading if the banner exceeds maxWidth.
func RenderASCIIBanner(text, style string, maxWidth int) string {
	rows := RenderASCIIBannerRows(text)
	if len(rows) == 0 {
		return ""
	}
	bannerW := len([]rune(rows[0]))
	if maxWidth > 0 && bannerW > maxWidth {
		return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Accent)).Render(strings.ToUpper(strings.TrimSpace(text)))
	}

	style = strings.ToLower(strings.TrimSpace(style))
	rowColors := []string{
		currentTheme.Accent,
		currentTheme.Accent,
		currentTheme.Secondary,
		currentTheme.Secondary,
		currentTheme.Success,
	}
	if style == "neon" {
		rowColors = []string{
			currentTheme.Secondary,
			currentTheme.Accent,
			currentTheme.Laser,
			currentTheme.Accent,
			currentTheme.Secondary,
		}
	} else if style == "accent" || style == "" {
		rowColors = []string{
			currentTheme.Accent,
			currentTheme.Accent,
			currentTheme.Accent,
			currentTheme.Accent,
			currentTheme.Accent,
		}
	}

	var styledRows []string
	for i, r := range rows {
		col := rowColors[i%len(rowColors)]
		styledRows = append(styledRows, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(col)).Render(r))
	}
	out := strings.Join(styledRows, "\n")
	if style == "box" {
		return lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(lipgloss.Color(currentTheme.Accent)).
			Padding(0, 2).
			Render(out)
	}
	return out
}

// --- Procedural ASCII Animation Engine ---

// IsValidAnimPreset reports whether preset is a recognized procedural animation name.
func IsValidAnimPreset(preset string) bool {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "matrix", "wave", "bars", "radar", "pulse", "typing", "stars", "starfield", "dna", "fire", "clock", "network", "orbit":
		return true
	default:
		return false
	}
}

// RenderProceduralAnimFrame generates a single frame of a procedural ASCII animation
// deterministically from frameIdx.
func RenderProceduralAnimFrame(preset, text string, width, height, frameIdx int) []string {
	if width <= 0 {
		width = 44
	}
	if height <= 0 {
		height = 7
	}
	if width > 80 {
		width = 80
	}
	if height > 16 {
		height = 16
	}
	if frameIdx < 0 {
		frameIdx = 0
	}

	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "matrix":
		return animMatrix(width, height, frameIdx)
	case "wave":
		return animWave(width, height, frameIdx)
	case "bars":
		return animBars(width, height, frameIdx)
	case "radar":
		return animRadar(width, height, frameIdx)
	case "pulse":
		return animPulse(width, height, frameIdx)
	case "typing":
		return animTyping(text, width, frameIdx)
	case "stars", "starfield":
		return animStars(width, height, frameIdx)
	case "dna":
		return animDNA(width, height, frameIdx)
	case "fire":
		return animFire(width, height, frameIdx)
	case "clock":
		return animClock(frameIdx)
	case "network":
		return animNetwork(width, height, frameIdx)
	case "orbit":
		return animOrbit(width, height, frameIdx)
	default:
		return animWave(width, height, frameIdx)
	}
}

// ProceduralAnimPeriod returns a sensible cycle length for presets that loop cleanly.
func ProceduralAnimPeriod(preset, text string) int {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "typing":
		n := len([]rune(text))
		if n < 1 {
			n = 12
		}
		return n + 8
	case "radar":
		return 16
	case "pulse":
		return 12
	default:
		return 60
	}
}

func animMatrix(w, h, tick int) []string {
	glyphs := []rune("01アイウエオカキクケコサシスセソ@#%&*+")
	lines := make([]string, h)
	for y := 0; y < h; y++ {
		var row strings.Builder
		for x := 0; x < w; x++ {
			if x%2 == 1 {
				row.WriteByte(' ')
				continue
			}
			colSeed := (x*7 + 13) % 19
			speed := 1 + (x % 2)
			head := (tick*speed + colSeed) % (h + 5)
			dist := head - y
			if dist == 0 {
				ch := glyphs[(x*3+y+tick)%len(glyphs)]
				row.WriteRune(ch)
			} else if dist > 0 && dist <= 3 {
				ch := glyphs[(x*5+y*2+tick)%len(glyphs)]
				row.WriteRune(ch)
			} else if dist == 4 {
				row.WriteByte('.')
			} else {
				row.WriteByte(' ')
			}
		}
		lines[y] = row.String()
	}
	return lines
}

func animWave(w, h, tick int) []string {
	lines := make([]string, h)
	grid := make([][]rune, h)
	for y := 0; y < h; y++ {
		grid[y] = make([]rune, w)
		for x := 0; x < w; x++ {
			grid[y][x] = ' '
		}
	}
	phase := float64(tick) * 0.35
	mid := float64(h-1) / 2.0
	amp := math.Max(1.0, mid-0.5)
	for x := 0; x < w; x++ {
		y1 := int(math.Round(mid + amp*math.Sin(float64(x)*0.22+phase)))
		y2 := int(math.Round(mid + (amp*0.6)*math.Cos(float64(x)*0.18-phase*0.8)))
		if y2 >= 0 && y2 < h {
			grid[y2][x] = '·'
		}
		if y1 >= 0 && y1 < h {
			if x%3 == 0 {
				grid[y1][x] = '≈'
			} else {
				grid[y1][x] = '~'
			}
		}
	}
	for y := 0; y < h; y++ {
		lines[y] = string(grid[y])
	}
	return lines
}

func animBars(w, h, tick int) []string {
	if h < 3 {
		h = 3
	}
	bars := w / 3
	if bars < 4 {
		bars = 4
	}
	if bars > 18 {
		bars = 18
	}
	levels := make([]int, bars)
	for i := 0; i < bars; i++ {
		val := 0.5 + 0.48*math.Sin(float64(tick)*0.45+float64(i)*0.75)
		lvl := int(math.Round(val * float64(h)))
		if lvl < 1 {
			lvl = 1
		}
		if lvl > h {
			lvl = h
		}
		levels[i] = lvl
	}
	lines := make([]string, h)
	for row := 0; row < h; row++ {
		threshold := h - row
		var sb strings.Builder
		for i, lvl := range levels {
			if i > 0 {
				sb.WriteByte(' ')
			}
			if lvl > threshold {
				sb.WriteString("██")
			} else if lvl == threshold {
				sb.WriteString("▆▆")
			} else {
				sb.WriteString("  ")
			}
		}
		lines[row] = sb.String()
	}
	return lines
}

func animRadar(w, h, tick int) []string {
	if h < 5 {
		h = 5
	}
	if w < 15 {
		w = 15
	}
	cx := float64(w) / 2.0
	cy := float64(h) / 2.0
	ry := math.Max(2.0, cy-0.5)
	rx := ry * 2.0

	angle := float64(tick%16) * (2.0 * math.Pi / 16.0)
	sx := math.Cos(angle)
	sy := math.Sin(angle)

	lines := make([]string, h)
	for y := 0; y < h; y++ {
		var sb strings.Builder
		for x := 0; x < w; x++ {
			dx := (float64(x) - cx) / rx
			dy := (float64(y) - cy) / ry
			r := math.Sqrt(dx*dx + dy*dy)
			if math.Abs(r-1.0) < 0.16 {
				sb.WriteByte('·')
			} else if r < 0.15 {
				sb.WriteByte('+')
			} else if r < 0.95 {
				// Dot product with sweep vector
				dot := (dx*sx + dy*sy) / math.Max(r, 0.001)
				if dot > 0.94 {
					sb.WriteByte('*')
				} else if (x == int(cx+rx*0.45) && y == int(cy-ry*0.3)) || (x == int(cx-rx*0.35) && y == int(cy+ry*0.4)) {
					if tick%4 < 2 {
						sb.WriteRune('◉')
					} else {
						sb.WriteByte('o')
					}
				} else {
					sb.WriteByte(' ')
				}
			} else {
				sb.WriteByte(' ')
			}
		}
		lines[y] = sb.String()
	}
	return lines
}

func animPulse(w, h, tick int) []string {
	cx := float64(w) / 2.0
	cy := float64(h) / 2.0
	maxR := math.Min(cx/2.0, cy)
	if maxR < 1.5 {
		maxR = 1.5
	}
	ring := math.Mod(float64(tick)*0.55, maxR+1.5)
	ring2 := math.Mod(float64(tick)*0.55+(maxR+1.5)/2.0, maxR+1.5)

	lines := make([]string, h)
	for y := 0; y < h; y++ {
		var sb strings.Builder
		for x := 0; x < w; x++ {
			dx := (float64(x) - cx) / 2.0
			dy := float64(y) - cy
			d := math.Sqrt(dx*dx + dy*dy)
			if d < 0.6 {
				sb.WriteRune('◉')
			} else if math.Abs(d-ring) < 0.45 {
				sb.WriteRune('◎')
			} else if math.Abs(d-ring2) < 0.45 {
				sb.WriteRune('○')
			} else {
				sb.WriteByte(' ')
			}
		}
		lines[y] = sb.String()
	}
	return lines
}

func animTyping(text string, width, tick int) []string {
	if strings.TrimSpace(text) == "" {
		text = "Initializing Termdeck Engine... Ready!"
	}
	runes := []rune(text)
	total := len(runes)
	period := total + 8
	pos := tick % period
	if pos > total {
		pos = total
	}
	cursor := "▌"
	if pos == total && (tick%2 == 1) {
		cursor = " "
	}
	shown := string(runes[:pos]) + cursor
	if width > 4 && len([]rune(shown)) > width {
		// Wrap nicely
		var lines []string
		r := []rune(shown)
		for len(r) > 0 {
			n := width
			if n > len(r) {
				n = len(r)
			}
			lines = append(lines, string(r[:n]))
			r = r[n:]
		}
		return lines
	}
	return []string{"$ " + shown}
}

func animStars(w, h, tick int) []string {
	lines := make([]string, h)
	grid := make([][]rune, h)
	for y := 0; y < h; y++ {
		grid[y] = make([]rune, w)
		for x := 0; x < w; x++ {
			grid[y][x] = ' '
		}
	}
	starChars := []rune{'·', '+', '*', '✦'}
	for i := 0; i < (w*h)/10+6; i++ {
		speed := 1 + (i % 3)
		y := (i*7 + 3) % h
		x := (i*13 + tick*speed) % w
		ch := starChars[i%len(starChars)]
		grid[y][x] = ch
	}
	for y := 0; y < h; y++ {
		lines[y] = string(grid[y])
	}
	return lines
}

func animDNA(w, h, tick int) []string {
	lines := make([]string, h)
	mid := w / 2
	amp := float64(w) / 4.5
	if amp > 12 {
		amp = 12
	}
	if amp < 3 {
		amp = 3
	}
	for y := 0; y < h; y++ {
		row := make([]rune, w)
		for x := 0; x < w; x++ {
			row[x] = ' '
		}
		angle := float64(y)*0.75 + float64(tick)*0.4
		x1 := mid + int(math.Round(amp*math.Sin(angle)))
		x2 := mid - int(math.Round(amp*math.Sin(angle)))
		lo, hi := x1, x2
		if lo > hi {
			lo, hi = hi, lo
		}
		if lo < 0 {
			lo = 0
		}
		if hi >= w {
			hi = w - 1
		}
		for x := lo + 1; x < hi; x++ {
			if (y+tick)%2 == 0 {
				row[x] = '═'
			} else {
				row[x] = '─'
			}
		}
		if x1 >= 0 && x1 < w {
			row[x1] = '●'
		}
		if x2 >= 0 && x2 < w {
			row[x2] = '○'
		}
		lines[y] = string(row)
	}
	return lines
}

func animFire(w, h, tick int) []string {
	shades := []rune{' ', '░', '▒', '▓', '█'}
	lines := make([]string, h)
	for y := 0; y < h; y++ {
		var sb strings.Builder
		heatBase := float64(y+1) / float64(h)
		for x := 0; x < w; x++ {
			flicker := 0.25 * math.Sin(float64(x)*0.6+float64(tick)*0.8) * math.Cos(float64(y)*0.9-float64(tick)*0.5)
			val := heatBase + flicker - 0.15
			idx := int(math.Round(val * float64(len(shades)-1)))
			if idx < 0 {
				idx = 0
			}
			if idx >= len(shades) {
				idx = len(shades) - 1
			}
			sb.WriteRune(shades[idx])
		}
		lines[y] = sb.String()
	}
	return lines
}

func animClock(tick int) []string {
	secs := tick % 86400
	hh := (secs / 3600) % 24
	mm := (secs / 60) % 60
	ss := secs % 60
	sep := ":"
	if tick%2 == 1 {
		sep = " "
	}
	str := fmt.Sprintf("%02d%s%02d%s%02d", hh, sep, mm, sep, ss)
	rows := RenderASCIIBannerRows(str)
	if len(rows) == 0 {
		return []string{str}
	}
	return rows
}

func animNetwork(w, h, tick int) []string {
	if h < 5 {
		h = 5
	}
	if w < 28 {
		w = 28
	}
	lines := make([]string, h)
	midY := h / 2
	n1 := 2
	n2 := w / 2
	n3 := w - 3
	pkt1 := n1 + 2 + (tick % (n2 - n1 - 3))
	pkt2 := n2 + 2 + ((tick + 3) % (n3 - n2 - 3))

	for y := 0; y < h; y++ {
		row := make([]rune, w)
		for x := 0; x < w; x++ {
			row[x] = ' '
		}
		if y == midY {
			for x := n1 + 1; x < n3; x++ {
				row[x] = '─'
			}
			row[n1] = '◉'
			row[n2] = '◈'
			row[n3] = '◉'
			if pkt1 > n1 && pkt1 < n2 {
				row[pkt1] = '▶'
			}
			if pkt2 > n2 && pkt2 < n3 {
				row[pkt2] = '▶'
			}
		} else if y == midY-1 && w >= 28 {
			copy(row[n1:], []rune("INGEST"))
			if n2-2 >= 0 {
				copy(row[n2-2:], []rune("ROUTER"))
			}
			if n3-3 >= 0 {
				copy(row[n3-3:], []rune("EDGE"))
			}
		}
		lines[y] = string(row)
	}
	return lines
}

func animOrbit(w, h, tick int) []string {
	cx := float64(w) / 2.0
	cy := float64(h) / 2.0
	rx := math.Max(4.0, cx*0.65)
	ry := math.Max(1.5, cy*0.75)

	grid := make([][]rune, h)
	for y := 0; y < h; y++ {
		grid[y] = make([]rune, w)
		for x := 0; x < w; x++ {
			grid[y][x] = ' '
		}
	}
	for a := 0; a < 36; a++ {
		th := float64(a) * (2.0 * math.Pi / 36.0)
		ox := int(math.Round(cx + rx*math.Cos(th)))
		oy := int(math.Round(cy + ry*math.Sin(th)))
		if oy >= 0 && oy < h && ox >= 0 && ox < w {
			grid[oy][ox] = '·'
		}
	}
	grid[int(cy)][int(cx)] = '☀'
	for i, speed := range []float64{0.35, -0.25} {
		scale := 1.0 - float64(i)*0.4
		th := float64(tick)*speed + float64(i)*2.1
		px := int(math.Round(cx + rx*scale*math.Cos(th)))
		py := int(math.Round(cy + ry*scale*math.Sin(th)))
		if py >= 0 && py < h && px >= 0 && px < w {
			if i == 0 {
				grid[py][px] = '●'
			} else {
				grid[py][px] = '◉'
			}
		}
	}
	lines := make([]string, h)
	for y := 0; y < h; y++ {
		lines[y] = string(grid[y])
	}
	return lines
}
