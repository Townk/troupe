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
