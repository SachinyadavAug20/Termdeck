package internal

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	reMarkdownImage = regexp.MustCompile(`^!\[(.*?)\]\((.*?)\)$`)
	reMarkdownLink  = regexp.MustCompile(`^\[(.*?)\]\((.*?)\)$`)
)

// --- Block types ---

type BlockKind int

const (
	BlockHeading BlockKind = iota
	BlockParagraph
	BlockCode
	BlockImage
	BlockDirective
	BlockList
	BlockTable
	BlockCallout
	BlockDivider
	BlockBranch
	BlockColumns
	BlockAnim
	BlockBanner
	BlockGauge
	BlockChart
	BlockSparkline
	BlockPoll
	BlockQuiz
	BlockPause
	BlockBadge
	BlockKPI
	BlockTimeline
)

type Block struct {
	Kind         BlockKind
	Level        int
	Text         string
	Lang         string
	Lines        []string
	Src          string
	Directive    string
	Raw          string
	Callout      string
	BranchKey    string
	BranchTarget string
	NoEval       bool
	Columns      [][]Block
	Env          []string // environment variables for code execution
	Frames       [][]string
	AnimSpeedMs  int
	AnimPreset   string
	AnimWidth    int
	AnimHeight   int
	BannerStyle  string
}

// --- Slide & Deck ---

type AlignKind string

const (
	AlignLeft   AlignKind = "left"
	AlignCenter AlignKind = "center"
	AlignRight  AlignKind = "right"
)

type Branch struct {
	Key    string
	Label  string
	Target string
}

type LoopConfig struct {
	Key        string
	Label      string
	Target     string
	MaxPasses  int
	ExitTarget string
}

type Slide struct {
	ID     string
	NextID string
	PrevID string
	Tags   []string
	Blocks []Block
	Align  AlignKind
	Loop   *LoopConfig
	Frame  string
	Theme  string
	Header string
	Footer string
}

func (s *Slide) VisibleBlockIndices() []int {
	var indices []int
	for i, b := range s.Blocks {
		if b.Kind == BlockDirective && strings.HasPrefix(b.Directive, "::notes") {
			continue
		}
		if b.Kind == BlockPause {
			continue
		}
		indices = append(indices, i)
	}
	return indices
}

// PauseCount returns the number of ::pause / ::step markers on the slide.
func (s *Slide) PauseCount() int {
	count := 0
	for _, b := range s.Blocks {
		if b.Kind == BlockPause {
			count++
		}
	}
	return count
}

// VisibleBlockIndicesAtStep returns the visible block indices up to the given reveal step.
// If step < 0 or the slide has no ::pause markers, all visible blocks are returned.
func (s *Slide) VisibleBlockIndicesAtStep(step int) []int {
	if step < 0 || s.PauseCount() == 0 {
		return s.VisibleBlockIndices()
	}
	var indices []int
	pausesSeen := 0
	for i, b := range s.Blocks {
		if b.Kind == BlockDirective && strings.HasPrefix(b.Directive, "::notes") {
			continue
		}
		if b.Kind == BlockPause {
			pausesSeen++
			if pausesSeen > step {
				break
			}
			continue
		}
		indices = append(indices, i)
	}
	return indices
}

func (s *Slide) Notes() string {
	for _, b := range s.Blocks {
		if b.Kind == BlockDirective && strings.HasPrefix(b.Directive, "::notes") {
			if len(b.Lines) > 0 {
				return strings.Join(b.Lines, "\n")
			}
			return b.Text
		}
	}
	return ""
}

func (s *Slide) Title() string {
	for _, b := range s.Blocks {
		if b.Kind == BlockHeading && strings.TrimSpace(b.Text) != "" {
			return strings.TrimSpace(b.Text)
		}
	}
	for _, b := range s.Blocks {
		if b.Kind == BlockParagraph && strings.TrimSpace(b.Text) != "" {
			txt := strings.TrimSpace(b.Text)
			if len(txt) > 30 {
				return txt[:30] + "..."
			}
			return txt
		}
	}
	return "Slide"
}

func (s *Slide) Branches() []Branch {
	var list []Branch
	for _, b := range s.Blocks {
		if b.Kind == BlockBranch {
			list = append(list, Branch{
				Key:    b.BranchKey,
				Label:  b.Text,
				Target: b.BranchTarget,
			})
		} else if b.Kind == BlockColumns {
			for _, col := range b.Columns {
				for _, inner := range col {
					if inner.Kind == BlockBranch {
						list = append(list, Branch{
							Key:    inner.BranchKey,
							Label:  inner.Text,
							Target: inner.BranchTarget,
						})
					}
				}
			}
		}
	}
	if s.Loop != nil && s.Loop.Target != "" {
		key := s.Loop.Key
		if key == "" {
			key = "⟳"
		}
		lbl := s.Loop.Label
		if lbl == "" {
			lbl = "Loop -> " + s.Loop.Target
		}
		list = append(list, Branch{
			Key:    key,
			Label:  lbl,
			Target: s.Loop.Target,
		})
	}
	return list
}

func (s *Slide) Slug() string {
	if s.ID != "" {
		return s.ID
	}
	t := strings.ToLower(strings.TrimSpace(s.Title()))
	t = strings.ReplaceAll(t, " ", "-")
	var clean []rune
	for _, r := range t {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			clean = append(clean, r)
		}
	}
	slug := string(clean)
	if slug == "" {
		slug = "slide"
	}
	return slug
}

func (s *Slide) HasTag(tag string) bool {
	if tag == "" || strings.EqualFold(tag, "all") {
		return true
	}
	tagLower := strings.ToLower(strings.TrimSpace(tag))
	for _, t := range s.Tags {
		if strings.ToLower(strings.TrimSpace(t)) == tagLower {
			return true
		}
	}
	return false
}

func (s *Slide) Summary() string {
	var kinds []string
	hasCode := false
	hasImage := false
	hasTable := false
	hasCallout := false
	hasTask := false
	hasBranch := false
	hasColumns := false

	for _, b := range s.Blocks {
		switch b.Kind {
		case BlockCode:
			hasCode = true
		case BlockImage:
			hasImage = true
		case BlockTable:
			hasTable = true
		case BlockCallout:
			hasCallout = true
		case BlockBranch:
			hasBranch = true
		case BlockColumns:
			hasColumns = true
		case BlockAnim:
			kinds = append(kinds, "anim")
		case BlockList:
			trimmed := strings.TrimSpace(b.Text)
			if strings.HasPrefix(trimmed, "- [ ]") || strings.HasPrefix(trimmed, "- [x]") {
				hasTask = true
			}
		}
	}

	visCount := len(s.VisibleBlockIndices())
	summary := fmt.Sprintf("%d blk", visCount)
	if visCount != 1 {
		summary += "s"
	}

	if hasCode {
		kinds = append(kinds, "code")
	}
	if hasTable {
		kinds = append(kinds, "table")
	}
	if hasCallout {
		kinds = append(kinds, "card")
	}
	if hasImage {
		kinds = append(kinds, "img")
	}
	if hasTask {
		kinds = append(kinds, "task")
	}
	if hasBranch {
		kinds = append(kinds, "fork")
	}
	if hasColumns {
		kinds = append(kinds, "cols")
	}
	if len(kinds) > 0 {
		summary += " · " + strings.Join(kinds, ",")
	}
	return summary
}

func (s *Slide) FindBranchByKey(key string) *Branch {
	keyLower := strings.ToLower(strings.TrimSpace(key))
	for _, b := range s.Branches() {
		if strings.ToLower(b.Key) == keyLower {
			return &b
		}
	}
	return nil
}

type Deck struct {
	Meta           map[string]string
	Slides         []Slide
	BaseDir        string
	Align          AlignKind
	Theme          string
	ThemeOverrides map[string]string
	Transition     string
	Header         string
	Footer         string
	ProgressStyle  string
	Keybinds       map[string]string
	Routes         map[string][]string // Route name -> slice of slide target IDs / slugs
}

func (d *Deck) AllRouteNames() []string {
	if len(d.Routes) == 0 {
		return nil
	}
	names := make([]string, 0, len(d.Routes))
	for k := range d.Routes {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func (d *Deck) RouteSlideIndices(routeName string) []int {
	if d.Routes == nil {
		return nil
	}
	steps, ok := d.Routes[routeName]
	if !ok {
		for k, v := range d.Routes {
			if strings.EqualFold(k, routeName) {
				steps = v
				break
			}
		}
	}
	if len(steps) == 0 {
		return nil
	}
	var indices []int
	for _, step := range steps {
		idx := d.FindSlideByID(step)
		if idx >= 0 && idx < len(d.Slides) {
			indices = append(indices, idx)
		}
	}
	return indices
}

func (d *Deck) AllTags() []string {
	seen := make(map[string]bool)
	var tags []string
	for _, s := range d.Slides {
		for _, t := range s.Tags {
			trimmed := strings.TrimSpace(t)
			if trimmed != "" {
				lower := strings.ToLower(trimmed)
				if !seen[lower] {
					seen[lower] = true
					tags = append(tags, trimmed)
				}
			}
		}
	}
	return tags
}

func (d *Deck) SlideIndicesForTag(tag string) []int {
	var indices []int
	for i, s := range d.Slides {
		if s.HasTag(tag) {
			indices = append(indices, i)
		}
	}
	return indices
}

func (d *Deck) FindSlideByID(target string) int {
	target = strings.TrimSpace(target)
	if target == "" {
		return -1
	}

	targetLower := strings.ToLower(target)

	// 1. Exact match on Slide.ID (case-insensitive)
	for i := range d.Slides {
		if d.Slides[i].ID != "" && strings.ToLower(d.Slides[i].ID) == targetLower {
			return i
		}
	}

	// 2. Exact match on Slide.Slug() (case-insensitive)
	for i := range d.Slides {
		if strings.ToLower(d.Slides[i].Slug()) == targetLower {
			return i
		}
	}

	// 3. Numeric 1-based index (e.g. "3" -> index 2)
	var num int
	if n, err := fmt.Sscanf(target, "%d", &num); err == nil && n == 1 {
		if num >= 1 && num <= len(d.Slides) {
			return num - 1
		}
	}

	// 4. Case-insensitive substring match on Slide.Title()
	for i := range d.Slides {
		if strings.Contains(strings.ToLower(d.Slides[i].Title()), targetLower) {
			return i
		}
	}

	return -1
}

func (d *Deck) HasBranches() bool {
	for i := range d.Slides {
		if len(d.Slides[i].Branches()) > 0 || d.Slides[i].NextID != "" {
			return true
		}
	}
	return false
}

// --- Parsing ---

func ParseDeck(src string) Deck {
	if strings.TrimSpace(src) == "" {
		return Deck{Meta: map[string]string{}, Align: AlignCenter, Theme: "termdeck", Routes: map[string][]string{}}
	}
	lines := strings.Split(src, "\n")
	meta := map[string]string{}
	routes := map[string][]string{}
	inFrontmatterRoutes := false

	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			trimmed := strings.TrimSpace(lines[i])
			if trimmed == "---" {
				lines = lines[i+1:]
				break
			}
			if trimmed == "routes:" {
				inFrontmatterRoutes = true
				continue
			}
			if inFrontmatterRoutes {
				if strings.HasPrefix(lines[i], "  ") || strings.HasPrefix(lines[i], "\t") {
					if name, steps, ok := parseRouteLine(trimmed); ok {
						routes[name] = steps
						continue
					}
				} else {
					inFrontmatterRoutes = false
				}
			}
			if strings.HasPrefix(trimmed, "route.") {
				if idx := strings.Index(trimmed, ":"); idx > 0 {
					name := strings.TrimPrefix(strings.TrimSpace(trimmed[:idx]), "route.")
					val := strings.TrimSpace(trimmed[idx+1:])
					if _, steps, ok := parseRouteLine("dummy: " + val); ok {
						routes[name] = steps
						continue
					}
				}
			}
			if idx := strings.Index(trimmed, ":"); idx > 0 {
				key := strings.TrimSpace(trimmed[:idx])
				val := strings.TrimSpace(trimmed[idx+1:])
				meta[key] = val
			}
		}
	}

	var cleanLines []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "::route") {
			if name, steps, ok := parseRouteLine(trimmed); ok {
				routes[name] = steps
				continue
			}
		}
		cleanLines = append(cleanLines, line)
	}
	lines = cleanLines

	var slideGroups [][]string
	var cur []string
	for _, line := range lines {
		if strings.TrimSpace(line) == "---" && len(cur) > 0 {
			slideGroups = append(slideGroups, cur)
			cur = nil
			continue
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 {
		slideGroups = append(slideGroups, cur)
	}

	var slides []Slide
	for _, group := range slideGroups {
		slides = append(slides, parseSlide(group))
	}

	deckAlign := AlignCenter
	if a, ok := meta["align"]; ok {
		switch strings.ToLower(strings.TrimSpace(a)) {
		case "left":
			deckAlign = AlignLeft
		case "right":
			deckAlign = AlignRight
		case "center":
			deckAlign = AlignCenter
		}
	}

	deckTheme := "termdeck"
	if th, ok := meta["theme"]; ok {
		deckTheme = strings.ToLower(strings.TrimSpace(th))
	}

	deckTransition := "none"
	if tr, ok := meta["transition"]; ok {
		deckTransition = strings.ToLower(strings.TrimSpace(tr))
	}

	themeOverrides := map[string]string{}
	keybinds := map[string]string{}
	for k, v := range meta {
		kl := strings.ToLower(strings.TrimSpace(k))
		if strings.HasPrefix(kl, "theme.") {
			tok := strings.TrimPrefix(kl, "theme.")
			if tok != "" && strings.TrimSpace(v) != "" {
				themeOverrides[tok] = strings.TrimSpace(v)
			}
		} else if strings.HasPrefix(kl, "bind.") {
			bindKey := strings.TrimPrefix(k, "bind.")
			if bindKey != "" && strings.TrimSpace(v) != "" {
				keybinds[bindKey] = strings.TrimSpace(v)
			}
		}
	}

	return Deck{
		Meta:           meta,
		Slides:         slides,
		Align:          deckAlign,
		Theme:          deckTheme,
		ThemeOverrides: themeOverrides,
		Transition:     deckTransition,
		Header:         strings.TrimSpace(meta["header"]),
		Footer:         strings.TrimSpace(meta["footer"]),
		ProgressStyle:  strings.ToLower(strings.TrimSpace(meta["progress_style"])),
		Keybinds:       keybinds,
		Routes:         routes,
	}
}

func parseRouteLine(s string) (string, []string, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "::")
	s = strings.TrimPrefix(s, "route")
	s = strings.TrimPrefix(s, ":")
	s = strings.TrimSpace(s)
	colonIdx := strings.Index(s, ":")
	if colonIdx <= 0 {
		return "", nil, false
	}
	name := strings.TrimSpace(s[:colonIdx])
	rest := strings.TrimSpace(s[colonIdx+1:])
	if name == "" || rest == "" {
		return "", nil, false
	}
	var steps []string
	if strings.Contains(rest, "->") {
		for _, part := range strings.Split(rest, "->") {
			if t := strings.TrimSpace(part); t != "" {
				steps = append(steps, t)
			}
		}
	} else if strings.Contains(rest, "=>") {
		for _, part := range strings.Split(rest, "=>") {
			if t := strings.TrimSpace(part); t != "" {
				steps = append(steps, t)
			}
		}
	} else {
		rest = strings.Trim(rest, "[]")
		for _, part := range strings.Split(rest, ",") {
			if t := strings.TrimSpace(part); t != "" {
				steps = append(steps, t)
			}
		}
	}
	if len(steps) == 0 {
		return "", nil, false
	}
	return name, steps, true
}

func parseCodeLangAndFlags(s string) (string, bool) {
	s = strings.TrimSpace(s)
	noEval := false
	lower := strings.ToLower(s)
	if strings.Contains(lower, "no-eval") || strings.Contains(lower, "eval=false") || strings.Contains(lower, "run=false") || strings.Contains(lower, "no_run") || strings.Contains(lower, "ignore") || strings.Contains(lower, "noexec") {
		noEval = true
	}

	lang := s
	if strings.HasPrefix(lower, "lang=") {
		parts := strings.Fields(s)
		lang = strings.TrimPrefix(parts[0], "lang=")
		lang = strings.TrimPrefix(lang, "LANG=")
	} else {
		parts := strings.Fields(s)
		if len(parts) > 0 {
			lang = parts[0]
		}
	}
	lang = strings.Trim(lang, `"',;`)
	return lang, noEval
}

func parseSlide(lines []string) Slide {
	var blocks []Block
	var slideAlign AlignKind
	var slideID string
	var nextID string
	var prevID string
	var tags []string
	var slideLoop *LoopConfig
	branchCount := 0

	inCode := false
	codeLang := ""
	codeNoEval := false
	var codeLines []string

	inAnim := false
	animLang := ""
	animSpeedMs := 0
	animPreset := ""
	animWidth := 0
	animHeight := 0
	animText := ""
	var animFrames [][]string
	var animLines []string

	inPoll := false
	pollIsQuiz := false
	pollQuestion := ""
	var pollLines []string

	inTimeline := false
	var timelineLines []string

	var slideFrame string
	var slideTheme string
	var slideHeader string
	var slideFooter string

	inNotes := false
	var noteLines []string

	inTable := false
	var tableLines []string

	inCallout := false
	var calloutLines []string

	flushCode := func() {
		blocks = append(blocks, Block{
			Kind:   BlockCode,
			Lang:   codeLang,
			Lines:  codeLines,
			Text:   strings.Join(codeLines, "\n"),
			NoEval: codeNoEval,
		})
		codeLines = nil
		codeLang = ""
		codeNoEval = false
	}

	flushAnimFrame := func() {
		for len(animLines) > 0 && strings.TrimSpace(animLines[0]) == "" {
			animLines = animLines[1:]
		}
		for len(animLines) > 0 && strings.TrimSpace(animLines[len(animLines)-1]) == "" {
			animLines = animLines[:len(animLines)-1]
		}
		if len(animLines) > 0 {
			frame := append([]string(nil), animLines...)
			animFrames = append(animFrames, frame)
		}
		animLines = nil
	}

	flushAnim := func() {
		flushAnimFrame()
		if len(animFrames) > 0 {
			speed := animSpeedMs
			if speed <= 0 {
				speed = 800
			}
			first := animFrames[0]
			blocks = append(blocks, Block{
				Kind:        BlockAnim,
				Lang:        animLang,
				Frames:      animFrames,
				Text:        strings.Join(first, "\n"),
				Lines:       first,
				AnimSpeedMs: speed,
			})
		}
		inAnim = false
		animLang = ""
		animSpeedMs = 0
		animFrames = nil
		animLines = nil
	}

	flushNotes := func() {
		blocks = append(blocks, Block{
			Kind:      BlockDirective,
			Directive: "::notes",
			Lines:     noteLines,
			Text:      strings.Join(noteLines, "\n"),
		})
		noteLines = nil
	}

	flushPoll := func() {
		kind := BlockPoll
		if pollIsQuiz {
			kind = BlockQuiz
		}
		blocks = append(blocks, Block{
			Kind:  kind,
			Text:  pollQuestion,
			Lines: append([]string(nil), pollLines...),
		})
		inPoll = false
		pollIsQuiz = false
		pollQuestion = ""
		pollLines = nil
	}

	flushTimeline := func() {
		if len(timelineLines) > 0 {
			blocks = append(blocks, Block{
				Kind:  BlockTimeline,
				Lines: append([]string(nil), timelineLines...),
			})
		}
		inTimeline = false
		timelineLines = nil
	}

	flushTable := func() {
		if len(tableLines) > 0 {
			blocks = append(blocks, Block{
				Kind:  BlockTable,
				Lines: tableLines,
				Text:  strings.Join(tableLines, "\n"),
			})
			tableLines = nil
		}
	}

	flushCallout := func() {
		if len(calloutLines) == 0 {
			return
		}
		first := strings.TrimSpace(calloutLines[0])
		first = strings.TrimPrefix(first, ">")
		first = strings.TrimSpace(first)

		calloutType := "quote"
		var bodyLines []string

		upperFirst := strings.ToUpper(first)
		switch {
		case strings.HasPrefix(upperFirst, "[!TIP]"):
			calloutType = "tip"
			rest := strings.TrimSpace(first[6:])
			if rest != "" {
				bodyLines = append(bodyLines, rest)
			}
		case strings.HasPrefix(upperFirst, "[!NOTE]"):
			calloutType = "note"
			rest := strings.TrimSpace(first[7:])
			if rest != "" {
				bodyLines = append(bodyLines, rest)
			}
		case strings.HasPrefix(upperFirst, "[!WARNING]"):
			calloutType = "warning"
			rest := strings.TrimSpace(first[10:])
			if rest != "" {
				bodyLines = append(bodyLines, rest)
			}
		case strings.HasPrefix(upperFirst, "[!IMPORTANT]"):
			calloutType = "important"
			rest := strings.TrimSpace(first[12:])
			if rest != "" {
				bodyLines = append(bodyLines, rest)
			}
		case strings.HasPrefix(upperFirst, "[!CAUTION]"):
			calloutType = "caution"
			rest := strings.TrimSpace(first[10:])
			if rest != "" {
				bodyLines = append(bodyLines, rest)
			}
		default:
			bodyLines = append(bodyLines, first)
		}

		for _, l := range calloutLines[1:] {
			cleaned := strings.TrimSpace(l)
			cleaned = strings.TrimPrefix(cleaned, ">")
			cleaned = strings.TrimPrefix(cleaned, " ")
			bodyLines = append(bodyLines, cleaned)
		}

		blocks = append(blocks, Block{
			Kind:    BlockCallout,
			Callout: calloutType,
			Lines:   bodyLines,
			Text:    strings.Join(bodyLines, "\n"),
		})
		calloutLines = nil
	}

	inColumns := false
	var colBlocks [][]Block
	var currentColLines []string
	hasColStarted := false

	flushColumns := func() {
		if hasColStarted && len(currentColLines) > 0 {
			colBlocks = append(colBlocks, parseColumnBlocks(currentColLines))
			currentColLines = nil
		}
		if len(colBlocks) > 0 {
			blocks = append(blocks, Block{
				Kind:    BlockColumns,
				Columns: colBlocks,
			})
			colBlocks = nil
		}
		inColumns = false
		hasColStarted = false
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Animated frame-block mode
		if inAnim {
			if trimmed == "::frame" || trimmed == "---frame---" || trimmed == ":::frame" {
				flushAnimFrame()
				continue
			}
			if trimmed == "::endanim" || trimmed == "::end" || trimmed == ":::" || trimmed == "::endframe" {
				flushAnim()
				continue
			}
			animLines = append(animLines, line)
			continue
		}

		// Column parsing mode
		if inColumns {
			if trimmed == ":::" || trimmed == ":::end" || trimmed == "::end" || trimmed == "::columns end" {
				flushColumns()
				continue
			}
			if trimmed == ":::col" || trimmed == "::col" || strings.HasPrefix(trimmed, ":::col ") || strings.HasPrefix(trimmed, "::col ") {
				if hasColStarted && len(currentColLines) > 0 {
					colBlocks = append(colBlocks, parseColumnBlocks(currentColLines))
					currentColLines = nil
				}
				hasColStarted = true
				continue
			}
			currentColLines = append(currentColLines, line)
			continue
		}

		if strings.HasPrefix(trimmed, ":::columns") || strings.HasPrefix(trimmed, "::columns") || strings.HasPrefix(trimmed, ":::split") || strings.HasPrefix(trimmed, "::split") {
			if inCode {
				flushCode()
				inCode = false
			}
			if inNotes {
				flushNotes()
				inNotes = false
			}
			if inTable {
				flushTable()
				inTable = false
			}
			if inCallout {
				flushCallout()
				inCallout = false
			}
			inColumns = true
			hasColStarted = true
			colBlocks = nil
			currentColLines = nil
			continue
		}

		// 1. Standard markdown code fences (```)
		if strings.HasPrefix(trimmed, "```") {
			if inCode {
				flushCode()
				inCode = false
				continue
			}
			if inNotes {
				flushNotes()
				inNotes = false
			}
			if inTable {
				flushTable()
				inTable = false
			}
			if inCallout {
				flushCallout()
				inCallout = false
			}
			inCode = true
			codeLang, codeNoEval = parseCodeLangAndFlags(strings.TrimPrefix(trimmed, "```"))
			continue
		}

		if strings.HasPrefix(trimmed, "::") {
			if inCode {
				flushCode()
				inCode = false
				if strings.HasPrefix(trimmed, "::code") && trimmed == "::code" {
					continue
				}
			}
			if strings.HasPrefix(trimmed, "::anim") {
				if inPoll {
					flushPoll()
				}
				animLang, animSpeedMs, animPreset, animWidth, animHeight, animText = parseAnimFullAttrs(strings.TrimPrefix(trimmed, "::anim"))
				if animPreset != "" {
					if animSpeedMs <= 0 {
						animSpeedMs = 150
					}
					first := RenderProceduralAnimFrame(animPreset, animText, animWidth, animHeight, 0)
					blocks = append(blocks, Block{
						Kind:        BlockAnim,
						Lang:        animLang,
						Text:        animText,
						Lines:       first,
						AnimSpeedMs: animSpeedMs,
						AnimPreset:  animPreset,
						AnimWidth:   animWidth,
						AnimHeight:  animHeight,
					})
					animPreset = ""
					animText = ""
					animWidth = 0
					animHeight = 0
					continue
				}
				inAnim = true
				animFrames = nil
				animLines = nil
				continue
			}
			if inPoll {
				flushPoll()
			}
			if inTimeline {
				flushTimeline()
			}
			if inNotes {
				flushNotes()
				inNotes = false
				if strings.HasPrefix(trimmed, "::notes") && trimmed == "::notes" {
					continue
				}
			}
			if inTable {
				flushTable()
				inTable = false
			}
			if inCallout {
				flushCallout()
				inCallout = false
			}

			if strings.HasPrefix(trimmed, "::code") {
				inCode = true
				_, val := ParseDirective(trimmed)
				codeLang, codeNoEval = parseCodeLangAndFlags(val)
				continue
			}

			if strings.HasPrefix(trimmed, "::notes") {
				inNotes = true
				continue
			}

			key, val := ParseDirective(trimmed)
			if key == "id" || key == "slug" {
				slideID = strings.TrimSpace(val)
				continue
			} else if key == "next" {
				nextID = strings.TrimSpace(val)
				continue
			} else if key == "prev" {
				prevID = strings.TrimSpace(val)
				continue
			} else if key == "tags" {
				for _, t := range strings.Split(val, ",") {
					if s := strings.Trim(strings.TrimSpace(t), "[]"); s != "" {
						tags = append(tags, s)
					}
				}
				continue
			} else if key == "loop" || key == "cycle" {
				if lcfg, ok := parseLoopDirective(line); ok {
					slideLoop = lcfg
					if nextID == "" && lcfg.ExitTarget != "" {
						nextID = lcfg.ExitTarget
					}
					continue
				}
			} else if key == "branch" || key == "fork" {
				if k, label, target, ok := parseBranchLine(line); ok {
					if k == "" {
						branchCount++
						k = strconv.Itoa(branchCount)
					}
					blocks = append(blocks, Block{
						Kind:         BlockBranch,
						Text:         label,
						BranchKey:    k,
						BranchTarget: target,
						Raw:          line,
					})
					continue
				}
			}

			if key == "align" {
				val = strings.ToLower(strings.TrimSpace(val))
				if val == "left" || val == "center" || val == "right" {
					slideAlign = AlignKind(val)
				}
				continue
			} else if key == "left" || key == "center" || key == "right" {
				slideAlign = AlignKind(key)
				continue
			}

			if key == "frame" {
				slideFrame = strings.ToLower(strings.TrimSpace(val))
				continue
			} else if key == "theme" {
				slideTheme = strings.TrimSpace(val)
				continue
			} else if key == "header" {
				slideHeader = strings.TrimSpace(val)
				continue
			} else if key == "footer" {
				slideFooter = strings.TrimSpace(val)
				continue
			} else if key == "pause" || key == "step" {
				blocks = append(blocks, Block{Kind: BlockPause, Directive: "::" + key, Raw: line})
				continue
			} else if key == "banner" {
				bStyle, bText := parseBannerVal(val)
				blocks = append(blocks, Block{Kind: BlockBanner, Text: bText, BannerStyle: bStyle, Raw: line})
				continue
			} else if key == "gauge" {
				blocks = append(blocks, Block{Kind: BlockGauge, Text: val, Raw: line})
				continue
			} else if key == "chart" {
				blocks = append(blocks, Block{Kind: BlockChart, Text: val, Raw: line})
				continue
			} else if key == "sparkline" {
				blocks = append(blocks, Block{Kind: BlockSparkline, Text: val, Raw: line})
				continue
			} else if key == "badge" || key == "badges" || key == "pills" {
				blocks = append(blocks, Block{Kind: BlockBadge, Text: val, Raw: line})
				continue
			} else if key == "kpi" || key == "metrics" {
				blocks = append(blocks, Block{Kind: BlockKPI, Text: val, Raw: line})
				continue
			} else if key == "timeline" {
				inTimeline = true
				timelineLines = nil
				continue
			} else if key == "poll" || key == "quiz" {
				inPoll = true
				pollIsQuiz = (key == "quiz")
				pollQuestion = strings.TrimSpace(val)
				pollLines = nil
				continue
			}

			if key == "image" {
				blocks = append(blocks, Block{Kind: BlockImage, Src: val})
			} else if key == "hr" {
				blocks = append(blocks, Block{Kind: BlockDivider, Raw: line})
			} else {
				blocks = append(blocks, Block{Kind: BlockDirective, Directive: trimmed, Raw: line})
			}
			continue
		}

		if inCode {
			codeLines = append(codeLines, line)
			continue
		}

		if inNotes {
			noteLines = append(noteLines, line)
			continue
		}

		if inPoll {
			if trimmed == "" {
				flushPoll()
				continue
			}
			if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
				pollLines = append(pollLines, trimmed)
				continue
			}
			flushPoll()
		}

		if inTimeline {
			if trimmed == "" {
				flushTimeline()
				continue
			}
			if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
				timelineLines = append(timelineLines, trimmed)
				continue
			}
			flushTimeline()
		}

		if trimmed == "" {
			if inTable {
				flushTable()
				inTable = false
			}
			if inCallout {
				flushCallout()
				inCallout = false
			}
			continue
		}

		// 2. Callout / Blockquote: line starts with '>'
		if strings.HasPrefix(trimmed, ">") {
			if inTable {
				flushTable()
				inTable = false
			}
			inCallout = true
			calloutLines = append(calloutLines, trimmed)
			continue
		} else if inCallout {
			flushCallout()
			inCallout = false
		}

		// 3. Horizontal divider: "***", "___", or "::hr"
		if trimmed == "***" || trimmed == "___" || trimmed == "::hr" {
			if inTable {
				flushTable()
				inTable = false
			}
			if inCallout {
				flushCallout()
				inCallout = false
			}
			blocks = append(blocks, Block{Kind: BlockDivider, Raw: line})
			continue
		}

		// 4. Markdown Table Detection: line starts with '|', ends with '|', has at least 2 '|'
		if strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") && strings.Count(trimmed, "|") >= 2 {
			inTable = true
			tableLines = append(tableLines, trimmed)
			continue
		} else if inTable {
			flushTable()
			inTable = false
		}

		// 3. Headings (#)
		if strings.HasPrefix(trimmed, "#") {
			level := 0
			for _, ch := range trimmed {
				if ch == '#' {
					level++
				} else {
					break
				}
			}
			text := strings.TrimSpace(trimmed[level:])
			if idx := strings.Index(text, "{#"); idx != -1 && strings.HasSuffix(text, "}") {
				slugPart := strings.TrimSuffix(text[idx+2:], "}")
				slugPart = strings.TrimSpace(slugPart)
				if slideID == "" && slugPart != "" {
					slideID = slugPart
				}
				text = strings.TrimSpace(text[:idx])
			}
			blocks = append(blocks, Block{Kind: BlockHeading, Level: level, Text: text, Raw: line})
			continue
		}

		// 4. Standard Markdown Image: ![alt](path)
		if m := reMarkdownImage.FindStringSubmatch(trimmed); len(m) == 3 {
			blocks = append(blocks, Block{Kind: BlockImage, Src: strings.TrimSpace(m[2]), Text: strings.TrimSpace(m[1]), Raw: line})
			continue
		}

		// 5. Lists
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			blocks = append(blocks, Block{Kind: BlockList, Text: trimmed, Raw: line})
			continue
		}
		if len(trimmed) > 2 && trimmed[0] >= '0' && trimmed[0] <= '9' && trimmed[1] == '.' {
			blocks = append(blocks, Block{Kind: BlockList, Text: trimmed, Raw: line})
			continue
		}

		// 6. Branch / Fork links: "-> [1] Deep Dive -> arch" or "-> [Deep Dive](arch)"
		if k, label, target, ok := parseBranchLine(line); ok {
			if k == "" {
				branchCount++
				k = strconv.Itoa(branchCount)
			}
			blocks = append(blocks, Block{
				Kind:         BlockBranch,
				Text:         label,
				BranchKey:    k,
				BranchTarget: target,
				Raw:          line,
			})
			continue
		}

		blocks = append(blocks, Block{Kind: BlockParagraph, Text: trimmed, Raw: line})
	}

	if inCode {
		flushCode()
	}
	if inAnim {
		flushAnim()
	}
	if inNotes {
		flushNotes()
	}
	if inTable {
		flushTable()
	}
	if inCallout {
		flushCallout()
	}
	if inPoll {
		flushPoll()
	}
	if inTimeline {
		flushTimeline()
	}
	if inColumns {
		flushColumns()
	}

	return Slide{
		ID:     slideID,
		NextID: nextID,
		PrevID: prevID,
		Tags:   tags,
		Blocks: blocks,
		Align:  slideAlign,
		Loop:   slideLoop,
		Frame:  slideFrame,
		Theme:  slideTheme,
		Header: slideHeader,
		Footer: slideFooter,
	}
}

func parseColumnBlocks(lines []string) []Block {
	slide := parseSlide(lines)
	return slide.Blocks
}

// parseAnimAttrs parses the attributes of an ::anim directive, e.g. "lang=text speed=650ms".
func parseAnimAttrs(rest string) (lang string, speedMs int) {
	lang, speedMs, _, _, _, _ = parseAnimFullAttrs(rest)
	return lang, speedMs
}

func parseAnimFullAttrs(rest string) (lang string, speedMs int, preset string, width int, height int, text string) {
	speedMs = 800
	if idx := strings.Index(strings.ToLower(rest), "text="); idx != -1 {
		after := strings.TrimSpace(rest[idx+5:])
		if strings.HasPrefix(after, `"`) {
			if end := strings.Index(after[1:], `"`); end != -1 {
				text = after[1 : 1+end]
				rest = rest[:idx] + " " + after[end+2:]
			}
		} else {
			text = after
			rest = rest[:idx]
		}
	}
	for _, field := range strings.Fields(rest) {
		lower := strings.ToLower(field)
		switch {
		case strings.HasPrefix(lower, "lang="):
			lang = strings.Trim(field[5:], `"',`)
		case strings.HasPrefix(lower, "preset="):
			preset = strings.ToLower(strings.Trim(field[7:], `"',`))
		case strings.HasPrefix(lower, "width="):
			if n, err := strconv.Atoi(field[6:]); err == nil && n > 0 {
				width = n
			}
		case strings.HasPrefix(lower, "height="):
			if n, err := strconv.Atoi(field[7:]); err == nil && n > 0 {
				height = n
			}
		case strings.HasPrefix(lower, "speed="):
			val := strings.ToLower(field[6:])
			if strings.HasSuffix(val, "ms") {
				if n, err := strconv.Atoi(strings.TrimSuffix(val, "ms")); err == nil && n > 0 {
					speedMs = n
				}
			} else if strings.HasSuffix(val, "s") {
				if n, err := strconv.ParseFloat(strings.TrimSuffix(val, "s"), 64); err == nil && n > 0 {
					speedMs = int(n * 1000)
				}
			} else {
				if n, err := strconv.Atoi(val); err == nil && n > 0 {
					speedMs = n
				}
			}
		}
	}
	if preset != "" && speedMs == 800 {
		speedMs = 150
	}
	if speedMs < 60 {
		speedMs = 60
	}
	return lang, speedMs, preset, width, height, text
}

func parseBannerVal(val string) (style string, text string) {
	fields := strings.Fields(val)
	var textParts []string
	for _, f := range fields {
		if strings.HasPrefix(strings.ToLower(f), "style=") {
			style = strings.ToLower(strings.Trim(f[6:], `"',`))
		} else {
			textParts = append(textParts, f)
		}
	}
	return style, strings.Join(textParts, " ")
}

func ParseDirective(line string) (key, value string) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "::") {
		return "", ""
	}
	content := trimmed[2:]
	if idx := strings.IndexAny(content, " ="); idx != -1 {
		key = content[:idx]
		rest := strings.TrimSpace(content[idx:])
		if eq := strings.Index(rest, "="); eq != -1 {
			value = strings.TrimSpace(rest[eq+1:])
		} else {
			value = rest
		}
	} else {
		key = content
	}
	return key, value
}

func parseBranchLine(line string) (key, label, target string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return "", "", "", false
	}

	if strings.HasPrefix(trimmed, "::branch") || strings.HasPrefix(trimmed, "::fork") {
		rest := ""
		if strings.HasPrefix(trimmed, "::branch") {
			rest = strings.TrimSpace(trimmed[len("::branch"):])
		} else {
			rest = strings.TrimSpace(trimmed[len("::fork"):])
		}
		return parseBranchContent(rest)
	}

	if strings.HasPrefix(trimmed, "->") || strings.HasPrefix(trimmed, "=>") {
		rest := strings.TrimSpace(trimmed[2:])
		return parseBranchContent(rest)
	}

	if strings.HasPrefix(trimmed, "↳") || strings.HasPrefix(trimmed, "↪") {
		r := []rune(trimmed)
		rest := strings.TrimSpace(string(r[1:]))
		return parseBranchContent(rest)
	}

	if strings.HasPrefix(trimmed, "[") {
		closeIdx := strings.Index(trimmed, "]")
		if closeIdx > 1 && len(trimmed) > closeIdx+1 {
			k := trimmed[1:closeIdx]
			after := strings.TrimSpace(trimmed[closeIdx+1:])
			// [1] -> label -> target
			if strings.HasPrefix(after, "->") || strings.HasPrefix(after, "=>") {
				rest := strings.TrimSpace(after[2:])
				_, l, tgt, valid := parseBranchContent(rest)
				if valid {
					return k, l, tgt, true
				}
			}
			// [1] label -> target or [1] [label](target)
			if strings.Contains(after, "->") || strings.Contains(after, "=>") || (strings.HasPrefix(after, "[") && strings.Contains(after, "](")) {
				_, l, tgt, valid := parseBranchContent(after)
				if valid {
					return k, l, tgt, true
				}
			}
		}
	}

	return "", "", "", false
}

func parseBranchContent(content string) (key, label, target string, ok bool) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "", "", "", false
	}

	// Extract [key] prefix if present: e.g. "[1] Deep Dive -> arch"
	if strings.HasPrefix(content, "[") {
		closeBracket := strings.Index(content, "]")
		if closeBracket != -1 {
			afterBracket := strings.TrimSpace(content[closeBracket+1:])
			if !strings.HasPrefix(afterBracket, "(") {
				key = strings.TrimSpace(content[1:closeBracket])
				content = afterBracket
			}
		}
	}

	// Check for markdown link: [label](target)
	if m := reMarkdownLink.FindStringSubmatch(content); len(m) == 3 {
		label = strings.TrimSpace(m[1])
		target = strings.TrimSpace(m[2])
		return key, label, target, true
	}

	// Check for "->" or "=>" separator: label -> target
	sep := ""
	if strings.Contains(content, "->") {
		sep = "->"
	} else if strings.Contains(content, "=>") {
		sep = "=>"
	}

	if sep != "" {
		parts := strings.SplitN(content, sep, 2)
		label = strings.TrimSpace(parts[0])
		target = strings.TrimSpace(parts[1])
		target = strings.TrimPrefix(target, "(")
		target = strings.TrimSuffix(target, ")")
		target = strings.TrimSpace(target)
		if label == "" {
			label = target
		}
		return key, label, target, true
	}

	// If single token without spaces, treat as target
	if content != "" && !strings.Contains(content, " ") {
		return key, content, content, true
	}

	return "", "", "", false
}

func parseLoopDirective(line string) (*LoopConfig, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "::") {
		return nil, false
	}
	content := strings.TrimPrefix(trimmed, "::")
	if strings.HasPrefix(content, "loop") {
		content = strings.TrimPrefix(content, "loop")
	} else if strings.HasPrefix(content, "cycle") {
		content = strings.TrimPrefix(content, "cycle")
	} else {
		return nil, false
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, false
	}

	lcfg := &LoopConfig{
		MaxPasses: 3,
	}

	// 1. Optional [key] prefix: e.g. [r] or [1]
	if strings.HasPrefix(content, "[") {
		closeIdx := strings.Index(content, "]")
		if closeIdx > 1 {
			lcfg.Key = strings.TrimSpace(content[1:closeIdx])
			content = strings.TrimSpace(content[closeIdx+1:])
		}
	}

	// 2. Extract key=value attributes from whitespace-separated tokens
	tokens := strings.Fields(content)
	var remainingTokens []string
	for _, tok := range tokens {
		lowerTok := strings.ToLower(tok)
		if strings.HasPrefix(lowerTok, "max=") || strings.HasPrefix(lowerTok, "limit=") || strings.HasPrefix(lowerTok, "passes=") || strings.HasPrefix(lowerTok, "count=") {
			eqIdx := strings.Index(tok, "=")
			val := strings.TrimSpace(tok[eqIdx+1:])
			lowerVal := strings.ToLower(val)
			if lowerVal == "0" || lowerVal == "-1" || lowerVal == "inf" || lowerVal == "infinite" || lowerVal == "repeat" || lowerVal == "repeate" || lowerVal == "unlimited" {
				lcfg.MaxPasses = 0 // 0 means infinite repeat loop (unbounded passes)
			} else {
				var num int
				if _, err := fmt.Sscanf(val, "%d", &num); err == nil {
					if num <= 0 {
						lcfg.MaxPasses = 0
					} else {
						lcfg.MaxPasses = num
					}
				}
			}
		} else if lowerTok == "repeat" || lowerTok == "repeate" || lowerTok == "infinite" || lowerTok == "inf" || lowerTok == "unlimited" {
			lcfg.MaxPasses = 0 // 0 means infinite repeat loop
		} else if strings.HasPrefix(lowerTok, "next=") || strings.HasPrefix(lowerTok, "exit=") || strings.HasPrefix(lowerTok, "break=") {
			eqIdx := strings.Index(tok, "=")
			lcfg.ExitTarget = strings.TrimSpace(tok[eqIdx+1:])
		} else {
			remainingTokens = append(remainingTokens, tok)
		}
	}

	body := strings.Join(remainingTokens, " ")
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, false
	}

	// 3. Parse label and target
	sep := ""
	if strings.Contains(body, "->") {
		sep = "->"
	} else if strings.Contains(body, "=>") {
		sep = "=>"
	}

	if sep != "" {
		parts := strings.SplitN(body, sep, 2)
		lcfg.Label = strings.TrimSpace(parts[0])
		lcfg.Target = strings.TrimSpace(parts[1])
		lcfg.Target = strings.TrimPrefix(lcfg.Target, "(")
		lcfg.Target = strings.TrimSuffix(lcfg.Target, ")")
		lcfg.Target = strings.TrimSpace(lcfg.Target)
	} else {
		lcfg.Target = body
	}

	if lcfg.Target == "" {
		return nil, false
	}
	if lcfg.Label == "" {
		lcfg.Label = "Loop"
	}

	return lcfg, true
}

// --- Serialization ---

func SerializeDeck(d Deck) string {
	var b strings.Builder

	meta := make(map[string]string)
	for k, v := range d.Meta {
		meta[k] = v
	}
	if d.Align != "" && d.Align != AlignCenter {
		meta["align"] = string(d.Align)
	}
	if d.Theme != "" && d.Theme != "termdeck" {
		meta["theme"] = d.Theme
	}

	if len(meta) > 0 {
		b.WriteString("---\n")
		for k, v := range meta {
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
		b.WriteString("---\n\n")
	}

	if len(d.Routes) > 0 {
		var rNames []string
		for k := range d.Routes {
			rNames = append(rNames, k)
		}
		sort.Strings(rNames)
		for _, name := range rNames {
			fmt.Fprintf(&b, "::route %s: %s\n", name, strings.Join(d.Routes[name], " -> "))
		}
		b.WriteString("\n")
	}

	for i, slide := range d.Slides {
		if i > 0 {
			b.WriteString("\n---\n\n")
		}
		if slide.ID != "" {
			fmt.Fprintf(&b, "::id %s\n", slide.ID)
		}
		if slide.NextID != "" && (slide.Loop == nil || slide.Loop.ExitTarget != slide.NextID) {
			fmt.Fprintf(&b, "::next %s\n", slide.NextID)
		}
		if slide.PrevID != "" {
			fmt.Fprintf(&b, "::prev %s\n", slide.PrevID)
		}
		if len(slide.Tags) > 0 {
			fmt.Fprintf(&b, "::tags %s\n", strings.Join(slide.Tags, ", "))
		}
		if slide.Align != "" && slide.Align != d.Align {
			fmt.Fprintf(&b, "::align %s\n", slide.Align)
		}
		if slide.Loop != nil && slide.Loop.Target != "" {
			maxPasses := slide.Loop.MaxPasses
			label := slide.Loop.Label
			if label == "" {
				label = "Loop"
			}
			var maxStr string
			if maxPasses == 0 {
				maxStr = "repeat"
			} else {
				if maxPasses < 0 {
					maxPasses = 3
				}
				maxStr = fmt.Sprintf("max=%d", maxPasses)
			}
			if slide.Loop.Key != "" {
				fmt.Fprintf(&b, "::loop [%s] %s -> %s %s", slide.Loop.Key, label, slide.Loop.Target, maxStr)
			} else {
				fmt.Fprintf(&b, "::loop %s -> %s %s", label, slide.Loop.Target, maxStr)
			}
			if slide.Loop.ExitTarget != "" {
				fmt.Fprintf(&b, " next=%s", slide.Loop.ExitTarget)
			}
			b.WriteString("\n")
		}
		for j, block := range slide.Blocks {
			if j > 0 {
				b.WriteString("\n")
			}
			b.WriteString(SerializeBlock(block))
			b.WriteString("\n")
		}
	}

	return b.String()
}

func SerializeBlock(blk Block) string {
	switch blk.Kind {
	case BlockHeading:
		prefix := strings.Repeat("#", blk.Level)
		return fmt.Sprintf("%s %s", prefix, blk.Text)
	case BlockParagraph:
		return blk.Text
	case BlockCode:
		var b strings.Builder
		if blk.NoEval {
			fmt.Fprintf(&b, "::code lang=%s eval=false\n", blk.Lang)
		} else {
			fmt.Fprintf(&b, "::code lang=%s\n", blk.Lang)
		}
		for _, line := range blk.Lines {
			b.WriteString(line)
			b.WriteString("\n")
		}
		return strings.TrimRight(b.String(), "\n")
	case BlockImage:
		return fmt.Sprintf("::image %s", blk.Src)
	case BlockDirective:
		if strings.HasPrefix(blk.Directive, "::notes") {
			var b strings.Builder
			b.WriteString("::notes\n")
			if len(blk.Lines) > 0 {
				for _, l := range blk.Lines {
					b.WriteString(l)
					b.WriteString("\n")
				}
			} else if blk.Text != "" {
				b.WriteString(blk.Text)
				b.WriteString("\n")
			}
			return strings.TrimRight(b.String(), "\n")
		}
		return blk.Directive
	case BlockList:
		return blk.Text
	case BlockTable:
		if len(blk.Lines) > 0 {
			return strings.Join(blk.Lines, "\n")
		}
		return blk.Text
	case BlockCallout:
		var b strings.Builder
		if blk.Callout != "" && blk.Callout != "quote" {
			fmt.Fprintf(&b, "> [!%s]\n", strings.ToUpper(blk.Callout))
		}
		lines := blk.Lines
		if len(lines) == 0 && blk.Text != "" {
			lines = strings.Split(blk.Text, "\n")
		}
		for i, line := range lines {
			if i > 0 {
				b.WriteString("\n")
			}
			b.WriteString("> " + line)
		}
		return b.String()
	case BlockDivider:
		return "***"
	case BlockBranch:
		if blk.BranchKey != "" {
			return fmt.Sprintf("::branch [%s] %s -> %s", blk.BranchKey, blk.Text, blk.BranchTarget)
		}
		return fmt.Sprintf("::branch %s -> %s", blk.Text, blk.BranchTarget)
	case BlockColumns:
		var b strings.Builder
		b.WriteString(":::columns\n")
		for _, col := range blk.Columns {
			b.WriteString(":::col\n")
			for j, inner := range col {
				if j > 0 {
					b.WriteString("\n")
				}
				b.WriteString(SerializeBlock(inner))
				b.WriteString("\n")
			}
		}
		b.WriteString(":::")
		return b.String()
	case BlockAnim:
		if blk.AnimPreset != "" {
			var attrs []string
			attrs = append(attrs, "preset="+blk.AnimPreset)
			if blk.AnimSpeedMs > 0 {
				attrs = append(attrs, fmt.Sprintf("speed=%dms", blk.AnimSpeedMs))
			}
			if blk.AnimWidth > 0 {
				attrs = append(attrs, fmt.Sprintf("width=%d", blk.AnimWidth))
			}
			if blk.AnimHeight > 0 {
				attrs = append(attrs, fmt.Sprintf("height=%d", blk.AnimHeight))
			}
			if blk.Text != "" {
				attrs = append(attrs, fmt.Sprintf("text=%q", blk.Text))
			}
			return "::anim " + strings.Join(attrs, " ")
		}
		var b strings.Builder
		attrs := ""
		if blk.Lang != "" {
			attrs += " lang=" + blk.Lang
		}
		speed := blk.AnimSpeedMs
		if speed <= 0 {
			speed = 800
		}
		attrs += fmt.Sprintf(" speed=%dms", speed)
		fmt.Fprintf(&b, "::anim%s\n", attrs)
		for i, frame := range blk.Frames {
			if i > 0 {
				b.WriteString("::frame\n")
			}
			b.WriteString(strings.Join(frame, "\n"))
			b.WriteString("\n")
		}
		b.WriteString("::endanim")
		return b.String()
	case BlockBanner:
		if blk.BannerStyle != "" {
			return fmt.Sprintf("::banner style=%s %s", blk.BannerStyle, blk.Text)
		}
		return "::banner " + blk.Text
	case BlockGauge:
		return "::gauge " + blk.Text
	case BlockChart:
		return "::chart " + blk.Text
	case BlockSparkline:
		return "::sparkline " + blk.Text
	case BlockPoll:
		var b strings.Builder
		b.WriteString("::poll " + blk.Text)
		for _, l := range blk.Lines {
			b.WriteString("\n" + l)
		}
		return b.String()
	case BlockQuiz:
		var b strings.Builder
		b.WriteString("::quiz " + blk.Text)
		for _, l := range blk.Lines {
			b.WriteString("\n" + l)
		}
		return b.String()
	case BlockPause:
		if blk.Directive != "" {
			return blk.Directive
		}
		return "::pause"
	case BlockBadge:
		return "::badge " + blk.Text
	case BlockKPI:
		return "::kpi " + blk.Text
	case BlockTimeline:
		var b strings.Builder
		b.WriteString("::timeline")
		for _, l := range blk.Lines {
			b.WriteString("\n" + l)
		}
		return b.String()
	default:
		return blk.Text
	}
}

// --- Links & animation helpers ---

var (
	reInlineLink = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\n]+)\)`)
	reBareURL    = regexp.MustCompile(`https?://[^\s)\]>"']+`)
)

// ExtractFirstURL returns the first URL in text, preferring markdown link targets.
func ExtractFirstURL(text string) string {
	if m := reInlineLink.FindStringSubmatch(text); len(m) == 3 {
		return strings.TrimSpace(m[2])
	}
	if m := reBareURL.FindString(text); m != "" {
		return trimTrailingURLPunct(m)
	}
	return ""
}

// InlineMarkdownLink finds the first [label](url) markdown link in text.
func InlineMarkdownLink(text string) (label, url string, ok bool) {
	if m := reInlineLink.FindStringSubmatch(text); len(m) == 3 {
		return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
	}
	return "", "", false
}

// BlockHasURL reports whether a block contains an HTTP(S) link.
func BlockHasURL(blk Block) bool {
	return firstURLInBlock(blk) != ""
}

func firstURLInBlock(blk Block) string {
	texts := []string{blk.Text, blk.Src, blk.Directive, strings.Join(blk.Lines, "\n")}
	for _, f := range blk.Frames {
		texts = append(texts, strings.Join(f, "\n"))
	}
	for _, t := range texts {
		if u := ExtractFirstURL(t); u != "" {
			return u
		}
	}
	for _, col := range blk.Columns {
		for _, inner := range col {
			if u := firstURLInBlock(inner); u != "" {
				return u
			}
		}
	}
	return ""
}

// SlideHasAnimation reports whether any block on the slide is an animated frame block.
func SlideHasAnimation(s Slide) bool {
	isAnim := func(b Block) bool {
		return b.Kind == BlockAnim && (len(b.Frames) > 0 || b.AnimPreset != "")
	}
	for _, b := range s.Blocks {
		if isAnim(b) {
			return true
		}
		if b.Kind == BlockColumns {
			for _, col := range b.Columns {
				for _, inner := range col {
					if isAnim(inner) {
						return true
					}
				}
			}
		}
	}
	return false
}

// DeckHasAnimations reports whether the deck contains any animated blocks.
func DeckHasAnimations(d Deck) bool {
	for _, s := range d.Slides {
		if SlideHasAnimation(s) {
			return true
		}
	}
	return false
}

// SlideAnimationInterval returns the frame interval for the slide's animation,
// defaulting to 800ms when absent.
func SlideAnimationInterval(s Slide) time.Duration {
	best := 0
	consider := func(b Block) {
		if b.Kind == BlockAnim && (len(b.Frames) > 0 || b.AnimPreset != "") {
			if b.AnimSpeedMs > 0 && (best == 0 || b.AnimSpeedMs < best) {
				best = b.AnimSpeedMs
			} else if b.AnimSpeedMs <= 0 && best == 0 {
				best = 800
			}
		}
	}
	for _, b := range s.Blocks {
		consider(b)
		if b.Kind == BlockColumns {
			for _, col := range b.Columns {
				for _, inner := range col {
					consider(inner)
				}
			}
		}
	}
	if best <= 0 {
		best = 800
	}
	return time.Duration(best) * time.Millisecond
}
