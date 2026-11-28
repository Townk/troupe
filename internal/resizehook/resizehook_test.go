package resizehook

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCmdSubstitutesAndRuns: the real hook builder substitutes %h/%w and
// runs the result via sh -c — a fake command records the substituted values
// to a temp file.
func TestCmdSubstitutesAndRuns(t *testing.T) {
	recFile := filepath.Join(t.TempDir(), "calls.txt")
	cmd := Cmd("echo %h %w >> "+recFile, 17, 57)
	if msg := cmd(); msg != (RanMsg{}) {
		t.Errorf("cmd() = %#v, want RanMsg{}", msg)
	}
	got, err := os.ReadFile(recFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "17 57\n" {
		t.Errorf("recorded %q, want %q", got, "17 57\n")
	}
}

// TestCmdIgnoresFailure: a failing command must not panic or surface an
// error — hook failures are ignored by contract.
func TestCmdIgnoresFailure(t *testing.T) {
	if msg := Cmd("exit 1", 10, 20)(); msg != (RanMsg{}) {
		t.Errorf("cmd() = %#v, want RanMsg{} even on failure", msg)
	}
}

func TestExpand(t *testing.T) {
	if got := Expand("rex resize -h %h -w %w %h", 20, 64); got != "rex resize -h 20 -w 64 20" {
		t.Errorf("Expand = %q", got)
	}
}

// TestTrackerDebounce: a change fires only on the second consecutive
// divergent observation, moves the baseline, and a revert before
// confirmation disarms it.
func TestTrackerDebounce(t *testing.T) {
	tr := NewTracker(20)
	if tr.Observe(20) {
		t.Fatal("matching observation must not fire")
	}
	if tr.Observe(15) || !tr.Pending() {
		t.Fatal("first divergent observation must arm, not fire")
	}
	if tr.Observe(20) || tr.Pending() {
		t.Fatal("a revert before confirmation must disarm without firing")
	}
	tr.Observe(15)
	if !tr.Observe(15) {
		t.Fatal("second consecutive divergent observation must fire")
	}
	if tr.Last != 15 || tr.Pending() {
		t.Fatalf("after firing: Last=%d pending=%v, want 15/false", tr.Last, tr.Pending())
	}
	if tr.Observe(15) {
		t.Fatal("stable observation after firing must not refire")
	}
}
