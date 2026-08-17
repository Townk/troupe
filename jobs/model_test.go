package jobs

import (
	"os"
	"path/filepath"
	"strings"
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

// TestMeasureFramelessReturnsFramelessHeight: --measure under --no-frame
// (Options.Frameless) must measure the FRAMELESS render, not the framed one
// — Measure is newModel(o).height(), and height() renders via m.render(),
// which must thread opts.Frameless through to jobs.Render exactly like a
// live run does. Same job/width, only Frameless flips: the frameless
// measurement must match the frameless render's own line count directly
// (not assumed via a fixed offset — model.go's height() and Render's
// frameless output must actually agree end to end).
func TestMeasureFramelessReturnsFramelessHeight(t *testing.T) {
	o := testOpts(t, "a", "b")
	o.Frameless = true

	got := Measure(o)
	want := len(splitLinesForTest(newModel(o).render()))
	if got != want {
		t.Errorf("Measure(Frameless=true) = %d, want %d (the frameless render's own line count)", got, want)
	}

	framedHeight := Measure(testOpts(t, "a", "b"))
	if got != framedHeight-2 {
		t.Errorf("Measure(Frameless=true) = %d, want %d (framed height %d minus the 2 border rows)", got, framedHeight-2, framedHeight)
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

	// The last-good frame, before any divergence — exit-before-repaint must
	// keep this exact string on screen through every subsequent View() call
	// in this test, right up to (and including) the quitting render.
	lastGood := m.View().Content

	// A third job appears: the rendered height grows past `launched`.
	writeJobDir(t, root, "job-c", `{"title":"c"}`, "1 0 working", false)
	wantHeight := Measure(Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50})
	if wantHeight == launched {
		t.Fatalf("setup: a third job must actually change the rendered height (both %d)", wantHeight)
	}

	// First divergent poll: debounced, must NOT fire yet — and the view
	// must already be frozen at lastGood (exit-before-repaint starts at
	// first divergence, not just at the confirming quit): no post-
	// divergence frame — not even a mid-transition one — may reach the
	// screen.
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
	if got := m.View().Content; got != lastGood {
		t.Errorf("view after first divergent poll changed — exit-before-repaint must freeze at the last good frame\ngot:  %q\nwant: %q", got, lastGood)
	}

	// Second consecutive divergent poll: fires, carrying the selected id
	// and the new height — and the render that accompanies this very Quit
	// must STILL be the frozen frame, never the new (taller) layout.
	m2, cmd = m.Update(pollTickMsg{})
	m = m2.(model)
	if !m.quitting {
		t.Fatal("second consecutive divergent poll must quit")
	}
	if m.outcome != (Outcome{Action: "resize", Height: wantHeight, ID: "job-b"}) {
		t.Errorf("outcome = %+v, want resize/%d/job-b", m.outcome, wantHeight)
	}
	if cmd == nil {
		t.Fatal("resize must return tea.Quit")
	}
	if got := m.View().Content; got != lastGood {
		t.Errorf("view on the quitting render changed — exit-before-repaint must never paint the new layout before exit\ngot:  %q\nwant: %q", got, lastGood)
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

// TestModelBarWidthRatchetCrossingInto100DoesNotShrink pins the 100%-never-
// carries-a-decimal fix (formatPercent) against the ratchet: once a job's
// fractional percent has established the widest possible field ("99.9%",
// 5-wide), that same job crossing into (and past) 100 must render as the
// clean, 4-wide "100%" — never a 6-wide "100.0%" — so the ratchet holds at
// its already-shrunk width instead of shrinking further to make room for a
// decimal that should never appear at 100%.
func TestModelBarWidthRatchetCrossingInto100DoesNotShrink(t *testing.T) {
	root := t.TempDir()
	// job a: 99.9% -> "99.9%" (5-wide, the widest field). job b: 10.0% ->
	// "10%" (3-wide, never the widest). Width=50: innerW=44, hasCursor=true
	// (2 jobs) -> prefix=6.
	writeJobDir(t, root, "a", `{"title":"a"}`, "1 99.9 working", false)
	writeJobDir(t, root, "b", `{"title":"b"}`, "1 10 working", false)
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50}

	m := newModel(o)
	if m.barWidthRatchet != 31 { // 44-6-2-5=31
		t.Fatalf("initial ratchet = %d, want 31 (fieldW=5, \"99.9%%\")", m.barWidthRatchet)
	}

	// The fractional task crosses into 100: formatPercent must clamp to the
	// clean 4-wide "100%", not a 6-wide "100.0%". The ratchet must NOT
	// shrink further (fieldW=5 still wins, from what would otherwise be an
	// improper decimal at 100% widening the field past its established
	// widest text).
	writeJobDir(t, root, "a", "", "2 100 working", false)
	m2, _ := m.Update(pollTickMsg{})
	m = m2.(model)
	if m.barWidthRatchet != 31 {
		t.Fatalf("after crossing into 100, ratchet = %d, want 31 (stays — no false 100.0%% decimal)", m.barWidthRatchet)
	}

	// Overshoot past 100 must also clamp, not widen anything.
	writeJobDir(t, root, "a", "", "3 105 working", false)
	m2, _ = m.Update(pollTickMsg{})
	m = m2.(model)
	if m.barWidthRatchet != 31 {
		t.Fatalf("after overshooting to 105, ratchet = %d, want 31 (clamped to \"100%%\", stays)", m.barWidthRatchet)
	}
}

// TestModelFreshTaskKeepsRightCapAcrossEarlyStates is the live-observed bug's
// regression, walked through the model's real shrink-only ratchet (8fc7a86)
// exactly as a single fresh task would: no sidecar yet (indeterminate) ->
// 0% -> its first nonzero updates (0.4%, then 1% — both narrow enough,
// against the ratcheted bar, to round DOWN to 0 filled cells) -> a normal
// mid-run percent -> 100%. Width=50, single job (no cursor column, prefix=3,
// innerW=44): the widest percent text seen keeps shrinking as the job's
// percent text grows ("⋯"->"0%"->"0.4%"), so the ratchet narrows the bar
// each poll and never grows back — the exact geometry the missing-cap bug
// needed, since narrowing the bar is what makes a small nonzero pct round
// to 0 filled cells. The approved contract: any no-fill state
// (indeterminate, 0%, or a pct whose rounded fill is 0 cells) renders the
// FULL frame — both caps; visible partial fill keeps only the right cap;
// 100% is solid fill with neither. The right cap is present at every step
// below 100% — it never disappears mid-task (the live bug).
func TestModelFreshTaskKeepsRightCapAcrossEarlyStates(t *testing.T) {
	root := t.TempDir()
	writeJobDir(t, root, "fresh", `{"title":"fresh"}`, "", false) // no sidecar yet: indeterminate
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50}
	m := newModel(o)

	steps := []struct {
		name         string
		progress     string // "" leaves the sidecar as-is (indeterminate at start)
		wantLeftCap  bool
		wantRightCap bool
	}{
		{"indeterminate (no sidecar)", "", true, true},
		{"0%", "1 0 starting", true, true},
		{"0.4% (just started)", "2 0.4 working", true, true},
		{"1% (still narrow enough to round to 0 fill)", "3 1 working", true, true},
		{"50% (ordinary mid-run fill)", "4 50 working", false, true},
		{"100% (solid fill, no caps)", "5 100 done", false, false},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			if s.progress != "" {
				writeJobDir(t, root, "fresh", "", s.progress, false)
				m2, _ := m.Update(pollTickMsg{})
				m = m2.(model)
			}
			plain := strip(m.render())
			gotLeft := strings.ContainsRune(plain, barCapLeft)
			gotRight := strings.ContainsRune(plain, barCapRight)
			if gotLeft != s.wantLeftCap {
				t.Errorf("left cap present=%v, want %v:\n%s", gotLeft, s.wantLeftCap, plain)
			}
			if gotRight != s.wantRightCap {
				t.Errorf("right cap present=%v, want %v:\n%s", gotRight, s.wantRightCap, plain)
			}
			assertPercentRightEdgesAligned(t, plain)
		})
	}
}

// --- Follow mode (spec §6 rev 2026-08-16 "host modes", Follow) -------------

// TestModelFollowStreamsActionsThenEsc: cancel then logs then ESC, scripted
// in ONE model run. Follow mode must stream both actions through OnAction,
// in order, WITHOUT quitting — the process only ends on ESC.
func TestModelFollowStreamsActionsThenEsc(t *testing.T) {
	var got []Outcome
	o := testOpts(t, "job-a", "job-b")
	o.Follow = true
	o.OnAction = func(out Outcome) { got = append(got, out) }
	m := newModel(o)

	// cancel job-a (cursor starts at 0).
	m2, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m = m2.(model)
	if m.quitting {
		t.Fatal("Follow mode must not quit on cancel")
	}
	if cmd != nil {
		t.Error("Follow mode's streamed cancel must not return a command")
	}

	// move to job-b, then logs.
	m2, _ = m.Update(key('j'))
	m = m2.(model)
	m2, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = m2.(model)
	if m.quitting {
		t.Fatal("Follow mode must not quit on logs")
	}
	if cmd != nil {
		t.Error("Follow mode's streamed logs must not return a command")
	}

	if len(got) != 2 {
		t.Fatalf("OnAction fired %d times, want 2: %+v", len(got), got)
	}
	if got[0] != (Outcome{Action: "cancel", ID: "job-a"}) {
		t.Errorf("first streamed action = %+v, want cancel/job-a", got[0])
	}
	if got[1] != (Outcome{Action: "logs", ID: "job-b"}) {
		t.Errorf("second streamed action = %+v, want logs/job-b", got[1])
	}

	// The dashboard is still running: process must have kept polling/
	// rendering between the two streamed actions and up to this point.
	if m.quitting {
		t.Fatal("Follow mode must still be running after two streamed actions")
	}

	// ESC ends it — exit 0, nothing further streamed.
	m2, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = m2.(model)
	if !m.quitting {
		t.Fatal("esc must quit even in Follow mode")
	}
	if cmd == nil {
		t.Fatal("esc must return tea.Quit")
	}
	if len(got) != 2 {
		t.Fatalf("esc must not stream another action, got %d: %+v", len(got), got)
	}
	if m.outcome != (Outcome{}) {
		t.Errorf("esc outcome = %+v, want the zero value (dismiss — nothing further on stdout)", m.outcome)
	}
}

// TestModelFollowCtrlCAndEnterNoopWithoutSelection: Follow mode's streamed
// actions require a selected job — with none, cancel/logs must be a no-op
// (no OnAction call, no quit), not a dismiss-and-exit like one-shot's
// analogous edge case.
func TestModelFollowCtrlCAndEnterNoopWithoutSelection(t *testing.T) {
	fired := false
	o := testOpts(t) // no jobs
	o.Follow = true
	o.OnAction = func(Outcome) { fired = true }
	m := newModel(o)

	m2, _ := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	m = m2.(model)
	if m.quitting || fired {
		t.Errorf("ctrl+c with no selection must be a no-op in Follow mode, got quitting=%v fired=%v", m.quitting, fired)
	}
	m2, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = m2.(model)
	if m.quitting || fired {
		t.Errorf("enter with no selection must be a no-op in Follow mode, got quitting=%v fired=%v", m.quitting, fired)
	}
}

// TestModelFollowIgnoresLaunchedHeight: Follow mode never fires the
// one-shot resize wire, even with LaunchedHeight set and a real,
// debounce-confirmed rendered-height divergence.
func TestModelFollowIgnoresLaunchedHeight(t *testing.T) {
	root := t.TempDir()
	writeJobDir(t, root, "a", `{"title":"a"}`, "1 0 working", false)
	launched := Measure(Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50})

	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50, LaunchedHeight: launched, Follow: true}
	m := newModel(o)

	writeJobDir(t, root, "b", `{"title":"b"}`, "1 0 working", false)
	for range 4 {
		m2, _ := m.Update(pollTickMsg{})
		m = m2.(model)
		if m.quitting || m.outcome != (Outcome{}) {
			t.Fatalf("Follow mode must never emit resize, got quitting=%v outcome=%+v", m.quitting, m.outcome)
		}
	}
}

// TestModelFollowResizeHookDebounced: the ResizeCmd hook fires exactly once
// per stable height change — not on the first (debounced) divergent poll,
// and not again on a later poll once the change has settled.
func TestModelFollowResizeHookDebounced(t *testing.T) {
	origHook := runResizeHook
	type call struct{ height, width int }
	var calls []call
	runResizeHook = func(template string, height, width int) tea.Cmd {
		calls = append(calls, call{height, width})
		return nil
	}
	t.Cleanup(func() { runResizeHook = origHook })

	root := t.TempDir()
	writeJobDir(t, root, "a", `{"title":"a"}`, "1 0 working", false)
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50, Follow: true, ResizeCmd: "irrelevant %h %w"}
	m := newModel(o)

	writeJobDir(t, root, "b", `{"title":"b"}`, "1 0 working", false)
	wantHeight := Measure(Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50})

	// First divergent poll: debounced, no invocation yet.
	m2, _ := m.Update(pollTickMsg{})
	m = m2.(model)
	if len(calls) != 0 {
		t.Fatalf("hook must not fire on the first divergent poll, got %+v", calls)
	}

	// Second consecutive divergent poll: fires exactly once, with the new
	// height and the configured width.
	m2, _ = m.Update(pollTickMsg{})
	m = m2.(model)
	if len(calls) != 1 {
		t.Fatalf("hook must fire exactly once on the confirming poll, got %+v", calls)
	}
	if calls[0] != (call{wantHeight, 50}) {
		t.Errorf("hook call = %+v, want {%d 50}", calls[0], wantHeight)
	}

	// Further stable polls (no change) must not re-fire it.
	for range 3 {
		m2, _ = m.Update(pollTickMsg{})
		m = m2.(model)
	}
	if len(calls) != 1 {
		t.Errorf("stable polls after the change re-fired the hook: %+v", calls)
	}
}

// TestModelFollowResizeHookAbsentIsNoop: ResizeCmd empty (the default) — no
// invocation, no matter how the height changes.
func TestModelFollowResizeHookAbsentIsNoop(t *testing.T) {
	origHook := runResizeHook
	fired := false
	runResizeHook = func(string, int, int) tea.Cmd { fired = true; return nil }
	t.Cleanup(func() { runResizeHook = origHook })

	root := t.TempDir()
	writeJobDir(t, root, "a", `{"title":"a"}`, "1 0 working", false)
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50, Follow: true} // ResizeCmd unset
	m := newModel(o)

	writeJobDir(t, root, "b", `{"title":"b"}`, "1 0 working", false)
	for range 3 {
		m2, _ := m.Update(pollTickMsg{})
		m = m2.(model)
	}
	if fired {
		t.Error("an absent ResizeCmd must never invoke the hook")
	}
}

// TestModelOneShotIgnoresResizeCmd: a one-shot model (Follow: false) must
// never invoke the hook even if ResizeCmd is set (defense in depth — the
// CLI layer already only wires TROUPE_RESIZE_CMD into Options for --follow,
// but the model itself must not depend on that).
func TestModelOneShotIgnoresResizeCmd(t *testing.T) {
	origHook := runResizeHook
	fired := false
	runResizeHook = func(string, int, int) tea.Cmd { fired = true; return nil }
	t.Cleanup(func() { runResizeHook = origHook })

	root := t.TempDir()
	writeJobDir(t, root, "a", `{"title":"a"}`, "1 0 working", false)
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50, ResizeCmd: "echo %h %w"} // Follow unset
	m := newModel(o)

	writeJobDir(t, root, "b", `{"title":"b"}`, "1 0 working", false)
	for range 3 {
		m2, _ := m.Update(pollTickMsg{})
		m = m2.(model)
	}
	if fired {
		t.Error("one-shot mode must ignore ResizeCmd entirely")
	}
}

// TestRunResizeHookCmdSubstitutesAndRuns: the real (non-stubbed) hook
// builder substitutes %h/%w and runs the result via sh -c — a fake command
// records the substituted values to a temp file.
func TestRunResizeHookCmdSubstitutesAndRuns(t *testing.T) {
	recFile := filepath.Join(t.TempDir(), "calls.txt")
	template := "echo %h %w >> " + recFile
	cmd := runResizeHookCmd(template, 17, 57)
	if msg := cmd(); msg != (resizeHookRanMsg{}) {
		t.Errorf("cmd() = %#v, want resizeHookRanMsg{}", msg)
	}
	got, err := os.ReadFile(recFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "17 57\n" {
		t.Errorf("recorded %q, want %q", got, "17 57\n")
	}
}

// TestRunResizeHookCmdIgnoresFailure: a failing command must not panic or
// surface an error — hook failures are ignored by contract.
func TestRunResizeHookCmdIgnoresFailure(t *testing.T) {
	cmd := runResizeHookCmd("exit 1", 10, 20)
	if msg := cmd(); msg != (resizeHookRanMsg{}) {
		t.Errorf("cmd() = %#v, want resizeHookRanMsg{} even on failure", msg)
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

// --- altscreen mode wiring + transient-height clamp (defect 2, pane-host
// pty-scroll fix) ------------------------------------------------------------

// TestModelViewAltScreenModeWiring pins the mode split: Follow (the
// long-lived pane host) must render into the alternate screen buffer, so a
// frame taller than the pane can never scroll the pane's own pty and leak
// into whatever tmux was showing underneath it; one-shot (the popup host,
// unchanged) must NOT — it stays inline, exactly as every other troupe
// dialog widget renders (dialog/*.go never sets AltScreen either).
func TestModelViewAltScreenModeWiring(t *testing.T) {
	root := t.TempDir()
	writeJobDir(t, root, "a", `{"title":"a"}`, "1 0 working", false)

	oneShot := newModel(Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50})
	if v := oneShot.View(); v.AltScreen {
		t.Error("one-shot (popup host) must not set AltScreen — it stays inline, unchanged")
	}

	follow := newModel(Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50, Follow: true})
	if v := follow.View(); !v.AltScreen {
		t.Error("Follow (pane host) must set AltScreen")
	}
}

// TestModelFollowTransientFrameClampedToKnownHeight is the transient-clamp
// regression (defect 2's second half): between a content change (here, a
// new job appearing) and the ResizeCmd hook actually landing (two-tick
// debounce), the model's underlying render legitimately grows taller — but
// the DISPLAYED content (View().Content) must never exceed m.hookHeight,
// the one height value the model actually knows it last told (or was
// constructed against). The model's own height() (used for the hook's
// height-change detection) must stay unclamped throughout, or the debounce
// would never see the divergence and the hook would never fire.
func TestModelFollowTransientFrameClampedToKnownHeight(t *testing.T) {
	root := t.TempDir()
	writeJobDir(t, root, "a", `{"title":"a"}`, "1 0 working", false)
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50, Follow: true, ResizeCmd: "irrelevant %h %w"}
	m := newModel(o)
	baseline := m.hookHeight
	if rows := strings.Count(m.View().Content, "\n") + 1; rows != baseline {
		t.Fatalf("initial displayed rows = %d, want %d (== hookHeight, unclamped)", rows, baseline)
	}

	// A second job grows the frame by 3 rows (one entry) — a genuine,
	// legitimate content change, not a bug in Render/entryLines.
	writeJobDir(t, root, "b", `{"title":"b"}`, "1 0 working", false)
	taller := Measure(Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50})
	if taller <= baseline {
		t.Fatalf("test fixture must grow the frame; taller=%d baseline=%d", taller, baseline)
	}

	// First divergent poll (debounced: the hook has not fired yet, so
	// hookHeight is still the OLD baseline) — the underlying render already
	// reflects the new, taller content (so the hook's next tick can detect
	// and confirm the divergence), but the DISPLAYED frame must stay
	// clamped to the old, still-current pane height.
	m2, _ := m.Update(pollTickMsg{})
	m = m2.(model)
	if m.hookHeight != baseline {
		t.Fatalf("hookHeight moved before the hook fired: got %d, want unchanged %d", m.hookHeight, baseline)
	}
	if gotUnclamped := strings.Count(m.render(), "\n") + 1; gotUnclamped != taller {
		t.Fatalf("m.render() (unclamped, feeds the hook debounce) = %d rows, want %d", gotUnclamped, taller)
	}
	if gotDisplayed := strings.Count(m.View().Content, "\n") + 1; gotDisplayed != baseline {
		t.Errorf("transient frame: View().Content = %d rows, want clamped to %d (the last known pane height) even though the real content is %d rows tall",
			gotDisplayed, baseline, taller)
	}

	// Second (confirming) poll: the hook fires, hookHeight moves to the new
	// height, and the displayed content is now allowed to render at its
	// full, un-clamped height.
	m2, _ = m.Update(pollTickMsg{})
	m = m2.(model)
	if m.hookHeight != taller {
		t.Fatalf("hookHeight after the confirming poll = %d, want %d", m.hookHeight, taller)
	}
	if gotDisplayed := strings.Count(m.View().Content, "\n") + 1; gotDisplayed != taller {
		t.Errorf("after the hook catches up, View().Content = %d rows, want the full %d (no longer clamped)", gotDisplayed, taller)
	}
}

// TestClampToKnownHeight pins the helper directly: truncate to at most
// maxRows lines, dropping any excess from the bottom; maxRows<=0 means "no
// known height yet" and must pass content through unchanged rather than
// blanking the screen.
func TestClampToKnownHeight(t *testing.T) {
	content := "a\nb\nc\nd"
	tests := []struct {
		name    string
		maxRows int
		want    string
	}{
		{"under the limit: unchanged", 10, "a\nb\nc\nd"},
		{"exactly the limit: unchanged", 4, "a\nb\nc\nd"},
		{"over the limit: truncated from the bottom", 2, "a\nb"},
		{"zero: no known height yet, unchanged", 0, "a\nb\nc\nd"},
		{"negative: treated the same as zero, unchanged", -1, "a\nb\nc\nd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := clampToKnownHeight(content, tt.maxRows); got != tt.want {
				t.Errorf("clampToKnownHeight(_, %d) = %q, want %q", tt.maxRows, got, tt.want)
			}
		})
	}
}
