package timeline

// Port-fidelity tests (troupe v0.2): timeline.go is a verbatim port of
// the chezmoi custom-builds tm-timeline binary. These pin the pure
// helpers' contracts (the session-file formats the scrub session writes)
// and the CLI error paths the wrapper depends on.

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSGR(t *testing.T) {
	if got := sgr("#a6e3a1", false); got != "\x1b[38;2;166;227;161m" {
		t.Errorf("fg sgr = %q", got)
	}
	if got := sgr("#1e1e2e", true); got != "\x1b[48;2;30;30;46m" {
		t.Errorf("bg sgr = %q", got)
	}
	if got := sgr("", false); got != "" {
		t.Errorf("empty hex must yield no SGR, got %q", got)
	}
	if got := sgr("#fff", true); got != "" {
		t.Errorf("short hex must yield no SGR, got %q", got)
	}
}

func TestReadLadder(t *testing.T) {
	dir := t.TempDir()
	// The ladder format the scrub session writes: <name>\t<epoch> lines;
	// malformed lines (no tab, non-numeric epoch) are skipped.
	os.WriteFile(filepath.Join(dir, "ladder"), []byte(
		"hourly-3\t1755300000\n"+
			"malformed-line\n"+
			"daily-1\tnot-a-number\n"+
			"weekly-2\t1755200000\n"), 0o644)
	rungs := readLadder(dir)
	if len(rungs) != 2 {
		t.Fatalf("rungs = %d, want 2 (malformed lines skipped)", len(rungs))
	}
	if rungs[0].epoch != 1755300000 || rungs[1].epoch != 1755200000 {
		t.Errorf("epochs = %d/%d", rungs[0].epoch, rungs[1].epoch)
	}
	if got := readLadder(filepath.Join(dir, "missing")); got != nil {
		t.Error("missing ladder must read as nil")
	}
}

func TestReadTrim(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "anchor")
	os.WriteFile(p, []byte("  2026-08-17T10:00:00Z \n"), 0o644)
	if got := readTrim(p); got != "2026-08-17T10:00:00Z" {
		t.Errorf("readTrim = %q", got)
	}
	if got := readTrim(filepath.Join(dir, "missing")); got != "" {
		t.Errorf("missing file must read as empty, got %q", got)
	}
}

// TestRunUsageErrors: the wrapper-visible error contract — no session dir
// is exit 2; an existing session with an empty ladder is exit 1. Both
// return before raw mode / the alt screen, so they are safe under test.
func TestRunUsageErrors(t *testing.T) {
	if code := Run(nil); code != 2 {
		t.Errorf("Run with no session = %d, want 2", code)
	}
	dir := t.TempDir() // no ladder file at all -> empty ladder
	if code := Run([]string{dir}); code != 1 {
		t.Errorf("Run with an empty ladder = %d, want 1", code)
	}
}
