---
title: Termdeck Advanced Showcase
author: Termdeck
theme: synthwave
transition: wipe
progress_style: blocks
header: "{title} · Theme: {theme}"
footer: "Slide {slide}/{total} ({pct}) · Press : for Command Palette · T for Transition"
bind.T: transition
---

::id hero
::frame double
::banner style=neon TERMDECK

::anim preset=stars speed=120ms width=54 height=5

**Next-Gen Terminal Presentations** — Live ASCII animations, data widgets, incremental reveals, and interactive polls.

::notes
Welcome to the Termdeck Advanced Showcase!
Press Space/Right to advance, 's' to pause animations, 't' to cycle themes, ':' for Command Palette.

---

::id animations
::frame rounded
::banner style=gradient ASCII MOTION

### Procedural Live ASCII Animations (`::anim preset=...`)

:::columns
:::col
**Matrix Digital Rain**
::anim preset=matrix speed=110ms width=34 height=7

**Audio / Telemetry Equalizer**
::anim preset=bars speed=130ms width=34 height=6

:::col
**Radar Sweep**
::anim preset=radar speed=140ms width=34 height=7

**Typewriter Reveal**
::anim preset=typing speed=75ms width=34 text="deck showcase.deck.md --present"
:::

---

::id helix-and-waves
::banner style=accent WAVE & HELIX

:::columns
:::col
**Multi-Layer Sine Wave**
::anim preset=wave speed=110ms width=36 height=7

**ASCII Flame**
::anim preset=fire speed=120ms width=36 height=5

:::col
**Double Helix DNA**
::anim preset=dna speed=120ms width=36 height=7

**Orbital Satellites**
::anim preset=orbit speed=130ms width=36 height=5
:::

::anim preset=network speed=140ms width=54 height=5

---

::id kpi-and-timeline
::theme kanagawa
::frame rounded
::banner style=gradient ENGINE METRICS

::kpi Latency: 0.25ms | Themes: 12+∞ | Presets: 12 | Deps: 0

::badge Go 1.25 | Bubble Tea | Lipgloss | Pure ASCII

::timeline
- v0.1 | Core Markdown Slide Engine & TUI
- v0.8 | Non-Linear DAG, Loops & BFS Pathfinder
- v1.0 | Procedural ASCII, Live Polls & Infinite Themes

---

::id telemetry
::frame rounded
::banner style=gradient TELEMETRY

### Live Gauges, Charts & Sparklines

::gauge CPU Usage | 42%
::gauge Memory Pool | 74%
::gauge Disk I/O | 91%

::sparkline P99 Latency (ms) | 12 18 15 42 38 22 19 65 30 14 16 11

::chart Request Distribution | API:85 | Cache:62 | Auth:41 | Worker:28

---

::id incremental
::banner style=neon STEP REVEAL

### Incremental Slide Reveals (`::pause`)

Press `Space` or `→` to reveal each architectural layer one step at a time:

::pause

1. **AST Parser** — Pure Go Markdown & directive tokenizer

::pause

2. **Procedural Engine** — Deterministic 60ms+ ASCII frame synthesis

::pause

3. **DAG Router** — Branching forks, bounded loops, and BFS pathfinder

---

::id interactive
::frame rounded
::banner style=accent LIVE POLL & QUIZ

Press `1`–`9` to vote or answer live! Press `0` to reset.

::poll Which terminal feature is your favorite?
- Procedural ASCII Animations
- Live Code Runner (X)
- Non-Linear DAG Branching
- Data Gauges & Sparklines

::quiz What key opens the Searchable Command Palette?
- Ctrl+K
* : or Ctrl+P
- Alt+Space

---

::id diff-view
::banner style=gradient DIFF VIEW

### Syntax-Highlighted Unified Diff (`lang=diff`)

```diff
--- a/internal/view.go
+++ b/internal/view.go
@@ -1048,6 +1048,9 @@ func renderSlide(slide Slide, w, h int) {
-   visibleIndices := slide.VisibleBlockIndices()
+   revealStep := e.CurrentRevealStep(e.SlideIdx)
+   visibleIndices := slide.VisibleBlockIndicesAtStep(revealStep)
+   // Smooth terminal transitions & live ASCII widgets
```

> [!TIP]
> Press `L` to toggle line numbers, `t` to cycle all 9 themes, and `:` to try **Cycle Slide Transition Effect**!
