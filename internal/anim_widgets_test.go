package internal

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestASCIIBannerRendering(t *testing.T) {
	rows := RenderASCIIBannerRows("TERM")
	if len(rows) != 5 {
		t.Fatalf("expected 5 banner rows, got %d", len(rows))
	}
	for _, style := range []string{"accent", "gradient", "neon", "box"} {
		out := RenderASCIIBanner("GO 2026!", style, 100)
		if out == "" {
			t.Fatalf("expected non-empty banner for style %q", style)
		}
	}
	narrow := RenderASCIIBanner("VERY LONG BANNER TITLE", "gradient", 10)
	if strings.Contains(narrow, "\n") {
		t.Fatalf("expected single-line fallback when narrow, got:\n%s", narrow)
	}
}

func TestProceduralAnimPresets(t *testing.T) {
	presets := []string{"matrix", "wave", "bars", "radar", "pulse", "typing", "stars", "dna", "fire", "clock", "network", "orbit"}
	for _, p := range presets {
		if !IsValidAnimPreset(p) {
			t.Fatalf("expected preset %q to be valid", p)
		}
		f0 := RenderProceduralAnimFrame(p, "Hello Termdeck", 40, 6, 0)
		f1 := RenderProceduralAnimFrame(p, "Hello Termdeck", 40, 6, 3)
		if len(f0) == 0 || len(f1) == 0 {
			t.Fatalf("preset %q returned empty frames", p)
		}
		if strings.Join(f0, "\n") == strings.Join(f1, "\n") {
			t.Errorf("preset %q did not advance between frame 0 and 3", p)
		}
	}
}

func TestParseAndSerializeNewBlocks(t *testing.T) {
	src := `---
title: Showcase
theme: tokyo-night
transition: wipe
---
::frame rounded
::banner style=gradient TERMDECK

::anim preset=matrix speed=120ms width=36 height=5

::gauge CPU Load | 78%

::chart Latency | p50:12 | p95:45 | p99:120

::sparkline Throughput | 10 25 18 42 60 35

::pause

::poll Best editor?
- Neovim
- VS Code

::quiz 2 + 2 = ?
- 3
* 4
`
	d := ParseDeck(src)
	if d.Transition != "wipe" {
		t.Fatalf("expected transition 'wipe', got %q", d.Transition)
	}
	if len(d.Slides) != 1 {
		t.Fatalf("expected 1 slide, got %d", len(d.Slides))
	}
	s := d.Slides[0]
	if s.Frame != "rounded" {
		t.Fatalf("expected slide frame 'rounded', got %q", s.Frame)
	}
	if !SlideHasAnimation(s) {
		t.Fatalf("expected SlideHasAnimation true for procedural anim")
	}
	if s.PauseCount() != 1 {
		t.Fatalf("expected 1 pause marker, got %d", s.PauseCount())
	}

	// Verify SerializeBlock round-trips
	for _, b := range s.Blocks {
		ser := SerializeBlock(b)
		if ser == "" {
			t.Fatalf("SerializeBlock returned empty for kind %v", b.Kind)
		}
	}

	// Verify View renders cleanly without panicking
	ed := NewEditor("")
	ed.TransitionFrame = 2
	out := View(d, ed, 100, 36)
	if out == "" {
		t.Fatalf("expected non-empty View output")
	}
}

func TestIncrementalRevealAndPollQuiz(t *testing.T) {
	src := `# Step Slide

First block

::pause

Second block

::poll Favorite?
- Go
- Rust

::quiz Capital of France?
- Berlin
* Paris
`
	d := ParseDeck(src)
	ed := NewEditor("")

	// Initially step 0: only First block (and heading) visible
	vis0 := d.Slides[0].VisibleBlockIndicesAtStep(ed.CurrentRevealStep(0))
	if len(vis0) != 2 {
		t.Fatalf("expected 2 visible blocks at step 0, got %d", len(vis0))
	}

	// Pressing space reveals step 1 instead of advancing slide
	ed.HandleKey(tea.KeyMsg{Type: tea.KeySpace}, &d)
	if ed.SlideIdx != 0 {
		t.Fatalf("expected to stay on slide 0 while revealing, got %d", ed.SlideIdx)
	}
	if ed.CurrentRevealStep(0) != 1 {
		t.Fatalf("expected reveal step 1, got %d", ed.CurrentRevealStep(0))
	}

	// Pressing left rewinds reveal step
	ed.HandleKey(tea.KeyMsg{Type: tea.KeyLeft}, &d)
	if ed.CurrentRevealStep(0) != 0 {
		t.Fatalf("expected reveal step 0 after rewind, got %d", ed.CurrentRevealStep(0))
	}

	// Poll voting
	ed.RevealAll(&d)
	if !ed.HandlePollQuizKey("1", &d) {
		t.Fatalf("expected poll vote to be handled")
	}
	if len(ed.PollVotes["0:4"]) == 0 || ed.PollVotes["0:4"][0] != 1 {
		t.Fatalf("expected 1 vote for option 1, got %v", ed.PollVotes)
	}

	// Quiz answering
	ed.BlockIdx = 5
	if !ed.HandlePollQuizKey("2", &d) {
		t.Fatalf("expected quiz answer to be handled")
	}
	if !strings.Contains(ed.Message, "Correct") {
		t.Fatalf("expected Correct message, got %q", ed.Message)
	}
	ed.HandlePollQuizKey("0", &d)
	if ed.QuizSelected["0:5"] != 0 {
		t.Fatalf("expected quiz reset to 0")
	}
}

func TestCycleTransitionAndExport(t *testing.T) {
	d := ParseDeck("::banner DEMO\n\n::anim preset=wave width=30 height=5\n\n::gauge Disk | 90%\n")
	ed := NewEditor("")
	ed.CycleTransition(&d)
	if ed.EffectiveTransition(&d) != "wipe" {
		t.Fatalf("expected 'wipe', got %q", ed.EffectiveTransition(&d))
	}
	html := ExportHTML(d, "Demo")
	if !strings.Contains(html, "ascii-banner") || !strings.Contains(html, "anim-block") {
		t.Fatalf("expected exported HTML to contain ascii-banner and anim-block")
	}
}

func TestInfiniteCustomizationAndNewWidgets(t *testing.T) {
	src := `---
title: Custom Deck
theme: synthwave
theme.accent: #ff6b6b
progress_style: dots
header: "{title} | {slide}/{total}"
footer: "Theme: {theme}"
bind.T: transition
---
::theme dracula accent=#00ff99
::badge Go 1.25 | Zero-Deps | Fast

::kpi Latency: 0.2ms | Tests: 200+

::timeline
- v0.1 | Start
- v1.0 | Release
`
	d := ParseDeck(src)
	if d.ProgressStyle != "dots" || d.ThemeOverrides["accent"] != "#ff6b6b" || d.Keybinds["T"] != "transition" {
		t.Fatalf("unexpected deck customization: %+v", d)
	}
	ed := NewEditor("")
	ed.SpotlightMode = true
	ed.CycleProgressStyle(&d)
	if ed.EffectiveProgressStyle(&d) != "arrows" {
		t.Fatalf("expected 'arrows', got %q", ed.EffectiveProgressStyle(&d))
	}
	ed.CyclePointerStyle()
	if ed.EffectivePointer() == "▸ " {
		t.Fatalf("expected pointer style to cycle")
	}
	out := View(d, ed, 100, 36)
	if !strings.Contains(out, "Custom Deck | 1/1") {
		t.Fatalf("expected expanded header in View output")
	}
	// Custom keybind execution
	ed.HandleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}}, &d)
	if ed.EffectiveTransition(&d) != "wipe" {
		t.Fatalf("expected custom keybind T to cycle transition to wipe, got %q", ed.EffectiveTransition(&d))
	}
	SetCurrentTheme("termdeck")
}
