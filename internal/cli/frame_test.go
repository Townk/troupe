package cli

import (
	"strings"
	"testing"
)

// --- envColorArgs: the flag > env > default seam for the ported widgets ---

func TestEnvColorArgsInjectsWhenSet(t *testing.T) {
	t.Setenv("TROUPE_FRAME_BG", "#181825")
	t.Setenv("TROUPE_FRAME_BORDER_COLOR", "#313244")
	got := envColorArgs("TROUPE_FRAME", frameColorFlags, []string{"--title", "T", "--", "fzf"})
	joined := strings.Join(got, " ")
	if !strings.Contains(joined, "--bg=#181825") || !strings.Contains(joined, "--border-color=#313244") {
		t.Errorf("env colors not injected: %v", got)
	}
	// Injected flags must come BEFORE the original args (last-wins parsers:
	// explicit flags override the env seed).
	if got[len(got)-1] != "fzf" || got[0] == "--title" {
		t.Errorf("injection must prepend, got %v", got)
	}
}

func TestEnvColorArgsExplicitFlagSuppressesInjection(t *testing.T) {
	t.Setenv("TROUPE_FRAME_BG", "#111111")
	for _, spelling := range [][]string{
		{"--bg", "#222222", "--", "fzf"},
		{"--bg=#222222", "--", "fzf"},
	} {
		got := envColorArgs("TROUPE_FRAME", frameColorFlags, spelling)
		if strings.Contains(strings.Join(got, " "), "#111111") {
			t.Errorf("explicit --bg must suppress the env seed entirely: %v", got)
		}
	}
}

func TestEnvColorArgsChildFlagsDoNotSuppress(t *testing.T) {
	// A --bg AFTER the `--` belongs to the child, not the frame — the env
	// seed must still be injected for the frame itself.
	t.Setenv("TROUPE_FRAME_BG", "#111111")
	got := envColorArgs("TROUPE_FRAME", frameColorFlags, []string{"--", "child", "--bg=#999999"})
	if !strings.Contains(strings.Join(got, " "), "--bg=#111111") {
		t.Errorf("child's --bg suppressed the frame's env seed: %v", got)
	}
}

func TestEnvColorArgsEmptyEnvIgnored(t *testing.T) {
	t.Setenv("TROUPE_FRAME_BG", "")
	got := envColorArgs("TROUPE_FRAME", frameColorFlags, []string{"--", "fzf"})
	if len(got) != 2 {
		t.Errorf("empty env value must inject nothing: %v", got)
	}
}

// --- dispatch: the subcommands are reachable with house help + the ported
// error contracts (both error before touching any tty, safe under test) ---

func TestFrameHelp(t *testing.T) {
	code, out, _ := runTroupe("frame", "-h")
	if code != exitOK {
		t.Fatalf("frame -h exit = %d, want 0", code)
	}
	// Env names are man-page material (docgen), not -h output — same as the
	// dialog verbs' --theme-* flags.
	for _, want := range []string{"troupe frame", "--focus-remap", "--bare"} {
		if !strings.Contains(out, want) {
			t.Errorf("frame help missing %q:\n%s", want, out)
		}
	}
}

func TestTimelineHelp(t *testing.T) {
	code, out, _ := runTroupe("timeline", "-h")
	if code != exitOK {
		t.Fatalf("timeline -h exit = %d, want 0", code)
	}
	for _, want := range []string{"troupe timeline", "--active-bg", "<session-dir>"} {
		if !strings.Contains(out, want) {
			t.Errorf("timeline help missing %q:\n%s", want, out)
		}
	}
}

func TestFrameMissingChildExit2(t *testing.T) {
	code, _, errOut := runTroupe("frame", "--title", "T")
	if code != 2 {
		t.Fatalf("frame without a child = %d, want 2", code)
	}
	if !strings.Contains(errOut, "missing child command") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestTimelineMissingSessionExit2(t *testing.T) {
	code, _, errOut := runTroupe("timeline")
	if code != 2 {
		t.Fatalf("timeline without a session = %d, want 2", code)
	}
	if !strings.Contains(errOut, "usage: troupe timeline") {
		t.Errorf("stderr = %q", errOut)
	}
}

// --- input: the ai-playbook-input compat surface --------------------------

// TestInputCompatMeasure drives `troupe input` through a real measure call —
// the exact shape the chezmoi input:: shims send — proving dialog.Main is
// wired and speaks the --type/--prompt CLI (measure needs no tty).
func TestInputCompatMeasure(t *testing.T) {
	code, out, _ := runTroupe("input", "--type", "confirm", "--prompt", "Sure?", "--measure", "--width", "50")
	if code != exitOK {
		t.Fatalf("input --measure exit = %d, want 0", code)
	}
	if strings.TrimSpace(out) == "" {
		t.Fatal("input --measure printed nothing — dialog.Main not reached")
	}
}
