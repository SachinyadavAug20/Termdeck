package internal

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// --- Styles ---

var (
	boldStyle      = lipgloss.NewStyle().Bold(true)
	italicStyle    = lipgloss.NewStyle().Italic(true)
	codeBlockStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(0, 1)
	imageStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Italic(true)
	dimStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	dimBoldStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Bold(true)
	cursorStyle    = lipgloss.NewStyle().Background(lipgloss.Color("240")).Foreground(lipgloss.Color("0"))
	editStyle      = lipgloss.NewStyle().Background(lipgloss.Color("22")).Foreground(lipgloss.Color("252")).Padding(0, 1)
	messageStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Italic(true)
	notesBoxStyle  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Foreground(lipgloss.Color("252")).Padding(0, 1)

	h2Style = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF"))
	h3Style = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#D8D8D8"))
	h4Style = lipgloss.NewStyle().Foreground(lipgloss.Color("#B0B0B0"))
	h5Style = lipgloss.NewStyle().Foreground(lipgloss.Color("#888888"))
	h6Style = lipgloss.NewStyle().Foreground(lipgloss.Color("#606060"))

	reCodeSpan = regexp.MustCompile("`" + `([^` + "`" + `]+)` + "`")
	reBold     = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reItalic   = regexp.MustCompile(`\*([^*]+)\*`)
)

// --- Inline styling ---

// terminalHyperlink wraps label in an OSC 8 hyperlink sequence so terminals
// supporting the spec make it directly clickable.
func terminalHyperlink(url, label string) string {
	url = strings.TrimSpace(url)
	if url == "" {
		return label
	}
	// Strip control characters that could break the OSC sequence.
	url = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, url)
	if url == "" {
		return label
	}
	return "\x1b]8;;" + url + "\x07" + label + "\x1b]8;;\x07"
}

func linkLabelStyle() lipgloss.Style {
	accent := currentTheme.Accent
	if accent == "" {
		accent = "6"
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(accent)).Bold(true).Underline(true)
}

func renderLink(url, label string) string {
	url = strings.TrimSpace(url)
	label = strings.TrimSpace(label)
	if label == "" {
		label = url
	}
	return terminalHyperlink(url, linkLabelStyle().Render(label))
}

// applyBoldItalic applies bold and italic markdown styles to plain segments.
func applyBoldItalic(text string) string {
	result := reBold.ReplaceAllStringFunc(text, func(m string) string {
		return boldStyle.Render(m[2 : len(m)-2])
	})
	return reItalic.ReplaceAllStringFunc(result, func(m string) string {
		return italicStyle.Render(m[1 : len(m)-1])
	})
}

func trimTrailingURLPunct(u string) string {
	return strings.TrimRight(u, ".,;:!?")
}

func inlineStyle(text string) string {
	// 1. Extract code spans first so their contents are never treated as links/markup.
	matches := reCodeSpan.FindAllStringIndex(text, -1)
	styledSpans := make([]string, len(matches))
	work := text
	if len(matches) > 0 {
		var cb strings.Builder
		lastIdx := 0
		for i, m := range matches {
			cb.WriteString(text[lastIdx:m[0]])
			inner := text[m[0]+1 : m[1]-1]
			styledSpans[i] = currentTheme.CodeSpanStyle.Render(inner)
			fmt.Fprintf(&cb, "\x00CODE%d\x00", i)
			lastIdx = m[1]
		}
		cb.WriteString(text[lastIdx:])
		work = cb.String()
	}

	// 2. Replace markdown links and bare URLs with placeholders so bold/italic
	// regexes cannot mangle the OSC 8 escape sequences.
	var linkSpans []string
	linkPlaceholder := func(url, label string) string {
		idx := len(linkSpans)
		if label == "" {
			label = url
		}
		// Allow inline code placeholders inside the label.
		linkSpans = append(linkSpans, renderLink(url, applyBoldItalic(label)))
		return fmt.Sprintf("\x00LINK%d\x00", idx)
	}

	work = reInlineLink.ReplaceAllStringFunc(work, func(m string) string {
		sub := reInlineLink.FindStringSubmatch(m)
		if len(sub) != 3 {
			return m
		}
		return linkPlaceholder(sub[2], sub[1])
	})
	work = reBareURL.ReplaceAllStringFunc(work, func(m string) string {
		url := trimTrailingURLPunct(m)
		trailing := m[len(url):]
		return linkPlaceholder(url, "") + trailing
	})

	// 3. Apply emphasis to remaining text.
	work = applyBoldItalic(work)

	// 4. Restore link placeholders, then code placeholders.
	for i, styled := range linkSpans {
		ph := fmt.Sprintf("\x00LINK%d\x00", i)
		work = strings.Replace(work, ph, styled, 1)
	}
	for i, styled := range styledSpans {
		ph := fmt.Sprintf("\x00CODE%d\x00", i)
		work = strings.Replace(work, ph, styled, 1)
	}

	return work
}

// --- Heading rendering ---

func renderHeading(text string, level int) string {
	switch level {
	case 1:
		return currentTheme.H1Style.Render(text)
	case 2:
		return h2Style.Render(text)
	case 3:
		return h3Style.Render(text)
	case 4:
		return h4Style.Render(text)
	case 5:
		return h5Style.Render(text)
	default:
		return h6Style.Render(text)
	}
}

// --- Syntax highlighting ---

var simpleKeywords = map[string]bool{
	// Go
	"func": true, "return": true, "if": true, "else": true, "for": true,
	"range": true, "var": true, "const": true, "type": true, "struct": true,
	"package": true, "import": true, "defer": true, "go": true, "chan": true,
	"select": true, "case": true, "switch": true, "default": true, "break": true,
	"continue": true, "true": true, "false": true, "nil": true, "interface": true,
	"map": true, "make": true, "new": true, "panic": true, "recover": true, "iota": true,
	"any": true,

	// Python
	"def": true, "class": true, "from": true, "as": true,
	"print": true, "self": true, "None": true, "True": true, "False": true,
	"with": true, "try": true, "except": true, "finally": true, "raise": true,
	"yield": true, "lambda": true, "pass": true, "del": true, "global": true,
	"nonlocal": true, "assert": true, "is": true, "in": true, "not": true,
	"and": true, "or": true, "elif": true, "while": true,

	// JavaScript / TypeScript
	"let": true, "function": true, "async": true, "await": true, "export": true,
	"null": true, "undefined": true, "typeof": true, "instanceof": true, "throw": true,
	"catch": true, "enum": true, "implements": true, "extends": true,

	// Rust
	"fn": true, "mut": true, "impl": true, "trait": true, "match": true,
	"pub": true, "use": true, "mod": true, "loop": true, "where": true,
	"crate": true, "ref": true, "move": true, "dyn": true,

	// Shell / Bash
	"echo": true, "then": true, "fi": true, "do": true, "done": true,
	"esac": true, "exit": true, "local": true,

	// SQL
	"SELECT": true, "FROM": true, "WHERE": true, "INSERT": true, "INTO": true,
	"UPDATE": true, "DELETE": true, "JOIN": true, "LEFT": true, "RIGHT": true,
	"INNER": true, "OUTER": true, "GROUP": true, "BY": true, "ORDER": true,
	"HAVING": true, "LIMIT": true, "OFFSET": true, "CREATE": true, "TABLE": true,
	"DROP": true, "ALTER": true,
}

func highlightLine(line string) string {
	var result strings.Builder
	i := 0
	for i < len(line) {
		ch := line[i]

		if ch == '#' || (ch == '/' && i+1 < len(line) && line[i+1] == '/') {
			result.WriteString(currentTheme.SyntaxComment.Render(line[i:]))
			return result.String()
		}
		if ch == '-' && i+1 < len(line) && line[i+1] == '-' {
			result.WriteString(currentTheme.SyntaxComment.Render(line[i:]))
			return result.String()
		}

		if ch == '"' || ch == '\'' || ch == '`' {
			quote := ch
			j := i + 1
			for j < len(line) && line[j] != quote {
				if line[j] == '\\' {
					j++
				}
				j++
			}
			if j < len(line) {
				j++
			}
			result.WriteString(currentTheme.SyntaxString.Render(line[i:j]))
			i = j
			continue
		}

		if ch >= '0' && ch <= '9' {
			j := i
			for j < len(line) && ((line[j] >= '0' && line[j] <= '9') || line[j] == '.') {
				j++
			}
			result.WriteString(currentTheme.SyntaxNumber.Render(line[i:j]))
			i = j
			continue
		}

		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' {
			j := i
			for j < len(line) && ((line[j] >= 'a' && line[j] <= 'z') || (line[j] >= 'A' && line[j] <= 'Z') || (line[j] >= '0' && line[j] <= '9') || line[j] == '_') {
				j++
			}
			word := line[i:j]
			if simpleKeywords[word] {
				result.WriteString(currentTheme.SyntaxKeyword.Render(word))
			} else if len(word) > 0 && word[0] >= 'A' && word[0] <= 'Z' {
				result.WriteString(currentTheme.SyntaxType.Render(word))
			} else {
				result.WriteString(currentTheme.SyntaxPlain.Render(word))
			}
			i = j
			continue
		}

		result.WriteString(currentTheme.SyntaxPlain.Render(string(ch)))
		i++
	}

	return result.String()
}

func highlightCode(lines []string, lang string, showLineNumbers bool) string {
	normLang := strings.ToLower(strings.TrimSpace(lang))
	var result strings.Builder

	digits := 1
	if len(lines) > 0 {
		digits = len(fmt.Sprintf("%d", len(lines)))
	}

	getGutter := func(idx int) string {
		if !showLineNumbers {
			return ""
		}
		numStr := fmt.Sprintf("%*d │ ", digits, idx+1)
		return currentTheme.SyntaxComment.Render(numStr)
	}

	if normLang == "diff" || normLang == "patch" {
		for i, line := range lines {
			if i > 0 {
				result.WriteString("\n")
			}
			gutter := getGutter(i)
			if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
				result.WriteString(gutter + currentTheme.SyntaxString.Render(line))
			} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
				result.WriteString(gutter + currentTheme.LaserPointerStyle.Render(line))
			} else if strings.HasPrefix(line, "@@") {
				result.WriteString(gutter + currentTheme.SyntaxType.Render(line))
			} else if strings.HasPrefix(line, "---") || strings.HasPrefix(line, "+++") {
				result.WriteString(gutter + currentTheme.SyntaxComment.Render(line))
			} else {
				result.WriteString(gutter + currentTheme.SyntaxPlain.Render(line))
			}
		}
		return result.String()
	}

	for i, line := range lines {
		if i > 0 {
			result.WriteString("\n")
		}
		gutter := getGutter(i)
		result.WriteString(gutter + highlightLine(line))
	}
	return result.String()
}

// --- Image card rendering ---

func renderImageCard(src string, baseDir string, maxW int) string {
	info := GetImageInfo(src, baseDir)

	cardW := maxW
	if cardW > 46 {
		cardW = 46
	}
	if cardW < 28 {
		cardW = 28
	}

	cardBorder := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240")).
		Padding(0, 1).
		Width(cardW)

	if !info.Exists {
		msg := fmt.Sprintf("⚠  image not found: %s", src)
		return cardBorder.BorderForeground(lipgloss.Color("196")).Render(
			lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Render(msg),
		)
	}

	name := filepath.Base(src)
	titleLine := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255")).Render("🖼  " + name)

	detail := ""
	if info.Width > 0 && info.Height > 0 {
		detail = fmt.Sprintf("%d × %d px", info.Width, info.Height)
		if info.Format != "" {
			detail += "  ·  " + info.Format
		}
	} else if info.Format != "" {
		detail = info.Format
	}

	detailLine := lipgloss.NewStyle().Foreground(lipgloss.Color("242")).Italic(true).Render(detail)
	hintLine := lipgloss.NewStyle().Foreground(lipgloss.Color("239")).Render("press 'p' to open")

	content := titleLine
	if detail != "" {
		content += "\n   " + detailLine
	}
	content += "\n   " + hintLine

	return cardBorder.Render(content)
}

// --- Block rendering ---

func renderBlock(blk Block, w int, maxBlockH int, baseDir string, isCursor bool, isEditing bool, editDraft string, cursorCol int, showLineNumbers bool) string {
	return renderBlockFrame(blk, w, maxBlockH, baseDir, isCursor, isEditing, editDraft, cursorCol, showLineNumbers, 0)
}

func renderBlockFrame(blk Block, w int, maxBlockH int, baseDir string, isCursor bool, isEditing bool, editDraft string, cursorCol int, showLineNumbers bool, animFrame int) string {
	var b strings.Builder

	cursorMark := "  "
	if isCursor && !isEditing {
		cursorMark = currentTheme.LaserPointerStyle.Render("▶ ")
	}

	switch blk.Kind {
	case BlockHeading:
		text := blk.Text
		if isEditing {
			text = editDraft
		}
		rendered := renderHeading(text, blk.Level)
		if isEditing {
			b.WriteString(editStyle.Width(w - 4).Render(text))
		} else {
			lines := strings.Split(rendered, "\n")
			for idx, l := range lines {
				if idx > 0 {
					b.WriteString("\n")
				}
				if idx == 0 && isCursor {
					b.WriteString(cursorMark + l)
				} else {
					b.WriteString("  " + l)
				}
			}
		}

	case BlockParagraph:
		text := blk.Text
		if isEditing {
			text = editDraft
		}
		rendered := inlineStyle(text)
		if isEditing {
			b.WriteString(editStyle.Width(w - 4).Render(text))
		} else {
			lines := strings.Split(rendered, "\n")
			for idx, l := range lines {
				if idx > 0 {
					b.WriteString("\n")
				}
				if idx == 0 && isCursor {
					b.WriteString(cursorMark + l)
				} else {
					b.WriteString("  " + l)
				}
			}
		}

	case BlockCode:
		content := strings.Join(blk.Lines, "\n")
		if isEditing {
			content = editDraft
			b.WriteString(editStyle.Width(w - 4).Render(content))
			break
		}

		maxCodeLineLen := 0
		for _, l := range blk.Lines {
			if len(l) > maxCodeLineLen {
				maxCodeLineLen = len(l)
			}
		}
		if showLineNumbers && len(blk.Lines) > 0 {
			digits := len(fmt.Sprintf("%d", len(blk.Lines)))
			maxCodeLineLen += digits + 3
		}
		if blk.Lang != "" && len(blk.Lang)+6 > maxCodeLineLen {
			maxCodeLineLen = len(blk.Lang) + 6
		}
		boxW := maxCodeLineLen + 6
		if boxW > w-8 {
			boxW = w - 8
		}
		if boxW < 32 {
			boxW = 32
		}

		header := ""
		if blk.Lang != "" {
			langLabel := dimBoldStyle.Render(" " + blk.Lang + " ")
			gap := boxW - lipgloss.Width(langLabel)
			if gap < 0 {
				gap = 0
			}
			header = strings.Repeat(" ", gap) + langLabel + "\n"
		}

		codeContent := highlightCode(blk.Lines, blk.Lang, showLineNumbers)
		rendered := codeBlockStyle.Width(boxW).Render(codeContent)

		fullCode := header + rendered
		lines := strings.Split(fullCode, "\n")
		targetLine := 0
		if header != "" {
			targetLine = 1
		}
		for idx, l := range lines {
			if idx > 0 {
				b.WriteString("\n")
			}
			if idx == targetLine && isCursor {
				b.WriteString(cursorMark + l)
			} else {
				b.WriteString("  " + l)
			}
		}

	case BlockImage:
		if isEditing {
			b.WriteString(editStyle.Width(w - 4).Render(editDraft))
			break
		}

		card := renderImageCard(blk.Src, baseDir, w-6)
		lines := strings.Split(card, "\n")
		for idx, l := range lines {
			if idx > 0 {
				b.WriteString("\n")
			}
			if idx == 0 && isCursor {
				b.WriteString(cursorMark + l)
			} else {
				b.WriteString("  " + l)
			}
		}

	case BlockList:
		text := blk.Text
		if isEditing {
			text = editDraft
			b.WriteString(editStyle.Width(w - 4).Render(text))
		} else {
			rendered := renderListItem(text)
			lines := strings.Split(rendered, "\n")
			for idx, l := range lines {
				if idx > 0 {
					b.WriteString("\n")
				}
				if idx == 0 && isCursor {
					b.WriteString(cursorMark + l)
				} else {
					b.WriteString("  " + l)
				}
			}
		}

	case BlockDirective:
		if strings.HasPrefix(blk.Directive, "::notes") {
			return ""
		}
		if isCursor {
			b.WriteString(cursorMark + dimStyle.Render(blk.Directive))
		} else {
			b.WriteString("  " + dimStyle.Render(blk.Directive))
		}

	case BlockTable:
		text := blk.Text
		if isEditing {
			text = editDraft
		}
		if isEditing {
			b.WriteString(editStyle.Width(w - 4).Render(text))
		} else {
			rendered := renderTable(blk, w)
			lines := strings.Split(rendered, "\n")
			for idx, l := range lines {
				if idx > 0 {
					b.WriteString("\n")
				}
				if idx == 0 && isCursor {
					b.WriteString(cursorMark + l)
				} else {
					b.WriteString("  " + l)
				}
			}
		}

	case BlockCallout:
		text := blk.Text
		if isEditing {
			text = editDraft
			b.WriteString(editStyle.Width(w - 4).Render(text))
		} else {
			rendered := renderCallout(blk, w)
			lines := strings.Split(rendered, "\n")
			for idx, l := range lines {
				if idx > 0 {
					b.WriteString("\n")
				}
				if idx == 0 && isCursor {
					b.WriteString(cursorMark + l)
				} else {
					b.WriteString("  " + l)
				}
			}
		}

	case BlockDivider:
		if isEditing {
			b.WriteString(editStyle.Width(w - 4).Render("***"))
		} else {
			divW := 32
			if divW > w-8 {
				divW = w - 8
			}
			divider := currentTheme.TableBorderStyle.Render(strings.Repeat("─", divW))
			if isCursor {
				b.WriteString(cursorMark + divider)
			} else {
				b.WriteString("  " + divider)
			}
		}

	case BlockBranch:
		if isEditing {
			b.WriteString(editStyle.Width(w - 4).Render(editDraft))
		} else {
			keyStr := blk.BranchKey
			if keyStr == "" {
				keyStr = "→"
			}
			badgeStyle := lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#ffffff")).
				Background(lipgloss.Color(currentTheme.Accent)).
				Padding(0, 1)

			keyBadge := badgeStyle.Render("[" + keyStr + "]")
			label := boldStyle.Render(blk.Text)
			arrow := currentTheme.TableBorderStyle.Render("──►")
			target := currentTheme.HelpDescStyle.Render("#" + blk.BranchTarget)

			cardContent := fmt.Sprintf("%s %s %s %s", keyBadge, label, arrow, target)
			cardW := lipgloss.Width(cardContent) + 4
			if cardW > w-8 {
				cardW = w - 8
			}
			if cardW < 36 {
				cardW = 36
			}

			borderCol := currentTheme.Comment
			if isCursor {
				borderCol = currentTheme.Accent
			}
			branchBox := lipgloss.NewStyle().
				BorderStyle(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(borderCol)).
				Padding(0, 1).
				Render(cardContent)

			lines := strings.Split(branchBox, "\n")
			for idx, l := range lines {
				if idx > 0 {
					b.WriteString("\n")
				}
				if idx == 0 && isCursor {
					b.WriteString(cursorMark + l)
				} else {
					b.WriteString("  " + l)
				}
			}
		}

	case BlockColumns:
		if isEditing {
			b.WriteString(editStyle.Width(w - 4).Render(editDraft))
		} else {
			rendered := renderColumns(blk.Columns, w-4, maxBlockH, baseDir, isCursor, cursorCol, showLineNumbers, animFrame)
			lines := strings.Split(rendered, "\n")
			for idx, l := range lines {
				if idx > 0 {
					b.WriteString("\n")
				}
				if idx == 0 && isCursor {
					b.WriteString(cursorMark + l)
				} else {
					b.WriteString("  " + l)
				}
			}
		}

	case BlockAnim:
		if blk.AnimPreset != "" {
			frame := RenderProceduralAnimFrame(blk.AnimPreset, blk.Text, blk.AnimWidth, blk.AnimHeight, animFrame)
			period := ProceduralAnimPeriod(blk.AnimPreset, blk.Text)
			frameIdx := animFrame % period
			maxLineLen := 0
			for _, l := range frame {
				if n := len([]rune(l)); n > maxLineLen {
					maxLineLen = n
				}
			}
			maxBoxW := w - 2
			if maxBoxW < 16 {
				maxBoxW = 16
			}
			boxW := maxLineLen + 4
			if boxW < 30 {
				boxW = 30
			}
			if boxW > maxBoxW {
				boxW = maxBoxW
			}
			colored := lipgloss.NewStyle().Foreground(lipgloss.Color(currentTheme.Secondary)).Render(strings.Join(frame, "\n"))
			box := codeBlockStyle.Width(boxW).Render(colored)
			speed := blk.AnimSpeedMs
			if speed <= 0 {
				speed = 150
			}
			header := dimStyle.Render(fmt.Sprintf("▶ %s · %d/%d · %dms · s pause", blk.AnimPreset, frameIdx+1, period, speed))
			lines := strings.Split(box, "\n")
			b.WriteString(header)
			for idx, l := range lines {
				b.WriteString("\n")
				if idx == 0 && isCursor {
					b.WriteString(cursorMark + l)
				} else {
					b.WriteString("  " + l)
				}
			}
			break
		}
		frames := blk.Frames
		if len(frames) == 0 && len(blk.Lines) > 0 {
			frames = [][]string{blk.Lines}
		}
		if len(frames) == 0 {
			return ""
		}
		frameIdx := animFrame % len(frames)
		if frameIdx < 0 {
			frameIdx = 0
		}
		frame := frames[frameIdx]

		// Use the widest line and tallest frame across all frames so the box
		// never resizes or shifts while animating.
		maxLines := 0
		maxLineLen := 0
		for _, f := range frames {
			if len(f) > maxLines {
				maxLines = len(f)
			}
			for _, l := range f {
				if n := len([]rune(l)); n > maxLineLen {
					maxLineLen = n
				}
			}
		}
		maxBoxW := w - 2
		if maxBoxW < 16 {
			maxBoxW = 16
		}
		boxW := maxLineLen + 4
		if boxW < 30 {
			boxW = 30
		}
		if boxW > maxBoxW {
			boxW = maxBoxW
		}

		padded := make([]string, maxLines)
		for i := 0; i < maxLines; i++ {
			if i < len(frame) {
				padded[i] = frame[i]
			}
		}
		box := codeBlockStyle.Width(boxW).Render(strings.Join(padded, "\n"))

		speed := blk.AnimSpeedMs
		if speed <= 0 {
			speed = 800
		}
		speedLabel := fmt.Sprintf("%dms", speed)
		if speed >= 1000 {
			secs := fmt.Sprintf("%.2f", float64(speed)/1000.0)
			secs = strings.TrimRight(strings.TrimRight(secs, "0"), ".")
			speedLabel = secs + "s"
		}
		pauseHint := ""
		if len(frames) > 1 {
			pauseHint = " · s pause"
		}
		header := dimStyle.Render(fmt.Sprintf("▶ %d/%d · %s%s", frameIdx+1, len(frames), speedLabel, pauseHint))

		lines := strings.Split(box, "\n")
		b.WriteString(header)
		for idx, l := range lines {
			b.WriteString("\n")
			if idx == 0 && isCursor {
				b.WriteString(cursorMark + l)
			} else {
				b.WriteString("  " + l)
			}
		}

	case BlockBanner:
		rendered := RenderASCIIBanner(blk.Text, blk.BannerStyle, w-4)
		for idx, l := range strings.Split(rendered, "\n") {
			if idx > 0 {
				b.WriteString("\n")
			}
			if idx == 0 && isCursor {
				b.WriteString(cursorMark + l)
			} else {
				b.WriteString("  " + l)
			}
		}

	case BlockGauge:
		rendered := RenderGaugeBlock(blk.Text, w-4)
		if isCursor {
			b.WriteString(cursorMark + rendered)
		} else {
			b.WriteString("  " + rendered)
		}

	case BlockChart:
		rendered := RenderChartBlock(blk.Text, w-4)
		for idx, l := range strings.Split(rendered, "\n") {
			if idx > 0 {
				b.WriteString("\n")
			}
			if idx == 0 && isCursor {
				b.WriteString(cursorMark + l)
			} else {
				b.WriteString("  " + l)
			}
		}

	case BlockSparkline:
		rendered := RenderSparklineBlock(blk.Text, w-4)
		if isCursor {
			b.WriteString(cursorMark + rendered)
		} else {
			b.WriteString("  " + rendered)
		}

	case BlockPoll, BlockQuiz:
		rendered := RenderPollBlock(blk, nil, -1, w-4)
		for idx, l := range strings.Split(rendered, "\n") {
			if idx > 0 {
				b.WriteString("\n")
			}
			if idx == 0 && isCursor {
				b.WriteString(cursorMark + l)
			} else {
				b.WriteString("  " + l)
			}
		}

	case BlockBadge:
		rendered := RenderBadgeBlock(blk.Text, w-4)
		for idx, l := range strings.Split(rendered, "\n") {
			if idx > 0 {
				b.WriteString("\n")
			}
			if idx == 0 && isCursor {
				b.WriteString(cursorMark + l)
			} else {
				b.WriteString("  " + l)
			}
		}

	case BlockKPI:
		rendered := RenderKPIBlock(blk.Text, w-4)
		for idx, l := range strings.Split(rendered, "\n") {
			if idx > 0 {
				b.WriteString("\n")
			}
			if idx == 0 && isCursor {
				b.WriteString(cursorMark + l)
			} else {
				b.WriteString("  " + l)
			}
		}

	case BlockTimeline:
		rendered := RenderTimelineBlock(blk.Lines, w-4)
		for idx, l := range strings.Split(rendered, "\n") {
			if idx > 0 {
				b.WriteString("\n")
			}
			if idx == 0 && isCursor {
				b.WriteString(cursorMark + l)
			} else {
				b.WriteString("  " + l)
			}
		}
	}

	return b.String()
}

func renderColumns(cols [][]Block, w int, maxBlockH int, baseDir string, isCursor bool, cursorCol int, showLineNumbers bool, animFrame int) string {
	numCols := len(cols)
	if numCols == 0 {
		return ""
	}
	gap := 3
	totalGap := gap * (numCols - 1)
	availW := w - totalGap
	if availW < numCols*16 {
		availW = numCols * 16
	}
	colW := availW / numCols

	// Responsive adaptation: on narrow viewports where columns cannot fit side-by-side,
	// stack columns vertically to preserve readability and syntax highlighting.
	if colW < 20 || w < 50 {
		var stackBuilder strings.Builder
		for i, colBlocks := range cols {
			if i > 0 {
				divW := w - 4
				if divW < 12 {
					divW = 12
				}
				stackBuilder.WriteString("\n" + dimStyle.Render(strings.Repeat("┄", divW)) + "\n")
			}
			for j, blk := range colBlocks {
				if j > 0 {
					stackBuilder.WriteString("\n")
				}
				rendered := renderBlockFrame(blk, w-4, maxBlockH, baseDir, false, false, "", 0, showLineNumbers, animFrame)
				lines := strings.Split(rendered, "\n")
				for lineIdx, line := range lines {
					if lineIdx > 0 {
						stackBuilder.WriteString("\n")
					}
					stackBuilder.WriteString(strings.TrimPrefix(line, "  "))
				}
			}
		}
		return stackBuilder.String()
	}

	colOutputs := make([]string, numCols)
	for i, colBlocks := range cols {
		var colBuilder strings.Builder
		for j, blk := range colBlocks {
			if j > 0 {
				colBuilder.WriteString("\n")
			}
			rendered := renderBlockFrame(blk, colW, maxBlockH, baseDir, false, false, "", 0, showLineNumbers, animFrame)
			lines := strings.Split(rendered, "\n")
			for lineIdx, line := range lines {
				if lineIdx > 0 {
					colBuilder.WriteString("\n")
				}
				colBuilder.WriteString(strings.TrimPrefix(line, "  "))
			}
		}
		colOutputs[i] = lipgloss.NewStyle().Width(colW).Render(colBuilder.String())
	}

	var joinedCols []string
	for i, colOutput := range colOutputs {
		if i > 0 {
			joinedCols = append(joinedCols, strings.Repeat(" ", gap))
		}
		joinedCols = append(joinedCols, colOutput)
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, joinedCols...)
}

func renderListItem(text string) string {
	trimmed := strings.TrimSpace(text)

	prefix := ""
	if strings.HasPrefix(trimmed, "- ") {
		prefix = "- "
	} else if strings.HasPrefix(trimmed, "* ") {
		prefix = "* "
	}

	if prefix != "" {
		content := trimmed[len(prefix):]
		if strings.HasPrefix(content, "[x] ") || strings.HasPrefix(content, "[X] ") {
			itemText := content[4:]
			checkMark := currentTheme.SyntaxString.Render("✔ ")
			return checkMark + dimStyle.Render(inlineStyle(itemText))
		} else if strings.HasPrefix(content, "[ ] ") {
			itemText := content[4:]
			circleMark := currentTheme.ProgressLineDimStyle.Render("○ ")
			return circleMark + inlineStyle(itemText)
		}
		bullet := currentTheme.TableHeaderStyle.Render("• ")
		return bullet + inlineStyle(content)
	}

	if idx := strings.Index(trimmed, ". "); idx > 0 && idx < 5 {
		isNum := true
		for _, ch := range trimmed[:idx] {
			if ch < '0' || ch > '9' {
				isNum = false
				break
			}
		}
		if isNum {
			numPart := trimmed[:idx+2]
			content := trimmed[idx+2:]
			return currentTheme.TableHeaderStyle.Render(numPart) + inlineStyle(content)
		}
	}

	return inlineStyle(text)
}

func renderCallout(blk Block, w int) string {
	boxW := w - 8
	if boxW > 68 {
		boxW = 68
	}
	if boxW < 30 {
		boxW = 30
	}

	icon := "💡"
	title := "TIP"
	color := currentTheme.Success

	switch blk.Callout {
	case "note":
		icon = "ℹ"
		title = "NOTE"
		color = currentTheme.Accent
	case "warning":
		icon = "⚠"
		title = "WARNING"
		color = currentTheme.Warning
	case "important":
		icon = "🚨"
		title = "IMPORTANT"
		color = currentTheme.Secondary
	case "caution":
		icon = "🛑"
		title = "CAUTION"
		color = currentTheme.Laser
	case "quote":
		icon = "❝"
		title = "QUOTE"
		color = currentTheme.Comment
	default:
		icon = "💡"
		title = "TIP"
		color = currentTheme.Success
	}

	header := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(color)).Render(icon + "  " + title)

	lines := blk.Lines
	if len(lines) == 0 && blk.Text != "" {
		lines = strings.Split(blk.Text, "\n")
	}

	var styledBody strings.Builder
	for i, l := range lines {
		if i > 0 {
			styledBody.WriteString("\n")
		}
		if blk.Callout == "quote" {
			styledBody.WriteString(lipgloss.NewStyle().Italic(true).Render(inlineStyle(l)))
		} else {
			styledBody.WriteString(inlineStyle(l))
		}
	}

	content := header + "\n" + styledBody.String()

	card := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(color)).
		Padding(0, 1).
		Width(boxW).
		Render(content)

	return card
}

func renderTable(blk Block, w int) string {
	rawLines := blk.Lines
	if len(rawLines) == 0 && blk.Text != "" {
		rawLines = strings.Split(blk.Text, "\n")
	}
	if len(rawLines) == 0 {
		return ""
	}

	var rows [][]string
	for _, l := range rawLines {
		trimmed := strings.TrimSpace(l)
		if !strings.HasPrefix(trimmed, "|") {
			continue
		}
		clean := strings.Trim(trimmed, "|")
		isSep := true
		for _, ch := range clean {
			if ch != '-' && ch != ':' && ch != '|' && ch != ' ' {
				isSep = false
				break
			}
		}
		if isSep {
			continue
		}

		parts := strings.Split(trimmed, "|")
		var row []string
		for i := 1; i < len(parts)-1; i++ {
			row = append(row, strings.TrimSpace(parts[i]))
		}
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}

	if len(rows) == 0 {
		return ""
	}

	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}

	colWidths := make([]int, cols)
	for _, r := range rows {
		for i, cell := range r {
			if len(cell) > colWidths[i] {
				colWidths[i] = len(cell)
			}
		}
	}
	for i := range colWidths {
		if colWidths[i] < 4 {
			colWidths[i] = 4
		}
	}

	var sb strings.Builder
	header := rows[0]
	sb.WriteString("│")
	for i := 0; i < cols; i++ {
		val := ""
		if i < len(header) {
			val = header[i]
		}
		padded := fmt.Sprintf(" %-*s ", colWidths[i], val)
		sb.WriteString(currentTheme.TableHeaderStyle.Render(padded))
		sb.WriteString(currentTheme.TableBorderStyle.Render("│"))
	}
	sb.WriteString("\n")

	sb.WriteString("├")
	for i := 0; i < cols; i++ {
		sb.WriteString(strings.Repeat("─", colWidths[i]+2))
		if i < cols-1 {
			sb.WriteString("┼")
		} else {
			sb.WriteString("┤")
		}
	}
	sb.WriteString("\n")

	for rIdx := 1; rIdx < len(rows); rIdx++ {
		r := rows[rIdx]
		sb.WriteString("│")
		for i := 0; i < cols; i++ {
			val := ""
			if i < len(r) {
				val = r[i]
			}
			padded := fmt.Sprintf(" %-*s ", colWidths[i], val)
			sb.WriteString(currentTheme.TableCellStyle.Render(padded))
			sb.WriteString(currentTheme.TableBorderStyle.Render("│"))
		}
		if rIdx < len(rows)-1 {
			sb.WriteString("\n")
		}
	}

	return sb.String()
}

// --- Slide rendering ---

func renderSlide(slide Slide, w, h int, baseDir string, e Editor) string {
	var lines []string
	maxBlockH := h - 4
	if maxBlockH < 8 {
		maxBlockH = 8
	}
	revealStep := e.CurrentRevealStep(e.SlideIdx)
	visibleIndices := slide.VisibleBlockIndicesAtStep(revealStep)
	animFrame := e.CurrentAnimFrame(e.SlideIdx)
	for _, idx := range visibleIndices {
		blk := slide.Blocks[idx]
		isCursor := idx == e.BlockIdx
		isEditing := isCursor && e.Mode == ModeEdit
		editDraft := ""
		if isEditing {
			editDraft = e.Draft
		}
		var rendered string
		if blk.Kind == BlockPoll || blk.Kind == BlockQuiz {
			key := fmt.Sprintf("%d:%d", e.SlideIdx, idx)
			var votes []int
			if e.PollVotes != nil {
				votes = e.PollVotes[key]
			}
			sel := -1
			if e.QuizSelected != nil && e.QuizSelected[key] > 0 {
				sel = e.QuizSelected[key] - 1
			}
			card := RenderPollBlock(blk, votes, sel, w-4)
			cursorMark := currentTheme.LaserPointerStyle.Render("▸ ")
			var sb strings.Builder
			for lIdx, l := range strings.Split(card, "\n") {
				if lIdx > 0 {
					sb.WriteString("\n")
				}
				if lIdx == 0 && isCursor {
					sb.WriteString(cursorMark + l)
				} else {
					sb.WriteString("  " + l)
				}
			}
			rendered = sb.String()
		} else {
			rendered = renderBlockFrame(blk, w, maxBlockH, baseDir, isCursor, isEditing, editDraft, e.CursorCol, e.ShowLineNumbers, animFrame)
		}
		if e.SpotlightMode && !isCursor && len(visibleIndices) > 1 && rendered != "" {
			rendered = dimStyle.Render(rendered)
		}
		if rendered != "" {
			lines = append(lines, rendered)
		}
		if isCursor && e.RunningCode {
			lines = append(lines, renderRunningCard(blk.Lang, w, e.SpinnerFrame, e.RunningElapsed()))
		}
	}
	if pauses := slide.PauseCount(); pauses > 0 && revealStep < pauses && !e.FocusMode {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("  ▸ step %d/%d · Space/→ to reveal next", revealStep+1, pauses+1)))
	}
	if e.ShowRunner && e.RunnerResult != nil && !e.FocusMode {
		lines = append(lines, renderRunnerCard(e.RunnerResult, w))
	}
	if slide.Loop != nil && !e.FocusMode {
		pass := 0
		if e.LoopCounters != nil {
			pass = e.LoopCounters[e.SlideIdx]
		}
		maxPasses := slide.Loop.MaxPasses
		if maxPasses < 0 {
			maxPasses = 0
		}
		lines = append(lines, renderLoopCard(slide.Loop, pass, maxPasses, w))
	}
	joined := strings.Join(lines, "\n\n")
	if slide.Frame != "" && !e.FocusMode {
		var bdr lipgloss.Border
		switch strings.ToLower(slide.Frame) {
		case "double":
			bdr = lipgloss.DoubleBorder()
		case "heavy", "thick":
			bdr = lipgloss.ThickBorder()
		case "ascii":
			bdr = lipgloss.ASCIIBorder()
		default:
			bdr = lipgloss.RoundedBorder()
		}
		frameW := w - 2
		if frameW < 24 {
			frameW = 24
		}
		joined = lipgloss.NewStyle().
			Border(bdr).
			BorderForeground(lipgloss.Color(currentTheme.Accent)).
			Width(frameW).
			Padding(1, 2).
			Render(joined)
	}
	return joined
}

func renderLoopCard(lcfg *LoopConfig, pass int, maxPasses int, w int) string {
	if lcfg == nil {
		return ""
	}
	cardW := w - 8
	if cardW > 72 {
		cardW = 72
	}
	if cardW < 36 {
		cardW = 36
	}

	label := lcfg.Label
	if label == "" {
		label = "Iteration Cycle"
	}

	var borderCol string
	var headerLine string
	var detailLine string
	var hintLine string

	if maxPasses == 0 {
		borderCol = currentTheme.Accent
		headerLine = fmt.Sprintf("⟳ LOOP ITERATION: %s [pass %d (infinite repeat)]", label, pass+1)
		detailLine = fmt.Sprintf("  Loop target: ──► #%s · Infinite repeat loop (no pass limit)", lcfg.Target)
		hints := "  [Space/Enter: Repeat Loop Pass · J: Branch HUD"
		if lcfg.Key != "" {
			hints += fmt.Sprintf(" · %s: Loop Hotkey", lcfg.Key)
		}
		hints += "]"
		hintLine = hints
	} else if pass < maxPasses {
		borderCol = currentTheme.Accent
		headerLine = fmt.Sprintf("⟳ LOOP ITERATION: %s [pass %d/%d]", label, pass+1, maxPasses)
		detailLine = fmt.Sprintf("  Loop target: ──► #%s · Remaining iterations: %d", lcfg.Target, maxPasses-pass-1)
		hints := "  [Space/Enter: Next Iteration · J: Branch HUD"
		if lcfg.Key != "" {
			hints += fmt.Sprintf(" · %s: Loop Hotkey", lcfg.Key)
		}
		hints += "]"
		hintLine = hints
	} else {
		borderCol = currentTheme.Success
		headerLine = fmt.Sprintf("✔ LOOP COMPLETED: %s (%d/%d passes)", label, maxPasses, maxPasses)
		exitTgt := lcfg.ExitTarget
		if exitTgt != "" {
			detailLine = fmt.Sprintf("  Exit target: ──► #%s", exitTgt)
		} else {
			detailLine = "  Exit target: ──► next slide"
		}
		hintLine = "  [Space/Enter: Proceed to Exit Target]"
	}

	headerStyled := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(borderCol)).Render(headerLine)
	detailStyled := currentTheme.HelpDescStyle.Render(detailLine)
	hintStyled := lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render(hintLine)

	cardContent := headerStyled + "\n" + detailStyled + "\n" + hintStyled

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(borderCol)).
		Width(cardW).
		Padding(0, 1).
		Render(cardContent)
}

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func spinnerGlyph(frame int) string {
	n := len(spinnerFrames)
	if n == 0 {
		return "*"
	}
	if frame < 0 {
		frame = 0
	}
	return spinnerFrames[frame%n]
}

func formatRunElapsed(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	secs := d.Seconds()
	if secs < 60 {
		return fmt.Sprintf("%.1fs", secs)
	}
	mins := int(secs) / 60
	rem := int(secs) % 60
	return fmt.Sprintf("%dm%02ds", mins, rem)
}

// renderRunningBanner preserves the simple banner API for tests and callers
// that only need a static frame.
func renderRunningBanner(lang string, w int) string {
	return renderRunningCard(lang, w, 0, 0)
}

// renderRunningCard draws a subtle animated loading card while a command runs
// in the background: a spinner, moving activity bar, elapsed time, and hint.
func renderRunningCard(lang string, w, frame int, elapsed time.Duration) string {
	if lang == "" {
		lang = "code"
	}
	if w < 44 {
		w = 44
	}
	cardW := w - 2
	if cardW > 74 {
		cardW = 74
	}
	if cardW < 40 {
		cardW = 40
	}

	spin := spinnerGlyph(frame)
	color := currentTheme.Accent
	elapsedStr := formatRunElapsed(elapsed)
	spinner := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(color)).Render(spin)
	header := fmt.Sprintf("%s  Running %s  ·  %s", spinner, lang, elapsedStr)

	barW := cardW - 12
	if barW > 42 {
		barW = 42
	}
	if barW < 18 {
		barW = 18
	}
	span := 4
	if span > barW-2 {
		span = barW - 2
	}
	cycle := barW - span
	if cycle < 1 {
		cycle = 1
	}
	period := cycle * 2
	pos := frame % period
	if pos < 0 {
		pos = -pos
	}
	if pos > cycle {
		pos = period - pos
	}
	highlight := lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(strings.Repeat("█", span))
	bar := dimStyle.Render(strings.Repeat("░", pos)) + highlight + dimStyle.Render(strings.Repeat("░", barW-pos-span))

	hint := dimStyle.Render("Output will appear automatically when the command exits.")
	content := header + "\n\n  " + bar + "\n\n" + hint
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(color)).
		Padding(0, 2).
		Width(cardW).
		Render(content)
}

func renderRunnerCard(res *ExecResult, w int) string {
	if res == nil {
		return ""
	}
	cardW := w - 8
	if cardW > 78 {
		cardW = 78
	}
	if cardW < 36 {
		cardW = 36
	}

	lang := res.Language
	if lang == "" {
		lang = "sh"
	}

	var badge string
	var borderCol string
	if res.ExitCode == 0 && res.Error == "" {
		badge = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(currentTheme.Success)).
			Render(fmt.Sprintf("EXIT 0 · %v · %s", res.Duration.Round(time.Millisecond), lang))
		borderCol = currentTheme.Success
	} else {
		badge = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(currentTheme.Laser)).
			Render(fmt.Sprintf("EXIT %d · %v · %s", res.ExitCode, res.Duration.Round(time.Millisecond), lang))
		borderCol = currentTheme.Laser
	}

	header := fmt.Sprintf("Command Output  %s", badge)

	var sb strings.Builder
	sb.WriteString(header + "\n\n")

	hasOutput := false
	if strings.TrimSpace(res.Stdout) != "" {
		hasOutput = true
		stdoutLines := strings.Split(res.Stdout, "\n")
		for _, l := range stdoutLines {
			sb.WriteString(currentTheme.TableCellStyle.Render(l) + "\n")
		}
	}

	if strings.TrimSpace(res.Stderr) != "" {
		hasOutput = true
		if res.Stdout != "" {
			sb.WriteString("\n")
		}
		sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(currentTheme.Warning)).Render("Stderr:") + "\n")
		stderrLines := strings.Split(res.Stderr, "\n")
		for _, l := range stderrLines {
			sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(currentTheme.Warning)).Render(l) + "\n")
		}
	}

	if res.Error != "" && !strings.Contains(res.Stderr, res.Error) {
		hasOutput = true
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(currentTheme.Laser)).Render("Error: "+res.Error) + "\n")
	}

	if !hasOutput {
		sb.WriteString(dimStyle.Render("(process completed with no output)") + "\n")
	}

	footer := dimStyle.Render("Esc / X: dismiss  ·  y: yank output  ·  X: re-run")
	sb.WriteString("\n" + footer)

	card := lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(borderCol)).
		Padding(0, 1).
		Width(cardW).
		Render(sb.String())

	return card
}

func renderFocusMode(d Deck, e Editor, w, h int) string {
	if len(d.Slides) == 0 || e.SlideIdx >= len(d.Slides) {
		return ""
	}
	slide := d.Slides[e.SlideIdx]
	blkIdx := e.BlockIdx
	if blkIdx < 0 || blkIdx >= len(slide.Blocks) {
		blkIdx = 0
	}
	blk := slide.Blocks[blkIdx]

	boxW := w - 4
	if boxW > 88 {
		boxW = 88
	}
	if boxW < 40 {
		boxW = 40
	}

	boxH := h - 4
	if boxH < 12 {
		boxH = 12
	}

	var sb strings.Builder

	kindName := "block"
	switch blk.Kind {
	case BlockCode:
		lang := blk.Lang
		if lang == "" {
			lang = "sh"
		}
		kindName = fmt.Sprintf("Code: %s", lang)
	case BlockHeading:
		kindName = fmt.Sprintf("Heading H%d", blk.Level)
	case BlockTable:
		kindName = "Table"
	case BlockCallout:
		kindName = fmt.Sprintf("Card: %s", blk.Callout)
	case BlockBranch:
		kindName = fmt.Sprintf("Branch Fork -> #%s", blk.BranchTarget)
	case BlockImage:
		kindName = "Image"
	case BlockList:
		kindName = "List"
	case BlockColumns:
		kindName = fmt.Sprintf("Columns: %d split", len(blk.Columns))
	default:
		kindName = "Paragraph"
	}

	title := currentTheme.HelpTitleStyle.Render("🔍 ZOOM FOCUS MODE")
	meta := dimBoldStyle.Render(fmt.Sprintf("Slide %02d/%02d · Block %d/%d (%s)", e.SlideIdx+1, len(d.Slides), blkIdx+1, len(slide.Blocks), kindName))
	hints := dimStyle.Render("j/k: scroll · f/Esc: normal view · X: run · y: yank")

	sb.WriteString(title + "  ·  " + meta + "\n")
	sb.WriteString(currentTheme.TableBorderStyle.Render(strings.Repeat("─", boxW-4)) + "\n\n")

	renderedBlock := renderBlockFrame(blk, boxW-4, boxH, d.BaseDir, false, false, "", 0, true, e.CurrentAnimFrame(e.SlideIdx))
	blockLines := strings.Split(renderedBlock, "\n")

	startLine := e.FocusScroll
	if startLine >= len(blockLines) {
		startLine = len(blockLines) - 1
	}
	if startLine < 0 {
		startLine = 0
	}

	maxVisibleLines := boxH - 6
	if maxVisibleLines < 4 {
		maxVisibleLines = 4
	}
	endLine := startLine + maxVisibleLines
	if endLine > len(blockLines) {
		endLine = len(blockLines)
	}

	if startLine > 0 {
		sb.WriteString(dimStyle.Render("  ▲  more content above") + "\n")
	}

	for i := startLine; i < endLine; i++ {
		sb.WriteString(blockLines[i] + "\n")
	}

	if endLine < len(blockLines) {
		sb.WriteString(dimStyle.Render("  ▼  more content below") + "\n")
	}

	if e.RunningCode {
		sb.WriteString("\n" + renderRunningCard(blk.Lang, boxW-4, e.SpinnerFrame, e.RunningElapsed()) + "\n")
	} else if e.ShowRunner && e.RunnerResult != nil {
		sb.WriteString("\n" + renderRunnerCard(e.RunnerResult, boxW-4) + "\n")
	}

	sb.WriteString("\n" + hints)

	card := lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(currentTheme.Accent)).
		Padding(1, 2).
		Width(boxW).
		Render(sb.String())

	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderNotesOverlay(notes string, width, maxHeight int) string {
	if maxHeight < 3 {
		maxHeight = 3
	}
	content := notes
	if strings.TrimSpace(content) == "" {
		content = dimStyle.Render("(no speaker notes for this slide)")
	}
	title := currentTheme.NotesTitleStyle.Render("📝 Speaker Notes") + dimStyle.Render(" (press 'n' to hide · 't' theme)")
	boxW := width - 4
	if boxW < 20 {
		boxW = width
	}
	inner := title + "\n" + content
	return notesBoxStyle.BorderForeground(lipgloss.Color(currentTheme.Accent)).Width(boxW).MaxHeight(maxHeight).Render(inner)
}

const totalHelpPages = 5

func renderHelpModal(args ...int) string {
	page := -1 // default to all-pages if called with 2 args (w, h)
	w := 80
	h := 24
	if len(args) == 2 {
		w = args[0]
		h = args[1]
	} else if len(args) >= 3 {
		page = args[0]
		w = args[1]
		h = args[2]
	} else if len(args) == 1 {
		page = args[0]
	}

	boxW := 76
	if boxW > w-4 {
		boxW = w - 4
	}
	if boxW < 36 {
		boxW = 36
	}

	var sb strings.Builder

	if page < 0 {
		// All-in-one comprehensive reference mode (backward-compatible)
		title := currentTheme.HelpTitleStyle.Render("Termdeck Keyboard Controls")
		sb.WriteString(title + "\n")
		sb.WriteString(dimStyle.Render("Press '?' or 'Esc' to close") + "\n\n")

		sb.WriteString(currentTheme.HelpHeaderStyle.Render("  NAVIGATION") + "\n")
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("→, l, Space, Enter"), currentTheme.HelpDescStyle.Render("Next slide / Advance graph edge")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("←, h"), currentTheme.HelpDescStyle.Render("Previous slide")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("Backspace"), currentTheme.HelpDescStyle.Render("Pop back 1 slide along traversal history")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("H"), currentTheme.HelpDescStyle.Render("Traversal history & visual reflog modal")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("1 - 9"), currentTheme.HelpDescStyle.Render("Follow branch option shortcut")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("J"), currentTheme.HelpDescStyle.Render("Branch fork HUD & destination preview picker")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("W"), currentTheme.HelpDescStyle.Render("Waypoint pathfinder & shortest-path graph router")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("V"), currentTheme.HelpDescStyle.Render("Graph exploration radar & branch coverage")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("U"), currentTheme.HelpDescStyle.Render("Return to upstream branch fork")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("M"), currentTheme.HelpDescStyle.Render("Presentation graph map & DAG explorer")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("K"), currentTheme.HelpDescStyle.Render("Audience tracks & subgraph filter")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("[ / ]"), currentTheme.HelpDescStyle.Render("Hop backward / forward along track")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("P"), currentTheme.HelpDescStyle.Render("Preset graph routes & guided paths")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("/"), currentTheme.HelpDescStyle.Render("Jump to slide (number or search)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("o / O"), currentTheme.HelpDescStyle.Render("Slide overview & grid sorter")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("↓, j"), currentTheme.HelpDescStyle.Render("Move laser pointer down")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("↑, k"), currentTheme.HelpDescStyle.Render("Move laser pointer up")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("g / G"), currentTheme.HelpDescStyle.Render("First / Last slide")))

		sb.WriteString("\n" + currentTheme.HelpHeaderStyle.Render("  PRESENTATION") + "\n")
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("t, T, ctrl+t, f2"), currentTheme.HelpDescStyle.Render(fmt.Sprintf("Cycle color theme (%s)", currentTheme.Name))))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("z"), currentTheme.HelpDescStyle.Render("Toggle clean Zen mode (hide all footer chrome)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("b / B"), currentTheme.HelpDescStyle.Render("Blank presentation screen")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("y / Y"), currentTheme.HelpDescStyle.Render("Copy block to clipboard (OSC 52)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("c / C"), currentTheme.HelpDescStyle.Render("Toggle presentation timer / Reset timer")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("r / R"), currentTheme.HelpDescStyle.Render("Reload deck file from disk")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("f / F"), currentTheme.HelpDescStyle.Render("Toggle element zoom & focus mode")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("X / ctrl+x"), currentTheme.HelpDescStyle.Render("Execute focused code block in terminal runner")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("x"), currentTheme.HelpDescStyle.Render("Run code (on code block) / Toggle task item")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("n"), currentTheme.HelpDescStyle.Render("Toggle speaker notes overlay")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("Tab / ctrl+a"), currentTheme.HelpDescStyle.Render("Cycle alignment (left/center/right)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("p"), currentTheme.HelpDescStyle.Render("Open image in system viewer")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("E"), currentTheme.HelpDescStyle.Render("Export presentation to HTML")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("S"), currentTheme.HelpDescStyle.Render("Presentation statistics & deck metrics")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("A"), currentTheme.HelpDescStyle.Render("Toggle auto-advance / rehearsal pacing")))

		sb.WriteString("\n" + currentTheme.HelpHeaderStyle.Render("  LIVE EDITOR") + "\n")
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("i"), currentTheme.HelpDescStyle.Render("Edit focused block")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("ctrl+t / f2"), currentTheme.HelpDescStyle.Render("Cycle color theme while editing")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("Enter"), currentTheme.HelpDescStyle.Render("Confirm edit & auto-save")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("Esc"), currentTheme.HelpDescStyle.Render("Cancel edit / Close help")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("ctrl+n / ctrl+d"), currentTheme.HelpDescStyle.Render("Add / Delete block")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("ctrl+k / ctrl+j"), currentTheme.HelpDescStyle.Render("Move block up / down")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("u / ctrl+r"), currentTheme.HelpDescStyle.Render("Undo / Redo")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("ctrl+s"), currentTheme.HelpDescStyle.Render("Save file manually")))

		sb.WriteString("\n" + fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("q / ctrl+c"), currentTheme.HelpDescStyle.Render("Quit (auto-saves changes)")))

		box := currentTheme.HelpBoxStyle.Width(boxW).Render(sb.String())
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
	}

	if page >= totalHelpPages {
		page = totalHelpPages - 1
	}

	tabNames := []string{
		"1:Navigation",
		"2:Graphs",
		"3:Tools",
		"4:Editor",
		"5:Guide",
	}

	title := currentTheme.HelpTitleStyle.Render("Termdeck Keyboard Controls & Interactive Learning Hub")
	sb.WriteString(title + "\n\n")

	var tabStrs []string
	for i, name := range tabNames {
		if i == page {
			activeTab := currentTheme.HelpKeyStyle.Bold(true).Render("[" + name + "]")
			tabStrs = append(tabStrs, activeTab)
		} else {
			inactiveTab := dimStyle.Render(" " + name + " ")
			tabStrs = append(tabStrs, inactiveTab)
		}
	}
	sb.WriteString("  " + strings.Join(tabStrs, dimStyle.Render("│")) + "\n\n")

	switch page {
	case 0:
		sb.WriteString(currentTheme.HelpHeaderStyle.Render("  SLIDE NAVIGATION & CANVAS CONTROLS") + "\n")
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("→, l, Space, Enter"), currentTheme.HelpDescStyle.Render("Advance next slide / Follow graph edge / Loop pass")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("←, h"), currentTheme.HelpDescStyle.Render("Go back to previous slide")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("↓, j / ↑, k"), currentTheme.HelpDescStyle.Render("Move laser pointer down / up to focus audience attention")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("/"), currentTheme.HelpDescStyle.Render("Quick jump modal (jump by slide number or search title)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("o / O"), currentTheme.HelpDescStyle.Render("Slide overview & 2D thumbnail grid sorter")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("g / G"), currentTheme.HelpDescStyle.Render("First slide (resets loops to pass 0) / Last slide")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("b / B"), currentTheme.HelpDescStyle.Render("Blank screen (presentation blackout to focus on speaker)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("c / C"), currentTheme.HelpDescStyle.Render("Toggle presentation talk timer / Reset timer to 00:00")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("z"), currentTheme.HelpDescStyle.Render("Toggle clean Zen mode (hides status bar, hints, and progress line)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render(": / ctrl+p"), currentTheme.HelpDescStyle.Render("Searchable Command Palette: filter & execute any action")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("Tab / ctrl+a"), currentTheme.HelpDescStyle.Render("Cycle text alignment (left → center → right, auto-saves)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("L"), currentTheme.HelpDescStyle.Render("Toggle code block line numbers on / off")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("p"), currentTheme.HelpDescStyle.Render("Open focused link in browser / image in system viewer")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("s"), currentTheme.HelpDescStyle.Render("Pause / resume animation frames on the current slide")))

	case 1:
		sb.WriteString(currentTheme.HelpHeaderStyle.Render("  DIRECTED GRAPH (DAG) & NON-LINEAR PRESENTATION") + "\n")
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("J"), currentTheme.HelpDescStyle.Render("Branch fork HUD: live destination syntax & text previews")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("1 - 9"), currentTheme.HelpDescStyle.Render("Direct branch jump shortcuts (follow numbered path)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("W"), currentTheme.HelpDescStyle.Render("Waypoint pathfinder: dynamic BFS shortest-path graph solver")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("V"), currentTheme.HelpDescStyle.Render("Graph exploration radar: branch completion matrix & budget")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("U"), currentTheme.HelpDescStyle.Render("Return to upstream branch fork: 1-key instant backtrack")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("Backspace"), currentTheme.HelpDescStyle.Render("Pop back 1 slide along visited traversal history")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("H"), currentTheme.HelpDescStyle.Render("Traversal history reflog modal: inspect journey & rewind")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("M"), currentTheme.HelpDescStyle.Render("Presentation graph map: visual ASCII topology map modal")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("[ / ]"), currentTheme.HelpDescStyle.Render("Hop backward / forward along slides in active audience track")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("::loop"), currentTheme.HelpDescStyle.Render("Bounded cycle engine: models TDD / retry loops with auto-exit")))

	case 2:
		sb.WriteString(currentTheme.HelpHeaderStyle.Render("  LIVE DEVELOPER TOOLS & PRESENTATION MODES") + "\n")
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("X / ctrl+x"), currentTheme.HelpDescStyle.Render("Execute focused code block (Bash, Go, Python, Node, Ruby) live")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("x"), currentTheme.HelpDescStyle.Render("Run code (on code block) / Toggle interactive checklist item")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("f / F"), currentTheme.HelpDescStyle.Render("Element Zoom & Focus mode: full-viewport zoom with j/k scroll")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("P"), currentTheme.HelpDescStyle.Render("Preset graph routes: pre-planned paths (lightning vs deep-dive)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("K"), currentTheme.HelpDescStyle.Render("Audience tracks modal: filter presentation for targeted groups")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("E"), currentTheme.HelpDescStyle.Render("Export presentation to standalone single-file offline HTML deck")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("S"), currentTheme.HelpDescStyle.Render("Presentation stats: word count, 130 WPM speaking pace, metrics")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("A"), currentTheme.HelpDescStyle.Render("Toggle auto-advance / hands-free rehearsal pacing mode")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("y / Y"), currentTheme.HelpDescStyle.Render("Copy block text or runner output to clipboard via ANSI OSC 52")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("t, T, ctrl+t, f2"), currentTheme.HelpDescStyle.Render(fmt.Sprintf("Cycle color theme (%s)", currentTheme.Name))))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("r / R"), currentTheme.HelpDescStyle.Render("Reload deck from disk (live file watcher supported with -w)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("n"), currentTheme.HelpDescStyle.Render("Toggle private speaker notes overlay (hidden from audience)")))

	case 3:
		sb.WriteString(currentTheme.HelpHeaderStyle.Render("  IN-SLIDE LIVE MARKDOWN EDITOR") + "\n")
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("i"), currentTheme.HelpDescStyle.Render("Enter edit mode on the focused slide block")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("Enter"), currentTheme.HelpDescStyle.Render("Confirm edit, re-render markdown AST, and auto-save to disk")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("Esc"), currentTheme.HelpDescStyle.Render("Cancel edit and revert buffer to original block text")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("ctrl+n / ctrl+d"), currentTheme.HelpDescStyle.Render("Add new block below / Delete focused block")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("ctrl+k / ctrl+j"), currentTheme.HelpDescStyle.Render("Move block up / down within slide")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("u / ctrl+r"), currentTheme.HelpDescStyle.Render("Undo / Redo live block edits")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("ctrl+s"), currentTheme.HelpDescStyle.Render("Save file manually (auto-saves on confirm, align, and quit)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("ctrl+t / f2"), currentTheme.HelpDescStyle.Render("Cycle color theme on the fly while typing inside edit mode")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("q / ctrl+c"), currentTheme.HelpDescStyle.Render("Quit Termdeck (auto-saves any unsaved changes)")))

	case 4:
		sb.WriteString(currentTheme.HelpHeaderStyle.Render("  MARKDOWN AUTHORING CHEAT SHEET") + "\n")
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("deck init [name]"), currentTheme.HelpDescStyle.Render("Scaffold a new presentation starter template on CLI")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("---"), currentTheme.HelpDescStyle.Render("Slide separator — creates a new slide")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("# Title {#slug}"), currentTheme.HelpDescStyle.Render("Slide heading with custom anchor ID for branching")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("::branch [1] L -> id"), currentTheme.HelpDescStyle.Render("Decision branch option linking to target slide slug")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("::loop [r] L -> id"), currentTheme.HelpDescStyle.Render("Bounded cycle: max=3 next=exit_slug for finite iteration")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("::next slug"), currentTheme.HelpDescStyle.Render("Convergence: merges divergent branches back into common slide")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render(":::columns ... :::col"), currentTheme.HelpDescStyle.Render("Side-by-side responsive multi-column comparison grids")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("::tags dev, arch"), currentTheme.HelpDescStyle.Render("Audience tracks tagging (filter with -k, --track <name>)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("routes: in frontmatter"), currentTheme.HelpDescStyle.Render("Named guided talk paths: lightning: s1 -> s2 -> s3")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("```lang ... ```"), currentTheme.HelpDescStyle.Render("Syntax highlighted code block (run live with X)")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("> [!TIP] / > [!NOTE]"), currentTheme.HelpDescStyle.Render("Modern callout and admonition card containers")))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", currentTheme.HelpKeyStyle.Render("::notes Reminders"), currentTheme.HelpDescStyle.Render("Private speaker notes (toggle with 'n', hidden in presentation)")))
	}

	sb.WriteString("\n" + dimStyle.Render("  Tab / l / → : Next Tab  ·  Shift+Tab / h / ← : Prev Tab  ·  1-5 : Direct Tab  ·  Esc / ? : Close"))

	box := currentTheme.HelpBoxStyle.Width(boxW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
}

func renderProgressLine(curSlide, totalSlides, width int) string {
	return renderProgressLineWithStyle(curSlide, totalSlides, width, "line")
}

func renderProgressLineWithStyle(curSlide, totalSlides, width int, style string) string {
	if width <= 0 {
		return ""
	}
	fillCh, emptyCh := "─", "─"
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "blocks":
		fillCh, emptyCh = "█", "░"
	case "dots":
		fillCh, emptyCh = "●", "○"
	case "arrows":
		fillCh, emptyCh = "▸", "·"
	case "neon":
		fillCh, emptyCh = "▬", "·"
	}
	if totalSlides <= 0 {
		return currentTheme.ProgressLineDimStyle.Render(strings.Repeat(emptyCh, width))
	}
	if curSlide < 1 {
		curSlide = 1
	}
	if curSlide > totalSlides {
		curSlide = totalSlides
	}

	filled := int(float64(curSlide) / float64(totalSlides) * float64(width))
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	unfilled := width - filled

	var b strings.Builder
	if filled > 0 {
		b.WriteString(currentTheme.ProgressLineFilledStyle.Render(strings.Repeat(fillCh, filled)))
	}
	if unfilled > 0 {
		b.WriteString(currentTheme.ProgressLineDimStyle.Render(strings.Repeat(emptyCh, unfilled)))
	}
	return b.String()
}

func renderPaletteModal(e Editor, w, h int) string {
	boxW := 74
	if boxW > w-4 {
		boxW = w - 4
	}
	if boxW < 36 {
		boxW = 36
	}

	var sb strings.Builder
	title := currentTheme.HelpTitleStyle.Render("Command Palette")
	sb.WriteString(title + "\n")
	sb.WriteString(dimStyle.Render("Type to search actions · ↑/↓ navigate · Enter execute · Esc close") + "\n\n")

	promptPrefix := currentTheme.HelpKeyStyle.Bold(true).Render("> ")
	queryStr := e.PaletteQuery
	if queryStr == "" {
		sb.WriteString(promptPrefix + dimStyle.Render("type a command, shortcut, or category...") + "\n\n")
	} else {
		cursorChar := currentTheme.HelpKeyStyle.Render("█")
		sb.WriteString(promptPrefix + currentTheme.HelpDescStyle.Bold(true).Render(queryStr) + cursorChar + "\n\n")
	}

	matches := FilterPaletteCommands(e.PaletteQuery)
	if len(matches) == 0 {
		sb.WriteString(dimStyle.Render(fmt.Sprintf("  No commands matching %q\n", e.PaletteQuery)))
	} else {
		maxVisible := 8
		startIdx := 0
		if e.PaletteCursor >= maxVisible {
			startIdx = e.PaletteCursor - maxVisible + 1
		}
		endIdx := startIdx + maxVisible
		if endIdx > len(matches) {
			endIdx = len(matches)
		}

		if startIdx > 0 {
			sb.WriteString(dimStyle.Render("    ▲ more commands above") + "\n")
		}

		for i := startIdx; i < endIdx; i++ {
			cmd := matches[i]
			isCursor := i == e.PaletteCursor

			prefix := "  "
			if isCursor {
				prefix = currentTheme.HelpKeyStyle.Render("▶ ")
			}

			availTitleW := boxW - 28
			if availTitleW < 18 {
				availTitleW = 18
			}
			titleText := cmd.Title
			if len(titleText) > availTitleW {
				titleText = titleText[:availTitleW-3] + "..."
			}

			scBadge := currentTheme.HelpKeyStyle.Render(fmt.Sprintf("(%s)", cmd.Shortcut))
			catBadge := dimStyle.Render("[" + cmd.Category + "]")

			var lineStr string
			if isCursor {
				titleStyled := currentTheme.TableCellStyle.Bold(true).Render(titleText)
				lineStr = fmt.Sprintf("%s%-*s  %-15s %s", prefix, availTitleW, titleStyled, scBadge, catBadge)
			} else {
				titleStyled := dimStyle.Render(titleText)
				lineStr = fmt.Sprintf("%s%-*s  %-15s %s", prefix, availTitleW, titleStyled, scBadge, catBadge)
			}
			sb.WriteString(lineStr + "\n")
		}

		if endIdx < len(matches) {
			sb.WriteString(dimStyle.Render(fmt.Sprintf("    ▼ %d more commands below", len(matches)-endIdx)) + "\n")
		}
	}

	sb.WriteString("\n" + dimStyle.Render("Press Enter to execute  ·  Esc to cancel"))

	card := currentTheme.HelpBoxStyle.Width(boxW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderJumpModal(d Deck, e Editor, w, h int) string {
	boxW := 54
	if boxW > w-4 {
		boxW = w - 4
	}
	if boxW < 32 {
		boxW = 32
	}

	var sb strings.Builder
	title := currentTheme.HelpTitleStyle.Render("🔍 Jump to Slide")
	sb.WriteString(title + "\n")
	sb.WriteString(dimStyle.Render("Type slide number (1-"+fmt.Sprintf("%d", len(d.Slides))+") or title search:") + "\n\n")

	cursorDraft := e.Draft + currentTheme.LaserPointerStyle.Render("█")
	inputLine := currentTheme.TableHeaderStyle.Render("  > ") + cursorDraft
	sb.WriteString(inputLine + "\n\n")

	// Show matching or nearby slides preview
	query := strings.ToLower(strings.TrimSpace(e.Draft))
	var matches []int
	for idx, slide := range d.Slides {
		if query == "" {
			if len(matches) < 6 {
				matches = append(matches, idx)
			}
		} else {
			numStr := fmt.Sprintf("%d", idx+1)
			if strings.HasPrefix(numStr, query) || strings.Contains(strings.ToLower(slide.Title()), query) {
				if len(matches) < 6 {
					matches = append(matches, idx)
				}
			}
		}
	}

	for _, idx := range matches {
		slide := d.Slides[idx]
		t := slide.Title()
		if len(t) > 34 {
			t = t[:34] + "..."
		}
		mark := "  "
		if idx == e.SlideIdx {
			mark = currentTheme.LaserPointerStyle.Render("▶ ")
		}
		num := fmt.Sprintf("%2d. ", idx+1)
		line := mark + dimBoldStyle.Render(num) + currentTheme.TableCellStyle.Render(t)
		sb.WriteString(line + "\n")
	}

	sb.WriteString("\n" + dimStyle.Render("Press Enter to jump · Esc to cancel"))

	card := currentTheme.HelpBoxStyle.Width(boxW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderOverviewModal(d Deck, e Editor, w, h int) string {
	totalSlides := len(d.Slides)
	if totalSlides == 0 {
		return ""
	}

	modalW := w - 4
	if modalW > 84 {
		modalW = 84
	}
	if modalW < 36 {
		modalW = 36
	}

	cols := 3
	if modalW < 54 {
		cols = 1
	} else if modalW < 74 {
		cols = 2
	}

	// Width of each card
	cardW := (modalW - 6 - (cols-1)*2) / cols
	if cardW < 18 {
		cardW = 18
	}

	cursor := e.OverviewCursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= totalSlides {
		cursor = totalSlides - 1
	}

	cursorRow := cursor / cols
	totalRows := (totalSlides + cols - 1) / cols

	// Determine how many rows we can display
	maxVisibleRows := (h - 9) / 4
	if maxVisibleRows < 1 {
		maxVisibleRows = 1
	}
	if maxVisibleRows > 4 {
		maxVisibleRows = 4
	}

	startRow := 0
	if cursorRow >= maxVisibleRows {
		startRow = cursorRow - maxVisibleRows + 1
	}
	endRow := startRow + maxVisibleRows
	if endRow > totalRows {
		endRow = totalRows
	}

	var sb strings.Builder
	title := currentTheme.HelpTitleStyle.Render("🗂  Slide Overview & Grid Sorter")
	sb.WriteString(title + "\n")
	sb.WriteString(dimStyle.Render(fmt.Sprintf("%d slides · slide %d/%d selected", totalSlides, cursor+1, totalSlides)) + "\n\n")

	if startRow > 0 {
		sb.WriteString(dimStyle.Render("  ▲  more slides above") + "\n")
	}

	for r := startRow; r < endRow; r++ {
		var rowCards []string
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			if idx >= totalSlides {
				emptyStyle := lipgloss.NewStyle().Width(cardW + 2)
				rowCards = append(rowCards, emptyStyle.Render(""))
				continue
			}

			slide := d.Slides[idx]
			isCursor := idx == cursor
			isCurrent := idx == e.SlideIdx

			// Header line: #N and badges
			numStr := fmt.Sprintf("#%d", idx+1)
			if isCursor {
				numStr = "▶ " + numStr
			} else {
				numStr = "  " + numStr
			}
			if isCurrent {
				numStr += " " + currentTheme.ProgressLineFilledStyle.Render("●")
			}

			// Title line: truncated
			titleText := slide.Title()
			maxTitleLen := cardW - 4
			if maxTitleLen < 8 {
				maxTitleLen = 8
			}
			if len(titleText) > maxTitleLen {
				titleText = titleText[:maxTitleLen-3] + "..."
			}

			// Summary line: blks, code, etc.
			sumText := slide.Summary()
			if len(slide.Tags) > 0 {
				sumText = "[" + strings.Join(slide.Tags, ",") + "] " + sumText
			}
			maxSumLen := cardW - 4
			if maxSumLen < 8 {
				maxSumLen = 8
			}
			if len(sumText) > maxSumLen {
				sumText = sumText[:maxSumLen-3] + "..."
			}

			var cardContent string
			if isCursor {
				cardContent = currentTheme.HelpKeyStyle.Render(numStr) + "\n" +
					dimBoldStyle.Render(titleText) + "\n" +
					dimStyle.Render(sumText)
			} else if isCurrent {
				cardContent = currentTheme.HelpDescStyle.Render(numStr) + "\n" +
					currentTheme.TableCellStyle.Render(titleText) + "\n" +
					dimStyle.Render(sumText)
			} else {
				cardContent = dimBoldStyle.Render(numStr) + "\n" +
					currentTheme.TableCellStyle.Render(titleText) + "\n" +
					dimStyle.Render(sumText)
			}

			// Border
			cardBorder := lipgloss.RoundedBorder()
			borderColor := lipgloss.Color(currentTheme.DimTrack)
			if isCursor {
				borderColor = lipgloss.Color(currentTheme.Laser)
			} else if isCurrent {
				borderColor = lipgloss.Color(currentTheme.Success)
			}

			cStyle := lipgloss.NewStyle().
				Border(cardBorder).
				BorderForeground(borderColor).
				Width(cardW).
				Height(3).
				Padding(0, 1)

			rowCards = append(rowCards, cStyle.Render(cardContent))
		}
		sb.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, rowCards...) + "\n")
	}

	if endRow < totalRows {
		sb.WriteString(dimStyle.Render("  ▼  more slides below") + "\n")
	}

	sb.WriteString("\n" + dimStyle.Render("←/→/↑/↓ or hjkl: navigate · Enter/Space: jump to slide · Esc/o: close"))

	card := currentTheme.HelpBoxStyle.Width(modalW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderStatsModal(d Deck, e Editor, w, h int) string {
	modalW := 66
	if modalW > w-4 {
		modalW = w - 4
	}
	if modalW < 36 {
		modalW = 36
	}

	stats := CalculateStats(&d, e.SlideIdx)
	var sb strings.Builder

	title := currentTheme.HelpTitleStyle.Render("📊 Presentation Statistics & Deck Metrics")
	sb.WriteString(title + "\n\n")

	sb.WriteString(currentTheme.HelpHeaderStyle.Render("  DECK METRICS") + "\n")
	durStr := fmt.Sprintf("~%d min %02d sec (130 WPM)", stats.EstDurationMin, stats.EstDurationSec)
	sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Total Slides:"), currentTheme.TableCellStyle.Render(fmt.Sprintf("%d slides · %d blocks", stats.TotalSlides, stats.TotalBlocks))))
	sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Total Word Count:"), currentTheme.TableCellStyle.Render(fmt.Sprintf("%d words", stats.TotalWords))))
	if stats.NotesWords > 0 {
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Speaker Notes:"), currentTheme.TableCellStyle.Render(fmt.Sprintf("%d words", stats.NotesWords))))
	}
	sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Est. Speaking Time:"), currentTheme.LaserPointerStyle.Render(durStr)))

	sb.WriteString("\n" + currentTheme.HelpHeaderStyle.Render("  TECHNICAL DENSITY") + "\n")
	sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Code Blocks:"), currentTheme.TableCellStyle.Render(fmt.Sprintf("%d blocks (%d code lines)", stats.CodeBlocks, stats.CodeLines))))
	sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Tables & Callouts:"), currentTheme.TableCellStyle.Render(fmt.Sprintf("%d tables · %d callouts", stats.TableBlocks, stats.CalloutBlocks))))
	sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Media & Dividers:"), currentTheme.TableCellStyle.Render(fmt.Sprintf("%d image cards · %d dividers", stats.ImageBlocks, stats.DividerBlocks))))

	sb.WriteString("\n" + currentTheme.HelpHeaderStyle.Render("  SPRINT TASK COMPLETION") + "\n")
	if stats.TaskTotal > 0 {
		bar := RenderProgressBar(stats.TaskPercent, 14, currentTheme.Success, currentTheme.DimTrack)
		taskStr := fmt.Sprintf("%s  %d/%d completed (%.1f%%)", bar, stats.TaskCompleted, stats.TaskTotal, stats.TaskPercent)
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Checklist Velocity:"), currentTheme.TableCellStyle.Render(taskStr)))
	} else {
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Checklist Velocity:"), dimStyle.Render("no task checklists found")))
	}

	if stats.TotalSlides > 0 {
		sb.WriteString("\n" + currentTheme.HelpHeaderStyle.Render("  ACTIVE SLIDE") + "\n")
		slideTitle := stats.CurrentSlideTitle
		if len(slideTitle) > 34 {
			slideTitle = slideTitle[:34] + "..."
		}
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Active Slide:"), currentTheme.TableHeaderStyle.Render(fmt.Sprintf("#%d: %s", stats.CurrentSlideIdx+1, slideTitle))))
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", dimBoldStyle.Render("Slide Breakdown:"), currentTheme.TableCellStyle.Render(fmt.Sprintf("%d blocks · %d words", stats.CurrentSlideBlocks, stats.CurrentSlideWords))))
	}

	sb.WriteString("\n" + dimStyle.Render("Press Esc, S, or q to close"))

	card := currentTheme.HelpBoxStyle.Width(modalW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderGraphModal(d Deck, e Editor, w, h int) string {
	totalSlides := len(d.Slides)
	if totalSlides == 0 {
		return ""
	}

	modalW := w - 4
	if modalW > 92 {
		modalW = 92
	}
	if modalW < 44 {
		modalW = 44
	}

	filtered := e.filterGraphSlides(&d)
	totalFiltered := len(filtered)

	cursor := e.GraphMapCursor
	if cursor < 0 {
		cursor = 0
	}
	if totalFiltered > 0 && cursor >= totalFiltered {
		cursor = totalFiltered - 1
	}

	g := BuildGraph(d)

	var sb strings.Builder

	// Header: Title & View Mode Tabs
	title := currentTheme.HelpTitleStyle.Render("🗺  Presentation Topology Map (DAG)")

	activeTabStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ffffff")).Background(lipgloss.Color(currentTheme.Accent)).Padding(0, 1)
	tabTree := "[1: Tree Flow]"
	tabList := "[2: Detailed List]"
	tabTopo := "[3: Topology Metrics]"
	switch e.GraphMapViewMode {
	case 0:
		tabTree = activeTabStyle.Render(tabTree)
		tabList = dimStyle.Render(tabList)
		tabTopo = dimStyle.Render(tabTopo)
	case 1:
		tabTree = dimStyle.Render(tabTree)
		tabList = activeTabStyle.Render(tabList)
		tabTopo = dimStyle.Render(tabTopo)
	case 2:
		tabTree = dimStyle.Render(tabTree)
		tabList = dimStyle.Render(tabList)
		tabTopo = activeTabStyle.Render(tabTopo)
	}

	sb.WriteString(title + "   " + fmt.Sprintf("%s  %s  %s\n", tabTree, tabList, tabTopo))

	// Traversal breadcrumbs
	if len(e.History) > 0 {
		var pathParts []string
		for _, hIdx := range e.History {
			pathParts = append(pathParts, fmt.Sprintf("[%02d]", hIdx+1))
		}
		pathParts = append(pathParts, fmt.Sprintf("[%02d]", e.SlideIdx+1))
		pathStr := strings.Join(pathParts, " ──► ")
		sb.WriteString(dimBoldStyle.Render("Path: ") + currentTheme.TableCellStyle.Render(pathStr) + "\n")
	}

	// Search / Filter Status Line
	if e.GraphMapFiltering {
		sb.WriteString(currentTheme.HelpKeyStyle.Render("Search:") + " " + currentTheme.TableCellStyle.Render(e.GraphMapFilter) + currentTheme.LaserPointerStyle.Render("█") + dimStyle.Render(" (press Enter or Esc to confirm)") + "\n")
	} else if e.GraphMapFilter != "" {
		sb.WriteString(dimBoldStyle.Render("Filter:") + " " + currentTheme.TableCellStyle.Render(fmt.Sprintf("%q", e.GraphMapFilter)) + " " + dimStyle.Render(fmt.Sprintf("(%d/%d matches · 'c': clear · '/': edit)", totalFiltered, totalSlides)) + "\n")
	}

	// Context Metadata
	if e.ActiveTrack != "" {
		matching := len(d.SlideIndicesForTag(e.ActiveTrack))
		sb.WriteString(currentTheme.TableHeaderStyle.Render(fmt.Sprintf("★ Track: %s (%d/%d slides tagged)", e.ActiveTrack, matching, totalSlides)) + "  ")
	}
	if e.ActiveRoute != "" {
		indices := d.RouteSlideIndices(e.ActiveRoute)
		sb.WriteString(currentTheme.ProgressLineFilledStyle.Render(fmt.Sprintf("⚡ Route: %s (step %d/%d)", e.ActiveRoute, e.RouteStep+1, len(indices))))
	}
	if e.ActiveTrack != "" || e.ActiveRoute != "" {
		sb.WriteString("\n")
	}

	if e.GraphMapViewMode == 2 {
		// MODE 2: TOPOLOGY METRICS DASHBOARD
		topo := g.AnalyzeTopology()

		sb.WriteString("\n")
		sb.WriteString(currentTheme.TableHeaderStyle.Render("📊 Structural Telemetry & Complexity") + "\n")
		sb.WriteString(dimStyle.Render(strings.Repeat("─", modalW-8)) + "\n")

		// Overview stats
		sb.WriteString(fmt.Sprintf("  • Total Slides:       %s   Total Edges: %s\n",
			currentTheme.HelpKeyStyle.Render(fmt.Sprintf("%d", topo.TotalNodes)),
			currentTheme.TableCellStyle.Render(fmt.Sprintf("%d (%d linear, %d branch, %d loop, %d exit, %d next)",
				topo.TotalEdges, topo.LinearEdges, topo.BranchEdges, topo.LoopEdges, topo.LoopExitEdges, topo.NextEdges))))

		// Branching & cyclomatic complexity
		complexityRating := "Linear (sequential)"
		if topo.CyclomaticComplexity > 8 {
			complexityRating = "High non-linearity (rich graph)"
		} else if topo.CyclomaticComplexity > 4 {
			complexityRating = "Moderate branching (multi-path)"
		} else if topo.CyclomaticComplexity > 1 {
			complexityRating = "Low branching"
		}

		sb.WriteString(fmt.Sprintf("  • Cyclomatic M:       %s %s\n",
			currentTheme.HelpKeyStyle.Render(fmt.Sprintf("M=%d", topo.CyclomaticComplexity)),
			dimStyle.Render("("+complexityRating+")")))

		sb.WriteString(fmt.Sprintf("  • Branching Factor:   %s\n\n",
			currentTheme.TableCellStyle.Render(fmt.Sprintf("%.2f transitions / slide", topo.BranchingFactor))))

		sb.WriteString(currentTheme.TableHeaderStyle.Render("🌿 Decision Points, Joins & Terminal Sinks") + "\n")
		sb.WriteString(dimStyle.Render(strings.Repeat("─", modalW-8)) + "\n")

		// Roots & Sinks
		var rootStr []string
		for _, r := range topo.RootNodes {
			if r < totalSlides {
				rootStr = append(rootStr, fmt.Sprintf("[%02d: %s]", r+1, d.Slides[r].Title()))
			}
		}
		if len(rootStr) == 0 {
			rootStr = append(rootStr, "[01]")
		}
		sb.WriteString(fmt.Sprintf("  • Entry / Roots:      %s\n", currentTheme.TableCellStyle.Render(strings.Join(rootStr, ", "))))

		var sinkStr []string
		for _, s := range topo.SinkNodes {
			if s < totalSlides {
				sinkStr = append(sinkStr, fmt.Sprintf("[%02d: %s]", s+1, d.Slides[s].Title()))
			}
		}
		if len(sinkStr) == 0 {
			sinkStr = append(sinkStr, "none")
		}
		sb.WriteString(fmt.Sprintf("  • Sinks / Terminals:  %s\n", currentTheme.TableCellStyle.Render(strings.Join(sinkStr, ", "))))

		// Forks & Joins
		var forkStr []string
		for _, f := range topo.ForkNodes {
			if f < totalSlides {
				forkStr = append(forkStr, fmt.Sprintf("[%02d]", f+1))
			}
		}
		sb.WriteString(fmt.Sprintf("  • Decision Forks:     %s\n",
			currentTheme.TableCellStyle.Render(fmt.Sprintf("%d fork%s %s", len(topo.ForkNodes), plural(len(topo.ForkNodes)), strings.Join(forkStr, ", ")))))

		var joinStr []string
		for _, j := range topo.JoinNodes {
			if j < totalSlides {
				joinStr = append(joinStr, fmt.Sprintf("[%02d]", j+1))
			}
		}
		sb.WriteString(fmt.Sprintf("  • Convergence Joins: %s\n\n",
			currentTheme.TableCellStyle.Render(fmt.Sprintf("%d join%s %s", len(topo.JoinNodes), plural(len(topo.JoinNodes)), strings.Join(joinStr, ", ")))))

		// Longest path
		sb.WriteString(currentTheme.TableHeaderStyle.Render("📏 Presentation Diameter (Longest Acyclic Path)") + "\n")
		sb.WriteString(dimStyle.Render(strings.Repeat("─", modalW-8)) + "\n")
		sb.WriteString(fmt.Sprintf("  • Maximum Depth:      %s\n",
			currentTheme.HelpKeyStyle.Render(fmt.Sprintf("%d hops (%d slides)", topo.MaxDepth, len(topo.LongestPath)))))

		if len(topo.LongestPath) > 0 {
			var pathVisual []string
			for _, pIdx := range topo.LongestPath {
				if pIdx < totalSlides {
					slug := d.Slides[pIdx].ID
					if slug == "" {
						slug = d.Slides[pIdx].Slug()
					}
					if len(slug) > 10 {
						slug = slug[:10]
					}
					pathVisual = append(pathVisual, fmt.Sprintf("[%02d:%s]", pIdx+1, slug))
				}
			}
			maxShow := 6
			if len(pathVisual) > maxShow {
				pathVisual = append(pathVisual[:maxShow-1], fmt.Sprintf("... (+%d more)", len(pathVisual)-maxShow+1))
			}
			sb.WriteString(fmt.Sprintf("  • Sequence:           %s\n",
				currentTheme.TableCellStyle.Render(strings.Join(pathVisual, " ──► "))))
		}
	} else if e.GraphMapViewMode == 1 {
		// MODE 1: DETAILED LIST VIEW
		maxRows := (h - 10) / 2
		if maxRows < 3 {
			maxRows = 3
		}
		if maxRows > 12 {
			maxRows = 12
		}

		start := 0
		if cursor >= maxRows {
			start = cursor - maxRows + 1
		}
		end := start + maxRows
		if end > totalFiltered {
			end = totalFiltered
		}

		if totalFiltered == 0 {
			sb.WriteString("\n  " + dimStyle.Render("No slides match filter. Press 'c' to clear filter or '/' to search.") + "\n\n")
		} else {
			if start > 0 {
				sb.WriteString(dimStyle.Render("  ▲  more slides above") + "\n")
			}

			for fIdx := start; fIdx < end; fIdx++ {
				i := filtered[fIdx]
				node := g.Nodes[i]
				isCursor := fIdx == cursor
				isActive := i == e.SlideIdx
				isTrackNode := e.ActiveTrack != "" && d.Slides[i].HasTag(e.ActiveTrack)

				pointer := "  "
				if isCursor {
					pointer = currentTheme.LaserPointerStyle.Render("▶ ")
				}

				numBadge := fmt.Sprintf("[%02d]", i+1)
				if isActive {
					numBadge += " " + currentTheme.ProgressLineFilledStyle.Render("●")
				}
				if isTrackNode {
					numBadge += " " + currentTheme.TableHeaderStyle.Render("★")
				}

				t := node.Title
				maxTLen := modalW - 32
				if maxTLen < 12 {
					maxTLen = 12
				}
				if len(t) > maxTLen {
					t = t[:maxTLen-3] + "..."
				}

				var line string
				if isCursor {
					line = pointer + currentTheme.HelpKeyStyle.Render(numBadge) + " " + currentTheme.H1Style.Render(t)
				} else if isTrackNode {
					line = pointer + currentTheme.TableHeaderStyle.Render(numBadge) + " " + currentTheme.TableHeaderStyle.Render(t)
				} else {
					line = pointer + dimBoldStyle.Render(numBadge) + " " + currentTheme.TableCellStyle.Render(t)
				}
				if node.ID != "" {
					line += " " + currentTheme.HelpDescStyle.Render("#"+node.ID)
				}
				sb.WriteString(line + "\n")

				// Telemetry: in/out edges and distance from active slide
				var detailParts []string
				detailParts = append(detailParts, fmt.Sprintf("in: %d · out: %d", len(node.InEdges), len(node.OutEdges)))

				if i == e.SlideIdx {
					detailParts = append(detailParts, currentTheme.ProgressLineFilledStyle.Render("(current slide)"))
				} else {
					path := g.ShortestPath(e.SlideIdx, i)
					if len(path) > 1 {
						detailParts = append(detailParts, currentTheme.TableHeaderStyle.Render(fmt.Sprintf("%d hops from current", len(path)-1)))
					} else {
						detailParts = append(detailParts, dimStyle.Render("unreachable from current"))
					}
				}
				if len(node.Tags) > 0 {
					detailParts = append(detailParts, dimStyle.Render("["+strings.Join(node.Tags, ",")+"]"))
				}
				sb.WriteString("       " + strings.Join(detailParts, "  ·  ") + "\n")
			}

			if end < totalFiltered {
				sb.WriteString(dimStyle.Render("  ▼  more slides below") + "\n")
			}
		}
	} else {
		// MODE 0: TREE / FLOW VIEW
		maxRows := (h - 10) / 2
		if maxRows < 3 {
			maxRows = 3
		}
		if maxRows > 12 {
			maxRows = 12
		}

		start := 0
		if cursor >= maxRows {
			start = cursor - maxRows + 1
		}
		end := start + maxRows
		if end > totalFiltered {
			end = totalFiltered
		}

		if totalFiltered == 0 {
			sb.WriteString("\n  " + dimStyle.Render("No slides match filter. Press 'c' to clear filter or '/' to search.") + "\n\n")
		} else {
			if start > 0 {
				sb.WriteString(dimStyle.Render("  ▲  more slides above") + "\n")
			}

			for fIdx := start; fIdx < end; fIdx++ {
				i := filtered[fIdx]
				node := g.Nodes[i]
				isCursor := fIdx == cursor
				isActive := i == e.SlideIdx
				isTrackNode := e.ActiveTrack != "" && d.Slides[i].HasTag(e.ActiveTrack)
				routeStep := -1
				if e.ActiveRoute != "" {
					for sIdx, rIdx := range d.RouteSlideIndices(e.ActiveRoute) {
						if rIdx == i {
							routeStep = sIdx + 1
							break
						}
					}
				}

				pointer := "  "
				if isCursor {
					pointer = currentTheme.LaserPointerStyle.Render("▶ ")
				}

				numBadge := fmt.Sprintf("[%02d]", i+1)
				if isActive {
					numBadge += " " + currentTheme.ProgressLineFilledStyle.Render("●")
				}
				if isTrackNode {
					numBadge += " " + currentTheme.TableHeaderStyle.Render("★")
				}
				if routeStep > 0 {
					numBadge += " " + currentTheme.ProgressLineFilledStyle.Render(fmt.Sprintf("#%d", routeStep))
				}

				t := node.Title
				maxTLen := modalW - 24
				if maxTLen < 12 {
					maxTLen = 12
				}
				if len(t) > maxTLen {
					t = t[:maxTLen-3] + "..."
				}

				var line string
				if isCursor {
					line = pointer + currentTheme.HelpKeyStyle.Render(numBadge) + " " + currentTheme.H1Style.Render(t)
				} else if isTrackNode {
					line = pointer + currentTheme.TableHeaderStyle.Render(numBadge) + " " + currentTheme.TableHeaderStyle.Render(t)
				} else {
					line = pointer + dimBoldStyle.Render(numBadge) + " " + currentTheme.TableCellStyle.Render(t)
				}

				if node.ID != "" {
					line += " " + currentTheme.HelpDescStyle.Render("#"+node.ID)
				}
				sb.WriteString(line + "\n")

				// Render edges / branches for this node
				if len(node.OutEdges) > 0 {
					var edgeStrs []string
					for _, edge := range node.OutEdges {
						switch edge.Kind {
						case EdgeLinear:
							targetName := "end"
							if edge.ToIndex >= 0 && edge.ToIndex < len(g.Nodes) {
								targetName = fmt.Sprintf("[%02d]", edge.ToIndex+1)
							}
							edgeStrs = append(edgeStrs, fmt.Sprintf("──► %s", targetName))
						case EdgeBranch:
							targetName := edge.TargetID
							if edge.ToIndex >= 0 && edge.ToIndex < len(g.Nodes) {
								targetName = fmt.Sprintf("[%02d]", edge.ToIndex+1)
							}
							edgeStrs = append(edgeStrs, fmt.Sprintf("[%s] ──► %s", edge.Key, targetName))
						case EdgeLoop:
							targetName := edge.TargetID
							if edge.ToIndex >= 0 && edge.ToIndex < len(g.Nodes) {
								targetName = fmt.Sprintf("[%02d]", edge.ToIndex+1)
							}
							keyStr := ""
							if edge.Key != "" {
								keyStr = fmt.Sprintf("[%s] ", edge.Key)
							}
							edgeStrs = append(edgeStrs, fmt.Sprintf("⟳ %s──► %s", keyStr, targetName))
						case EdgeLoopExit:
							targetName := edge.TargetID
							if edge.ToIndex >= 0 && edge.ToIndex < len(g.Nodes) {
								targetName = fmt.Sprintf("[%02d]", edge.ToIndex+1)
							}
							edgeStrs = append(edgeStrs, fmt.Sprintf("exit ──► %s", targetName))
						case EdgeNext:
							targetName := edge.TargetID
							if edge.ToIndex >= 0 && edge.ToIndex < len(g.Nodes) {
								targetName = fmt.Sprintf("[%02d]", edge.ToIndex+1)
							}
							edgeStrs = append(edgeStrs, fmt.Sprintf("next ──► %s", targetName))
						}
					}
					if len(edgeStrs) > 0 {
						sb.WriteString("       " + dimStyle.Render(strings.Join(edgeStrs, "  ·  ")) + "\n")
					}
				} else if i+1 == totalSlides {
					sb.WriteString("       " + dimStyle.Render("└──► (terminal slide)") + "\n")
				}
			}

			if end < totalFiltered {
				sb.WriteString(dimStyle.Render("  ▼  more slides below") + "\n")
			}
		}
	}

	sb.WriteString("\n" + dimStyle.Render("v: mode  ·  /: search  ·  t: track  ·  y: copy Mermaid  ·  d: copy DOT  ·  w: waypoint  ·  Enter: jump  ·  Esc: close"))

	card := currentTheme.HelpBoxStyle.Width(modalW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderTrackModal(d Deck, e Editor, w, h int) string {
	tags := d.AllTags()
	totalOptions := len(tags) + 1

	modalW := 62
	if modalW > w-4 {
		modalW = w - 4
	}
	if modalW < 36 {
		modalW = 36
	}

	var sb strings.Builder
	title := currentTheme.HelpTitleStyle.Render("🎯  Audience Tracks & Subgraph Filtering")
	sb.WriteString(title + "\n")
	sb.WriteString(dimStyle.Render("Filter presentation navigation and DAG exploration to a specific track:") + "\n\n")

	cursor := e.TrackCursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= totalOptions {
		cursor = totalOptions - 1
	}

	// Option 0: All Slides
	isAllCursor := cursor == 0
	isAllActive := e.ActiveTrack == ""
	allPtr := "  "
	if isAllCursor {
		allPtr = currentTheme.LaserPointerStyle.Render("▶ ")
	}
	allKey := "[0]"
	allLabel := fmt.Sprintf("All Slides (%d slides)", len(d.Slides))
	if isAllActive {
		allLabel += "  " + currentTheme.ProgressLineFilledStyle.Render("● active")
	}
	if isAllCursor {
		sb.WriteString(allPtr + currentTheme.HelpKeyStyle.Render(allKey) + "  " + currentTheme.H1Style.Render(allLabel) + "\n")
	} else {
		sb.WriteString(allPtr + dimBoldStyle.Render(allKey) + "  " + currentTheme.TableCellStyle.Render(allLabel) + "\n")
	}

	// Tag options
	for i, tag := range tags {
		optIdx := i + 1
		isCursor := cursor == optIdx
		isActive := strings.EqualFold(e.ActiveTrack, tag)

		ptr := "  "
		if isCursor {
			ptr = currentTheme.LaserPointerStyle.Render("▶ ")
		}

		keyBadge := fmt.Sprintf("[%d]", optIdx)
		if optIdx > 9 {
			keyBadge = "   "
		}

		matchingCount := len(d.SlideIndicesForTag(tag))
		label := fmt.Sprintf("%-16s (%d slides)", tag, matchingCount)
		if isActive {
			label += "  " + currentTheme.ProgressLineFilledStyle.Render("● active")
		}

		if isCursor {
			sb.WriteString(ptr + currentTheme.HelpKeyStyle.Render(keyBadge) + "  " + currentTheme.H1Style.Render(label) + "\n")
		} else {
			sb.WriteString(ptr + dimBoldStyle.Render(keyBadge) + "  " + currentTheme.TableCellStyle.Render(label) + "\n")
		}
	}

	sb.WriteString("\n" + dimStyle.Render("0-9: quick select  ·  ▲/▼ or j/k: navigate  ·  Enter: apply  ·  Esc: close"))

	card := currentTheme.HelpBoxStyle.Width(modalW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderRouteModal(d Deck, e Editor, w, h int) string {
	routeNames := d.AllRouteNames()
	totalOptions := len(routeNames) + 1

	modalW := 68
	if modalW > w-4 {
		modalW = w - 4
	}
	if modalW < 36 {
		modalW = 36
	}

	var sb strings.Builder
	title := currentTheme.HelpTitleStyle.Render("🛣️   Preset Graph Routes & Guided Paths")
	sb.WriteString(title + "\n")
	sb.WriteString(dimStyle.Render("Select a pre-planned presentation path through the directed graph:") + "\n\n")

	cursor := e.RouteCursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= totalOptions {
		cursor = totalOptions - 1
	}

	// Option 0: None (Free graph navigation)
	isNoneCursor := cursor == 0
	isNoneActive := e.ActiveRoute == ""
	nonePtr := "  "
	if isNoneCursor {
		nonePtr = currentTheme.LaserPointerStyle.Render("▶ ")
	}
	noneKey := "[0]"
	noneLabel := "Free Graph Navigation (no route constraint)"
	if isNoneActive {
		noneLabel += "  " + currentTheme.ProgressLineFilledStyle.Render("● active")
	}
	if isNoneCursor {
		sb.WriteString(nonePtr + currentTheme.HelpKeyStyle.Render(noneKey) + "  " + currentTheme.H1Style.Render(noneLabel) + "\n")
	} else {
		sb.WriteString(nonePtr + dimBoldStyle.Render(noneKey) + "  " + currentTheme.TableCellStyle.Render(noneLabel) + "\n")
	}

	if len(routeNames) == 0 {
		sb.WriteString("\n" + dimStyle.Render("  No preset routes defined.") + "\n")
		sb.WriteString(dimStyle.Render("  Add in frontmatter (`routes:`) or `::route <name>: s1 -> s2`.") + "\n")
	}

	// Routes
	for i, name := range routeNames {
		optIdx := i + 1
		isCursor := cursor == optIdx
		isActive := strings.EqualFold(e.ActiveRoute, name)

		ptr := "  "
		if isCursor {
			ptr = currentTheme.LaserPointerStyle.Render("▶ ")
		}

		keyBadge := fmt.Sprintf("[%d]", optIdx)
		if optIdx > 9 {
			keyBadge = "   "
		}

		indices := d.RouteSlideIndices(name)
		stepCount := len(indices)

		totalWords := 0
		for _, sIdx := range indices {
			if sIdx >= 0 && sIdx < len(d.Slides) {
				for _, b := range d.Slides[sIdx].Blocks {
					totalWords += len(strings.Fields(b.Text))
					for _, l := range b.Lines {
						totalWords += len(strings.Fields(l))
					}
				}
			}
		}
		estMin := (totalWords + 129) / 130
		if estMin < 1 && stepCount > 0 {
			estMin = 1
		}

		label := fmt.Sprintf("%-14s (%d slides · ~%d min)", name, stepCount, estMin)
		if isActive {
			label += "  " + currentTheme.ProgressLineFilledStyle.Render("● active")
		}

		if isCursor {
			sb.WriteString(ptr + currentTheme.HelpKeyStyle.Render(keyBadge) + "  " + currentTheme.H1Style.Render(label) + "\n")
		} else {
			sb.WriteString(ptr + dimBoldStyle.Render(keyBadge) + "  " + currentTheme.TableCellStyle.Render(label) + "\n")
		}

		var stepNames []string
		for _, sIdx := range indices {
			if sIdx >= 0 && sIdx < len(d.Slides) {
				t := d.Slides[sIdx].Title()
				if len(t) > 12 {
					t = t[:12] + "…"
				}
				stepNames = append(stepNames, fmt.Sprintf("[%02d:%s]", sIdx+1, t))
			}
		}
		if len(stepNames) > 0 {
			preview := "      " + strings.Join(stepNames, " ──► ")
			if len(preview) > modalW-4 {
				preview = preview[:modalW-5] + "…"
			}
			sb.WriteString(dimStyle.Render(preview) + "\n")
		}
	}

	sb.WriteString("\n" + dimStyle.Render("0-9: quick select  ·  ▲/▼ or j/k: navigate  ·  Enter: apply  ·  Esc: close"))

	card := currentTheme.HelpBoxStyle.Width(modalW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderHistoryModal(d Deck, e Editor, w, h int) string {
	modalW := 68
	if modalW > w-4 {
		modalW = w - 4
	}
	if modalW < 36 {
		modalW = 36
	}

	var sb strings.Builder
	title := currentTheme.HelpTitleStyle.Render("⏮   Presentation Traversal History (Reflog)")
	sb.WriteString(title + "\n")
	sb.WriteString(dimStyle.Render("Your path through the directed graph (rewind or jump to any step):") + "\n\n")

	totalSteps := len(e.History) + 1
	cursor := e.HistoryCursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= totalSteps {
		cursor = totalSteps - 1
	}

	if len(e.History) == 0 {
		curTitle := "Slide"
		if e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) {
			curTitle = d.Slides[e.SlideIdx].Title()
		}
		sb.WriteString("  " + currentTheme.HelpKeyStyle.Render("[1]") + "  " + currentTheme.H1Style.Render(fmt.Sprintf("[%02d] %s", e.SlideIdx+1, curTitle)) + "  " + currentTheme.ProgressLineFilledStyle.Render("● CURRENT") + "\n\n")
		sb.WriteString(dimStyle.Render("  You are at the start of your presentation traversal.\n  Taking branches (1-9) or links builds your history stack.\n"))
	} else {
		for i := 0; i < totalSteps; i++ {
			isCurrent := i == len(e.History)
			isCursor := cursor == i
			sIdx := e.SlideIdx
			if !isCurrent {
				sIdx = e.History[i]
			}

			sTitle := "Slide"
			sID := ""
			if sIdx >= 0 && sIdx < len(d.Slides) {
				sTitle = d.Slides[sIdx].Title()
				sID = d.Slides[sIdx].ID
			}

			ptr := "  "
			if isCursor {
				ptr = currentTheme.LaserPointerStyle.Render("▶ ")
			}

			keyBadge := fmt.Sprintf("[%d]", i+1)
			if i >= 9 {
				keyBadge = "   "
			}
			if isCurrent {
				keyBadge = "[•]"
			}

			label := fmt.Sprintf("[%02d] %s", sIdx+1, sTitle)
			if sID != "" {
				label += "  #" + sID
			}
			if isCurrent {
				label += "  " + currentTheme.ProgressLineFilledStyle.Render("● CURRENT")
			} else {
				stepsBack := len(e.History) - i
				label += "  " + dimStyle.Render(fmt.Sprintf("(%d step%s back)", stepsBack, plural(stepsBack)))
			}

			if isCursor {
				sb.WriteString(ptr + currentTheme.HelpKeyStyle.Render(keyBadge) + "  " + currentTheme.H1Style.Render(label) + "\n")
			} else {
				sb.WriteString(ptr + dimBoldStyle.Render(keyBadge) + "  " + currentTheme.TableCellStyle.Render(label) + "\n")
			}
		}
	}

	sb.WriteString("\n" + dimStyle.Render("1-9: rewind to step  ·  ▲/▼ or j/k: navigate  ·  Enter: jump  ·  c: clear  ·  Esc/H: close"))

	card := currentTheme.HelpBoxStyle.Width(modalW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderBranchHUDModal(d Deck, e Editor, w, h int) string {
	modalW := 74
	if modalW > w-4 {
		modalW = w - 4
	}
	if modalW < 36 {
		modalW = 36
	}

	options := GetForkOptions(e.SlideIdx, d, e.ActiveTrack, e.ActiveRoute)
	var sb strings.Builder

	curTitle := "Slide"
	if e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) {
		curTitle = d.Slides[e.SlideIdx].Title()
	}
	title := currentTheme.HelpTitleStyle.Render("⚡   Branch Decision Fork HUD")
	sb.WriteString(title + "\n")
	sb.WriteString(dimStyle.Render(fmt.Sprintf("From [%02d] %s  ·  Select outgoing path:", e.SlideIdx+1, curTitle)) + "\n\n")

	if len(options) == 0 {
		sb.WriteString(dimStyle.Render("  No outgoing branches or links from this slide.\n  (Terminal slide in presentation topology)\n\n"))
	} else {
		cursor := e.BranchHUDCursor
		if cursor < 0 {
			cursor = 0
		}
		if cursor >= len(options) {
			cursor = len(options) - 1
		}

		for i, opt := range options {
			isCursor := cursor == i
			ptr := "  "
			if isCursor {
				ptr = currentTheme.LaserPointerStyle.Render("▶ ")
			}

			keyBadge := fmt.Sprintf("[%s]", opt.Key)
			targetLabel := fmt.Sprintf("[%02d] %s", opt.TargetIndex+1, opt.TargetTitle)
			if opt.TargetID != "" {
				targetLabel += "  #" + opt.TargetID
			}

			line1 := ptr + currentTheme.HelpKeyStyle.Render(keyBadge) + " " + currentTheme.H1Style.Render(opt.Label) + dimStyle.Render(" ──► ") + currentTheme.TableCellStyle.Render(targetLabel)

			subMetrics := fmt.Sprintf("     %d slide%s · ~%dm", opt.DownstreamCount, plural(opt.DownstreamCount), opt.EstimatedMin)
			if opt.CodeBlocksCount > 0 {
				subMetrics += fmt.Sprintf(" · %d code snippet%s", opt.CodeBlocksCount, plural(opt.CodeBlocksCount))
			}
			if opt.IsTrackMatch {
				subMetrics += "  " + currentTheme.ProgressLineFilledStyle.Render("★ Track Match")
			}
			if opt.IsRouteMatch {
				subMetrics += "  " + currentTheme.TableBorderStyle.Render("⚡ Route Step")
			}

			if isCursor {
				sb.WriteString(line1 + "\n" + currentTheme.HelpDescStyle.Render(subMetrics) + "\n")
			} else {
				sb.WriteString(line1 + "\n" + dimStyle.Render(subMetrics) + "\n")
			}
		}

		if cursor >= 0 && cursor < len(options) && options[cursor].TargetIndex >= 0 && options[cursor].TargetIndex < len(d.Slides) {
			tgtSlide := d.Slides[options[cursor].TargetIndex]
			sb.WriteString("\n")
			previewBoxW := modalW - 6
			if previewBoxW < 30 {
				previewBoxW = 30
			}

			var previewContent strings.Builder
			previewContent.WriteString(currentTheme.HelpHeaderStyle.Render(fmt.Sprintf("Destination Preview: [%02d] %s", options[cursor].TargetIndex+1, tgtSlide.Title())) + "\n")

			linesShown := 0
			maxPreviewLines := 4
			for _, blk := range tgtSlide.Blocks {
				if blk.Kind == BlockDirective || blk.Kind == BlockDivider {
					continue
				}
				if blk.Kind == BlockCode {
					for _, l := range blk.Lines {
						if linesShown >= maxPreviewLines {
							break
						}
						lTrim := strings.TrimSpace(l)
						if lTrim == "" {
							continue
						}
						if len(lTrim) > previewBoxW-4 {
							lTrim = lTrim[:previewBoxW-7] + "..."
						}
						previewContent.WriteString("  " + currentTheme.SyntaxKeyword.Render("│ ") + dimStyle.Render(lTrim) + "\n")
						linesShown++
					}
				} else {
					text := blk.Text
					if text == "" && len(blk.Lines) > 0 {
						text = strings.Join(blk.Lines, " ")
					}
					trimmed := strings.TrimSpace(text)
					if trimmed == "" {
						continue
					}
					for _, l := range strings.Split(trimmed, "\n") {
						if linesShown >= maxPreviewLines {
							break
						}
						lTrim := strings.TrimSpace(l)
						if lTrim == "" {
							continue
						}
						if len(lTrim) > previewBoxW-4 {
							lTrim = lTrim[:previewBoxW-7] + "..."
						}
						previewContent.WriteString("  " + dimStyle.Render("• "+lTrim) + "\n")
						linesShown++
					}
				}
				if linesShown >= maxPreviewLines {
					break
				}
			}
			if linesShown == 0 {
				previewContent.WriteString("  " + dimStyle.Render("(No previewable content)") + "\n")
			}

			cardPreview := lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(currentTheme.Comment)).
				Padding(0, 1).
				Width(previewBoxW).
				Render(previewContent.String())

			sb.WriteString(cardPreview + "\n")
		}
	}

	sb.WriteString("\n" + dimStyle.Render("1-9: jump to branch  ·  ▲/▼ or j/k: select  ·  Enter: jump  ·  Esc/J: close"))

	card := currentTheme.HelpBoxStyle.Width(modalW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderWaypointModal(d Deck, e Editor, w, h int) string {
	modalW := 76
	if modalW > w-4 {
		modalW = w - 4
	}
	if modalW < 36 {
		modalW = 36
	}

	candidates := FindWaypointCandidates(e.SlideIdx, d, e.WaypointQuery)
	var sb strings.Builder

	curTitle := "Slide"
	if e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) {
		curTitle = d.Slides[e.SlideIdx].Title()
	}
	title := currentTheme.HelpTitleStyle.Render("🧭   Waypoint Pathfinder & Graph Routing")
	sb.WriteString(title + "\n")
	sb.WriteString(dimStyle.Render(fmt.Sprintf("Origin: [%02d] %s", e.SlideIdx+1, curTitle)))

	queryStr := e.WaypointQuery
	if queryStr == "" {
		queryStr = "(all destinations)"
	}
	sb.WriteString("  ·  " + currentTheme.HelpHeaderStyle.Render("Search: ") + currentTheme.HelpKeyStyle.Render(queryStr) + "\n\n")

	if len(candidates) == 0 {
		if e.WaypointQuery != "" {
			sb.WriteString(dimStyle.Render(fmt.Sprintf("  No destinations matching %q.\n", e.WaypointQuery)))
		} else {
			sb.WriteString(dimStyle.Render("  No other slides in presentation.\n"))
		}
	} else {
		cursor := e.WaypointCursor
		if cursor < 0 {
			cursor = 0
		}
		if cursor >= len(candidates) {
			cursor = len(candidates) - 1
		}

		maxVisible := 5
		startIdx := 0
		if cursor >= maxVisible {
			startIdx = cursor - maxVisible + 1
		}
		endIdx := startIdx + maxVisible
		if endIdx > len(candidates) {
			endIdx = len(candidates)
		}

		for i := startIdx; i < endIdx; i++ {
			cand := candidates[i]
			isCursor := cursor == i
			ptr := "  "
			if isCursor {
				ptr = currentTheme.LaserPointerStyle.Render("▶ ")
			}

			destBadge := fmt.Sprintf("[%02d] %s", cand.SlideIndex+1, cand.Title)
			if cand.ID != "" {
				destBadge += "  #" + cand.ID
			}

			if isCursor {
				sb.WriteString(ptr + currentTheme.H1Style.Render(destBadge) + "\n")
			} else {
				sb.WriteString(ptr + currentTheme.TableCellStyle.Render(destBadge) + "\n")
			}

			if cand.Reachable {
				var pathParts []string
				for pIdx, sIdx := range cand.Path {
					if sIdx >= 0 && sIdx < len(d.Slides) {
						s := d.Slides[sIdx]
						name := s.ID
						if name == "" {
							name = s.Slug()
						}
						if len(name) > 8 {
							name = name[:8]
						}
						pathParts = append(pathParts, fmt.Sprintf("[%02d:%s]", sIdx+1, name))
						if pIdx < len(cand.Details) {
							det := cand.Details[pIdx]
							edgeLabel := "──►"
							if det.Key != "" {
								edgeLabel = fmt.Sprintf("──[%s]──►", det.Key)
							} else if det.EdgeKind == EdgeNext {
								edgeLabel = "──(next)──►"
							}
							pathParts = append(pathParts, edgeLabel)
						}
					}
				}
				trailStr := strings.Join(pathParts, " ")
				subInfo := fmt.Sprintf("     Path: %s", trailStr)
				metrics := fmt.Sprintf("     %d hop%s · ~%dm talk time", cand.HopCount, plural(cand.HopCount), cand.EstMin)
				if len(cand.Tags) > 0 {
					metrics += fmt.Sprintf("  [%s]", strings.Join(cand.Tags, ","))
				}

				if isCursor {
					sb.WriteString(currentTheme.HelpDescStyle.Render(subInfo) + "\n")
					sb.WriteString(currentTheme.HelpDescStyle.Render(metrics) + "\n")
				} else {
					sb.WriteString(dimStyle.Render(subInfo) + "\n")
					sb.WriteString(dimStyle.Render(metrics) + "\n")
				}
			} else {
				unreachMsg := "     (No downstream path from current slide · Rewind via Backspace / H)"
				sb.WriteString(dimStyle.Render(unreachMsg) + "\n")
			}
		}

		if len(candidates) > maxVisible {
			sb.WriteString(dimStyle.Render(fmt.Sprintf("  ... showing %d-%d of %d candidates ...\n", startIdx+1, endIdx, len(candidates))))
		}
	}

	sb.WriteString("\n" + dimStyle.Render("Enter: follow optimal route  ·  w: step 1 hop  ·  Type: filter  ·  Backspace: erase  ·  Esc/W: close"))

	card := currentTheme.HelpBoxStyle.Width(modalW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderRadarModal(d Deck, e Editor, w, h int) string {
	modalW := 78
	if modalW > w-4 {
		modalW = w - 4
	}
	if modalW < 36 {
		modalW = 36
	}

	bg := BuildGraph(d)
	visitedMap := e.BuildVisitedMap()
	stats := bg.CalculateRadarStats(d, visitedMap, e.SlideIdx)

	var sb strings.Builder
	title := currentTheme.HelpTitleStyle.Render("📡   Graph Exploration Radar & Branch Coverage")
	sb.WriteString(title + "\n")

	barLen := 24
	filled := int(float64(barLen) * (stats.CoveragePct / 100.0))
	if filled > barLen {
		filled = barLen
	}
	bar := currentTheme.H1Style.Render(strings.Repeat("█", filled)) + dimStyle.Render(strings.Repeat("░", barLen-filled))

	gaugeLine := fmt.Sprintf("Coverage: %s  %s  (%d/%d unique slides)",
		bar,
		currentTheme.HelpKeyStyle.Render(fmt.Sprintf("%.1f%%", stats.CoveragePct)),
		stats.VisitedSlides, stats.TotalSlides,
	)
	sb.WriteString(gaugeLine + "\n")

	inProgress := 0
	unvisited := 0
	for _, item := range stats.Items {
		if item.IsUnvisited {
			unvisited++
		} else if !item.IsComplete {
			inProgress++
		}
	}

	statsLine := fmt.Sprintf("Speaking: ~%dm visited / ~%dm total (~%dm unvisited)  ·  Forks: %d  ·  Branches: %d (%d complete, %d in-progress, %d unvisited)",
		stats.VisitedEstMin, stats.TotalDeckEstMin, stats.UnvisitedEstMin,
		stats.ForkCount, stats.TotalBranches, stats.CompletedBranches, inProgress, unvisited,
	)
	sb.WriteString(dimStyle.Render(statsLine) + "\n\n")

	if len(stats.Items) == 0 {
		sb.WriteString(dimStyle.Render("  No branching decision points in presentation (strictly linear deck).\n"))
	} else {
		cursor := e.RadarCursor
		if cursor < 0 {
			cursor = 0
		}
		if cursor >= len(stats.Items) {
			cursor = len(stats.Items) - 1
		}

		maxVisible := 5
		startIdx := 0
		if cursor >= maxVisible {
			startIdx = cursor - maxVisible + 1
		}
		endIdx := startIdx + maxVisible
		if endIdx > len(stats.Items) {
			endIdx = len(stats.Items)
		}

		curFork := -1
		for i := startIdx; i < endIdx; i++ {
			item := stats.Items[i]
			isCursor := cursor == i

			if item.ForkSlideIdx != curFork {
				curFork = item.ForkSlideIdx
				forkSlug := ""
				if item.ForkID != "" {
					forkSlug = " #" + item.ForkID
				}
				forkHeader := fmt.Sprintf("Fork [%02d]%s: %s", item.ForkSlideIdx+1, forkSlug, item.ForkTitle)
				sb.WriteString(currentTheme.HelpHeaderStyle.Render(forkHeader) + "\n")
			}

			ptr := "  "
			if isCursor {
				ptr = currentTheme.LaserPointerStyle.Render("▶ ")
			}

			marker := "○"
			statusText := fmt.Sprintf("%d/%d slides · Unvisited · ~%dm", item.SubtreeVisited, item.SubtreeTotal, item.SubtreeEstMin)
			if item.IsComplete {
				marker = "✔"
				statusText = fmt.Sprintf("%d/%d slides · 100%% complete", item.SubtreeVisited, item.SubtreeTotal)
			} else if !item.IsUnvisited {
				pct := int((float64(item.SubtreeVisited) / float64(item.SubtreeTotal)) * 100.0)
				marker = "◐"
				statusText = fmt.Sprintf("%d/%d slides · %d%% in-progress · ~%dm left", item.SubtreeVisited, item.SubtreeTotal, pct, item.SubtreeEstMin)
			}

			targetSlug := ""
			if item.TargetID != "" {
				targetSlug = " ──► #" + item.TargetID
			}

			branchRow := fmt.Sprintf("%s [%s] %s%s", marker, item.BranchKey, item.BranchLabel, targetSlug)
			if isCursor {
				sb.WriteString(ptr + currentTheme.H1Style.Render(branchRow) + "\n")
				sb.WriteString(fmt.Sprintf("       %s\n", currentTheme.HelpDescStyle.Render(statusText)))
			} else {
				sb.WriteString(ptr + currentTheme.TableCellStyle.Render(branchRow) + "\n")
				sb.WriteString(fmt.Sprintf("       %s\n", dimStyle.Render(statusText)))
			}
		}

		if len(stats.Items) > maxVisible {
			sb.WriteString(dimStyle.Render(fmt.Sprintf("  ... showing %d-%d of %d branches ...\n", startIdx+1, endIdx, len(stats.Items))))
		}
	}

	sb.WriteString("\n" + dimStyle.Render("Enter: jump to branch  ·  u: return to fork  ·  1-9: quick jump  ·  j/k: browse  ·  Esc/V: close"))

	card := currentTheme.HelpBoxStyle.Width(modalW).Render(sb.String())
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, card)
}

func renderBlankScreen(w, h int) string {
	msg := dimStyle.Render("●  presentation paused  ·  press any key to resume")
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, msg)
}

// --- Full view ---

func View(d Deck, e Editor, width, height int) string {
	if width == 0 {
		width = 80
	}
	if height == 0 {
		height = 24
	}

	themeName := e.Theme
	if themeName == "" {
		themeName = d.Theme
	}
	themeOverrides := d.ThemeOverrides
	if e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].Theme != "" {
		base, ov := ParseThemeSpec(d.Slides[e.SlideIdx].Theme)
		if base != "" {
			themeName = base
		}
		if len(ov) > 0 {
			merged := map[string]string{}
			for k, v := range themeOverrides {
				merged[k] = v
			}
			for k, v := range ov {
				merged[k] = v
			}
			themeOverrides = merged
		}
	}
	SetCurrentTheme(themeName, themeOverrides)

	if width < 36 || height < 6 {
		msg := fmt.Sprintf("Terminal too small (%dx%d)\nResize to at least 40x8", width, height)
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, dimStyle.Render(msg))
	}

	if e.ScreenBlank {
		return renderBlankScreen(width, height)
	}

	if e.FocusMode {
		return renderFocusMode(d, e, width, height)
	}

	if e.ShowPalette {
		return renderPaletteModal(e, width, height)
	}

	if e.ShowHelp {
		return renderHelpModal(e.HelpPage, width, height)
	}

	if e.ShowStats {
		return renderStatsModal(d, e, width, height)
	}

	if e.ShowOverview {
		return renderOverviewModal(d, e, width, height)
	}

	if e.ShowGraphMap {
		return renderGraphModal(d, e, width, height)
	}

	if e.ShowTrackModal {
		return renderTrackModal(d, e, width, height)
	}

	if e.ShowRouteModal {
		return renderRouteModal(d, e, width, height)
	}

	if e.ShowHistoryModal {
		return renderHistoryModal(d, e, width, height)
	}

	if e.ShowBranchHUD {
		return renderBranchHUDModal(d, e, width, height)
	}

	if e.ShowWaypointModal {
		return renderWaypointModal(d, e, width, height)
	}

	if e.ShowRadarModal {
		return renderRadarModal(d, e, width, height)
	}

	if e.Mode == ModePrompt {
		return renderJumpModal(d, e, width, height)
	}

	notesOverlay := ""
	notesHeight := 0
	if e.ShowNotes {
		notes := ""
		if e.SlideIdx < len(d.Slides) {
			notes = d.Slides[e.SlideIdx].Notes()
		}
		maxNotesH := height / 3
		if maxNotesH < 4 {
			maxNotesH = 4
		}
		if maxNotesH > 8 {
			maxNotesH = 8
		}
		notesOverlay = renderNotesOverlay(notes, width, maxNotesH)
		notesHeight = lipgloss.Height(notesOverlay)
	}

	bodyHeight := height - 3
	if e.ZenMode {
		bodyHeight = height
		if e.CountdownActive && e.CountdownDuration > 0 {
			bodyHeight--
		}
	}
	if notesHeight > 0 {
		bodyHeight -= notesHeight
	}
	if bodyHeight < 1 {
		bodyHeight = 1
	}

	baseDir := d.BaseDir
	if baseDir == "" && e.FilePath != "" {
		baseDir = filepath.Dir(e.FilePath)
	}

	align := d.Align
	if align == "" {
		align = AlignCenter
	}
	if e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].Align != "" {
		align = d.Slides[e.SlideIdx].Align
	}

	// Aspect ratio and optimal reading width adaptation
	hasColumns := false
	if e.SlideIdx < len(d.Slides) {
		for _, b := range d.Slides[e.SlideIdx].Blocks {
			if b.Kind == BlockColumns {
				hasColumns = true
				break
			}
		}
	}

	maxCanvasW := 104
	if hasColumns {
		maxCanvasW = 124
	}

	canvasW := width - 4
	if canvasW > maxCanvasW {
		canvasW = maxCanvasW
	}
	if canvasW < 32 {
		canvasW = 32
	}

	var hAlign lipgloss.Position
	padLeft := 0
	padRight := 0

	switch align {
	case AlignLeft:
		hAlign = lipgloss.Left
		if width < 70 {
			padLeft = 2
		} else {
			padLeft = 4
		}
	case AlignRight:
		hAlign = lipgloss.Right
		if width < 70 {
			padRight = 2
		} else {
			padRight = 4
		}
	default:
		hAlign = lipgloss.Center
	}

	contentW := canvasW - padLeft - padRight
	if contentW < 32 {
		contentW = 32
	}

	headerTmpl := d.Header
	if e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].Header != "" {
		headerTmpl = d.Slides[e.SlideIdx].Header
	}
	headerBar := ""
	if !e.ZenMode && headerTmpl != "" {
		expanded := FormatTemplateBar(headerTmpl, d, e)
		headerBar = lipgloss.NewStyle().
			Foreground(lipgloss.Color(currentTheme.Muted)).
			Width(width).
			Padding(0, 2).
			Render(expanded)
		bodyHeight--
		if bodyHeight < 1 {
			bodyHeight = 1
		}
	}

	footerTmpl := d.Footer
	if e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].Footer != "" {
		footerTmpl = d.Slides[e.SlideIdx].Footer
	}
	footerBar := ""
	if !e.ZenMode && footerTmpl != "" {
		expanded := FormatTemplateBar(footerTmpl, d, e)
		footerBar = lipgloss.NewStyle().
			Foreground(lipgloss.Color(currentTheme.Muted)).
			Width(width).
			Padding(0, 2).
			Render(expanded)
		bodyHeight--
		if bodyHeight < 1 {
			bodyHeight = 1
		}
	}

	content := ""
	if e.SlideIdx < len(d.Slides) {
		content = renderSlide(d.Slides[e.SlideIdx], contentW, bodyHeight, baseDir, e)
	}

	contentHeight := lipgloss.Height(content)
	var vAlign lipgloss.Position = lipgloss.Center
	if contentHeight >= bodyHeight {
		vAlign = lipgloss.Top
	}

	body := lipgloss.NewStyle().
		Width(canvasW).
		Height(bodyHeight).
		Align(hAlign, vAlign).
		PaddingLeft(padLeft).
		PaddingRight(padRight).
		Render(content)

	if width > canvasW {
		body = lipgloss.PlaceHorizontal(width, lipgloss.Center, body)
	}

	if e.TransitionFrame > 0 {
		body = ApplySlideTransition(body, e.EffectiveTransition(&d), e.TransitionFrame, width)
	}

	status := ""
	if !e.ZenMode {
		if e.Mode == ModeEdit {
			status = editStatus(e, width)
		} else {
			status = navStatus(d, e, width)
		}
	}

	curSlide := e.SlideIdx + 1
	totalSlides := len(d.Slides)
	progressLine := renderProgressLineWithStyle(curSlide, totalSlides, width, e.EffectiveProgressStyle(&d))

	var sb strings.Builder
	if headerBar != "" {
		sb.WriteString(headerBar)
		sb.WriteString("\n")
	}
	sb.WriteString(body)
	if footerBar != "" {
		sb.WriteString("\n")
		sb.WriteString(footerBar)
	}
	if notesOverlay != "" {
		sb.WriteString("\n")
		sb.WriteString(notesOverlay)
	}
	if !e.ZenMode {
		sb.WriteString("\n")
		sb.WriteString(status)
		sb.WriteString("\n")
		sb.WriteString(progressLine)
	} else if e.CountdownActive && e.CountdownDuration > 0 {
		// In clean Zen mode, keep only the countdown as a minimal bottom-right line.
		tt, tc := countdownDisplay(e)
		styledCountdown := lipgloss.NewStyle().Foreground(lipgloss.Color(tc)).Render(tt)
		pad := width - lipgloss.Width(tt) - 2
		if pad < 0 {
			pad = 0
		}
		sb.WriteString("\n")
		sb.WriteString(strings.Repeat(" ", pad))
		sb.WriteString(styledCountdown)
	}

	return sb.String()
}

// countdownDisplay renders the remaining --timer countdown as (text, themeColorKey).
// It returns red (Laser) when in overtime, yellow (Warning) at or under one minute,
// and normal (Success) otherwise.
func countdownDisplay(e Editor) (string, string) {
	remaining := e.CountdownDuration - time.Since(e.TimerStart)
	overtime := time.Since(e.TimerStart) - e.CountdownDuration
	if overtime > 0 {
		om := int(overtime.Minutes())
		os := int(overtime.Seconds()) % 60
		return fmt.Sprintf("⏳ +%02d:%02d", om, os), currentTheme.Laser
	}
	if remaining < 0 {
		remaining = 0
	}
	mins := int(remaining.Minutes())
	secs := int(remaining.Seconds()) % 60
	if remaining <= time.Minute {
		return fmt.Sprintf("⏳ %02d:%02d", mins, secs), currentTheme.Warning
	}
	return fmt.Sprintf("⏳ %02d:%02d", mins, secs), currentTheme.Success
}

func navStatus(d Deck, e Editor, w int) string {
	align := d.Align
	if align == "" {
		align = AlignCenter
	}
	if e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].Align != "" {
		align = d.Slides[e.SlideIdx].Align
	}

	visibleCount := 0
	hasNotes := false
	if e.SlideIdx < len(d.Slides) {
		visibleCount = len(d.Slides[e.SlideIdx].VisibleBlockIndices())
		hasNotes = d.Slides[e.SlideIdx].Notes() != ""
	}

	totalSlides := len(d.Slides)
	curSlide := e.SlideIdx + 1

	left := fmt.Sprintf("slide %d/%d (%s)  ·  %s  ·  blocks %d", curSlide, totalSlides, align, currentTheme.Name, visibleCount)

	if hasNotes {
		if e.ShowNotes {
			left += "  ·  [n: notes open]"
		} else {
			left += "  ·  [n: notes]"
		}
	}
	if e.ShowLineNumbers {
		left += "  ·  [L: lines]"
	}
	if e.WatchMode {
		left += "  ·  [watch]"
	}
	if e.ShowTimer && !e.TimerStart.IsZero() && !e.CountdownActive {
		elapsed := int(time.Since(e.TimerStart).Seconds())
		if elapsed < 0 {
			elapsed = 0
		}
		mins := elapsed / 60
		secs := elapsed % 60
		timerStr := fmt.Sprintf("⏱ %02d:%02d", mins, secs)
		if mins >= 60 {
			hours := mins / 60
			mins = mins % 60
			timerStr = fmt.Sprintf("⏱ %d:%02d:%02d", hours, mins, secs)
		}
		left += "  ·  [" + timerStr + "]"
	}

	var countdownSegment string
	if e.CountdownActive && e.CountdownDuration > 0 {
		tt, tc := countdownDisplay(e)
		countdownSegment = "  ·  [" + lipgloss.NewStyle().Foreground(lipgloss.Color(tc)).Render(tt) + "]"
	}
	if e.Dirty {
		left += "  ·  [modified]"
	}
	if e.Autoplay {
		left += fmt.Sprintf("  ·  [▶ auto: %ds (%ds)]", e.AutoplayInterval, e.AutoplayCountdown)
	}
	if e.RunningCode {
		left += fmt.Sprintf("  ·  [%s running code %s...]", spinnerGlyph(e.SpinnerFrame), formatRunElapsed(e.RunningElapsed()))
	}
	if e.ShowRunner && e.RunnerResult != nil {
		left += fmt.Sprintf("  ·  [run: exit %d]", e.RunnerResult.ExitCode)
	}
	if e.FocusMode {
		left += "  ·  [zoom: on]"
	}
	if e.SlideIdx < len(d.Slides) {
		branches := d.Slides[e.SlideIdx].Branches()
		if len(branches) > 0 {
			bs := BranchSummary(d.Slides[e.SlideIdx])
			if bs != "" {
				left += fmt.Sprintf("  ·  [fork: %d paths (J) · %s]", len(branches), bs)
			} else {
				left += fmt.Sprintf("  ·  [fork: %d paths (J)]", len(branches))
			}
		}
	}
	if len(e.History) > 0 {
		left += fmt.Sprintf("  ·  [history: %d (H)]", len(e.History))
		trail := BreadcrumbTrail(e.History, e.SlideIdx, d)
		if trail != "" {
			left += "  ·  [path: " + trail + "]"
		}
	}
	if e.ActiveTrack != "" {
		left += fmt.Sprintf("  ·  [★ track: %s]", e.ActiveTrack)
	}
	if e.ActiveRoute != "" {
		indices := d.RouteSlideIndices(e.ActiveRoute)
		left += fmt.Sprintf("  ·  [⚡ route: %s (%d/%d)]", e.ActiveRoute, e.RouteStep+1, len(indices))
	}
	if e.FindLastForkIndex(&d) >= 0 {
		left += "  ·  [U: return to fork]"
	}
	if e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].Loop != nil {
		lcfg := d.Slides[e.SlideIdx].Loop
		pass, maxPasses, _ := e.CurrentLoopPass(e.SlideIdx, &d)
		if maxPasses == 0 {
			left += fmt.Sprintf("  ·  [⟳ loop: pass %d (infinite repeat ──► %s)]", pass+1, lcfg.Target)
		} else if pass < maxPasses {
			left += fmt.Sprintf("  ·  [⟳ loop: pass %d/%d (%s ──► %s)]", pass+1, maxPasses, lcfg.Label, lcfg.Target)
		} else {
			left += fmt.Sprintf("  ·  [✔ loop: %d/%d done (%s)]", maxPasses, maxPasses, lcfg.Label)
		}
	}
	if len(d.Slides) > 0 {
		bg := BuildGraph(d)
		if len(bg.Edges) > len(d.Slides)-1 {
			visitedMap := e.BuildVisitedMap()
			radar := bg.CalculateRadarStats(d, visitedMap, e.SlideIdx)
			if radar.TotalBranches > 0 {
				left += fmt.Sprintf("  ·  [radar: %.0f%% (V)]", radar.CoveragePct)
			}
		}
	}
	if e.Message != "" {
		left += "  ·  " + e.Message
	}
	right := "? help · / jump · M map · K track · P route · H history · : menu · J fork · W waypoint · V radar · U fork · [ / ] hop · o grid · f focus · X run · y yank · E export · S stats · A auto · b blank · c timer · r reload · L lines · z zen · x task · tab align · t theme · n notes · i edit · ^n add · ^d del · ^s save · u undo · z clean · q quit"
	status := dimStyle.Render(left) + countdownSegment + dimStyle.Render("  ·  "+right)
	return lipgloss.NewStyle().Width(w).Render(status)
}

func editStatus(e Editor, w int) string {
	left := fmt.Sprintf("editing  ·  %s  ·  col %d/%d", currentTheme.Name, e.CursorCol, len(e.Draft))
	right := "^t theme · esc cancel · enter confirm"
	status := left + "  ·  " + right
	if e.Message != "" {
		status = e.Message + "  ·  " + status
	}
	return messageStyle.Width(w).Render(status)
}
