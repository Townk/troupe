package jobs

import (
	"os"
	"path/filepath"
	"testing"
	"time"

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

// --- poll / completed beat ----------------------------------------------------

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
	if m.completing {
		t.Error("completing must clear once a job is found")
	}
	if cmd == nil {
		t.Error("poll must re-arm the next tick")
	}
}

func TestModelCompletedBeatFiresEmptyAfterLastJobFinishes(t *testing.T) {
	origBeat := completedBeat
	completedBeat = time.Millisecond
	t.Cleanup(func() { completedBeat = origBeat })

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
	if !m.completing {
		t.Fatal("must enter the completing state once live jobs hit 0")
	}
	if m.quitting {
		t.Fatal("must not quit on the poll that finds 0 jobs — only after the beat")
	}
	if cmd == nil {
		t.Fatal("must arm both the next poll and the completed-beat timer")
	}

	m2, _ = m.Update(completedBeatMsg{})
	m = m2.(model)
	if !m.quitting {
		t.Fatal("completedBeatMsg must quit once completing")
	}
	if m.outcome != (Outcome{Action: "empty"}) {
		t.Errorf("outcome = %+v, want empty", m.outcome)
	}
}

func TestModelNewJobDuringCompletedBeatCancelsIt(t *testing.T) {
	root := t.TempDir()
	o := Options{Theme: dialog.DefaultTheme(), StateRoot: root, Resolver: testResolver(), Width: 50}
	m := newModel(o) // 0 jobs from the start: completing=true already
	if !m.completing {
		t.Fatal("setup: expected completing=true with 0 jobs at start")
	}

	writeJobDir(t, root, "just-started", `{"title":"Just started"}`, "1 0 go", false)
	m2, _ := m.Update(pollTickMsg{})
	m = m2.(model)
	if m.completing {
		t.Fatal("a job appearing must cancel the completed beat")
	}

	// A stale completedBeatMsg (from before the job appeared) must be a no-op
	// now that completing is false.
	m2, _ = m.Update(completedBeatMsg{})
	m = m2.(model)
	if m.quitting {
		t.Fatal("a stale completedBeatMsg must not quit once jobs reappeared")
	}
}

func TestModelStartsInCompletedBeatWhenNoJobsFromTheStart(t *testing.T) {
	m := newModel(testOpts(t)) // no jobs at all
	if !m.completing {
		t.Fatal("must start in the completing state with 0 jobs from the start")
	}
}

// TestCompletedBeatCmdWaitsFullDuration (I2): completedBeatCmd must be a
// genuine relative one-shot delay (tea.Tick), not tea.Every, which aligns
// to the wall clock — a one-shot deadline scheduled with tea.Every fires at
// the next wall-clock boundary that's a multiple of completedBeat, which can
// be anywhere from ~0 to completedBeat after the call, not "completedBeat
// from now". This executes the real returned tea.Cmd (not a message
// injected by hand) and asserts it never returns before completedBeat has
// actually elapsed.
func TestCompletedBeatCmdWaitsFullDuration(t *testing.T) {
	orig := completedBeat
	completedBeat = 200 * time.Millisecond
	t.Cleanup(func() { completedBeat = orig })

	start := time.Now()
	msg := completedBeatCmd()()
	elapsed := time.Since(start)

	if _, ok := msg.(completedBeatMsg); !ok {
		t.Fatalf("completedBeatCmd() produced %T, want completedBeatMsg", msg)
	}
	if elapsed < completedBeat {
		t.Errorf("completedBeatCmd fired after %v, want >= %v (must be a relative one-shot delay, not wall-clock-aligned)", elapsed, completedBeat)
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
