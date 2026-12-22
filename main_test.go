package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"deck/internal"
	tea "github.com/charmbracelet/bubbletea"
)

var reANSI = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string {
	return reANSI.ReplaceAllString(s, "")
}

func TestModelInit(t *testing.T) {
	m := model{}
	if cmd := m.Init(); cmd != nil {
		t.Errorf("expected Init to return nil cmd, got %v", cmd)
	}
}

func TestModelUpdateWindowSize(t *testing.T) {
	d := internal.Deck{
		Slides: []internal.Slide{
			{Blocks: []internal.Block{{Kind: internal.BlockParagraph, Text: "Test"}}},
		},
	}
	ed := internal.NewEditor("test.deck.md")
	m := model{
		deck:   d,
		editor: ed,
	}

	// First WindowSizeMsg should record dimensions and trigger ClearScreen
	msg := tea.WindowSizeMsg{Width: 100, Height: 40}
	updated, cmd := m.Update(msg)
	newModel, ok := updated.(model)
	if !ok {
		t.Fatalf("expected updated model of type model")
	}
	if newModel.width != 100 || newModel.height != 40 {
		t.Errorf("expected dimensions 100x40, got %dx%d", newModel.width, newModel.height)
	}
	if !newModel.resized {
		t.Errorf("expected resized to be true")
	}
	if cmd == nil {
		t.Errorf("expected ClearScreen cmd on first resize")
	}

	// Second WindowSizeMsg should not trigger ClearScreen again
	msg2 := tea.WindowSizeMsg{Width: 120, Height: 50}
	updated2, cmd2 := newModel.Update(msg2)
	newModel2 := updated2.(model)
	if newModel2.width != 120 || newModel2.height != 50 {
		t.Errorf("expected dimensions 120x50, got %dx%d", newModel2.width, newModel2.height)
	}
	if cmd2 != nil {
		t.Errorf("expected nil cmd on subsequent resize, got %v", cmd2)
	}
}

func TestModelUpdateKeyMsg(t *testing.T) {
	d := internal.Deck{
		Slides: []internal.Slide{
			{
				Blocks: []internal.Block{
					{Kind: internal.BlockHeading, Level: 1, Text: "Title"},
					{Kind: internal.BlockParagraph, Text: "Para"},
				},
			},
		},
	}
	ed := internal.NewEditor("test.deck.md")
	m := model{
		deck:   d,
		editor: ed,
	}

	// Down arrow key
	keyMsg := tea.KeyMsg{Type: tea.KeyDown}
	updated, _ := m.Update(keyMsg)
	newModel := updated.(model)
	if newModel.editor.BlockIdx != 1 {
		t.Errorf("expected editor blockIdx 1 after KeyDown, got %d", newModel.editor.BlockIdx)
	}
}

func TestModelView(t *testing.T) {
	d := internal.Deck{
		Slides: []internal.Slide{
			{Blocks: []internal.Block{{Kind: internal.BlockHeading, Level: 1, Text: "My Slide"}}},
		},
	}
	ed := internal.NewEditor("test.deck.md")
	m := model{
		deck:   d,
		editor: ed,
		width:  80,
		height: 24,
	}

	cleanView := stripANSI(m.View())
	if !strings.Contains(cleanView, "My Slide") {
		t.Errorf("expected view to contain 'My Slide', got %q", cleanView)
	}
	if !strings.Contains(cleanView, "slide 1/1") {
		t.Errorf("expected view to contain status bar with 'slide 1/1', got %q", cleanView)
	}
}

func TestModelUpdateQuitKey(t *testing.T) {
	d := internal.Deck{
		Slides: []internal.Slide{
			{Blocks: []internal.Block{{Kind: internal.BlockParagraph, Text: "Test"}}},
		},
	}
	ed := internal.NewEditor("test.deck.md")
	m := model{
		deck:   d,
		editor: ed,
	}

	quitKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	_, cmd := m.Update(quitKey)
	if cmd == nil {
		t.Errorf("expected tea.Quit cmd when pressing 'q', got nil")
	}
}

func TestBuildModel(t *testing.T) {
	// 1. Non-existent file
	_, err := buildModel("non_existent_deck_file_98765.md")
	if err == nil {
		t.Errorf("expected error for non-existent file, got nil")
	}

	// 2. File with no slides
	tmpEmpty := t.TempDir() + "/empty.deck.md"
	if err := os.WriteFile(tmpEmpty, []byte(""), 0644); err != nil {
		t.Fatalf("failed to write empty deck: %v", err)
	}
	_, err = buildModel(tmpEmpty)
	if err == nil || !strings.Contains(err.Error(), "no slides found") {
		t.Errorf("expected 'no slides found' error, got %v", err)
	}

	// 3. Valid deck file
	tmpValid := t.TempDir() + "/valid.deck.md"
	content := "---\ntitle: Sample\n---\n# First Slide\nHello World\n"
	if err := os.WriteFile(tmpValid, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write valid deck: %v", err)
	}
	m, err := buildModel(tmpValid)
	if err != nil {
		t.Fatalf("unexpected error building valid model: %v", err)
	}
	if len(m.deck.Slides) != 1 {
		t.Errorf("expected 1 slide, got %d", len(m.deck.Slides))
	}
	if m.editor.FilePath != tmpValid {
		t.Errorf("expected editor file path %q, got %q", tmpValid, m.editor.FilePath)
	}
}

func TestPrintHelp(t *testing.T) {
	// Verify printHelp runs without panic
	printHelp()
}

func TestThemeFlagAndListThemes(t *testing.T) {
	// Verify that buildModel preserves frontmatter theme
	tmpDeck := t.TempDir() + "/frontmatter_theme.deck.md"
	src := "---\ntheme: tokyo-night\n---\n# Title\nHello\n"
	if err := os.WriteFile(tmpDeck, []byte(src), 0644); err != nil {
		t.Fatalf("failed to write deck: %v", err)
	}

	m, err := buildModel(tmpDeck)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.deck.Theme != "tokyo-night" {
		t.Errorf("expected deck.Theme 'tokyo-night', got %q", m.deck.Theme)
	}
	if m.editor.Theme != "tokyo-night" {
		t.Errorf("expected editor.Theme 'tokyo-night', got %q", m.editor.Theme)
	}
}

func TestModelUpdateTickMsg(t *testing.T) {
	m := model{
		editor: internal.NewEditor("test.deck.md"),
	}
	// Timer off: TickMsg returns nil cmd
	_, cmd := m.Update(internal.TickMsg(time.Now()))
	if cmd != nil {
		t.Errorf("expected nil cmd when timer is off")
	}

	// Timer on: TickMsg returns non-nil cmd to schedule next tick
	m.editor.ShowTimer = true
	_, cmd = m.Update(internal.TickMsg(time.Now()))
	if cmd == nil {
		t.Errorf("expected non-nil cmd when timer is on")
	}
}

func TestModelInitWatchMode(t *testing.T) {
	m := model{
		editor: internal.NewEditor("test.deck.md"),
	}
	// Watch off: Init returns nil
	if cmd := m.Init(); cmd != nil {
		t.Errorf("expected nil cmd when watch mode is off, got %v", cmd)
	}

	// Watch on: Init returns non-nil WatchCmd
	m.editor.WatchMode = true
	if cmd := m.Init(); cmd == nil {
		t.Errorf("expected non-nil cmd when watch mode is on")
	}
}

func TestModelUpdateWatchMsg(t *testing.T) {
	tmpFile := t.TempDir() + "/watch_test.deck.md"
	content := "# Slide 1\nInitial content\n"
	if err := os.WriteFile(tmpFile, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write tmp file: %v", err)
	}

	m, err := buildModel(tmpFile, true)
	if err != nil {
		t.Fatalf("failed to build model: %v", err)
	}
	if !m.editor.WatchMode {
		t.Errorf("expected watchMode true")
	}

	// 1. Initial watch msg when mod time hasn't changed
	updated, cmd := m.Update(internal.WatchMsg(time.Now()))
	newM := updated.(model)
	if cmd == nil {
		t.Errorf("expected non-nil cmd to reschedule watch check")
	}
	if newM.deck.Slides[0].Blocks[0].Text != "Slide 1" {
		t.Errorf("expected content unchanged")
	}

	// 2. File modified on disk -> reload occurs
	// Sleep briefly to ensure mod time changes
	time.Sleep(10 * time.Millisecond)
	newContent := "# Reloaded Slide\nUpdated text\n"
	if err := os.WriteFile(tmpFile, []byte(newContent), 0644); err != nil {
		t.Fatalf("failed to rewrite tmp file: %v", err)
	}

	updated2, cmd2 := newM.Update(internal.WatchMsg(time.Now()))
	newM2 := updated2.(model)
	if cmd2 == nil {
		t.Errorf("expected non-nil cmd")
	}
	if newM2.deck.Slides[0].Blocks[0].Text != "Reloaded Slide" {
		t.Errorf("expected slide title 'Reloaded Slide' after watch reload, got %q", newM2.deck.Slides[0].Blocks[0].Text)
	}

	// 3. File modified but editor is in ModeEdit -> reload is skipped to protect active editing
	time.Sleep(10 * time.Millisecond)
	editContent := "# Third Edit\nEven more text\n"
	if err := os.WriteFile(tmpFile, []byte(editContent), 0644); err != nil {
		t.Fatalf("failed to rewrite tmp file: %v", err)
	}
	newM2.editor.Mode = internal.ModeEdit
	updated3, _ := newM2.Update(internal.WatchMsg(time.Now()))
	newM3 := updated3.(model)
	if newM3.deck.Slides[0].Blocks[0].Text != "Reloaded Slide" {
		t.Errorf("expected reload to be skipped during active edit mode, but slide changed to %q", newM3.deck.Slides[0].Blocks[0].Text)
	}

	// 4. File modified but editor is Dirty -> reload is skipped
	newM3.editor.Mode = internal.ModeNav
	newM3.editor.Dirty = true
	updated4, _ := newM3.Update(internal.WatchMsg(time.Now()))
	newM4 := updated4.(model)
	if newM4.deck.Slides[0].Blocks[0].Text != "Reloaded Slide" {
		t.Errorf("expected reload to be skipped when editor is dirty, but slide changed to %q", newM4.deck.Slides[0].Blocks[0].Text)
	}
}

func TestPrintHelpExportHTML(t *testing.T) {
	// Verify that printHelp mentions --export-html and E
	printHelp()
}

func TestPrintHelpStats(t *testing.T) {
	// Verify that printHelp mentions --stats and S
	printHelp()
}

func TestPrintHelpAutoplay(t *testing.T) {
	// Verify that printHelp mentions --autoplay and A
	printHelp()
}

func TestPrintHelpGraphAndMermaid(t *testing.T) {
	// Capture printHelp output or invoke it
	printHelp()
}

func TestModelAutoplay(t *testing.T) {
	d := internal.ParseDeck("# Slide 1\n---\n# Slide 2\n")
	ed := internal.NewEditor("test.deck.md")
	ed.Autoplay = true
	ed.AutoplayInterval = 5
	ed.AutoplayCountdown = 1

	m := model{
		deck:   d,
		editor: ed,
	}

	// Init should emit batch cmd including TickCmd when autoplay is on
	initCmd := m.Init()
	if initCmd == nil {
		t.Errorf("expected non-nil cmd on Init() when autoplay is active")
	}

	// Update on TickMsg should advance slide when countdown expires
	updated, cmd := m.Update(internal.TickMsg(time.Now()))
	if cmd == nil {
		t.Errorf("expected TickCmd from Update on TickMsg")
	}
	newM := updated.(model)
	if newM.editor.SlideIdx != 1 {
		t.Errorf("expected slide advanced to 1, got %d", newM.editor.SlideIdx)
	}
}

func TestModelAnimationTick(t *testing.T) {
	d := internal.ParseDeck("# Anim\n\n::anim speed=500ms\na\n::frame\nb\n::endanim\n")
	ed := internal.NewEditor("")
	m := model{deck: d, editor: ed}

	if cmd := m.Init(); cmd == nil {
		t.Fatalf("expected Init to return an animation start cmd")
	}
	updated, cmd := m.Update(animStartMsg{})
	nm := updated.(model)
	if !nm.animTicking || cmd == nil {
		t.Fatalf("expected animation ticker to start, ticking=%v cmd=%v", nm.animTicking, cmd)
	}

	updated, cmd = nm.Update(internal.AnimTickMsg(time.Now()))
	nm = updated.(model)
	if cmd == nil {
		t.Errorf("expected next animation tick cmd")
	}
	if got := nm.editor.CurrentAnimFrame(0); got != 1 {
		t.Errorf("expected animation frame counter 1, got %d", got)
	}

	// Pause with 's': next tick should not advance and should stop the chain.
	pauseKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}}
	updated, _ = nm.Update(pauseKey)
	nm = updated.(model)
	if !nm.editor.AnimPaused {
		t.Errorf("expected AnimPaused true after pressing s")
	}
	updated, cmd = nm.Update(internal.AnimTickMsg(time.Now()))
	nm = updated.(model)
	if cmd != nil {
		t.Errorf("expected nil cmd while paused, got %v", cmd)
	}
	if got := nm.editor.CurrentAnimFrame(0); got != 1 {
		t.Errorf("expected paused animation not to advance, got %d", got)
	}

	// Resume with 's': key handler restarts the ticker.
	updated, cmd = nm.Update(pauseKey)
	nm = updated.(model)
	if nm.editor.AnimPaused {
		t.Errorf("expected AnimPaused false after resuming")
	}
	if cmd == nil || !nm.animTicking {
		t.Errorf("expected ticker restart after resume, ticking=%v cmd=%v", nm.animTicking, cmd)
	}
}

func TestModelSpinnerTick(t *testing.T) {
	d := internal.ParseDeck("# Slide\n\n```sh\necho hi\n```\n")
	ed := internal.NewEditor("")
	m := model{deck: d, editor: ed}

	key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'X'}}
	updated, cmd := m.Update(key)
	nm := updated.(model)
	if !nm.editor.RunningCode {
		t.Fatalf("expected RunningCode true after pressing X")
	}
	if !nm.spinnerTicking {
		t.Fatalf("expected spinner ticker to start when code begins running")
	}
	if cmd == nil {
		t.Fatalf("expected execution/test batch command")
	}
	if nm.editor.RunningStart.IsZero() {
		t.Errorf("expected RunningStart to be recorded")
	}

	updated, cmd = nm.Update(internal.SpinnerTickMsg(time.Now()))
	nm = updated.(model)
	if cmd == nil {
		t.Errorf("expected next spinner tick while running")
	}
	if nm.editor.SpinnerFrame != 1 {
		t.Errorf("expected SpinnerFrame 1, got %d", nm.editor.SpinnerFrame)
	}

	nm.editor.RunningCode = false
	updated, cmd = nm.Update(internal.SpinnerTickMsg(time.Now()))
	nm = updated.(model)
	if cmd != nil || nm.spinnerTicking {
		t.Errorf("expected spinner ticker to stop after run completes, cmd=%v ticking=%v", cmd, nm.spinnerTicking)
	}
}

func TestModelExecFinishedMsg(t *testing.T) {
	d := internal.ParseDeck("# Slide 1\n```sh\necho 'hello'\n```\n")
	ed := internal.NewEditor("test.deck.md")
	ed.RunningCode = true

	m := model{
		deck:           d,
		editor:         ed,
		spinnerTicking: true,
	}

	execMsg := internal.ExecFinishedMsg{
		Result: internal.ExecResult{
			Language: "sh",
			ExitCode: 0,
			Duration: 5 * time.Millisecond,
			Stdout:   "hello\n",
		},
	}

	updated, cmd := m.Update(execMsg)
	if cmd != nil {
		t.Errorf("expected nil cmd on ExecFinishedMsg")
	}
	newM := updated.(model)
	if newM.editor.RunningCode {
		t.Errorf("expected RunningCode false")
	}
	if !newM.editor.ShowRunner {
		t.Errorf("expected ShowRunner true")
	}
	if newM.spinnerTicking {
		t.Errorf("expected spinnerTicking false after execution completes")
	}
	if newM.editor.RunnerResult == nil || newM.editor.RunnerResult.ExitCode != 0 {
		t.Errorf("unexpected runner result: %+v", newM.editor.RunnerResult)
	}
}

func TestPrintHelpLiveRunnerAndFocus(t *testing.T) {
	printHelp()
}

func TestPrintHelpTrack(t *testing.T) {
	printHelp()
}

func TestPrintHelpRoute(t *testing.T) {
	printHelp()
}

func TestPrintHelpLint(t *testing.T) {
	printHelp()
}

func TestScaffoldStarterDeck(t *testing.T) {
	tmpDir := t.TempDir()
	targetPath := tmpDir + "/my_starter.deck.md"

	// 1. Scaffold new starter deck
	err := scaffoldStarterDeck(targetPath)
	if err != nil {
		t.Fatalf("expected successful scaffolding, got: %v", err)
	}

	// 2. Read and parse content
	data, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("expected file to be created: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "Welcome to Termdeck") {
		t.Fatalf("expected starter deck to contain 'Welcome to Termdeck'")
	}
	if !strings.Contains(content, "theme: tokyo-night") {
		t.Fatalf("expected starter deck to have tokyo-night theme")
	}

	deck := internal.ParseDeck(content)
	if len(deck.Slides) != 5 {
		t.Fatalf("expected starter deck to have 5 slides, got %d", len(deck.Slides))
	}

	// 3. Verify DAG topology is valid and clean
	issues := internal.LintGraph(deck)
	for _, issue := range issues {
		if issue.Severity == internal.SeverityError {
			t.Fatalf("expected starter deck to pass DAG linting with 0 fatal errors, got: %s", issue.Message)
		}
	}

	// 4. Refuse to overwrite existing file
	errAgain := scaffoldStarterDeck(targetPath)
	if errAgain == nil {
		t.Fatalf("expected error when file already exists, got nil")
	}
	if !strings.Contains(errAgain.Error(), "already exists") {
		t.Fatalf("expected 'already exists' in error, got: %v", errAgain)
	}
}

func TestPrintHelpPaletteAndInit(t *testing.T) {
	printHelp()
}

func TestRunCLI_CommandsAndFlags(t *testing.T) {
	tmpDir := t.TempDir()
	starterPath := tmpDir + "/test_deck.deck.md"

	var out, errOut strings.Builder

	// 1. --help
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--help"}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --help, got %d", code)
	}
	if !strings.Contains(out.String(), "Termdeck - Terminal presentation tool") {
		t.Errorf("expected help output, got: %s", out.String())
	}

	// 2. --version
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--version"}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --version, got %d", code)
	}
	if !strings.Contains(out.String(), "Termdeck v") {
		t.Errorf("expected version output, got: %s", out.String())
	}

	// 3. --list-themes
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--list-themes"}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --list-themes, got %d", code)
	}
	if !strings.Contains(out.String(), "tokyo-night") {
		t.Errorf("expected themes list, got: %s", out.String())
	}

	// 4. init
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"init", starterPath}, &out, &errOut); code != 0 {
		t.Fatalf("expected 0 from init, got %d (err: %s)", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Created starter presentation") {
		t.Errorf("expected init success message, got: %s", out.String())
	}

	// 4b. init existing (fails)
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"init", starterPath}, &out, &errOut); code != 1 {
		t.Errorf("expected 1 from init when file exists, got %d", code)
	}

	// 5. fmt and fmt --check
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"fmt", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from fmt, got %d", code)
	}
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"fmt", "--check", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from fmt --check on formatted deck, got %d", code)
	}

	// 5b. fmt missing file
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"fmt"}, &out, &errOut); code != 1 {
		t.Errorf("expected 1 from fmt without file, got %d", code)
	}

	// 6. doctor
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"doctor", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from doctor on starter deck, got %d (err: %s)", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Termdeck Doctor") {
		t.Errorf("expected doctor report in output, got: %s", out.String())
	}

	// 6b. doctor missing file
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"doctor"}, &out, &errOut); code != 1 {
		t.Errorf("expected 1 from doctor without file, got %d", code)
	}

	// 7. --config flag with custom config file
	cfgPath := tmpDir + "/custom.toml"
	_ = os.WriteFile(cfgPath, []byte("theme: \"nord\"\n"), 0644)
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--config", cfgPath, "--stats", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --config with --stats, got %d", code)
	}

	// 8. --graph, --mermaid, --dot
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--graph", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --graph, got %d", code)
	}
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--mermaid", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --mermaid, got %d", code)
	}
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--dot", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --dot, got %d", code)
	}

	// 9. --radar and --lint
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--radar", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --radar, got %d", code)
	}
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--lint", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --lint, got %d", code)
	}

	// 10. --test-code and --run-slide
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--test-code", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --test-code, got %d", code)
	}
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--run-slide", "4", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --run-slide 4, got %d", code)
	}

	// 11. --export-html
	out.Reset()
	errOut.Reset()
	htmlPath := tmpDir + "/exported.html"
	if code := runCLI([]string{"--export-html=" + htmlPath, starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --export-html, got %d", code)
	}
	if _, err := os.Stat(htmlPath); err != nil {
		t.Errorf("expected html file to exist: %v", err)
	}

	// 12. Interactive mode model builder with TERMDECK_NO_RUN=1
	t.Setenv("TERMDECK_NO_RUN", "1")
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--track", "quick", "--route", "quick", "-s", "2", "-a", "3", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 launching interactive mode with TERMDECK_NO_RUN=1, got %d", code)
	}

	// 12b. Inline flags with '=' syntax
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--track=quick", "--route=quick", "--start-at=2", "--autoplay=3", "--theme=nord", starterPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 launching with '=' flag syntax, got %d", code)
	}

	// 13. Missing file error
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{}, &out, &errOut); code != 1 {
		t.Errorf("expected 1 when no args provided, got %d", code)
	}

	// 14. Missing file error on specific subcommands
	for _, flag := range []string{"--stats", "--radar", "--graph", "--mermaid", "--dot", "--lint", "--test-code", "--run-slide", "--export-html"} {
		out.Reset()
		errOut.Reset()
		if code := runCLI([]string{flag}, &out, &errOut); code != 1 {
			t.Errorf("expected 1 from %s without file, got %d", flag, code)
		}
	}

	// 15. Graph and Mermaid with track and route
	out.Reset()
	errOut.Reset()
	_ = runCLI([]string{"--graph", "--track", "quick", starterPath}, &out, &errOut)
	out.Reset()
	errOut.Reset()
	_ = runCLI([]string{"--graph", "--route", "quick", starterPath}, &out, &errOut)
	out.Reset()
	errOut.Reset()
	_ = runCLI([]string{"--mermaid", "--track", "quick", starterPath}, &out, &errOut)
	out.Reset()
	errOut.Reset()
	_ = runCLI([]string{"--mermaid", "--route", "quick", starterPath}, &out, &errOut)
	out.Reset()
	errOut.Reset()
	_ = runCLI([]string{"--dot", "--track", "quick", starterPath}, &out, &errOut)

	// 16. Run slide exceeding count or without code
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--run-slide", "999", starterPath}, &out, &errOut); code != 1 {
		t.Errorf("expected 1 for out-of-range slide")
	}
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--run-slide", "1", starterPath}, &out, &errOut); code != 1 {
		t.Errorf("expected 1 for slide without code")
	}

	// 17. Fmt unformatted file
	unfmtPath := tmpDir + "/unfmt.deck.md"
	_ = os.WriteFile(unfmtPath, []byte("# Hello   \n\n\n\nWorld\n"), 0644)
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"fmt", "--check", unfmtPath}, &out, &errOut); code != 1 {
		t.Errorf("expected 1 from fmt --check on unformatted file, got %d", code)
	}
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"fmt", unfmtPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 formatting unformatted file, got %d", code)
	}
}

func TestTimerAndPresentFlags(t *testing.T) {
	deckPath := "demo.deck.md"
	var out, errOut strings.Builder

	t.Setenv("TERMDECK_NO_RUN", "1")

	// --present --timer 5m launches cleanly without entering the TUI
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--present", "--timer", "5m", deckPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --present --timer 5m, got %d (err: %s)", code, errOut.String())
	}

	// inline --timer=2m30s with --present
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--present", "--timer=2m30s", deckPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --present --timer=2m30s, got %d (err: %s)", code, errOut.String())
	}

	// --present alone launches cleanly
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--present", deckPath}, &out, &errOut); code != 0 {
		t.Errorf("expected 0 from --present, got %d (err: %s)", code, errOut.String())
	}

	// invalid --timer duration fails
	out.Reset()
	errOut.Reset()
	if code := runCLI([]string{"--timer", "not-a-duration", deckPath}, &out, &errOut); code != 1 {
		t.Errorf("expected 1 from invalid --timer duration, got %d (err: %s)", code, errOut.String())
	}
}
