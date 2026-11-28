// Package resizehook is the TROUPE_RESIZE_CMD contract shared by every troupe
// widget that can ask its host to re-fit it live (`troupe jobs --follow` and
// the dialog widgets): an opaque shell command template whose %h/%w
// placeholders are substituted with the new full-frame height and width and
// run via `sh -c`. `jobs --follow` fires it and forgets once a height change
// has been confirmed by a two-observation debounce (Tracker); the dialogs run
// it synchronously (Run, off the UI goroutine) and hold their current frame
// until it returns.
package resizehook

import (
	"os/exec"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Env is the environment variable that carries the hook template. Unset or
// empty means "no hook": callers must behave exactly as if it didn't exist.
const Env = "TROUPE_RESIZE_CMD"

// Expand substitutes %h (height) and %w (width) into template.
func Expand(template string, height, width int) string {
	s := strings.ReplaceAll(template, "%h", strconv.Itoa(height))
	return strings.ReplaceAll(s, "%w", strconv.Itoa(width))
}

// RanMsg is the (unobserved) tea.Msg Cmd produces once the hook process
// exits. It exists only so the Cmd func returns SOME Msg; models let it fall
// through their Update switch.
type RanMsg struct{}

// Run runs the expanded template via `sh -c` and waits for it to exit. Its
// output is discarded (nothing ever reaches the TTY); the error is the
// process's, which callers are free to ignore — the dialogs only use it to
// stop holding their frame early.
func Run(template string, height, width int) error {
	return exec.Command("sh", "-c", Expand(template, height, width)).Run()
}

// Cmd returns a tea.Cmd that runs the hook through Run. Like every tea.Cmd,
// the bubbletea runtime executes it in its own goroutine, so it never blocks
// Update/View; failures are discarded by contract.
func Cmd(template string, height, width int) tea.Cmd {
	return func() tea.Msg {
		_ = Run(template, height, width) // fire-and-forget; errors ignored
		return RanMsg{}
	}
}

// Tracker is the hook's debounce: it remembers the last height reported to
// the host (Last) and only confirms a change once TWO consecutive
// observations disagree with it — a lone divergent observation is treated
// as a mid-transition frame, not a real content-height change. Last moves to
// the new height every time Observe confirms one, so later observations
// compare against what the host was actually told.
type Tracker struct {
	Last  int
	armed bool
}

// NewTracker returns a Tracker whose baseline is the height the host is
// already sized to.
func NewTracker(baseline int) Tracker { return Tracker{Last: baseline} }

// Observe records one observation of the current full-frame height and
// reports whether the hook should fire now (with current as %h). A
// matching observation disarms a pending change.
func (t *Tracker) Observe(current int) bool {
	if current == t.Last {
		t.armed = false
		return false
	}
	if !t.armed {
		t.armed = true
		return false
	}
	t.Last = current
	t.armed = false
	return true
}

// Pending reports whether a divergent observation is waiting for its
// confirming one.
func (t Tracker) Pending() bool { return t.armed }
