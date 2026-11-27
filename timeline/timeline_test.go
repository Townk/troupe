package timeline

// Port-fidelity tests (troupe v0.2): timeline.go is a verbatim port of
// the chezmoi custom-builds tm-timeline binary. These pin the pure
// helpers' contracts (the session-file formats the scrub session writes)
// and the CLI error paths the wrapper depends on.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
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
	if err := os.WriteFile(filepath.Join(dir, "ladder"), []byte(
		"hourly-3\t1755300000\n"+
			"malformed-line\n"+
			"daily-1\tnot-a-number\n"+
			"weekly-2\t1755200000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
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
	if err := os.WriteFile(p, []byte("  2026-08-17T10:00:00Z \n"), 0o644); err != nil {
		t.Fatal(err)
	}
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

// TestFrameHighlightPadsAreNBSP pins the tmux-redraw workaround (live
// tm --diff find, 2026-08-17): the selected rung's highlight rows pad to
// full width with NBSP ( ), NOT spaces — tmux's client-redraw
// optimizer treats a trailing run of SPACE cells that carry only a
// background as erasable and repaints them bg-off + EL, chopping the
// highlight bar short (zellij redraws the same bytes faithfully). NBSP
// renders just as blank but is not a "blank" to the optimizer. Both rows
// must land exactly at width cells so the bar spans the pane edge to edge.
func TestFrameHighlightPadsAreNBSP(t *testing.T) {
	u := &ui{
		activeBG: sgr("#656a83", true), inactiveBG: sgr("#282c41", true),
		ladder:  []rung{{epoch: 1755300000}, {epoch: 1755303600}},
		rungIdx: 2, focus: true, w: 24, h: 20,
	}
	frame := u.frame()
	if strings.Contains(frame, " ") == false {
		t.Fatal("highlighted rows must pad with NBSP")
	}
	for _, line := range strings.Split(frame, "\r\n") {
		if !strings.Contains(line, u.activeBG) {
			continue // not a highlight row
		}
		plain := stripANSI(line)
		if w := len([]rune(strings.TrimSuffix(plain, "\x1b[K"))); w != u.w {
			t.Errorf("highlight row is %d cells, want the full width %d: %q", w, u.w, plain)
		}
		if strings.Contains(plain, "  ") || strings.HasSuffix(strings.TrimSuffix(plain, "\x1b[K"), " ") {
			t.Errorf("highlight row must not end in plain spaces: %q", plain)
		}
	}
}

var ansiSGR = regexp.MustCompile("\x1b\\[[0-9;]*[mK]")

func stripANSI(s string) string { return ansiSGR.ReplaceAllString(s, "") }
