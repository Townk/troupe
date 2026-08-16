package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/Townk/troupe/dialog"
)

// TestMeasureParityConfirm asserts that `troupe confirm --measure` reports the
// same rendered height as dialog.Main()'s `input --type confirm --measure`
// (ai-playbook's private wrapper around the same widget) for an identical
// dialog. Both are driven in-process; --measure needs no TTY.
func TestMeasureParityConfirm(t *testing.T) {
	const (
		prompt = "Proceed with the migration?"
		width  = "44"
	)

	// troupe path.
	troupeCode, troupeOut, _ := runTroupe("confirm", prompt, "--measure", "--width", width)
	if troupeCode != 0 {
		t.Fatalf("troupe exit = %d", troupeCode)
	}

	// dialog.Main()'s `input` path (donor-private plumbing, driven via os.Args).
	origArgs := os.Args
	os.Args = []string{"ai-playbook", "input", "--type", "confirm", "--prompt", prompt, "--measure", "--width", width}
	inCode, inOut, _ := capture(func() int { return dialog.Main() })
	os.Args = origArgs
	if inCode != 0 {
		t.Fatalf("input exit = %d", inCode)
	}

	if strings.TrimSpace(troupeOut) != strings.TrimSpace(inOut) {
		t.Errorf("measure mismatch: troupe=%q input=%q", troupeOut, inOut)
	}
	if strings.TrimSpace(troupeOut) == "" {
		t.Fatalf("measure produced empty output")
	}
}

// TestMeasureNoTTY confirms --measure runs without a terminal (no widget seam,
// no hasTTY gate).
func TestMeasureNoTTY(t *testing.T) {
	origTTY := hasTTY
	hasTTY = func() bool { return false }
	defer func() { hasTTY = origTTY }()
	code, out, _ := runTroupe("line", "Name?", "--measure")
	if code != 0 || strings.TrimSpace(out) == "" {
		t.Errorf("measure code=%d out=%q", code, out)
	}
}
