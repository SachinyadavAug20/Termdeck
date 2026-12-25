package internal

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// --- Tick messages for presentation timer ---

type TickMsg time.Time

func TickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return TickMsg(t)
	})
}

// AnimTickMsg drives auto-cycling animation frame blocks (::anim).
type AnimTickMsg time.Time

func AnimTickCmd(interval time.Duration) tea.Cmd {
	if interval <= 0 {
		interval = 800 * time.Millisecond
	}
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return AnimTickMsg(t)
	})
}

// TransitionTickMsg drives fast multi-frame slide transitions.
type TransitionTickMsg time.Time

func TransitionTickCmd() tea.Cmd {
	return tea.Tick(30*time.Millisecond, func(t time.Time) tea.Msg {
		return TransitionTickMsg(t)
	})
}

type WatchMsg time.Time

func WatchCmd() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg {
		return WatchMsg(t)
	})
}

// SpinnerTickMsg drives the animated loading card while a code block runs.
type SpinnerTickMsg time.Time

func SpinnerTickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return SpinnerTickMsg(t)
	})
}

// --- Editor modes ---

type EditorMode int

const (
	ModeNav EditorMode = iota
	ModeEdit
	ModePrompt
)

// --- Editor state ---

type Editor struct {
	Mode              EditorMode
	SlideIdx          int
	BlockIdx          int
	CursorCol         int
	Draft             string
	UndoStack         []string
	RedoStack         []string
	FilePath          string
	Dirty             bool
	Message           string
	ShowNotes         bool
	ShowHelp          bool
	HelpPage          int
	ZenMode           bool
	ShowLineNumbers   bool
	ShowTimer         bool
	TimerStart        time.Time
	CountdownDuration time.Duration
	CountdownActive   bool
	WatchMode         bool
	Theme             string
	ShowOverview      bool
	OverviewCursor    int
	OverviewCols      int
	ScreenBlank       bool
	ShowStats         bool
	Autoplay          bool
	AutoplayInterval  int
	AutoplayCountdown int
	AutoplayLoop      bool
	History           []int
	ShowGraphMap      bool
	GraphMapCursor    int
	GraphMapFilter    string
	GraphMapFiltering bool
	GraphMapViewMode  int // 0: Tree / Flow, 1: Detailed List, 2: Topology Metrics
	RunningCode       bool
	RunningStart      time.Time
	SpinnerFrame      int
	ShowRunner        bool
	RunnerResult      *ExecResult
	AnimFrames        map[int]int
	AnimPaused        bool
	FocusMode         bool
	FocusScroll       int
	ActiveTrack       string
	ShowTrackModal    bool
	TrackCursor       int
	ActiveRoute       string
	RouteStep         int
	ShowRouteModal    bool
	RouteCursor       int
	ShowHistoryModal  bool
	HistoryCursor     int
	ShowBranchHUD     bool
	BranchHUDCursor   int
	ShowWaypointModal bool
	WaypointCursor    int
	WaypointQuery     string
	ShowRadarModal    bool
	RadarCursor       int
	LoopCounters      map[int]int
	ShowPalette       bool
	PaletteCursor     int
	PaletteQuery      string
	RevealStep        map[int]int
	PollVotes         map[string][]int
	QuizSelected      map[string]int
	TransitionMode    string
	TransitionFrame   int
	ProgressStyle     string
	SpotlightMode     bool
	PointerStyle      string
}

func NewEditor(filePath string) Editor {
	return Editor{
		Mode:              ModeNav,
		FilePath:          filePath,
		OverviewCols:      3,
		AutoplayInterval:  5,
		AutoplayCountdown: 5,
		AutoplayLoop:      true,
		LoopCounters:      make(map[int]int),
		AnimFrames:        make(map[int]int),
		RevealStep:        make(map[int]int),
		PollVotes:         make(map[string][]int),
		QuizSelected:      make(map[string]int),
	}
}

// CurrentRevealStep returns the incremental reveal step for slideIdx.
func (e Editor) CurrentRevealStep(slideIdx int) int {
	if e.RevealStep == nil {
		return 0
	}
	return e.RevealStep[slideIdx]
}

// AdvanceReveal reveals the next ::pause group on the current slide if any remain.
func (e *Editor) AdvanceReveal(d *Deck) bool {
	if d == nil || e.SlideIdx < 0 || e.SlideIdx >= len(d.Slides) {
		return false
	}
	pauses := d.Slides[e.SlideIdx].PauseCount()
	if pauses == 0 {
		return false
	}
	if e.RevealStep == nil {
		e.RevealStep = make(map[int]int)
	}
	cur := e.RevealStep[e.SlideIdx]
	if cur < pauses {
		e.RevealStep[e.SlideIdx] = cur + 1
		e.Message = fmt.Sprintf("step %d/%d revealed", cur+2, pauses+1)
		return true
	}
	return false
}

// RewindReveal hides the last revealed ::pause group on the current slide if step > 0.
func (e *Editor) RewindReveal(d *Deck) bool {
	if d == nil || e.SlideIdx < 0 || e.SlideIdx >= len(d.Slides) {
		return false
	}
	if e.RevealStep == nil {
		return false
	}
	cur := e.RevealStep[e.SlideIdx]
	if cur > 0 {
		e.RevealStep[e.SlideIdx] = cur - 1
		return true
	}
	return false
}

// RevealAll reveals all ::pause steps on the current slide.
func (e *Editor) RevealAll(d *Deck) {
	if d == nil || e.SlideIdx < 0 || e.SlideIdx >= len(d.Slides) {
		return
	}
	pauses := d.Slides[e.SlideIdx].PauseCount()
	if pauses > 0 {
		if e.RevealStep == nil {
			e.RevealStep = make(map[int]int)
		}
		e.RevealStep[e.SlideIdx] = pauses
		e.Message = "all steps revealed"
	}
}

// EffectiveTransition returns the active slide transition mode.
func (e Editor) EffectiveTransition(d *Deck) string {
	if e.TransitionMode != "" {
		return e.TransitionMode
	}
	if d != nil && d.Transition != "" {
		return d.Transition
	}
	return "none"
}

// TriggerTransition starts a slide transition animation if enabled.
func (e *Editor) TriggerTransition(d *Deck) {
	mode := e.EffectiveTransition(d)
	if mode != "" && mode != "none" {
		e.TransitionFrame = TransitionTotalFrames
	}
}

// CycleTransition cycles through built-in slide transition effects.
func (e *Editor) CycleTransition(d *Deck) {
	modes := []string{"none", "wipe", "slide-left", "dissolve"}
	cur := e.EffectiveTransition(d)
	next := modes[1]
	for i, m := range modes {
		if m == cur {
			next = modes[(i+1)%len(modes)]
			break
		}
	}
	e.TransitionMode = next
	e.Message = "transition: " + next
}

// EffectiveProgressStyle returns the active progress bar style.
func (e Editor) EffectiveProgressStyle(d *Deck) string {
	if e.ProgressStyle != "" {
		return e.ProgressStyle
	}
	if d != nil && d.ProgressStyle != "" {
		return d.ProgressStyle
	}
	return "line"
}

// CycleProgressStyle cycles through progress bar styles.
func (e *Editor) CycleProgressStyle(d *Deck) {
	styles := []string{"line", "blocks", "dots", "arrows", "neon"}
	cur := e.EffectiveProgressStyle(d)
	next := styles[1]
	for i, s := range styles {
		if s == cur {
			next = styles[(i+1)%len(styles)]
			break
		}
	}
	e.ProgressStyle = next
	e.Message = "progress style: " + next
}

// EffectivePointer returns the active laser pointer symbol.
func (e Editor) EffectivePointer() string {
	if e.PointerStyle != "" {
		return e.PointerStyle
	}
	return "▸ "
}

// CyclePointerStyle cycles through laser pointer glyphs.
func (e *Editor) CyclePointerStyle() {
	gl := []string{"▸ ", "➤ ", "❯ ", "⚡", "◆ "}
	cur := e.EffectivePointer()
	next := gl[1]
	for i, g := range gl {
		if g == cur {
			next = gl[(i+1)%len(gl)]
			break
		}
	}
	e.PointerStyle = next
	e.Message = "pointer style: " + strings.TrimSpace(next)
}

// HandlePollQuizKey handles 0-9 key presses for interactive ::poll and ::quiz blocks.
func (e *Editor) HandlePollQuizKey(key string, d *Deck) bool {
	if d == nil || e.SlideIdx < 0 || e.SlideIdx >= len(d.Slides) {
		return false
	}
	s := d.Slides[e.SlideIdx]
	targetBlkIdx := -1
	// Prefer focused block if it is a poll/quiz, else first poll/quiz on slide.
	if e.BlockIdx >= 0 && e.BlockIdx < len(s.Blocks) {
		if s.Blocks[e.BlockIdx].Kind == BlockPoll || s.Blocks[e.BlockIdx].Kind == BlockQuiz {
			targetBlkIdx = e.BlockIdx
		}
	}
	if targetBlkIdx == -1 {
		for i, b := range s.Blocks {
			if b.Kind == BlockPoll || b.Kind == BlockQuiz {
				targetBlkIdx = i
				break
			}
		}
	}
	if targetBlkIdx == -1 {
		return false
	}
	blk := s.Blocks[targetBlkIdx]
	opts := ParsePollOptions(blk.Lines)
	if len(opts) == 0 {
		return false
	}
	k := fmt.Sprintf("%d:%d", e.SlideIdx, targetBlkIdx)
	if key == "0" {
		if blk.Kind == BlockQuiz {
			if e.QuizSelected != nil {
				delete(e.QuizSelected, k)
			}
			e.Message = "quiz reset"
		} else {
			if e.PollVotes != nil {
				delete(e.PollVotes, k)
			}
			e.Message = "poll votes reset"
		}
		return true
	}
	idx, err := strconv.Atoi(key)
	if err != nil || idx < 1 || idx > len(opts) {
		return false
	}
	optIdx := idx - 1
	if blk.Kind == BlockQuiz {
		if e.QuizSelected == nil {
			e.QuizSelected = make(map[string]int)
		}
		e.QuizSelected[k] = optIdx + 1
		if opts[optIdx].Correct {
			e.Message = fmt.Sprintf("✔ Correct: %s", opts[optIdx].Label)
		} else {
			e.Message = fmt.Sprintf("✘ Incorrect (%s) — try another option", opts[optIdx].Label)
		}
		return true
	}
	if e.PollVotes == nil {
		e.PollVotes = make(map[string][]int)
	}
	votes := e.PollVotes[k]
	if len(votes) < len(opts) {
		grown := make([]int, len(opts))
		copy(grown, votes)
		votes = grown
	}
	votes[optIdx]++
	e.PollVotes[k] = votes
	e.Message = fmt.Sprintf("voted [%d] %s (%d votes)", idx, opts[optIdx].Label, votes[optIdx])
	return true
}

// CurrentAnimFrame returns the animation tick counter for a slide (raw counter;
// callers modulo by their own frame count).
func (e Editor) CurrentAnimFrame(slideIdx int) int {
	if e.AnimFrames == nil {
		return 0
	}
	return e.AnimFrames[slideIdx]
}

// AdvanceAnimation steps the current slide's animation to its next frame.
func (e *Editor) AdvanceAnimation(d *Deck) bool {
	if d == nil || e.SlideIdx < 0 || e.SlideIdx >= len(d.Slides) {
		return false
	}
	if !SlideHasAnimation(d.Slides[e.SlideIdx]) {
		return false
	}
	if e.AnimFrames == nil {
		e.AnimFrames = make(map[int]int)
	}
	e.AnimFrames[e.SlideIdx]++
	return true
}

func (e *Editor) CycleTheme(d *Deck) {
	currentID := e.Theme
	if currentID == "" && d != nil {
		currentID = d.Theme
	}
	next := NextTheme(currentID)
	e.Theme = next.ID
	if d != nil {
		d.Theme = next.ID
		if d.Meta == nil {
			d.Meta = make(map[string]string)
		}
		d.Meta["theme"] = next.ID
		e.Save(*d)
	}
	e.Message = fmt.Sprintf("theme: %s", next.Name)
}

// --- Undo / Redo ---

func (e *Editor) SaveUndo(d Deck) {
	state := SerializeDeck(d)
	e.UndoStack = append(e.UndoStack, state)
	e.RedoStack = nil
	if len(e.UndoStack) > 100 {
		e.UndoStack = e.UndoStack[1:]
	}
}

// --- Block operations ---

func (e *Editor) currentBlock(d *Deck) *Block {
	if e.SlideIdx >= len(d.Slides) {
		return nil
	}
	slide := &d.Slides[e.SlideIdx]
	if e.BlockIdx >= len(slide.Blocks) {
		return nil
	}
	return &slide.Blocks[e.BlockIdx]
}

func (e *Editor) ToggleAutoplay(interval ...int) tea.Cmd {
	e.Autoplay = !e.Autoplay
	if e.Autoplay {
		if len(interval) > 0 && interval[0] > 0 {
			e.AutoplayInterval = interval[0]
		}
		if e.AutoplayInterval <= 0 {
			e.AutoplayInterval = 5
		}
		e.AutoplayCountdown = e.AutoplayInterval
		e.Message = fmt.Sprintf("autoplay: on (%ds interval)", e.AutoplayInterval)
		return TickCmd()
	}
	e.Message = "autoplay: off"
	return nil
}

func (e *Editor) TickAutoplay(d *Deck) bool {
	if !e.Autoplay || d == nil || len(d.Slides) == 0 {
		return false
	}
	if e.AutoplayCountdown > 1 {
		e.AutoplayCountdown--
		return false
	}

	// Countdown expired -> advance slide
	e.AutoplayCountdown = e.AutoplayInterval
	if e.SlideIdx < len(d.Slides)-1 {
		e.SlideIdx++
		e.BlockIdx = 0
		e.ClampBlockIdx(d)
		return true
	} else if e.AutoplayLoop {
		e.SlideIdx = 0
		e.BlockIdx = 0
		e.ClampBlockIdx(d)
		return true
	}
	return false
}

func (e *Editor) FollowBranch(target string, d *Deck) bool {
	if d == nil {
		return false
	}
	targetIdx := d.FindSlideByID(target)
	if targetIdx < 0 || targetIdx >= len(d.Slides) {
		return false
	}
	e.History = append(e.History, e.SlideIdx)
	e.SlideIdx = targetIdx
	e.BlockIdx = 0
	e.ClampBlockIdx(d)
	return true
}

func (e *Editor) BackHistory(d *Deck) bool {
	if len(e.History) == 0 {
		return false
	}
	prevIdx := e.History[len(e.History)-1]
	e.History = e.History[:len(e.History)-1]
	if d != nil && prevIdx >= 0 && prevIdx < len(d.Slides) {
		e.SlideIdx = prevIdx
		e.BlockIdx = 0
		e.ClampBlockIdx(d)
		return true
	}
	return false
}

func (e *Editor) JumpToHistory(stepIndex int, d *Deck) bool {
	if stepIndex < 0 || stepIndex >= len(e.History) {
		return false
	}
	targetIdx := e.History[stepIndex]
	e.History = e.History[:stepIndex]
	if d != nil && targetIdx >= 0 && targetIdx < len(d.Slides) {
		e.SlideIdx = targetIdx
		e.BlockIdx = 0
		e.ClampBlockIdx(d)
		e.Message = fmt.Sprintf("rewound to slide %d/%d", e.SlideIdx+1, len(d.Slides))
		return true
	}
	return false
}

func (e *Editor) SelectTrack(track string, d *Deck) {
	track = strings.TrimSpace(track)
	if strings.EqualFold(track, "all") {
		track = ""
	}
	e.ActiveTrack = track
	if track == "" {
		e.Message = "track: all slides"
	} else {
		e.Message = "track: " + track
		if d != nil && len(d.Slides) > 0 && !d.Slides[e.SlideIdx].HasTag(track) {
			matching := d.SlideIndicesForTag(track)
			if len(matching) > 0 {
				e.History = append(e.History, e.SlideIdx)
				e.SlideIdx = matching[0]
				e.BlockIdx = 0
				e.ClampBlockIdx(d)
			}
		}
	}
}

// CycleTrack cycles to the next available audience track tag, or wraps around to all slides.
func (e *Editor) CycleTrack(d *Deck) {
	if d == nil {
		return
	}
	tags := d.AllTags()
	if len(tags) == 0 {
		e.ActiveTrack = ""
		e.Message = "graph: deck has no audience track tags"
		return
	}
	curIdx := -1
	for i, t := range tags {
		if strings.EqualFold(t, e.ActiveTrack) {
			curIdx = i
			break
		}
	}
	nextIdx := curIdx + 1
	if nextIdx >= len(tags) {
		e.SelectTrack("", d)
	} else {
		e.SelectTrack(tags[nextIdx], d)
	}
}

func (e *Editor) NextTrackSlide(d *Deck) bool {
	if d == nil || len(d.Slides) == 0 {
		return false
	}
	if e.ActiveTrack == "" {
		if e.SlideIdx < len(d.Slides)-1 {
			e.SlideIdx++
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
			return true
		}
		return false
	}
	for i := 1; i <= len(d.Slides); i++ {
		targetIdx := (e.SlideIdx + i) % len(d.Slides)
		if d.Slides[targetIdx].HasTag(e.ActiveTrack) {
			if targetIdx != e.SlideIdx {
				e.History = append(e.History, e.SlideIdx)
				e.SlideIdx = targetIdx
				e.BlockIdx = 0
				e.ClampBlockIdx(d)
				return true
			}
			return false
		}
	}
	return false
}

func (e *Editor) PrevTrackSlide(d *Deck) bool {
	if d == nil || len(d.Slides) == 0 {
		return false
	}
	if e.ActiveTrack == "" {
		if e.SlideIdx > 0 {
			e.SlideIdx--
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
			return true
		}
		return false
	}
	for i := 1; i <= len(d.Slides); i++ {
		targetIdx := (e.SlideIdx - i + len(d.Slides)) % len(d.Slides)
		if d.Slides[targetIdx].HasTag(e.ActiveTrack) {
			if targetIdx != e.SlideIdx {
				e.History = append(e.History, e.SlideIdx)
				e.SlideIdx = targetIdx
				e.BlockIdx = 0
				e.ClampBlockIdx(d)
				return true
			}
			return false
		}
	}
	return false
}

func (e *Editor) SelectRoute(routeName string, d *Deck) {
	routeName = strings.TrimSpace(routeName)
	if strings.EqualFold(routeName, "none") || strings.EqualFold(routeName, "off") || strings.EqualFold(routeName, "all") {
		routeName = ""
	}
	if routeName == "" {
		e.ActiveRoute = ""
		e.RouteStep = 0
		e.Message = "route: none (free graph traversal)"
		return
	}
	if d == nil || len(d.Slides) == 0 {
		return
	}
	indices := d.RouteSlideIndices(routeName)
	if len(indices) == 0 {
		e.Message = "route " + routeName + ": no matching slides"
		return
	}
	e.ActiveRoute = routeName
	// Check if current slide is on this route
	foundStep := -1
	for step, idx := range indices {
		if idx == e.SlideIdx {
			foundStep = step
			break
		}
	}
	if foundStep >= 0 {
		e.RouteStep = foundStep
		e.Message = fmt.Sprintf("route: %s (step %d/%d: %s)", routeName, e.RouteStep+1, len(indices), d.Slides[e.SlideIdx].Title())
	} else {
		e.History = append(e.History, e.SlideIdx)
		e.RouteStep = 0
		e.SlideIdx = indices[0]
		e.BlockIdx = 0
		e.ClampBlockIdx(d)
		e.Message = fmt.Sprintf("route: %s (step 1/%d: %s)", routeName, len(indices), d.Slides[e.SlideIdx].Title())
	}
}

func (e *Editor) NextRouteSlide(d *Deck) bool {
	if d == nil || len(d.Slides) == 0 || e.ActiveRoute == "" {
		return false
	}
	indices := d.RouteSlideIndices(e.ActiveRoute)
	if len(indices) == 0 {
		return false
	}
	if e.RouteStep < len(indices)-1 {
		e.History = append(e.History, e.SlideIdx)
		e.RouteStep++
		e.SlideIdx = indices[e.RouteStep]
		e.BlockIdx = 0
		e.ClampBlockIdx(d)
		e.Message = fmt.Sprintf("route: %s (step %d/%d: %s)", e.ActiveRoute, e.RouteStep+1, len(indices), d.Slides[e.SlideIdx].Title())
		return true
	}
	e.Message = fmt.Sprintf("route: %s (completed - step %d/%d)", e.ActiveRoute, len(indices), len(indices))
	return false
}

func (e *Editor) PrevRouteSlide(d *Deck) bool {
	if d == nil || len(d.Slides) == 0 || e.ActiveRoute == "" {
		return false
	}
	indices := d.RouteSlideIndices(e.ActiveRoute)
	if len(indices) == 0 {
		return false
	}
	if e.RouteStep > 0 {
		e.History = append(e.History, e.SlideIdx)
		e.RouteStep--
		e.SlideIdx = indices[e.RouteStep]
		e.BlockIdx = 0
		e.ClampBlockIdx(d)
		e.Message = fmt.Sprintf("route: %s (step %d/%d: %s)", e.ActiveRoute, e.RouteStep+1, len(indices), d.Slides[e.SlideIdx].Title())
		return true
	}
	return false
}

func (e *Editor) ToggleBranchHUD(d *Deck) {
	if d == nil || len(d.Slides) == 0 {
		return
	}
	options := GetForkOptions(e.SlideIdx, *d, e.ActiveTrack, e.ActiveRoute)
	if len(options) == 0 {
		e.Message = "terminal slide: no outgoing branches"
		return
	}
	e.ShowBranchHUD = !e.ShowBranchHUD
	if e.ShowBranchHUD {
		e.BranchHUDCursor = 0
		e.Message = "branch HUD: select path (arrows/jk, enter/1-9 to jump, J/esc to close)"
	} else {
		e.Message = "branch HUD closed"
	}
}

func (e *Editor) JumpToForkOption(opt BranchForkOption, d *Deck) bool {
	if d == nil || opt.TargetIndex < 0 || opt.TargetIndex >= len(d.Slides) {
		return false
	}
	e.History = append(e.History, e.SlideIdx)
	e.SlideIdx = opt.TargetIndex
	e.BlockIdx = 0
	e.ClampBlockIdx(d)
	e.ShowBranchHUD = false
	if opt.Key != "" && opt.Label != "" {
		e.Message = fmt.Sprintf("branch [%s] ──► %s", opt.Key, opt.Label)
	} else {
		e.Message = fmt.Sprintf("jumped to slide %d/%d", e.SlideIdx+1, len(d.Slides))
	}
	return true
}

func (e *Editor) ToggleWaypointModal(d *Deck) {
	if d == nil || len(d.Slides) <= 1 {
		e.Message = "waypoint pathfinder: presentation must have multiple slides"
		return
	}
	e.ShowWaypointModal = !e.ShowWaypointModal
	if e.ShowWaypointModal {
		e.WaypointCursor = 0
		e.WaypointQuery = ""
		e.Message = "waypoint pathfinder: select destination (arrows/jk, enter: follow path, w: step, esc: close)"
	} else {
		e.Message = "waypoint pathfinder closed"
	}
}

func (e *Editor) ApplyWaypointPath(cand WaypointCandidate, d *Deck) bool {
	if d == nil || !cand.Reachable || len(cand.Path) < 2 {
		return false
	}
	routeName := fmt.Sprintf("waypoint-%d", cand.SlideIndex+1)
	var slugs []string
	for _, nodeIdx := range cand.Path {
		if nodeIdx >= 0 && nodeIdx < len(d.Slides) {
			s := d.Slides[nodeIdx]
			slug := s.ID
			if slug == "" {
				slug = s.Slug()
			}
			slugs = append(slugs, slug)
		}
	}
	if d.Routes == nil {
		d.Routes = make(map[string][]string)
	}
	d.Routes[routeName] = slugs
	e.SelectRoute(routeName, d)
	e.ShowWaypointModal = false
	e.Message = fmt.Sprintf("following optimal path to slide %d: %s (%d hops · ~%dm)", cand.SlideIndex+1, cand.Title, cand.HopCount, cand.EstMin)
	return true
}

func (e *Editor) StepWaypointPath(cand WaypointCandidate, d *Deck) bool {
	if d == nil || !cand.Reachable || len(cand.Path) < 2 {
		return false
	}
	nextIdx := cand.Path[1]
	e.History = append(e.History, e.SlideIdx)
	e.SlideIdx = nextIdx
	e.BlockIdx = 0
	e.ClampBlockIdx(d)
	e.ShowWaypointModal = false
	e.Message = fmt.Sprintf("stepped along path to [%02d] %s (target: [%02d] %s)", e.SlideIdx+1, d.Slides[e.SlideIdx].Title(), cand.SlideIndex+1, cand.Title)
	return true
}

// filterGraphSlides returns the slice of slide indices matching the current GraphMapFilter.
// If the filter is empty, it returns all slide indices [0, 1, ..., len(d.Slides)-1].
func (e *Editor) filterGraphSlides(d *Deck) []int {
	if d == nil || len(d.Slides) == 0 {
		return nil
	}
	var indices []int
	queryLower := strings.ToLower(strings.TrimSpace(e.GraphMapFilter))
	for i, s := range d.Slides {
		if queryLower == "" {
			indices = append(indices, i)
			continue
		}
		titleLower := strings.ToLower(s.Title())
		idLower := strings.ToLower(s.ID)
		idxStr := fmt.Sprintf("%d", i+1)
		matches := strings.Contains(titleLower, queryLower) ||
			strings.Contains(idLower, queryLower) ||
			idxStr == queryLower
		if !matches {
			for _, t := range s.Tags {
				if strings.Contains(strings.ToLower(t), queryLower) {
					matches = true
					break
				}
			}
		}
		if matches {
			indices = append(indices, i)
		}
	}
	return indices
}

func (e Editor) BuildVisitedMap() map[int]bool {
	visited := make(map[int]bool)
	visited[0] = true
	for _, sIdx := range e.History {
		visited[sIdx] = true
	}
	visited[e.SlideIdx] = true
	return visited
}

func (e *Editor) FindLastForkIndex(d *Deck) int {
	if d == nil || len(d.Slides) == 0 {
		return -1
	}
	for i := len(e.History) - 1; i >= 0; i-- {
		sIdx := e.History[i]
		if sIdx >= 0 && sIdx < len(d.Slides) && sIdx != e.SlideIdx {
			s := d.Slides[sIdx]
			if len(s.Branches()) > 1 {
				return sIdx
			}
		}
	}
	return -1
}

func (e *Editor) ReturnToUpstreamFork(d *Deck) bool {
	if d == nil || len(d.Slides) == 0 {
		return false
	}
	forkIdx := e.FindLastForkIndex(d)
	if forkIdx < 0 {
		e.Message = "no prior fork found in traversal history"
		return false
	}

	lastStep := -1
	for i := len(e.History) - 1; i >= 0; i-- {
		if e.History[i] == forkIdx {
			lastStep = i
			break
		}
	}
	if lastStep >= 0 {
		e.History = e.History[:lastStep]
	}
	e.SlideIdx = forkIdx
	e.BlockIdx = 0
	e.ClampBlockIdx(d)
	e.Message = fmt.Sprintf("⤺ returned to upstream fork: [%02d] %s", forkIdx+1, d.Slides[forkIdx].Title())
	return true
}

func (e *Editor) ToggleRadarModal(d *Deck) {
	if d == nil || len(d.Slides) == 0 {
		e.Message = "exploration radar: presentation has no slides"
		return
	}
	e.ShowRadarModal = !e.ShowRadarModal
	if e.ShowRadarModal {
		e.RadarCursor = 0
		e.ShowHelp = false
		e.ShowStats = false
		e.ShowOverview = false
		e.ShowGraphMap = false
		e.ShowTrackModal = false
		e.ShowRouteModal = false
		e.ShowHistoryModal = false
		e.ShowBranchHUD = false
		e.ShowWaypointModal = false
		e.Message = "graph exploration radar: browse branches (arrows/jk, enter: jump, u: fork, esc: close)"
	} else {
		e.Message = "exploration radar closed"
	}
}

func (e *Editor) JumpToRadarBranch(item BranchCoverageItem, d *Deck) bool {
	if d == nil || item.TargetIdx < 0 || item.TargetIdx >= len(d.Slides) {
		return false
	}
	e.History = append(e.History, e.SlideIdx)
	e.SlideIdx = item.TargetIdx
	e.BlockIdx = 0
	e.ClampBlockIdx(d)
	e.ShowRadarModal = false
	e.Message = fmt.Sprintf("jumped to branch [%s] %s", item.BranchKey, item.TargetTitle)
	return true
}

// --- Interactive Command Palette & Quick Actions ---

type PaletteCommand struct {
	ID          string
	Title       string
	Description string
	Shortcut    string
	Category    string
}

func GetAllPaletteCommands() []PaletteCommand {
	return []PaletteCommand{
		{ID: "next", Title: "Next Slide / Advance Edge", Description: "Advance to the next slide, graph branch, or loop pass", Shortcut: "Space / Enter", Category: "Navigation"},
		{ID: "prev", Title: "Previous Slide", Description: "Go back to the previous slide in presentation sequence", Shortcut: "← / h", Category: "Navigation"},
		{ID: "jump", Title: "Quick Slide Jump & Search", Description: "Jump directly to a slide by number or fuzzy title search", Shortcut: "/", Category: "Navigation"},
		{ID: "overview", Title: "Slide Overview & Grid Sorter", Description: "Open visual 2D thumbnail card overview of all slides", Shortcut: "o", Category: "Navigation"},
		{ID: "first", Title: "First Slide", Description: "Jump directly to the title slide (resets all loop passes)", Shortcut: "g", Category: "Navigation"},
		{ID: "last", Title: "Last Slide", Description: "Jump directly to the final slide in presentation", Shortcut: "G", Category: "Navigation"},

		{ID: "fork_hud", Title: "Branch Decision Fork HUD", Description: "Interactive preview picker for outgoing branches with live slide preview", Shortcut: "J", Category: "Graph"},
		{ID: "waypoint", Title: "Waypoint Pathfinder (Shortest Path)", Description: "Calculate and follow shortest BFS graph path to any slide", Shortcut: "W", Category: "Graph"},
		{ID: "radar", Title: "Graph Exploration Radar", Description: "View DAG completion matrix and speaking duration budget", Shortcut: "V", Category: "Graph"},
		{ID: "fork_return", Title: "Fast-Return to Upstream Fork", Description: "1-key backtrack teleport to nearest upstream decision fork", Shortcut: "U", Category: "Graph"},
		{ID: "history", Title: "Traversal History & Reflog", Description: "Inspect full presentation journey stack and rewind to any step", Shortcut: "H", Category: "Graph"},
		{ID: "map", Title: "Presentation Graph Map (ASCII DAG)", Description: "Visual ASCII diagram of slides, branches, and connections", Shortcut: "M", Category: "Graph"},
		{ID: "export_mermaid", Title: "Copy Mermaid Topology Diagram", Description: "Export presentation DAG to Mermaid graph and copy to clipboard", Shortcut: "y (in Map)", Category: "Graph"},
		{ID: "export_dot", Title: "Copy Graphviz DOT Topology", Description: "Export presentation DAG to Graphviz DOT digraph and copy to clipboard", Shortcut: "d (in Map)", Category: "Graph"},
		{ID: "route", Title: "Preset Talk Routes Switcher", Description: "Activate pre-planned paths (e.g. lightning vs deep-dive)", Shortcut: "P", Category: "Graph"},
		{ID: "track", Title: "Audience Tracks Filter", Description: "Filter presentation DAG navigation for targeted audience groups", Shortcut: "K", Category: "Graph"},
		{ID: "track_next", Title: "Hop Forward along Active Track", Description: "Jump forward to the next slide tagged with the active track", Shortcut: "]", Category: "Graph"},
		{ID: "track_prev", Title: "Hop Backward along Active Track", Description: "Jump backward to the previous slide tagged with the active track", Shortcut: "[", Category: "Graph"},

		{ID: "run_code", Title: "Execute Focused Code Snippet", Description: "Run code block live in Bash, Go, Python, Node, Ruby with output drawer", Shortcut: "X", Category: "Tools"},
		{ID: "focus_mode", Title: "Toggle Viewport Focus & Zoom", Description: "Maximize current block to fill entire terminal viewport with j/k scroll", Shortcut: "f", Category: "Tools"},
		{ID: "timer", Title: "Toggle Presentation Stopwatch", Description: "Start or pause live presentation timer on status line", Shortcut: "c", Category: "Tools"},
		{ID: "timer_reset", Title: "Reset Presentation Stopwatch", Description: "Reset presentation timer back to 00:00", Shortcut: "C", Category: "Tools"},
		{ID: "autoplay", Title: "Toggle Hands-Free Auto-Advance", Description: "Rehearse presentation with automated slide advancing pacing", Shortcut: "A", Category: "Tools"},
		{ID: "blank", Title: "Blackout / Blank Screen", Description: "Blank the screen during Q&A or discussion; any key resumes", Shortcut: "b", Category: "Tools"},
		{ID: "export_html", Title: "Export Standalone HTML Presentation", Description: "Generate single-file self-contained offline HTML deck", Shortcut: "E", Category: "Tools"},
		{ID: "stats", Title: "Presentation Metrics & Telemetry", Description: "Inspect word count, ~130 WPM pacing, and block distribution", Shortcut: "S", Category: "Tools"},
		{ID: "theme", Title: "Cycle Color Theme", Description: "Switch between 12 curated themes (Tokyo Night, Synthwave, Rose Pine, etc.)", Shortcut: "t", Category: "Tools"},
		{ID: "transition", Title: "Cycle Slide Transition Effect", Description: "Switch between none, wipe, slide-left, and dissolve slide transitions", Shortcut: "", Category: "Tools"},
		{ID: "progress_style", Title: "Cycle Progress Bar Style", Description: "Switch between line, blocks, dots, arrows, and neon progress bars", Shortcut: "", Category: "Tools"},
		{ID: "spotlight", Title: "Toggle Block Spotlight Mode", Description: "Dim all non-focused blocks on the slide to highlight the active block", Shortcut: "", Category: "Tools"},
		{ID: "pointer_style", Title: "Cycle Laser Pointer Style", Description: "Switch block cursor glyph (▸, ➤, ❯, ⚡, ◆)", Shortcut: "", Category: "Tools"},
		{ID: "reveal_all", Title: "Reveal All Incremental Steps", Description: "Show all ::pause / ::step blocks on the current slide immediately", Shortcut: "", Category: "Tools"},
		{ID: "notes", Title: "Toggle Speaker Notes Overlay", Description: "Show private speaker notes at bottom of screen", Shortcut: "n", Category: "Tools"},
		{ID: "zen", Title: "Toggle Clean Zen Mode", Description: "Hide status bar, shortcut hints, and progress line for a clean presentation canvas", Shortcut: "z", Category: "Tools"},
		{ID: "line_numbers", Title: "Toggle Code Block Line Numbers", Description: "Show line numbers on code blocks and diffs", Shortcut: "L", Category: "Tools"},
		{ID: "align", Title: "Cycle Slide Alignment", Description: "Switch text alignment between left, center, and right", Shortcut: "Tab", Category: "Tools"},
		{ID: "task", Title: "Toggle Interactive Checklist Item", Description: "Flip checklist task item state between [ ] and [x]", Shortcut: "x", Category: "Tools"},
		{ID: "yank", Title: "Copy Block / Output to Clipboard", Description: "Copy focused text or execution output via ANSI OSC 52", Shortcut: "y", Category: "Tools"},
		{ID: "open_image", Title: "Open Focused Image or Link", Description: "Open focused image in viewer, or open its link in browser", Shortcut: "p", Category: "Tools"},
		{ID: "reload", Title: "Reload Deck File from Disk", Description: "Manually re-read and parse presentation file from disk", Shortcut: "r", Category: "Tools"},

		{ID: "help", Title: "Interactive 5-Page Learning Hub", Description: "Open comprehensive in-app guide and authoring cheat sheet", Shortcut: "?", Category: "Help"},
		{ID: "edit", Title: "Enter In-Slide Markdown Editor", Description: "Edit focused slide block directly in-place with instant AST update", Shortcut: "i", Category: "Editor"},
		{ID: "add_block", Title: "Add New Slide Block Below", Description: "Insert a new block below the current selection", Shortcut: "Ctrl+N", Category: "Editor"},
		{ID: "del_block", Title: "Delete Focused Slide Block", Description: "Remove the selected slide block", Shortcut: "Ctrl+D", Category: "Editor"},
		{ID: "quit", Title: "Quit Termdeck", Description: "Exit application (auto-saves any unsaved modifications)", Shortcut: "q", Category: "System"},
	}
}

func FilterPaletteCommands(query string) []PaletteCommand {
	all := GetAllPaletteCommands()
	q := strings.TrimSpace(strings.ToLower(query))
	if q == "" {
		return all
	}
	var matches []PaletteCommand
	for _, cmd := range all {
		t := strings.ToLower(cmd.Title)
		s := strings.ToLower(cmd.Shortcut)
		c := strings.ToLower(cmd.Category)
		d := strings.ToLower(cmd.Description)
		if strings.Contains(t, q) || strings.Contains(s, q) || strings.Contains(c, q) || strings.Contains(d, q) {
			matches = append(matches, cmd)
		}
	}
	return matches
}

func (e *Editor) TogglePalette() {
	e.ShowPalette = !e.ShowPalette
	if e.ShowPalette {
		e.PaletteCursor = 0
		e.PaletteQuery = ""
		e.ShowStats = false
		e.ShowOverview = false
		e.ShowGraphMap = false
		e.ShowTrackModal = false
		e.ShowRouteModal = false
		e.ShowHistoryModal = false
		e.ShowBranchHUD = false
		e.ShowWaypointModal = false
		e.ShowRadarModal = false
		e.ShowHelp = false
		e.DismissRunner()
		e.Message = "command palette: type to filter · enter to execute · esc to close"
	} else {
		e.Message = "command palette closed"
	}
}

func (e *Editor) ExecutePaletteCommand(cmdID string, d *Deck) tea.Cmd {
	e.ShowPalette = false
	e.PaletteQuery = ""
	e.PaletteCursor = 0

	switch cmdID {
	case "next":
		if e.ActiveRoute != "" {
			e.NextRouteSlide(d)
			return nil
		}
		if d != nil && e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].Loop != nil {
			pass, maxPasses, _ := e.CurrentLoopPass(e.SlideIdx, d)
			if maxPasses == 0 || pass < maxPasses {
				e.AdvanceLoop(e.SlideIdx, d)
				return nil
			}
			curLoop := d.Slides[e.SlideIdx].Loop
			exitTarget := curLoop.ExitTarget
			if exitTarget == "" {
				exitTarget = d.Slides[e.SlideIdx].NextID
			}
			if exitTarget != "" {
				nextIdx := d.FindSlideByID(exitTarget)
				if nextIdx >= 0 && nextIdx < len(d.Slides) {
					e.History = append(e.History, e.SlideIdx)
					e.SlideIdx = nextIdx
					e.BlockIdx = 0
					e.ClampBlockIdx(d)
					e.Message = fmt.Sprintf("⟳ loop [%s] completed (%d/%d passes) ──► %s", curLoop.Label, maxPasses, maxPasses, exitTarget)
					return nil
				}
			}
		}
		if d != nil && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].NextID != "" {
			nextIdx := d.FindSlideByID(d.Slides[e.SlideIdx].NextID)
			if nextIdx >= 0 && nextIdx < len(d.Slides) {
				e.History = append(e.History, e.SlideIdx)
				e.SlideIdx = nextIdx
				e.BlockIdx = 0
				e.ClampBlockIdx(d)
				return nil
			}
		}
		if d != nil && e.SlideIdx < len(d.Slides)-1 {
			e.History = append(e.History, e.SlideIdx)
			e.SlideIdx++
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
		}
		return nil

	case "prev":
		if e.ActiveRoute != "" {
			e.PrevRouteSlide(d)
			return nil
		}
		if d != nil && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].PrevID != "" {
			prevIdx := d.FindSlideByID(d.Slides[e.SlideIdx].PrevID)
			if prevIdx >= 0 && prevIdx < len(d.Slides) {
				e.SlideIdx = prevIdx
				e.BlockIdx = 0
				e.ClampBlockIdx(d)
				return nil
			}
		}
		if e.SlideIdx > 0 {
			e.SlideIdx--
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
		}
		return nil

	case "jump":
		e.Mode = ModePrompt
		e.Draft = ""
		e.Message = "jump to slide: enter number or search title"
		return nil

	case "overview", "grid":
		e.ShowOverview = true
		e.OverviewCursor = e.SlideIdx
		if e.OverviewCols <= 0 {
			e.OverviewCols = 3
		}
		e.Message = "slide overview (arrows/hjkl to navigate, enter to jump, esc/o to close)"
		return nil

	case "first":
		e.ResetAllLoops()
		e.SlideIdx = 0
		e.BlockIdx = 0
		e.ClampBlockIdx(d)
		e.Message = fmt.Sprintf("slide %d/%d (loops reset)", e.SlideIdx+1, len(d.Slides))
		return nil

	case "last":
		if len(d.Slides) > 0 {
			e.SlideIdx = len(d.Slides) - 1
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
			e.Message = fmt.Sprintf("slide %d/%d", e.SlideIdx+1, len(d.Slides))
		}
		return nil

	case "fork_hud":
		e.ToggleBranchHUD(d)
		return nil

	case "waypoint":
		e.ToggleWaypointModal(d)
		return nil

	case "radar":
		e.ToggleRadarModal(d)
		return nil

	case "fork_return":
		e.ReturnToUpstreamFork(d)
		return nil

	case "history":
		e.ShowHistoryModal = true
		e.HistoryCursor = len(e.History)
		return nil

	case "map":
		e.ShowGraphMap = true
		e.GraphMapCursor = e.SlideIdx
		e.GraphMapFilter = ""
		e.GraphMapFiltering = false
		e.Message = "graph map: v: view mode  ·  /: search  ·  t: track  ·  y: copy Mermaid  ·  d: copy DOT  ·  w: waypoint"
		return nil

	case "export_mermaid":
		if d != nil {
			g := BuildGraph(*d)
			mermaid := g.ToMermaidWithTrack(e.ActiveTrack)
			CopyToSystemClipboard(mermaid)
			e.Message = "graph: Mermaid diagram copied to clipboard"
		}
		return nil

	case "export_dot":
		if d != nil {
			g := BuildGraph(*d)
			dot := g.ToGraphvizDOTWithTrack(e.ActiveTrack)
			CopyToSystemClipboard(dot)
			e.Message = "graph: Graphviz DOT copied to clipboard"
		}
		return nil

	case "route":
		e.ShowRouteModal = true
		e.RouteCursor = 0
		return nil

	case "track":
		e.ShowTrackModal = true
		e.TrackCursor = 0
		return nil

	case "track_next":
		e.NextTrackSlide(d)
		return nil

	case "track_prev":
		e.PrevTrackSlide(d)
		return nil

	case "run_code":
		return e.RunFocusedCode(d)

	case "focus_mode", "focus":
		e.ToggleFocusMode(d)
		return nil

	case "timer", "timer_toggle":
		e.ShowTimer = !e.ShowTimer
		if e.ShowTimer {
			if e.TimerStart.IsZero() {
				e.TimerStart = time.Now()
			}
			e.Message = "timer: on"
			return TickCmd()
		}
		e.Message = "timer: off"
		return nil

	case "timer_reset":
		e.TimerStart = time.Now()
		e.Message = "timer reset to 00:00"
		return nil

	case "autoplay":
		return e.ToggleAutoplay()

	case "blank":
		e.ScreenBlank = !e.ScreenBlank
		if e.ScreenBlank {
			e.Message = "screen blanked (press any key to resume)"
		} else {
			e.Message = "screen resumed"
		}
		return nil

	case "export_html":
		_, _ = e.ExportHTML(d)
		return nil

	case "stats":
		e.ShowStats = !e.ShowStats
		if e.ShowStats {
			e.Message = "talk statistics (press 'S', 'q', or 'esc' to close)"
		} else {
			e.Message = "statistics closed"
		}
		return nil

	case "theme":
		e.CycleTheme(d)
		return nil

	case "transition":
		e.CycleTransition(d)
		return nil

	case "progress_style":
		e.CycleProgressStyle(d)
		return nil

	case "spotlight":
		e.SpotlightMode = !e.SpotlightMode
		if e.SpotlightMode {
			e.Message = "spotlight mode: on (non-focused blocks dimmed)"
		} else {
			e.Message = "spotlight mode: off"
		}
		return nil

	case "pointer_style":
		e.CyclePointerStyle()
		return nil

	case "reveal_all":
		e.RevealAll(d)
		return nil

	case "notes":
		e.ShowNotes = !e.ShowNotes
		return nil

	case "zen":
		e.ZenMode = !e.ZenMode
		if e.ZenMode {
			e.Message = "zen mode: on"
		} else {
			e.Message = "zen mode: off"
		}
		return nil

	case "line_numbers", "lines":
		e.ShowLineNumbers = !e.ShowLineNumbers
		if e.ShowLineNumbers {
			e.Message = "line numbers: on"
		} else {
			e.Message = "line numbers: off"
		}
		return nil

	case "align":
		e.ToggleAlign(d)
		return nil

	case "task":
		e.ToggleTask(d)
		return nil

	case "yank":
		if e.ShowRunner && e.RunnerResult != nil {
			output := e.RunnerResult.Stdout
			if e.RunnerResult.Stderr != "" {
				if output != "" {
					output += "\n"
				}
				output += e.RunnerResult.Stderr
			}
			e.Message = fmt.Sprintf("yanked %d chars of execution output to clipboard", len(output))
			return tea.Printf("%s", OSC52Copy(output))
		}
		text, err := e.YankBlock(d)
		if err != nil {
			e.Message = "yank: " + err.Error()
			return nil
		}
		blk := e.currentBlock(d)
		if blk != nil && blk.Kind == BlockCode {
			e.Message = fmt.Sprintf("yanked %d code lines to clipboard", len(blk.Lines))
		} else {
			e.Message = fmt.Sprintf("yanked %d chars to clipboard", len(text))
		}
		return tea.Printf("%s", OSC52Copy(text))

	case "open_image":
		e.OpenFocusedResource(d)
		return nil

	case "reload":
		e.Reload(d)
		return nil

	case "help":
		e.ShowHelp = true
		e.HelpPage = 0
		e.Message = "help: 1-5 or tab to switch pages · esc to close"
		return nil

	case "edit":
		e.EnterEdit(d)
		return nil

	case "add_block":
		e.AddBlock(d)
		return nil

	case "del_block":
		e.DeleteBlock(d)
		return nil

	case "quit":
		if e.Dirty && e.FilePath != "" {
			e.Save(*d)
		}
		return tea.Quit
	}
	return nil
}

func (e Editor) CurrentLoopPass(slideIdx int, d *Deck) (pass int, maxPasses int, hasLoop bool) {
	if d == nil || slideIdx < 0 || slideIdx >= len(d.Slides) {
		return 0, 0, false
	}
	s := d.Slides[slideIdx]
	if s.Loop == nil {
		return 0, 0, false
	}
	if e.LoopCounters != nil {
		pass = e.LoopCounters[slideIdx]
	}
	maxPasses = s.Loop.MaxPasses
	if maxPasses < 0 {
		maxPasses = 0
	}
	return pass, maxPasses, true
}

func (e *Editor) ResetLoopCounter(slideIdx int) {
	if e.LoopCounters != nil {
		delete(e.LoopCounters, slideIdx)
	}
}

func (e *Editor) ResetAllLoops() {
	e.LoopCounters = make(map[int]int)
}

func (e *Editor) AdvanceLoop(slideIdx int, d *Deck) (tookLoop bool, targetIdx int) {
	if d == nil || slideIdx < 0 || slideIdx >= len(d.Slides) {
		return false, -1
	}
	s := d.Slides[slideIdx]
	if s.Loop == nil {
		return false, -1
	}
	if e.LoopCounters == nil {
		e.LoopCounters = make(map[int]int)
	}
	pass := e.LoopCounters[slideIdx]
	maxPasses := s.Loop.MaxPasses
	if maxPasses < 0 {
		maxPasses = 0
	}

	if maxPasses == 0 || pass < maxPasses {
		e.LoopCounters[slideIdx] = pass + 1
		tgtIdx := d.FindSlideByID(s.Loop.Target)
		if tgtIdx >= 0 && tgtIdx < len(d.Slides) {
			e.History = append(e.History, e.SlideIdx)
			e.SlideIdx = tgtIdx
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
			if maxPasses == 0 {
				e.Message = fmt.Sprintf("⟳ loop [%s]: pass %d (infinite repeat) ──► %s", s.Loop.Label, pass+1, s.Loop.Target)
			} else {
				e.Message = fmt.Sprintf("⟳ loop [%s]: pass %d/%d ──► %s", s.Loop.Label, pass+1, maxPasses, s.Loop.Target)
			}
			return true, tgtIdx
		}
	}

	// Loop pass threshold reached or target invalid -> Exit loop
	exitTarget := s.Loop.ExitTarget
	if exitTarget == "" {
		exitTarget = s.NextID
	}
	if exitTarget != "" {
		exitIdx := d.FindSlideByID(exitTarget)
		if exitIdx >= 0 && exitIdx < len(d.Slides) {
			e.History = append(e.History, e.SlideIdx)
			e.SlideIdx = exitIdx
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
			e.Message = fmt.Sprintf("✔ loop [%s] completed (%d/%d) ──► %s", s.Loop.Label, maxPasses, maxPasses, exitTarget)
			return false, exitIdx
		}
	}

	if e.SlideIdx < len(d.Slides)-1 {
		e.SlideIdx++
		e.BlockIdx = 0
		e.ClampBlockIdx(d)
		e.Message = fmt.Sprintf("✔ loop [%s] completed (%d/%d)", s.Loop.Label, maxPasses, maxPasses)
		return false, e.SlideIdx
	}

	return false, -1
}

func (e *Editor) ClampBlockIdx(d *Deck) {
	if e.SlideIdx >= len(d.Slides) {
		e.BlockIdx = 0
		return
	}
	vis := d.Slides[e.SlideIdx].VisibleBlockIndices()
	if len(vis) == 0 {
		e.BlockIdx = 0
		return
	}
	for _, idx := range vis {
		if idx == e.BlockIdx {
			return
		}
	}
	e.BlockIdx = vis[0]
}

func (e *Editor) MoveUp(d *Deck) {
	if e.SlideIdx >= len(d.Slides) {
		return
	}
	vis := d.Slides[e.SlideIdx].VisibleBlockIndices()
	if len(vis) == 0 {
		return
	}
	for i, idx := range vis {
		if idx == e.BlockIdx {
			if i > 0 {
				e.BlockIdx = vis[i-1]
				e.CursorCol = 0
			}
			return
		}
	}
	e.BlockIdx = vis[0]
	e.CursorCol = 0
}

func (e *Editor) MoveDown(d *Deck) {
	if e.SlideIdx >= len(d.Slides) {
		return
	}
	vis := d.Slides[e.SlideIdx].VisibleBlockIndices()
	if len(vis) == 0 {
		return
	}
	for i, idx := range vis {
		if idx == e.BlockIdx {
			if i < len(vis)-1 {
				e.BlockIdx = vis[i+1]
				e.CursorCol = 0
			}
			return
		}
	}
	e.BlockIdx = vis[0]
	e.CursorCol = 0
}

func (e *Editor) EnterEdit(d *Deck) {
	blk := e.currentBlock(d)
	if blk == nil {
		return
	}
	if blk.Kind == BlockAnim {
		e.Message = "animation block: edit source in deck file"
		return
	}
	e.Mode = ModeEdit
	switch blk.Kind {
	case BlockHeading:
		e.Draft = blk.Text
		e.CursorCol = len(blk.Text)
	case BlockParagraph:
		e.Draft = blk.Text
		e.CursorCol = len(blk.Text)
	case BlockCode:
		e.Draft = strings.Join(blk.Lines, "\n")
		e.CursorCol = len(e.Draft)
	case BlockList:
		e.Draft = blk.Text
		e.CursorCol = len(blk.Text)
	case BlockImage:
		e.Draft = blk.Src
		e.CursorCol = len(blk.Src)
	default:
		e.Draft = blk.Text
		e.CursorCol = len(e.Draft)
	}
}

func (e *Editor) ExitEdit(d *Deck) {
	blk := e.currentBlock(d)
	if blk == nil {
		e.Mode = ModeNav
		return
	}
	e.SaveUndo(*d)
	switch blk.Kind {
	case BlockHeading:
		blk.Text = e.Draft
	case BlockParagraph:
		blk.Text = e.Draft
	case BlockCode:
		blk.Lines = strings.Split(e.Draft, "\n")
	case BlockList:
		blk.Text = e.Draft
	case BlockImage:
		blk.Src = strings.TrimSpace(e.Draft)
	case BlockCallout:
		blk.Text = e.Draft
		blk.Lines = strings.Split(e.Draft, "\n")
	case BlockDivider:
		if e.Draft != "***" && e.Draft != "___" && e.Draft != "::hr" {
			blk.Kind = BlockParagraph
			blk.Text = e.Draft
		}
	}
	e.Mode = ModeNav
	e.Dirty = true
	e.Message = ""
}

func (e *Editor) CancelEdit() {
	e.Mode = ModeNav
	e.Draft = ""
	e.Message = ""
}

func (e *Editor) AddBlock(d *Deck) {
	if e.SlideIdx >= len(d.Slides) {
		return
	}
	e.SaveUndo(*d)
	slide := &d.Slides[e.SlideIdx]
	newBlock := Block{Kind: BlockParagraph, Text: "new block"}
	pos := e.BlockIdx + 1
	slide.Blocks = append(slide.Blocks, Block{})
	copy(slide.Blocks[pos+1:], slide.Blocks[pos:])
	slide.Blocks[pos] = newBlock
	e.BlockIdx = pos
	e.Dirty = true
	e.Message = "block added"
}

func (e *Editor) DeleteBlock(d *Deck) {
	if e.SlideIdx >= len(d.Slides) {
		return
	}
	slide := &d.Slides[e.SlideIdx]
	vis := slide.VisibleBlockIndices()
	if len(vis) <= 1 {
		e.Message = "can't delete last block"
		return
	}
	if e.BlockIdx >= len(slide.Blocks) {
		return
	}
	e.SaveUndo(*d)
	slide.Blocks = append(slide.Blocks[:e.BlockIdx], slide.Blocks[e.BlockIdx+1:]...)
	if e.BlockIdx >= len(slide.Blocks) {
		e.BlockIdx = len(slide.Blocks) - 1
	}
	e.ClampBlockIdx(d)
	e.Dirty = true
	e.Message = "block deleted"
}

func (e *Editor) MoveBlockUp(d *Deck) {
	if e.SlideIdx >= len(d.Slides) {
		return
	}
	slide := &d.Slides[e.SlideIdx]
	vis := slide.VisibleBlockIndices()
	currPos := -1
	for i, idx := range vis {
		if idx == e.BlockIdx {
			currPos = i
			break
		}
	}
	if currPos <= 0 {
		return
	}
	prevIdx := vis[currPos-1]
	e.SaveUndo(*d)
	slide.Blocks[e.BlockIdx], slide.Blocks[prevIdx] = slide.Blocks[prevIdx], slide.Blocks[e.BlockIdx]
	e.BlockIdx = prevIdx
	e.Dirty = true
}

func (e *Editor) MoveBlockDown(d *Deck) {
	if e.SlideIdx >= len(d.Slides) {
		return
	}
	slide := &d.Slides[e.SlideIdx]
	vis := slide.VisibleBlockIndices()
	currPos := -1
	for i, idx := range vis {
		if idx == e.BlockIdx {
			currPos = i
			break
		}
	}
	if currPos == -1 || currPos >= len(vis)-1 {
		return
	}
	nextIdx := vis[currPos+1]
	e.SaveUndo(*d)
	slide.Blocks[e.BlockIdx], slide.Blocks[nextIdx] = slide.Blocks[nextIdx], slide.Blocks[e.BlockIdx]
	e.BlockIdx = nextIdx
	e.Dirty = true
}

func (e *Editor) AddSlide(d *Deck) {
	e.SaveUndo(*d)
	newSlide := Slide{Blocks: []Block{{Kind: BlockParagraph, Text: "new slide"}}}
	pos := e.SlideIdx + 1
	d.Slides = append(d.Slides, Slide{})
	copy(d.Slides[pos+1:], d.Slides[pos:])
	d.Slides[pos] = newSlide
	e.SlideIdx = pos
	e.BlockIdx = 0
	e.Dirty = true
	e.Message = "slide added"
}

func (e *Editor) DeleteSlide(d *Deck) {
	if len(d.Slides) <= 1 {
		e.Message = "can't delete last slide"
		return
	}
	e.SaveUndo(*d)
	d.Slides = append(d.Slides[:e.SlideIdx], d.Slides[e.SlideIdx+1:]...)
	if e.SlideIdx >= len(d.Slides) {
		e.SlideIdx = len(d.Slides) - 1
	}
	e.BlockIdx = 0
	e.Dirty = true
	e.Message = "slide deleted"
}

// --- Save ---

func (e *Editor) Save(d Deck) {
	data := SerializeDeck(d)
	if err := os.WriteFile(e.FilePath, []byte(data), 0644); err != nil {
		e.Message = fmt.Sprintf("save error: %v", err)
		return
	}
	e.Dirty = false
	e.Message = "saved"
}

// --- Reload from disk ---

func (e *Editor) Reload(d *Deck) error {
	if e.FilePath == "" {
		return fmt.Errorf("no file path")
	}
	content, err := os.ReadFile(e.FilePath)
	if err != nil {
		return err
	}
	newDeck := ParseDeck(string(content))
	if len(newDeck.Slides) == 0 {
		return fmt.Errorf("file contains no slides")
	}
	baseDir := d.BaseDir
	deckTheme := d.Theme
	deckAlign := d.Align
	newDeck.BaseDir = baseDir
	if newDeck.Theme == "" {
		newDeck.Theme = deckTheme
	}
	if newDeck.Align == "" {
		newDeck.Align = deckAlign
	}
	*d = newDeck
	if e.Theme != "" && newDeck.Theme != "" {
		e.Theme = newDeck.Theme
		SetCurrentTheme(e.Theme)
	}
	if e.SlideIdx >= len(d.Slides) {
		e.SlideIdx = len(d.Slides) - 1
		if e.SlideIdx < 0 {
			e.SlideIdx = 0
		}
	}
	e.ClampBlockIdx(d)
	e.Dirty = false
	e.Message = "reloaded from disk"
	return nil
}

// --- Slide alignment ---

func (e *Editor) ToggleAlign(d *Deck) {
	if e.SlideIdx >= len(d.Slides) {
		return
	}
	e.SaveUndo(*d)
	cur := d.Slides[e.SlideIdx].Align
	if cur == "" {
		cur = d.Align
		if cur == "" {
			cur = AlignCenter
		}
	}
	var next AlignKind
	switch cur {
	case AlignLeft:
		next = AlignCenter
	case AlignCenter:
		next = AlignRight
	case AlignRight:
		next = AlignLeft
	default:
		next = AlignCenter
	}
	d.Slides[e.SlideIdx].Align = next
	e.Dirty = true
	e.Message = "align: " + string(next)
	if e.FilePath != "" {
		if _, err := os.Stat(e.FilePath); err == nil {
			e.Save(*d)
			e.Message = "align: " + string(next) + " (saved)"
		}
	}
}

// --- Task toggle ---

func (e *Editor) ToggleTask(d *Deck) {
	blk := e.currentBlock(d)
	if blk == nil || blk.Kind != BlockList {
		return
	}
	trimmed := strings.TrimSpace(blk.Text)
	prefix := ""
	if strings.HasPrefix(trimmed, "- ") {
		prefix = "- "
	} else if strings.HasPrefix(trimmed, "* ") {
		prefix = "* "
	}
	if prefix == "" {
		return
	}
	content := trimmed[len(prefix):]
	e.SaveUndo(*d)

	if strings.HasPrefix(content, "[ ] ") {
		blk.Text = prefix + "[x] " + content[4:]
		e.Dirty = true
		e.Message = "task: complete"
	} else if strings.HasPrefix(content, "[x] ") || strings.HasPrefix(content, "[X] ") {
		blk.Text = prefix + "[ ] " + content[4:]
		e.Dirty = true
		e.Message = "task: pending"
	} else {
		blk.Text = prefix + "[x] " + content
		e.Dirty = true
		e.Message = "task: converted"
	}

	if e.FilePath != "" {
		if _, err := os.Stat(e.FilePath); err == nil {
			e.Save(*d)
		}
	}
}

// --- Live code runner & focus mode ---

func (e *Editor) RunFocusedCode(d *Deck) tea.Cmd {
	if d == nil || e.SlideIdx >= len(d.Slides) {
		e.Message = "no slide active"
		return nil
	}
	slide := d.Slides[e.SlideIdx]
	var targetBlock *Block
	blkIdx := e.BlockIdx

	findCodeInColumns := func(cols [][]Block) *Block {
		for _, col := range cols {
			for i := range col {
				if col[i].Kind == BlockCode {
					return &col[i]
				}
			}
		}
		return nil
	}

	// 1. Check current block
	if blkIdx >= 0 && blkIdx < len(slide.Blocks) {
		if slide.Blocks[blkIdx].Kind == BlockCode {
			targetBlock = &slide.Blocks[blkIdx]
		} else if slide.Blocks[blkIdx].Kind == BlockColumns {
			targetBlock = findCodeInColumns(slide.Blocks[blkIdx].Columns)
		}
	}
	// 2. Search for first BlockCode on this slide
	if targetBlock == nil {
		for i, b := range slide.Blocks {
			if b.Kind == BlockCode {
				targetBlock = &slide.Blocks[i]
				blkIdx = i
				e.BlockIdx = i
				break
			} else if b.Kind == BlockColumns {
				if inner := findCodeInColumns(b.Columns); inner != nil {
					targetBlock = inner
					blkIdx = i
					e.BlockIdx = i
					break
				}
			}
		}
	}

	if targetBlock == nil {
		e.Message = "no code block found on this slide"
		return nil
	}

	if targetBlock.NoEval {
		e.Message = "code block is marked display-only (no-eval)"
		return nil
	}

	lang := targetBlock.Lang
	if !IsExecutableLanguage(lang) && lang != "" {
		e.Message = fmt.Sprintf("language '%s' is display-only (supported: sh, python, go, node, ruby)", lang)
		return nil
	}

	e.RunningCode = true
	e.RunningStart = time.Now()
	e.SpinnerFrame = 0
	e.ShowRunner = false
	if lang == "" {
		lang = "sh"
	}
	e.Message = fmt.Sprintf("executing [%s] code...", lang)
	env := targetBlock.Env
	if env == nil {
		env = []string{}
	}
	return ExecuteCodeCmd(*targetBlock, DefaultTimeout, e.SlideIdx+1, blkIdx+1, env)
}

// AdvanceSpinner moves the live-run loading animation forward one frame.
func (e *Editor) AdvanceSpinner() {
	e.SpinnerFrame++
	if e.SpinnerFrame < 0 {
		e.SpinnerFrame = 0
	}
}

// RunningElapsed reports how long the current code execution has been running.
func (e *Editor) RunningElapsed() time.Duration {
	if e.RunningStart.IsZero() {
		return 0
	}
	d := time.Since(e.RunningStart)
	if d < 0 {
		return 0
	}
	return d
}

func (e *Editor) ToggleFocusMode(d *Deck) {
	e.FocusMode = !e.FocusMode
	e.FocusScroll = 0
	if e.FocusMode {
		e.Message = "focus mode: on (j/k to scroll, X to run, f/esc to exit)"
	} else {
		e.Message = "focus mode: off"
	}
}

func (e *Editor) DismissRunner() {
	e.ShowRunner = false
	e.Message = "runner closed"
}

const TotalHelpPages = 5

func (e *Editor) NextHelpPage() {
	e.HelpPage = (e.HelpPage + 1) % TotalHelpPages
}

func (e *Editor) PrevHelpPage() {
	e.HelpPage = (e.HelpPage - 1 + TotalHelpPages) % TotalHelpPages
}

// --- Input handling ---

func (e *Editor) HandleKey(msg tea.KeyMsg, d *Deck) tea.Cmd {
	key := msg.String()

	switch e.Mode {
	case ModeNav:
		return e.handleNav(key, d)
	case ModeEdit:
		return e.handleEdit(key, d)
	case ModePrompt:
		return e.handlePrompt(key, d)
	}
	return nil
}

func (e *Editor) handleNav(key string, d *Deck) tea.Cmd {
	if e.ScreenBlank {
		e.ScreenBlank = false
		e.Message = "screen resumed"
		return nil
	}

	if e.ShowOverview {
		cols := e.OverviewCols
		if cols <= 0 {
			cols = 3
		}
		totalSlides := len(d.Slides)
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "o", "O":
			e.ShowOverview = false
			e.Message = ""
			return nil
		case "left", "h":
			if e.OverviewCursor > 0 {
				e.OverviewCursor--
			}
			return nil
		case "right", "l":
			if e.OverviewCursor < totalSlides-1 {
				e.OverviewCursor++
			}
			return nil
		case "up", "k":
			if e.OverviewCursor-cols >= 0 {
				e.OverviewCursor -= cols
			}
			return nil
		case "down", "j":
			if e.OverviewCursor+cols < totalSlides {
				e.OverviewCursor += cols
			} else if e.OverviewCursor < totalSlides-1 {
				e.OverviewCursor = totalSlides - 1
			}
			return nil
		case "enter", " ":
			if e.OverviewCursor >= 0 && e.OverviewCursor < totalSlides {
				e.SlideIdx = e.OverviewCursor
				e.BlockIdx = 0
				e.ClampBlockIdx(d)
				e.Message = fmt.Sprintf("jumped to slide %d/%d", e.SlideIdx+1, totalSlides)
			}
			e.ShowOverview = false
			return nil
		case "g", "home":
			e.OverviewCursor = 0
			return nil
		case "G", "end":
			if totalSlides > 0 {
				e.OverviewCursor = totalSlides - 1
			}
			return nil
		case "q", "ctrl+c":
			e.ShowOverview = false
			return nil
		}
		return nil
	}

	if e.ShowStats {
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "S", "q", "ctrl+c":
			e.ShowStats = false
			return nil
		}
		return nil
	}

	if e.ShowGraphMap {
		filtered := e.filterGraphSlides(d)
		totalFiltered := len(filtered)

		if e.GraphMapFiltering {
			if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
			case "esc":
				e.GraphMapFiltering = false
				return nil
			case "enter":
				e.GraphMapFiltering = false
				return nil
			case "backspace":
				if len(e.GraphMapFilter) > 0 {
					r := []rune(e.GraphMapFilter)
					e.GraphMapFilter = string(r[:len(r)-1])
					e.GraphMapCursor = 0
				}
				return nil
			case "ctrl+u":
				e.GraphMapFilter = ""
				e.GraphMapCursor = 0
				return nil
			default:
				if len(key) == 1 {
					e.GraphMapFilter += key
					e.GraphMapCursor = 0
					return nil
				} else if key == "space" {
					e.GraphMapFilter += " "
					e.GraphMapCursor = 0
					return nil
				}
			}
			return nil
		}

		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "M", "m":
			e.ShowGraphMap = false
			e.GraphMapFiltering = false
			e.GraphMapFilter = ""
			e.Message = ""
			return nil
		case "v":
			e.GraphMapViewMode = (e.GraphMapViewMode + 1) % 3
			modeNames := []string{"Tree / Flow View", "Detailed List View", "Topology Metrics"}
			e.Message = fmt.Sprintf("graph: switched to %s", modeNames[e.GraphMapViewMode])
			return nil
		case "/":
			e.GraphMapFiltering = true
			return nil
		case "c":
			e.GraphMapFilter = ""
			e.GraphMapCursor = 0
			e.Message = "graph: filter cleared"
			return nil
		case "t", "tab":
			e.CycleTrack(d)
			e.Message = fmt.Sprintf("graph: active track -> %s", e.ActiveTrack)
			return nil
		case "y":
			if d != nil {
				g := BuildGraph(*d)
				mermaid := g.ToMermaidWithTrack(e.ActiveTrack)
				CopyToSystemClipboard(mermaid)
				e.Message = "graph: Mermaid diagram copied to clipboard"
			}
			return nil
		case "d":
			if d != nil {
				g := BuildGraph(*d)
				dot := g.ToGraphvizDOTWithTrack(e.ActiveTrack)
				CopyToSystemClipboard(dot)
				e.Message = "graph: Graphviz DOT copied to clipboard"
			}
			return nil
		case "w":
			targetSlideIdx := -1
			if e.GraphMapCursor >= 0 && e.GraphMapCursor < totalFiltered {
				targetSlideIdx = filtered[e.GraphMapCursor]
			}
			e.ShowGraphMap = false
			e.GraphMapFiltering = false
			if d != nil && targetSlideIdx >= 0 && targetSlideIdx != e.SlideIdx {
				e.ToggleWaypointModal(d)
				if targetSlideIdx < len(d.Slides) {
					e.WaypointQuery = d.Slides[targetSlideIdx].Title()
				}
			}
			return nil
		case "up", "k":
			if e.GraphMapCursor > 0 {
				e.GraphMapCursor--
			}
			return nil
		case "down", "j":
			if e.GraphMapCursor < totalFiltered-1 {
				e.GraphMapCursor++
			}
			return nil
		case "g", "home":
			e.GraphMapCursor = 0
			return nil
		case "G", "end":
			if totalFiltered > 0 {
				e.GraphMapCursor = totalFiltered - 1
			}
			return nil
		case "enter", " ":
			if d != nil && e.GraphMapCursor >= 0 && e.GraphMapCursor < totalFiltered {
				targetIdx := filtered[e.GraphMapCursor]
				if targetIdx >= 0 && targetIdx < len(d.Slides) {
					if targetIdx != e.SlideIdx {
						e.History = append(e.History, e.SlideIdx)
						e.SlideIdx = targetIdx
						e.BlockIdx = 0
						e.ClampBlockIdx(d)
						e.Message = fmt.Sprintf("jumped to slide %d/%d", e.SlideIdx+1, len(d.Slides))
					}
				}
			}
			e.ShowGraphMap = false
			e.GraphMapFiltering = false
			return nil
		case "q", "ctrl+c":
			e.ShowGraphMap = false
			e.GraphMapFiltering = false
			return nil
		}
		return nil
	}

	if e.ShowTrackModal {
		tags := d.AllTags()
		totalOptions := len(tags) + 1
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "q", "K":
			e.ShowTrackModal = false
			return nil
		case "up", "k":
			if e.TrackCursor > 0 {
				e.TrackCursor--
			}
			return nil
		case "down", "j":
			if e.TrackCursor < totalOptions-1 {
				e.TrackCursor++
			}
			return nil
		case "g", "home":
			e.TrackCursor = 0
			return nil
		case "G", "end":
			if totalOptions > 0 {
				e.TrackCursor = totalOptions - 1
			}
			return nil
		case "0":
			e.SelectTrack("", d)
			e.ShowTrackModal = false
			return nil
		case "1", "2", "3", "4", "5", "6", "7", "8", "9":
			idx := int(key[0] - '0')
			if idx <= len(tags) {
				e.SelectTrack(tags[idx-1], d)
				e.ShowTrackModal = false
				return nil
			}
		case "enter", " ":
			if e.TrackCursor == 0 {
				e.SelectTrack("", d)
			} else if e.TrackCursor-1 < len(tags) {
				e.SelectTrack(tags[e.TrackCursor-1], d)
			}
			e.ShowTrackModal = false
			return nil
		}
		return nil
	}

	if e.ShowRouteModal {
		routeNames := d.AllRouteNames()
		totalOptions := len(routeNames) + 1
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "q", "P":
			e.ShowRouteModal = false
			return nil
		case "up", "k":
			if e.RouteCursor > 0 {
				e.RouteCursor--
			}
			return nil
		case "down", "j":
			if e.RouteCursor < totalOptions-1 {
				e.RouteCursor++
			}
			return nil
		case "g", "home":
			e.RouteCursor = 0
			return nil
		case "G", "end":
			if totalOptions > 0 {
				e.RouteCursor = totalOptions - 1
			}
			return nil
		case "0":
			e.SelectRoute("", d)
			e.ShowRouteModal = false
			return nil
		case "1", "2", "3", "4", "5", "6", "7", "8", "9":
			idx := int(key[0] - '0')
			if idx <= len(routeNames) {
				e.SelectRoute(routeNames[idx-1], d)
				e.ShowRouteModal = false
				return nil
			}
		case "enter", " ":
			if e.RouteCursor == 0 {
				e.SelectRoute("", d)
			} else if e.RouteCursor-1 < len(routeNames) {
				e.SelectRoute(routeNames[e.RouteCursor-1], d)
			}
			e.ShowRouteModal = false
			return nil
		}
		return nil
	}

	if e.ShowHistoryModal {
		totalSteps := len(e.History) + 1
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "q", "H":
			e.ShowHistoryModal = false
			return nil
		case "up", "k":
			if e.HistoryCursor > 0 {
				e.HistoryCursor--
			}
			return nil
		case "down", "j":
			if e.HistoryCursor < totalSteps-1 {
				e.HistoryCursor++
			}
			return nil
		case "g", "home":
			e.HistoryCursor = 0
			return nil
		case "G", "end":
			if totalSteps > 0 {
				e.HistoryCursor = totalSteps - 1
			}
			return nil
		case "c", "C":
			e.History = nil
			e.HistoryCursor = 0
			e.Message = "traversal history cleared"
			e.ShowHistoryModal = false
			return nil
		case "backspace":
			if e.BackHistory(d) {
				if e.HistoryCursor > len(e.History) {
					e.HistoryCursor = len(e.History)
				}
				e.Message = fmt.Sprintf("back to slide %d/%d", e.SlideIdx+1, len(d.Slides))
			}
			return nil
		case "1", "2", "3", "4", "5", "6", "7", "8", "9":
			step := int(key[0]-'0') - 1
			if step < len(e.History) {
				e.JumpToHistory(step, d)
				e.ShowHistoryModal = false
				return nil
			}
		case "enter", " ":
			if e.HistoryCursor < len(e.History) {
				e.JumpToHistory(e.HistoryCursor, d)
			}
			e.ShowHistoryModal = false
			return nil
		}
		return nil
	}

	if e.ShowPalette {
		matches := FilterPaletteCommands(e.PaletteQuery)
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "ctrl+c":
			e.ShowPalette = false
			e.Message = "command palette closed"
			return nil
		case "up", "ctrl+p":
			if len(matches) > 0 {
				e.PaletteCursor = (e.PaletteCursor - 1 + len(matches)) % len(matches)
			}
			return nil
		case "down", "ctrl+n", "tab":
			if len(matches) > 0 {
				e.PaletteCursor = (e.PaletteCursor + 1) % len(matches)
			}
			return nil
		case "shift+tab":
			if len(matches) > 0 {
				e.PaletteCursor = (e.PaletteCursor - 1 + len(matches)) % len(matches)
			}
			return nil
		case "enter":
			if len(matches) > 0 && e.PaletteCursor < len(matches) {
				cmd := matches[e.PaletteCursor]
				return e.ExecutePaletteCommand(cmd.ID, d)
			}
			e.ShowPalette = false
			return nil
		case "backspace":
			if len(e.PaletteQuery) > 0 {
				e.PaletteQuery = e.PaletteQuery[:len(e.PaletteQuery)-1]
				e.PaletteCursor = 0
			}
			return nil
		default:
			if len(key) == 1 && key[0] >= 32 {
				e.PaletteQuery += key
				e.PaletteCursor = 0
			}
			return nil
		}
	}

	if e.ShowHelp {
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "q", "?", "f1":
			e.ShowHelp = false
			e.Message = "help closed"
			return nil
		case "right", "l", "tab", "n", "pgdown":
			e.NextHelpPage()
			return nil
		case "left", "h", "shift+tab", "p", "pgup":
			e.PrevHelpPage()
			return nil
		case "1":
			e.HelpPage = 0
			return nil
		case "2":
			e.HelpPage = 1
			return nil
		case "3":
			e.HelpPage = 2
			return nil
		case "4":
			e.HelpPage = 3
			return nil
		case "5":
			e.HelpPage = 4
			return nil
		}
		return nil
	}

	if e.ShowBranchHUD {
		options := GetForkOptions(e.SlideIdx, *d, e.ActiveTrack, e.ActiveRoute)
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "q", "J":
			e.ShowBranchHUD = false
			e.Message = "branch HUD closed"
			return nil
		case "up", "k":
			if e.BranchHUDCursor > 0 {
				e.BranchHUDCursor--
			}
			return nil
		case "down", "j":
			if e.BranchHUDCursor < len(options)-1 {
				e.BranchHUDCursor++
			}
			return nil
		case "g", "home":
			e.BranchHUDCursor = 0
			return nil
		case "G", "end":
			if len(options) > 0 {
				e.BranchHUDCursor = len(options) - 1
			}
			return nil
		case "1", "2", "3", "4", "5", "6", "7", "8", "9":
			for _, opt := range options {
				if opt.Key == key {
					e.JumpToForkOption(opt, d)
					return nil
				}
			}
			idx := int(key[0] - '0')
			if idx <= len(options) {
				e.JumpToForkOption(options[idx-1], d)
				return nil
			}
		case "enter", " ":
			if e.BranchHUDCursor >= 0 && e.BranchHUDCursor < len(options) {
				e.JumpToForkOption(options[e.BranchHUDCursor], d)
			}
			return nil
		}
		return nil
	}

	if e.ShowWaypointModal {
		candidates := FindWaypointCandidates(e.SlideIdx, *d, e.WaypointQuery)
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "W":
			e.ShowWaypointModal = false
			e.Message = "waypoint pathfinder closed"
			return nil
		case "up", "k":
			if e.WaypointCursor > 0 {
				e.WaypointCursor--
			}
			return nil
		case "down", "j":
			if e.WaypointCursor < len(candidates)-1 {
				e.WaypointCursor++
			}
			return nil
		case "g", "home":
			e.WaypointCursor = 0
			return nil
		case "G", "end":
			if len(candidates) > 0 {
				e.WaypointCursor = len(candidates) - 1
			}
			return nil
		case "backspace":
			if len(e.WaypointQuery) > 0 {
				e.WaypointQuery = e.WaypointQuery[:len(e.WaypointQuery)-1]
				e.WaypointCursor = 0
			} else {
				e.ShowWaypointModal = false
				e.Message = "waypoint pathfinder closed"
			}
			return nil
		case "enter":
			if e.WaypointCursor >= 0 && e.WaypointCursor < len(candidates) {
				cand := candidates[e.WaypointCursor]
				if cand.Reachable {
					e.ApplyWaypointPath(cand, d)
				} else {
					e.Message = fmt.Sprintf("target [%02d] %s is not reachable downstream from current slide", cand.SlideIndex+1, cand.Title)
				}
			}
			return nil
		case "w":
			if e.WaypointCursor >= 0 && e.WaypointCursor < len(candidates) {
				cand := candidates[e.WaypointCursor]
				if cand.Reachable {
					e.StepWaypointPath(cand, d)
				} else {
					e.Message = fmt.Sprintf("target [%02d] %s is not reachable downstream", cand.SlideIndex+1, cand.Title)
				}
			}
			return nil
		default:
			if len(key) == 1 && key[0] >= 32 {
				e.WaypointQuery += key
				e.WaypointCursor = 0
			}
			return nil
		}
	}

	if e.ShowRadarModal {
		bg := BuildGraph(*d)
		visitedMap := e.BuildVisitedMap()
		radar := bg.CalculateRadarStats(*d, visitedMap, e.SlideIdx)
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "q", "V":
			e.ShowRadarModal = false
			e.Message = "graph exploration radar closed"
			return nil
		case "up", "k":
			if e.RadarCursor > 0 {
				e.RadarCursor--
			}
			return nil
		case "down", "j":
			if e.RadarCursor < len(radar.Items)-1 {
				e.RadarCursor++
			}
			return nil
		case "g", "home":
			e.RadarCursor = 0
			return nil
		case "G", "end":
			if len(radar.Items) > 0 {
				e.RadarCursor = len(radar.Items) - 1
			}
			return nil
		case "u", "U":
			if len(radar.Items) > 0 && e.RadarCursor >= 0 && e.RadarCursor < len(radar.Items) {
				item := radar.Items[e.RadarCursor]
				e.History = append(e.History, e.SlideIdx)
				e.SlideIdx = item.ForkSlideIdx
				e.BlockIdx = 0
				e.ClampBlockIdx(d)
				e.ShowRadarModal = false
				e.Message = fmt.Sprintf("jumped to fork: [%02d] %s", item.ForkSlideIdx+1, item.ForkTitle)
			}
			return nil
		case "1", "2", "3", "4", "5", "6", "7", "8", "9":
			for _, item := range radar.Items {
				if item.BranchKey == key {
					e.JumpToRadarBranch(item, d)
					return nil
				}
			}
			idx := int(key[0] - '1')
			if idx >= 0 && idx < len(radar.Items) {
				e.JumpToRadarBranch(radar.Items[idx], d)
				return nil
			}
		case "enter", " ":
			if len(radar.Items) > 0 && e.RadarCursor >= 0 && e.RadarCursor < len(radar.Items) {
				e.JumpToRadarBranch(radar.Items[e.RadarCursor], d)
			}
			return nil
		}
		return nil
	}

	if e.FocusMode {
		if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
		case "esc", "f", "F", "q", "ctrl+c":
			e.FocusMode = false
			e.FocusScroll = 0
			e.Message = "focus mode: off"
			return nil
		case "down", "j":
			e.FocusScroll++
			return nil
		case "up", "k":
			if e.FocusScroll > 0 {
				e.FocusScroll--
			}
			return nil
		case "g", "home":
			e.FocusScroll = 0
			return nil
		case "G", "end":
			e.FocusScroll = 100
			return nil
		case "X", "ctrl+x":
			return e.RunFocusedCode(d)
		case "x":
			blk := e.currentBlock(d)
			if blk != nil && blk.Kind == BlockCode {
				return e.RunFocusedCode(d)
			}
			e.ToggleTask(d)
			return nil
		case "y", "Y":
			if e.ShowRunner && e.RunnerResult != nil {
				output := e.RunnerResult.Stdout
				if e.RunnerResult.Stderr != "" {
					if output != "" {
						output += "\n"
					}
					output += e.RunnerResult.Stderr
				}
				e.Message = fmt.Sprintf("yanked %d chars of execution output to clipboard", len(output))
				return tea.Printf("%s", OSC52Copy(output))
			}
			text, err := e.YankBlock(d)
			if err != nil {
				e.Message = "yank: " + err.Error()
				return nil
			}
			return tea.Printf("%s", OSC52Copy(text))
		case "t", "T":
			e.CycleTheme(d)
			return nil
		case "L":
			e.ShowLineNumbers = !e.ShowLineNumbers
			return nil
		case "p":
			e.OpenFocusedResource(d)
			return nil
		}
		return nil
	}

	if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
	case "q", "ctrl+c":
		if e.Dirty && e.FilePath != "" {
			e.Save(*d)
		}
		return tea.Quit

	case "right", "l", " ", "enter", "pgdown":
		if e.ShowRunner {
			e.ShowRunner = false
		}
		if e.Autoplay {
			e.AutoplayCountdown = e.AutoplayInterval
		}
		if key == "enter" {
			blk := e.currentBlock(d)
			if blk != nil && blk.Kind == BlockBranch && blk.BranchTarget != "" {
				if e.FollowBranch(blk.BranchTarget, d) {
					e.Message = fmt.Sprintf("branch [%s] ──► %s", blk.BranchKey, blk.Text)
					e.TriggerTransition(d)
					return nil
				}
			}
		}
		if e.AdvanceReveal(d) {
			return nil
		}
		if e.ActiveRoute != "" {
			if e.NextRouteSlide(d) {
				e.TriggerTransition(d)
				return nil
			}
		}
		if d != nil && e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].Loop != nil {
			pass, maxPasses, _ := e.CurrentLoopPass(e.SlideIdx, d)
			if maxPasses == 0 || pass < maxPasses {
				e.AdvanceLoop(e.SlideIdx, d)
				return nil
			}
			curLoop := d.Slides[e.SlideIdx].Loop
			loopLabel := curLoop.Label
			exitTarget := curLoop.ExitTarget
			if exitTarget == "" {
				exitTarget = d.Slides[e.SlideIdx].NextID
			}
			if exitTarget != "" {
				nextIdx := d.FindSlideByID(exitTarget)
				if nextIdx >= 0 && nextIdx < len(d.Slides) {
					e.History = append(e.History, e.SlideIdx)
					e.SlideIdx = nextIdx
					e.BlockIdx = 0
					e.ClampBlockIdx(d)
					e.TriggerTransition(d)
					e.Message = fmt.Sprintf("✔ loop [%s] completed (%d/%d) ──► %s", loopLabel, maxPasses, maxPasses, exitTarget)
					return nil
				}
			}
		}
		if d != nil && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].NextID != "" {
			nextIdx := d.FindSlideByID(d.Slides[e.SlideIdx].NextID)
			if nextIdx >= 0 && nextIdx < len(d.Slides) {
				e.History = append(e.History, e.SlideIdx)
				e.SlideIdx = nextIdx
				e.BlockIdx = 0
				e.ClampBlockIdx(d)
				e.TriggerTransition(d)
				return nil
			}
		}
		if d != nil && e.SlideIdx < len(d.Slides)-1 {
			e.SlideIdx++
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
			e.TriggerTransition(d)
		}

	case "left", "h", "pgup":
		if e.ShowRunner {
			e.ShowRunner = false
		}
		if e.Autoplay {
			e.AutoplayCountdown = e.AutoplayInterval
		}
		if e.RewindReveal(d) {
			return nil
		}
		if e.ActiveRoute != "" {
			if e.PrevRouteSlide(d) {
				e.TriggerTransition(d)
				return nil
			}
		}
		if d != nil && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].PrevID != "" {
			prevIdx := d.FindSlideByID(d.Slides[e.SlideIdx].PrevID)
			if prevIdx >= 0 && prevIdx < len(d.Slides) {
				e.SlideIdx = prevIdx
				e.BlockIdx = 0
				e.ClampBlockIdx(d)
				e.TriggerTransition(d)
				return nil
			}
		}
		if e.SlideIdx > 0 {
			e.SlideIdx--
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
			e.TriggerTransition(d)
		}

	case "backspace":
		if e.ShowRunner {
			e.ShowRunner = false
		}
		if e.Autoplay {
			e.AutoplayCountdown = e.AutoplayInterval
		}
		if e.BackHistory(d) {
			e.Message = fmt.Sprintf("back to slide %d/%d", e.SlideIdx+1, len(d.Slides))
			return nil
		}
		if d != nil && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].PrevID != "" {
			prevIdx := d.FindSlideByID(d.Slides[e.SlideIdx].PrevID)
			if prevIdx >= 0 && prevIdx < len(d.Slides) {
				e.SlideIdx = prevIdx
				e.BlockIdx = 0
				e.ClampBlockIdx(d)
				return nil
			}
		}
		if e.SlideIdx > 0 {
			e.SlideIdx--
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
		}

	case "H":
		if e.ShowRunner {
			e.ShowRunner = false
		}
		e.ShowHistoryModal = !e.ShowHistoryModal
		e.HistoryCursor = len(e.History)
		return nil

	case "J":
		if e.ShowRunner {
			e.ShowRunner = false
		}
		e.ToggleBranchHUD(d)
		return nil

	case "W":
		if e.ShowRunner {
			e.ShowRunner = false
		}
		e.ToggleWaypointModal(d)
		return nil

	case "V":
		if e.ShowRunner {
			e.ShowRunner = false
		}
		e.ToggleRadarModal(d)
		return nil

	case "U":
		if e.ShowRunner {
			e.ShowRunner = false
		}
		e.ReturnToUpstreamFork(d)
		return nil

	case "0":
		if e.HandlePollQuizKey("0", d) {
			return nil
		}

	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		if e.ShowRunner {
			e.ShowRunner = false
		}
		if d != nil && e.SlideIdx < len(d.Slides) {
			if d.Slides[e.SlideIdx].Loop != nil && d.Slides[e.SlideIdx].Loop.Key == key {
				e.AdvanceLoop(e.SlideIdx, d)
				return nil
			}
			branch := d.Slides[e.SlideIdx].FindBranchByKey(key)
			if branch != nil {
				if e.FollowBranch(branch.Target, d) {
					e.Message = fmt.Sprintf("branch [%s] ──► %s", branch.Key, branch.Label)
					e.TriggerTransition(d)
					return nil
				}
			}
			if e.HandlePollQuizKey(key, d) {
				return nil
			}
		}

	case "M":
		e.ShowGraphMap = !e.ShowGraphMap
		if e.ShowGraphMap {
			e.GraphMapCursor = e.SlideIdx
			e.GraphMapFilter = ""
			e.GraphMapFiltering = false
			e.Message = "presentation graph map (arrows/jk to select, enter to jump, M/esc to close)"
		} else {
			e.Message = "graph map closed"
		}

	case "down", "j":
		e.MoveDown(d)
	case "up", "k":
		e.MoveUp(d)

	case "/":
		e.Mode = ModePrompt
		e.Draft = ""
		e.CursorCol = 0
		e.Message = "jump: enter slide number or search"

	case "g":
		e.ResetAllLoops()
		e.SlideIdx = 0
		e.BlockIdx = 0
		e.ClampBlockIdx(d)
	case "G":
		e.SlideIdx = len(d.Slides) - 1
		e.BlockIdx = 0
		if e.SlideIdx < 0 {
			e.SlideIdx = 0
		}
		e.ClampBlockIdx(d)

	case "n":
		e.ShowNotes = !e.ShowNotes
		if e.ShowNotes {
			e.Message = "notes open (press 'n' to hide)"
		} else {
			e.Message = "notes closed"
		}

	case "z", "Z":
		e.ZenMode = !e.ZenMode
		if e.ZenMode {
			e.Message = "clean mode: on (press z to restore footer)"
		} else {
			e.Message = "clean mode: off"
		}

	case "c":
		e.ShowTimer = !e.ShowTimer
		if e.ShowTimer {
			if e.TimerStart.IsZero() {
				e.TimerStart = time.Now()
			}
			e.Message = "timer: on (press 'C' to reset)"
			return TickCmd()
		}
		e.Message = "timer: off"

	case "C":
		e.TimerStart = time.Now()
		if e.CountdownActive {
			e.Message = "countdown reset"
		} else {
			e.ShowTimer = true
			e.Message = "timer: reset to 00:00"
		}
		return TickCmd()

	case "r", "R":
		if d != nil && e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) && d.Slides[e.SlideIdx].Loop != nil && strings.EqualFold(d.Slides[e.SlideIdx].Loop.Key, "r") {
			e.AdvanceLoop(e.SlideIdx, d)
			return nil
		}
		if err := e.Reload(d); err == nil {
			e.Message = "reloaded from disk"
		} else {
			e.Message = "reload error: " + err.Error()
		}

	case "L":
		e.ShowLineNumbers = !e.ShowLineNumbers
		if e.ShowLineNumbers {
			e.Message = "line numbers: on"
		} else {
			e.Message = "line numbers: off"
		}

	case "s":
		if d != nil && e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) && SlideHasAnimation(d.Slides[e.SlideIdx]) {
			e.AnimPaused = !e.AnimPaused
			if e.AnimPaused {
				e.Message = "animation paused (press s to resume)"
			} else {
				e.Message = "animation playing"
			}
		}

	case "x":
		blk := e.currentBlock(d)
		if blk != nil && blk.Kind == BlockCode {
			return e.RunFocusedCode(d)
		}
		e.ToggleTask(d)

	case "X", "ctrl+x":
		return e.RunFocusedCode(d)

	case "f", "F":
		e.ToggleFocusMode(d)
		return nil

	case "o", "O":
		e.ShowOverview = true
		e.OverviewCursor = e.SlideIdx
		if e.OverviewCols <= 0 {
			e.OverviewCols = 3
		}
		e.Message = "slide overview (arrows/hjkl to navigate, enter to jump, esc/o to close)"

	case "b", "B":
		e.ScreenBlank = !e.ScreenBlank
		if e.ScreenBlank {
			e.Message = "screen blanked (press any key to resume)"
		} else {
			e.Message = "screen resumed"
		}

	case "y", "Y":
		if e.ShowRunner && e.RunnerResult != nil {
			output := e.RunnerResult.Stdout
			if e.RunnerResult.Stderr != "" {
				if output != "" {
					output += "\n"
				}
				output += e.RunnerResult.Stderr
			}
			e.Message = fmt.Sprintf("yanked %d chars of execution output to clipboard", len(output))
			return tea.Printf("%s", OSC52Copy(output))
		}
		text, err := e.YankBlock(d)
		if err != nil {
			e.Message = "yank: " + err.Error()
			return nil
		}
		blk := e.currentBlock(d)
		if blk != nil && blk.Kind == BlockCode {
			e.Message = fmt.Sprintf("yanked %d code lines to clipboard", len(blk.Lines))
		} else {
			e.Message = fmt.Sprintf("yanked %d chars to clipboard", len(text))
		}
		return tea.Printf("%s", OSC52Copy(text))

	case "E":
		_, _ = e.ExportHTML(d)

	case "S":
		e.ShowStats = !e.ShowStats
		if e.ShowStats {
			e.Message = "talk statistics (press 'S', 'q', or 'esc' to close)"
		} else {
			e.Message = "statistics closed"
		}

	case "A":
		return e.ToggleAutoplay()

	case "i", "a", "I":
		e.EnterEdit(d)

	case "ctrl+n":
		e.AddBlock(d)
	case "ctrl+d":
		e.DeleteBlock(d)

	case "ctrl+k":
		e.MoveBlockUp(d)
	case "ctrl+j":
		e.MoveBlockDown(d)

	case "ctrl+N":
		e.AddSlide(d)
	case "ctrl+D":
		e.DeleteSlide(d)

	case "u":
		if len(e.UndoStack) > 0 {
			currentState := SerializeDeck(*d)
			e.RedoStack = append(e.RedoStack, currentState)
			state := e.UndoStack[len(e.UndoStack)-1]
			e.UndoStack = e.UndoStack[:len(e.UndoStack)-1]
			baseDir := d.BaseDir
			deckAlign := d.Align
			deckTheme := d.Theme
			*d = ParseDeck(state)
			d.BaseDir = baseDir
			if d.Align == "" {
				d.Align = deckAlign
			}
			if d.Theme == "" {
				d.Theme = deckTheme
			}
			e.Theme = d.Theme
			e.Message = "undo"
		}
	case "ctrl+r":
		if len(e.RedoStack) > 0 {
			currentState := SerializeDeck(*d)
			e.UndoStack = append(e.UndoStack, currentState)
			state := e.RedoStack[len(e.RedoStack)-1]
			e.RedoStack = e.RedoStack[:len(e.RedoStack)-1]
			baseDir := d.BaseDir
			deckAlign := d.Align
			deckTheme := d.Theme
			*d = ParseDeck(state)
			d.BaseDir = baseDir
			if d.Align == "" {
				d.Align = deckAlign
			}
			if d.Theme == "" {
				d.Theme = deckTheme
			}
			e.Theme = d.Theme
			e.Message = "redo"
		}

	case "ctrl+s":
		e.Save(*d)

	case "tab", "ctrl+a":
		e.ToggleAlign(d)

	case "t", "T", "ctrl+t", "f2":
		e.CycleTheme(d)

	case "p":
		e.OpenFocusedResource(d)

	case "K":
		e.ShowTrackModal = !e.ShowTrackModal
		e.TrackCursor = 0
		e.ShowHelp = false
		e.ShowOverview = false
		e.ShowStats = false
		e.ShowGraphMap = false
		e.ShowRouteModal = false
		e.DismissRunner()
		return nil

	case "P":
		e.ShowRouteModal = !e.ShowRouteModal
		e.RouteCursor = 0
		e.ShowHelp = false
		e.ShowOverview = false
		e.ShowStats = false
		e.ShowGraphMap = false
		e.ShowTrackModal = false
		e.DismissRunner()
		return nil

	case "]", "ctrl+]":
		e.NextTrackSlide(d)
		return nil

	case "[", "ctrl+[":
		e.PrevTrackSlide(d)
		return nil

	case ":", "ctrl+p":
		e.TogglePalette()
		return nil

	case "?", "f1":
		e.ShowHelp = !e.ShowHelp
		if e.ShowHelp {
			e.ShowPalette = false
			e.ShowStats = false
			e.ShowOverview = false
			e.ShowGraphMap = false
			e.ShowTrackModal = false
			e.ShowRouteModal = false
			e.ShowHistoryModal = false
			e.ShowBranchHUD = false
			e.ShowWaypointModal = false
			e.ShowRadarModal = false
			e.DismissRunner()
			e.Message = "help: 1-5 or tab to switch pages · esc to close"
		} else {
			e.Message = "help closed"
		}
		return nil

	case "esc":
		if e.ShowPalette {
			e.ShowPalette = false
			e.Message = "command palette closed"
			return nil
		}
		if e.ShowRunner {
			e.ShowRunner = false
			e.Message = "runner closed"
			return nil
		}
		if e.ShowHelp {
			e.ShowHelp = false
			e.Message = "help closed"
			return nil
		}
		if e.ShowOverview {
			e.ShowOverview = false
			return nil
		}
		if e.ShowGraphMap {
			e.ShowGraphMap = false
			return nil
		}
		if e.ShowTrackModal {
			e.ShowTrackModal = false
			return nil
		}
		if e.ShowRouteModal {
			e.ShowRouteModal = false
			return nil
		}
		if e.ShowStats {
			e.ShowStats = false
			return nil
		}
		e.Message = ""
	}

	return nil
}

// OpenFocusedResource opens the focused image card in the system viewer, or
// opens the first HTTP(S) link found in the focused block (or current slide).
func (e *Editor) OpenFocusedResource(d *Deck) {
	blk := e.currentBlock(d)
	if blk != nil && blk.Kind == BlockImage {
		fullPath, found := ResolveImagePath(blk.Src, d.BaseDir)
		if found {
			if err := openFile(fullPath); err == nil {
				e.Message = "opened " + filepath.Base(fullPath)
			} else {
				e.Message = fmt.Sprintf("open error: %v", err)
			}
		} else {
			e.Message = "image not found: " + blk.Src
		}
		return
	}

	url := ""
	if blk != nil {
		url = firstURLInBlock(*blk)
	}
	if url == "" && d != nil && e.SlideIdx >= 0 && e.SlideIdx < len(d.Slides) {
		for _, b := range d.Slides[e.SlideIdx].Blocks {
			if u := firstURLInBlock(b); u != "" {
				url = u
				break
			}
		}
	}
	if url == "" {
		if blk != nil {
			e.Message = "focused block has no link or image"
		}
		return
	}
	if err := openFile(url); err == nil {
		e.Message = "opened " + url
	} else {
		e.Message = fmt.Sprintf("open error: %v", err)
	}
}

func openFile(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}

// OSC52Copy constructs the terminal OSC 52 sequence for copying text to the host system clipboard.
func OSC52Copy(text string) string {
	b64 := base64.StdEncoding.EncodeToString([]byte(text))
	return fmt.Sprintf("\x1b]52;c;%s\x07", b64)
}

// CopyToSystemClipboard attempts to dispatch text to standard host clipboard utilities.
func CopyToSystemClipboard(text string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "windows":
		cmd = exec.Command("clip")
	default:
		if _, err := exec.LookPath("wl-copy"); err == nil {
			cmd = exec.Command("wl-copy")
		} else if _, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command("xclip", "-selection", "clipboard")
		} else if _, err := exec.LookPath("xsel"); err == nil {
			cmd = exec.Command("xsel", "--clipboard", "--input")
		}
	}
	if cmd != nil {
		cmd.Stdin = strings.NewReader(text)
		_ = cmd.Start()
	}
}

// YankBlock extracts the text/code content of the focused block and dispatches it to the system clipboard.
func (e *Editor) YankBlock(d *Deck) (string, error) {
	blk := e.currentBlock(d)
	if blk == nil {
		return "", fmt.Errorf("no block selected")
	}
	var text string
	switch blk.Kind {
	case BlockCode:
		text = strings.Join(blk.Lines, "\n")
	case BlockTable:
		text = strings.Join(blk.Lines, "\n")
	case BlockCallout:
		if len(blk.Lines) > 0 {
			text = strings.Join(blk.Lines, "\n")
		} else {
			text = blk.Text
		}
	default:
		text = blk.Text
	}
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("block is empty")
	}
	CopyToSystemClipboard(text)
	return text, nil
}

func (e *Editor) handleEdit(key string, d *Deck) tea.Cmd {
	if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
	case "esc", "ctrl+c":
		e.CancelEdit()
		return nil

	case "enter":
		e.ExitEdit(d)
		if e.FilePath != "" {
			if _, err := os.Stat(e.FilePath); err == nil {
				e.Save(*d)
			}
		}
		return nil

	case "ctrl+t", "f2":
		e.CycleTheme(d)
		return nil

	case "backspace":
		if e.CursorCol > 0 && len(e.Draft) > 0 {
			e.Draft = e.Draft[:e.CursorCol-1] + e.Draft[e.CursorCol:]
			e.CursorCol--
		}
		return nil

	case "delete":
		if e.CursorCol < len(e.Draft) {
			e.Draft = e.Draft[:e.CursorCol] + e.Draft[e.CursorCol+1:]
		}
		return nil

	case "left":
		if e.CursorCol > 0 {
			e.CursorCol--
		}
		return nil

	case "right":
		if e.CursorCol < len(e.Draft) {
			e.CursorCol++
		}
		return nil

	case "home", "0":
		e.CursorCol = 0
		return nil

	case "end", "$":
		e.CursorCol = len(e.Draft)
		return nil

	default:
		if len(key) == 1 && key[0] >= 32 {
			e.Draft = e.Draft[:e.CursorCol] + key + e.Draft[e.CursorCol:]
			e.CursorCol++
		}
	}

	return nil
}

func (e *Editor) handlePrompt(key string, d *Deck) tea.Cmd {
	if d != nil && len(d.Keybinds) > 0 {
		if cmdID, ok := d.Keybinds[key]; ok {
			return e.ExecutePaletteCommand(cmdID, d)
		}
	}

	switch key {
	case "esc", "ctrl+c":
		e.Mode = ModeNav
		e.Draft = ""
		e.Message = ""
		return nil

	case "enter":
		query := strings.TrimSpace(e.Draft)
		e.Mode = ModeNav
		e.Draft = ""
		if query == "" {
			e.Message = ""
			return nil
		}

		var slideNum int
		if n, err := fmt.Sscanf(query, "%d", &slideNum); err == nil && n == 1 {
			target := slideNum - 1
			if target < 0 {
				target = 0
			}
			if target >= len(d.Slides) {
				target = len(d.Slides) - 1
			}
			e.SlideIdx = target
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
			e.Message = fmt.Sprintf("jumped to slide %d/%d", target+1, len(d.Slides))
			return nil
		}

		lowerQuery := strings.ToLower(query)
		foundIdx := -1
		for idx, slide := range d.Slides {
			title := strings.ToLower(slide.Title())
			if strings.Contains(title, lowerQuery) {
				foundIdx = idx
				break
			}
			foundInBlock := false
			for _, b := range slide.Blocks {
				if strings.Contains(strings.ToLower(b.Text), lowerQuery) {
					foundInBlock = true
					break
				}
				for _, l := range b.Lines {
					if strings.Contains(strings.ToLower(l), lowerQuery) {
						foundInBlock = true
						break
					}
				}
				if foundInBlock {
					break
				}
			}
			if foundInBlock {
				foundIdx = idx
				break
			}
		}

		if foundIdx != -1 {
			e.SlideIdx = foundIdx
			e.BlockIdx = 0
			e.ClampBlockIdx(d)
			e.Message = fmt.Sprintf("jumped to slide %d: %s", foundIdx+1, d.Slides[foundIdx].Title())
		} else {
			e.Message = fmt.Sprintf("no slide matching %q", query)
		}
		return nil

	case "backspace":
		if len(e.Draft) > 0 {
			e.Draft = e.Draft[:len(e.Draft)-1]
			e.CursorCol = len(e.Draft)
		}
		return nil

	default:
		if len(key) == 1 && key[0] >= 32 {
			e.Draft += key
			e.CursorCol = len(e.Draft)
		}
		return nil
	}
}
