package internal

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// --- Data Visualization Widgets: Gauge, Chart, Sparkline ---

// ParseGaugeSpec parses "Label | 78%" or "Label 78/100" or "78%".
func ParseGaugeSpec(raw string) (label string, pct float64, detail string) {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "|"); idx != -1 {
		label = strings.TrimSpace(s[:idx])
		s = strings.TrimSpace(s[idx+1:])
	}
	fields := strings.Fields(s)
	if len(fields) > 0 {
		last := fields[len(fields)-1]
		if label == "" && len(fields) > 1 {
			label = strings.Join(fields[:len(fields)-1], " ")
		}
		if strings.HasSuffix(last, "%") {
			if v, err := strconv.ParseFloat(strings.TrimSuffix(last, "%"), 64); err == nil {
				pct = clampFloat(v, 0, 100)
				detail = fmt.Sprintf("%.0f%%", pct)
				return
			}
		}
		if slash := strings.Index(last, "/"); slash != -1 {
			num, err1 := strconv.ParseFloat(last[:slash], 64)
			den, err2 := strconv.ParseFloat(last[slash+1:], 64)
			if err1 == nil && err2 == nil && den > 0 {
				pct = clampFloat((num/den)*100.0, 0, 100)
				detail = fmt.Sprintf("%s (%.0f%%)", last, pct)
				return
			}
		}
		if v, err := strconv.ParseFloat(last, 64); err == nil {
			pct = clampFloat(v, 0, 100)
			detail = fmt.Sprintf("%.0f%%", pct)
			return
		}
	}
	if label == "" {
		label = s
	}
	return label, 0, "0%"
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// RenderGaugeBlock renders a threshold-colored progress gauge bar.
func RenderGaugeBlock(raw string, maxW int) string {
	label, pct, detail := ParseGaugeSpec(raw)
	barW := maxW - 28
	if barW > 36 {
		barW = 36
	}
	if barW < 12 {
		barW = 12
	}
	filled := int(math.Round((pct / 100.0) * float64(barW)))
	if filled > barW {
		filled = barW
	}
	if filled < 0 {
		filled = 0
	}
	col := currentTheme.Success
	if pct >= 85 {
		col = currentTheme.Laser
	} else if pct >= 60 {
		col = currentTheme.Warning
	}
	filledStr := lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render(strings.Repeat("█", filled))
	emptyStr := lipgloss.NewStyle().Foreground(lipgloss.Color(currentTheme.DimTrack)).Render(strings.Repeat("░", barW-filled))
	lblStr := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Accent)).Render(label)
	detStr := lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render(detail)
	if label != "" {
		return fmt.Sprintf("%-18s [%s%s] %s", lblStr, filledStr, emptyStr, detStr)
	}
	return fmt.Sprintf("[%s%s] %s", filledStr, emptyStr, detStr)
}

// ChartItem represents one bar in a ::chart directive.
type ChartItem struct {
	Label string
	Value float64
}

// ParseChartSpec parses "Title | A:42 | B:88 | C:15".
func ParseChartSpec(raw string) (title string, items []ChartItem) {
	parts := strings.Split(raw, "|")
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		if colon := strings.LastIndex(t, ":"); colon != -1 {
			lbl := strings.TrimSpace(t[:colon])
			valStr := strings.TrimSpace(strings.TrimSuffix(t[colon+1:], "%"))
			if v, err := strconv.ParseFloat(valStr, 64); err == nil {
				items = append(items, ChartItem{Label: lbl, Value: v})
				continue
			}
		}
		if title == "" && len(items) == 0 {
			title = t
		}
	}
	return title, items
}

// RenderChartBlock renders a horizontal Unicode bar chart.
func RenderChartBlock(raw string, maxW int) string {
	title, items := ParseChartSpec(raw)
	if len(items) == 0 {
		return dimStyle.Render("(empty chart)")
	}
	maxVal := 0.0
	maxLbl := 0
	for _, it := range items {
		if it.Value > maxVal {
			maxVal = it.Value
		}
		if n := len([]rune(it.Label)); n > maxLbl {
			maxLbl = n
		}
	}
	if maxVal <= 0 {
		maxVal = 1
	}
	if maxLbl > 20 {
		maxLbl = 20
	}
	barMaxW := maxW - maxLbl - 18
	if barMaxW > 38 {
		barMaxW = 38
	}
	if barMaxW < 10 {
		barMaxW = 10
	}

	colors := []string{currentTheme.Accent, currentTheme.Secondary, currentTheme.Success, currentTheme.Warning}
	var rows []string
	if title != "" {
		rows = append(rows, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Accent)).Render("📊 "+title))
	}
	for i, it := range items {
		lbl := it.Label
		if len([]rune(lbl)) > maxLbl {
			lbl = string([]rune(lbl)[:maxLbl])
		}
		barLen := int(math.Round((it.Value / maxVal) * float64(barMaxW)))
		if barLen < 1 && it.Value > 0 {
			barLen = 1
		}
		col := colors[i%len(colors)]
		bar := lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Render(strings.Repeat("▇", barLen))
		valStr := fmt.Sprintf("%.0f", it.Value)
		if it.Value != math.Trunc(it.Value) {
			valStr = fmt.Sprintf("%.1f", it.Value)
		}
		rows = append(rows, fmt.Sprintf("  %-*s │ %s %s", maxLbl, lbl, bar, dimStyle.Render(valStr)))
	}
	boxW := maxW - 4
	if boxW > 76 {
		boxW = 76
	}
	if boxW < 30 {
		boxW = 30
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(currentTheme.Muted)).
		Width(boxW).
		Padding(0, 1).
		Render(strings.Join(rows, "\n"))
}

// RenderSparklineBlock renders "Label | 12 18 15 42 38 22 65" using Unicode spark blocks.
func RenderSparklineBlock(raw string, maxW int) string {
	s := strings.TrimSpace(raw)
	label := ""
	if idx := strings.Index(s, "|"); idx != -1 {
		label = strings.TrimSpace(s[:idx])
		s = strings.TrimSpace(s[idx+1:])
	}
	var vals []float64
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t'
	}) {
		if v, err := strconv.ParseFloat(f, 64); err == nil {
			vals = append(vals, v)
		}
	}
	if len(vals) == 0 {
		return dimStyle.Render("(empty sparkline)")
	}
	minV, maxV, sum := vals[0], vals[0], 0.0
	for _, v := range vals {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
		sum += v
	}
	sparks := []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
	var sb strings.Builder
	span := maxV - minV
	for _, v := range vals {
		idx := 3
		if span > 0 {
			idx = int(math.Round(((v - minV) / span) * float64(len(sparks)-1)))
		}
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sparks) {
			idx = len(sparks) - 1
		}
		sb.WriteRune(sparks[idx])
	}
	sparkStyled := lipgloss.NewStyle().Foreground(lipgloss.Color(currentTheme.Secondary)).Bold(true).Render(sb.String())
	avg := sum / float64(len(vals))
	stats := dimStyle.Render(fmt.Sprintf("min %.0f · avg %.1f · max %.0f", minV, avg, maxV))
	if label != "" {
		lblStyled := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Accent)).Render(label)
		return fmt.Sprintf("%s  %s  %s", lblStyled, sparkStyled, stats)
	}
	return fmt.Sprintf("%s  %s", sparkStyled, stats)
}

// --- Interactive Poll / Quiz ---

// PollOption represents one choice in a ::poll or ::quiz block.
type PollOption struct {
	Label   string
	Correct bool
}

// ParsePollOptions parses lines like "- tmux" or "* O(V + E)" into PollOptions.
func ParsePollOptions(lines []string) []PollOption {
	var opts []PollOption
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		correct := false
		if strings.HasPrefix(t, "* ") {
			correct = true
			t = strings.TrimSpace(t[2:])
		} else if strings.HasPrefix(t, "- ") {
			t = strings.TrimSpace(t[2:])
		}
		if t != "" {
			opts = append(opts, PollOption{Label: t, Correct: correct})
		}
	}
	return opts
}

// RenderPollBlock renders an interactive ::poll or ::quiz card.
func RenderPollBlock(blk Block, votes []int, selected int, maxW int) string {
	opts := ParsePollOptions(blk.Lines)
	if len(opts) == 0 {
		return ""
	}
	isQuiz := blk.Kind == BlockQuiz
	totalVotes := 0
	for _, v := range votes {
		totalVotes += v
	}

	boxW := maxW - 6
	if boxW > 74 {
		boxW = 74
	}
	if boxW < 34 {
		boxW = 34
	}

	var rows []string
	icon := "📊 POLL: "
	if isQuiz {
		icon = "🧠 QUIZ: "
	}
	rows = append(rows, lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Accent)).Render(icon+blk.Text))
	rows = append(rows, "")

	barMax := 18
	for i, opt := range opts {
		keyStr := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Secondary)).Render(fmt.Sprintf("[%d]", i+1))
		if isQuiz {
			status := ""
			lblStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
			if selected == i {
				if opt.Correct {
					status = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Success)).Render(" ✔ Correct!")
					lblStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Success))
				} else {
					status = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Laser)).Render(" ✘ Try again")
					lblStyle = lipgloss.NewStyle().Foreground(lipgloss.Color(currentTheme.Laser))
				}
			}
			rows = append(rows, fmt.Sprintf("  %s %s%s", keyStr, lblStyle.Render(opt.Label), status))
		} else {
			v := 0
			if i < len(votes) {
				v = votes[i]
			}
			pct := 0.0
			if totalVotes > 0 {
				pct = (float64(v) / float64(totalVotes)) * 100.0
			}
			filled := int(math.Round((pct / 100.0) * float64(barMax)))
			if filled > barMax {
				filled = barMax
			}
			bar := lipgloss.NewStyle().Foreground(lipgloss.Color(currentTheme.Success)).Render(strings.Repeat("█", filled)) +
				lipgloss.NewStyle().Foreground(lipgloss.Color(currentTheme.DimTrack)).Render(strings.Repeat("░", barMax-filled))
			rows = append(rows, fmt.Sprintf("  %s %-20s %s %3.0f%% (%d)", keyStr, opt.Label, bar, pct, v))
		}
	}

	rows = append(rows, "")
	hint := "Press 1-9 to vote · 0 to reset"
	if isQuiz {
		hint = "Press 1-9 to answer · 0 to reset"
	}
	rows = append(rows, dimStyle.Render("  "+hint))

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(currentTheme.Secondary)).
		Width(boxW).
		Padding(0, 1).
		Render(strings.Join(rows, "\n"))
}

// --- Slide Transitions ---

const TransitionTotalFrames = 5

// ApplySlideTransition applies a fast multi-frame terminal transition effect
// to an already-rendered slide view. frame=0 means transition is complete.
func ApplySlideTransition(rendered string, mode string, frame int, width int) string {
	if frame <= 0 || mode == "" || mode == "none" {
		return rendered
	}
	progress := float64(TransitionTotalFrames-frame+1) / float64(TransitionTotalFrames)
	if progress < 0.1 {
		progress = 0.1
	}
	if progress >= 1.0 {
		return rendered
	}

	lines := strings.Split(rendered, "\n")
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "wipe", "wipe-down":
		keep := int(math.Ceil(float64(len(lines)) * progress))
		for i := keep; i < len(lines); i++ {
			lines[i] = ""
		}
		return strings.Join(lines, "\n")
	case "slide-left", "slide":
		// Shift lines in from the right using leading spaces
		offset := int(math.Round(float64(width/3) * (1.0 - progress)))
		if offset > 0 {
			pad := strings.Repeat(" ", offset)
			for i, l := range lines {
				if strings.TrimSpace(l) != "" {
					lines[i] = pad + l
				}
			}
		}
		return strings.Join(lines, "\n")
	case "dissolve", "fade":
		// Show every Nth line or reveal progressively from center outward
		mid := len(lines) / 2
		radius := int(math.Ceil(float64(len(lines)) * progress / 2.0))
		for i := range lines {
			if i < mid-radius || i > mid+radius {
				lines[i] = ""
			}
		}
		return strings.Join(lines, "\n")
	default:
		return rendered
	}
}

// --- Modern Customization Widgets: Badges, KPIs, Timeline, Template Bars ---

// RenderBadgeBlock renders "Go 1.25 | Zero-Deps | <0.2ms" as styled pill badges.
func RenderBadgeBlock(raw string, maxW int) string {
	parts := strings.Split(raw, "|")
	colors := []string{currentTheme.Accent, currentTheme.Secondary, currentTheme.Success, currentTheme.Warning}
	var pills []string
	idx := 0
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		col := colors[idx%len(colors)]
		pill := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(col)).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(col)).
			Padding(0, 1).
			Render(t)
		pills = append(pills, pill)
		idx++
	}
	if len(pills) == 0 {
		return ""
	}
	return lipgloss.JoinHorizontal(lipgloss.Center, pills...)
}

// RenderKPIBlock renders "Latency: 0.25ms | Coverage: 90% | Tests: 185+" as side-by-side stat cards.
func RenderKPIBlock(raw string, maxW int) string {
	parts := strings.Split(raw, "|")
	colors := []string{currentTheme.Accent, currentTheme.Secondary, currentTheme.Success, currentTheme.Warning}
	var cards []string
	for i, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		label, val := t, ""
		if colon := strings.Index(t, ":"); colon != -1 {
			label = strings.TrimSpace(t[:colon])
			val = strings.TrimSpace(t[colon+1:])
		}
		col := colors[i%len(colors)]
		valRendered := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(col)).Render(val)
		lblRendered := dimStyle.Render(label)
		body := lblRendered
		if val != "" {
			body = valRendered + "\n" + lblRendered
		}
		card := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(col)).
			Padding(0, 2).
			Align(lipgloss.Center).
			Render(body)
		cards = append(cards, card)
	}
	if len(cards) == 0 {
		return ""
	}
	joined := lipgloss.JoinHorizontal(lipgloss.Top, cards...)
	if maxW > 0 && lipgloss.Width(joined) > maxW {
		return lipgloss.JoinVertical(lipgloss.Left, cards...)
	}
	return joined
}

// RenderTimelineBlock renders "- v0.1 | Core Engine" items as a connected vertical timeline.
func RenderTimelineBlock(lines []string, maxW int) string {
	if len(lines) == 0 {
		return ""
	}
	var rows []string
	for i, raw := range lines {
		t := strings.TrimSpace(raw)
		t = strings.TrimPrefix(t, "- ")
		t = strings.TrimPrefix(t, "* ")
		if t == "" {
			continue
		}
		marker := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Accent)).Render("●")
		if i == len(lines)-1 {
			marker = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Success)).Render("◆")
		}
		if idx := strings.Index(t, "|"); idx != -1 {
			tag := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Secondary)).Render(strings.TrimSpace(t[:idx]))
			desc := lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Render(strings.TrimSpace(t[idx+1:]))
			rows = append(rows, fmt.Sprintf("  %s  %s  %s", marker, tag, desc))
		} else {
			rows = append(rows, fmt.Sprintf("  %s  %s", marker, t))
		}
		if i < len(lines)-1 {
			rows = append(rows, lipgloss.NewStyle().Foreground(lipgloss.Color(currentTheme.Muted)).Render("  │"))
		}
	}
	return strings.Join(rows, "\n")
}

// FormatTemplateBar expands placeholders like {title}, {author}, {slide}, {total}, {pct}, {theme}, {timer}, {track}, {route}.
func FormatTemplateBar(tmpl string, d Deck, e Editor) string {
	if strings.TrimSpace(tmpl) == "" {
		return ""
	}
	title := d.Meta["title"]
	if title == "" && len(d.Slides) > 0 {
		title = d.Slides[0].Title()
	}
	author := d.Meta["author"]
	total := len(d.Slides)
	cur := e.SlideIdx + 1
	pct := 0
	if total > 0 {
		pct = (cur * 100) / total
	}
	theme := e.Theme
	if theme == "" {
		theme = d.Theme
	}
	timer := "00:00"
	if !e.TimerStart.IsZero() {
		sec := int(time.Since(e.TimerStart).Seconds())
		if sec < 0 {
			sec = 0
		}
		timer = fmt.Sprintf("%02d:%02d", sec/60, sec%60)
	}
	replacer := strings.NewReplacer(
		"{title}", title,
		"{author}", author,
		"{slide}", strconv.Itoa(cur),
		"{total}", strconv.Itoa(total),
		"{pct}", fmt.Sprintf("%d%%", pct),
		"{theme}", theme,
		"{timer}", timer,
		"{track}", e.ActiveTrack,
		"{route}", e.ActiveRoute,
	)
	return replacer.Replace(tmpl)
}
