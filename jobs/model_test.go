package jobs

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Townk/troupe/dialog"
)

func testOpts(t *testing.T, jobIDs ...string) Options {
	t.Helper()
	root := t.TempDir()
	for _, id := range jobIDs {
		writeJobDir(t, root, id, `{"title":"`+id+`"}`, "1 0 working", false)
	}
	return Options{
		Theme:     dialog.DefaultTheme(),
		StateRoot: root,
		Resolver:  testResolver(),
		Width:     50,
	}
}

func key(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

// --- cursor movement ---------------------------------------------------------

func TestModelCursorMovement(t *testing.T) {
	m := newModel(testOpts(t, "a", "b", "c"))
	if m.cursor != 0 {
		t.Fatalf("initial cursor = %d, want 0", m.cursor)
	}

	m2, _ := m.Update(key('j'))
	m = m2.(model)
	if m.cursor != 1 {
		t.Fatalf("after j, cursor = %d, want 1", m.cursor)
	}

	m2, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = m2.(model)
	if m.cursor != 2 {
		t.Fatalf("after down, cursor = %d, want 2", m.cursor)
	}

	// Clamped at the end.
	m2, _ = m.Update(key('j'))
	m = m2.(model)
	if m.cursor != 2 {
		t.Fatalf("cursor must clamp at len-1, got %d", m.cursor)
	}

	m2, _ = m.Update(key('k'))
	m = m2.(model)
	if m.cursor != 1 {
		t.Fatalf("after k, cursor = %d, want 1", m.cursor)
	}

	m2, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	m = m2.(model)
	if m.cursor != 0 {
		t.Fatalf("after up, cursor = %d, want 0", m.cursor)
	}

	// Clamped at the start.
	m2, _ = m.Update(key('k'))
	m = m2.(model)
	if m.cursor != 0 {
		t.Fatalf("cursor must clamp at 0, got %d", m.cursor)
	}
}

// --- terminal actions ---------------------------------------------------------

func TestModelEscDismisses(t *testing.T) {
	m := newModel(testOpts(t, "a", "b"))
	m2, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = m2.(model)
	if !m.quitting {
		t.Fatal("esc must quit")
	}
	if m.outcome != (Outcome{}) {
		t.Errorf("esc outcome = %+v, want the zero value (dismiss)", m.outcome)
	}
	if cmd == nil {
		t.Fatal("esc must return tea.Quit")
	}
}

func TestModelQDismisses(t *testing.T) {
	m := newModel(testOpts(t, "a", "b"))
	m2, _ := m.Update(key('q'))
	m = m2.(model)
	if !m.quitting || m.outcome != (Outcome{}) {
		t.Errorf("q must dismiss: quitting=%v outcome=%+v", m.quitting, m.outcome)
	}
}

func TestModelCtrlCCancelsSelected(t *testing.T) {
	m := newModel(testOpts(t, "job-a", "job-b"))
	m2, _ := m.Update(key('j')) // move to job-b
	m = m2.(model)
	m2, _ = m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m = m2.(model)
	if !m.quitting {
		t.Fatal("ctrl+c must quit")
	}
	if m.outcome != (Outcome{Action: "cancel", ID: "job-b"}) {
		t.Errorf("ctrl+c outcome = %+v, want cancel/job-b", m.outcome)
	}
}

func TestModelEnterOpensLogs(t *testing.T) {
	m := newModel(testOpts(t, "job-a", "job-b"))
	m2, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = m2.(model)
	if !m.quitting {
		t.Fatal("enter must quit")
	}
	if m.outcome != (Outcome{Action: "logs", ID: "job-a"}) {
		t.Errorf("enter outcome = %+v, want logs/job-a", m.outcome)
	}
}

func TestModelCtrlCWithNoJobsIsDismiss(t *testing.T) {
	m := newModel(testOpts(t)) // no jobs
	m2, _ := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m = m2.(model)
	if m.outcome != (Outcome{}) {
		t.Errorf("ctrl+c with no selection = %+v, want the zero value", m.outcome)
	}
}

// --- poll / persistent empty state (spec §6 rev: no auto-close) -------------

func TestModelPollPicksUpNewJobs(t *testing.T) {
	root := t.TempDir()
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50}
	m := newModel(o)
	if len(m.jobsList) != 0 {
		t.Fatalf("expected 0 jobs initially, got %d", len(m.jobsList))
	}

	writeJobDir(t, root, "late-job", `{"title":"Late"}`, "1 0 starting", false)

	m2, cmd := m.Update(pollTickMsg{})
	m = m2.(model)
	if len(m.jobsList) != 1 || m.jobsList[0].ID != "late-job" {
		t.Fatalf("poll must pick up the new job: %+v", m.jobsList)
	}
	if cmd == nil {
		t.Error("poll must re-arm the next tick")
	}
}

// TestModelEmptyScanNeverQuits (spec §6 rev): a poll that finds zero live
// jobs must NOT set quitting or an outcome — the dashboard renders the
// empty state and keeps polling; only ESC/q ends the loop now that the
// completed beat/`empty` wire action is retired.
func TestModelEmptyScanNeverQuits(t *testing.T) {
	root := t.TempDir()
	writeJobDir(t, root, "only-job", `{"title":"Only"}`, "1 0 working", false)
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50}
	m := newModel(o)
	if len(m.jobsList) != 1 {
		t.Fatalf("setup: expected 1 job, got %d", len(m.jobsList))
	}

	// The job finishes (a result file appears) between polls.
	if err := os.WriteFile(filepath.Join(root, "only-job", "result"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	m2, cmd := m.Update(pollTickMsg{})
	m = m2.(model)
	if len(m.jobsList) != 0 {
		t.Fatalf("expected the finished job to drop out of the live list, got %+v", m.jobsList)
	}
	if m.quitting {
		t.Fatal("an empty scan must not quit — the dashboard stays open showing the empty state")
	}
	if m.outcome != (Outcome{}) {
		t.Errorf("an empty scan must not set an outcome, got %+v", m.outcome)
	}
	if cmd == nil {
		t.Fatal("an empty scan must still re-arm the next poll")
	}

	// A job reappearing on a later poll must render live again.
	writeJobDir(t, root, "new-job", `{"title":"New"}`, "1 0 go", false)
	m2, _ = m.Update(pollTickMsg{})
	m = m2.(model)
	if len(m.jobsList) != 1 || m.jobsList[0].ID != "new-job" {
		t.Fatalf("a job reappearing must render live again: %+v", m.jobsList)
	}
}

func TestModelStartsEmptyWithNoJobsFromTheStart(t *testing.T) {
	m := newModel(testOpts(t)) // no jobs at all
	if len(m.jobsList) != 0 {
		t.Fatalf("expected 0 jobs, got %d", len(m.jobsList))
	}
	if m.quitting {
		t.Fatal("starting with 0 jobs must not quit — it renders the empty state")
	}
}

// --- Measure -------------------------------------------------------------------

func TestMeasureMatchesRenderedHeight(t *testing.T) {
	o := testOpts(t, "a", "b")
	got := Measure(o)
	m := newModel(o)
	want := len(splitLinesForTest(m.render()))
	if got != want {
		t.Errorf("Measure = %d, want %d (rendered height)", got, want)
	}
	if got == 0 {
		t.Fatal("Measure must be >0")
	}
}

// --- resize wire (spec §6: --launched-height / --select) -----------------

// TestModelResizeAbsentLaunchedHeightNeverFires: LaunchedHeight's zero
// value (every inline caller, and any popup caller that never passed the
// flag) must never emit resize, no matter how much the rendered height
// actually drifts across polls.
func TestModelResizeAbsentLaunchedHeightNeverFires(t *testing.T) {
	root := t.TempDir()
	writeJobDir(t, root, "a", `{"title":"a"}`, "1 0 working", false)
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50}
	m := newModel(o)
	if m.opts.LaunchedHeight != 0 {
		t.Fatalf("setup: LaunchedHeight = %d, want 0", m.opts.LaunchedHeight)
	}

	// Drop to zero jobs — a real height change (entry rows -> empty state)
	// — across two consecutive polls (past the debounce window).
	if err := os.WriteFile(filepath.Join(root, "a", "result"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		m2, _ := m.Update(pollTickMsg{})
		m = m2.(model)
		if m.quitting || m.outcome != (Outcome{}) {
			t.Fatalf("LaunchedHeight=0 must never emit resize, got quitting=%v outcome=%+v", m.quitting, m.outcome)
		}
	}
}

// TestModelResizeDivergenceEmitsResizeAfterDebounce: a height that differs
// from LaunchedHeight must NOT fire on the first divergent poll (mid-
// transition debounce) but must fire on the second consecutive one, with
// the selected job's id riding along (cursor preservation).
func TestModelResizeDivergenceEmitsResizeAfterDebounce(t *testing.T) {
	root := t.TempDir()
	writeJobDir(t, root, "job-a", `{"title":"a"}`, "1 0 working", false)
	writeJobDir(t, root, "job-b", `{"title":"b"}`, "1 0 working", false)
	launched := Measure(Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50})

	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50, LaunchedHeight: launched}
	m := newModel(o)
	m2, _ := m.Update(key('j')) // move cursor onto job-b
	m = m2.(model)
	if id := m.selectedID(); id != "job-b" {
		t.Fatalf("setup: selectedID = %q, want job-b", id)
	}

	// A third job appears: the rendered height grows past `launched`.
	writeJobDir(t, root, "job-c", `{"title":"c"}`, "1 0 working", false)

	// First divergent poll: debounced, must NOT fire yet.
	m2, cmd := m.Update(pollTickMsg{})
	m = m2.(model)
	if m.quitting || m.outcome != (Outcome{}) {
		t.Fatalf("first divergent poll must be debounced, got quitting=%v outcome=%+v", m.quitting, m.outcome)
	}
	if !m.heightDivergent {
		t.Fatal("first divergent poll must record heightDivergent")
	}
	if cmd == nil {
		t.Fatal("debounced poll must still re-arm the next tick")
	}

	// Second consecutive divergent poll: fires, carrying the selected id.
	m2, cmd = m.Update(pollTickMsg{})
	m = m2.(model)
	if !m.quitting {
		t.Fatal("second consecutive divergent poll must quit")
	}
	if m.outcome != (Outcome{Action: "resize", ID: "job-b"}) {
		t.Errorf("outcome = %+v, want resize/job-b", m.outcome)
	}
	if cmd == nil {
		t.Fatal("resize must return tea.Quit")
	}
}

// TestModelResizeDebounceResetsOnConvergence: a single divergent tick that
// converges back before a second one must NOT fire — and a later, fresh
// divergence still needs its own two consecutive ticks.
func TestModelResizeDebounceResetsOnConvergence(t *testing.T) {
	root := t.TempDir()
	writeJobDir(t, root, "job-a", `{"title":"a"}`, "1 0 working", false)
	launched := Measure(Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50})

	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50, LaunchedHeight: launched}
	m := newModel(o)

	// Diverge for one tick (job-b appears)...
	writeJobDir(t, root, "job-b", `{"title":"b"}`, "1 0 working", false)
	m2, _ := m.Update(pollTickMsg{})
	m = m2.(model)
	if !m.heightDivergent {
		t.Fatal("expected heightDivergent after the first divergent poll")
	}

	// ...then converge back (job-b finishes) before the second tick.
	if err := os.WriteFile(filepath.Join(root, "job-b", "result"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	m2, _ = m.Update(pollTickMsg{})
	m = m2.(model)
	if m.quitting || m.outcome != (Outcome{}) {
		t.Fatalf("convergence must cancel the pending resize, got quitting=%v outcome=%+v", m.quitting, m.outcome)
	}
	if m.heightDivergent {
		t.Fatal("heightDivergent must clear once heights match again")
	}
}

// TestModelSelectHonoredAtStartup: --select places the cursor on the given
// job id when it is live at startup (the resize relaunch's cursor
// preservation half).
func TestModelSelectHonoredAtStartup(t *testing.T) {
	o := testOpts(t, "job-a", "job-b", "job-c")
	o.Select = "job-b"
	m := newModel(o)
	if id := m.selectedID(); id != "job-b" {
		t.Errorf("selectedID = %q, want job-b (honoring --select)", id)
	}
}

// TestModelSelectMissingIDFallsBackToTop: a --select id that isn't live
// falls back to the default cursor (0), not an out-of-range cursor.
func TestModelSelectMissingIDFallsBackToTop(t *testing.T) {
	o := testOpts(t, "job-a", "job-b")
	o.Select = "gone"
	m := newModel(o)
	if m.cursor != 0 {
		t.Errorf("cursor = %d, want 0 (unmatched --select falls back to top)", m.cursor)
	}
}

// --- bar-width ratchet (the user's bar-width contract point 3): the shared
// bar width is monotonic non-increasing within one process run — it only
// ever narrows, even when a later poll's widest percent text would allow
// the bar to grow back. Two jobs stay live throughout so hasCursor (and so
// prefixW) never changes; only each poll's widest percent-text width (and,
// in the resize phase, innerW) drives the natural bar width the ratchet
// tracks. Each expected width is innerW-prefix-gapW-fieldW, spelled out in
// its own comment (mirrors entryLines' rowBarW-style derivation comments
// elsewhere in this package's tests). -----------------------------------

// TestModelBarWidthRatchetShrinkOnly walks the ratchet through widen-back
// (stays), a real narrow (shrinks), widen-back again (stays), a resize-
// driven further narrow (shrinks further), and a resize back up (stays) —
// the full shrink-only contract, not just one direction of it.
func TestModelBarWidthRatchetShrinkOnly(t *testing.T) {
	root := t.TempDir()
	// job a: 100.0% -> "100%" (4-wide). job b: 10.0% -> "10%" (3-wide, never
	// the widest). Width=50: innerW=44, hasCursor=true (2 jobs) -> prefix=6.
	writeJobDir(t, root, "a", `{"title":"a"}`, "1 100 working", false)
	writeJobDir(t, root, "b", `{"title":"b"}`, "1 10 working", false)
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50}

	m := newModel(o)
	if m.barWidthRatchet != 32 { // 44-6-2-4=32
		t.Fatalf("initial ratchet = %d, want 32 (fieldW=4, \"100%%\")", m.barWidthRatchet)
	}

	// Widest percent text gets WIDER ("99.9%", 5-wide) -> the natural bar
	// gets genuinely narrower: the ratchet must shrink to follow it.
	writeJobDir(t, root, "a", "", "2 99.9 working", false)
	m2, _ := m.Update(pollTickMsg{})
	m = m2.(model)
	if m.barWidthRatchet != 31 { // 44-6-2-5=31
		t.Fatalf("after widening to 5-wide, ratchet = %d, want 31 (shrink)", m.barWidthRatchet)
	}

	// Widest percent text narrows back to 4-wide ("100%") -> the natural bar
	// would be wider again (32), but the ratchet must NOT grow back.
	writeJobDir(t, root, "a", "", "3 100 working", false)
	m2, _ = m.Update(pollTickMsg{})
	m = m2.(model)
	if m.barWidthRatchet != 31 {
		t.Fatalf("after narrowing back to 4-wide, ratchet = %d, want 31 (stays — shrink-only)", m.barWidthRatchet)
	}

	// A resize (still fieldW=4) narrows innerW itself -> a genuinely smaller
	// natural bar again: the ratchet must shrink further to follow it.
	m2, _ = m.Update(tea.WindowSizeMsg{Width: 40})
	m = m2.(model)
	if m.barWidthRatchet != 22 { // InnerWidth(40)=34: 34-6-2-4=22
		t.Fatalf("after resizing narrower, ratchet = %d, want 22 (shrink further)", m.barWidthRatchet)
	}

	// Resizing back wide again would allow a much bigger natural bar, but
	// the ratchet must still hold at its process-run minimum.
	m2, _ = m.Update(tea.WindowSizeMsg{Width: 50})
	m = m2.(model)
	if m.barWidthRatchet != 22 {
		t.Fatalf("after resizing back wide, ratchet = %d, want 22 (stays — shrink-only)", m.barWidthRatchet)
	}
}

func splitLinesForTest(s string) []string {
	var lines []string
	start := 0
	for i, r := range s {
		if r == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	return append(lines, s[start:])
}
