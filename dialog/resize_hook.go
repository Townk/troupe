package dialog

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Townk/troupe/internal/resizehook"
)

// This file wires the TROUPE_RESIZE_CMD live re-fit hook (the same contract
// `troupe jobs --follow` honours, see internal/resizehook) into the dialog
// widgets. A dialog's frame height can change while it runs — a prompt
// re-wrapping at a new width, say; a form does not, since it pads every
// field to the --measure height (the tallest field) — so a host that can
// resize its pane live passes a hook template and the dialog reports every
// height change through it. The hook is a transparent wrapper model: an empty template (the
// default) never wraps anything, so behaviour without the env var is
// byte-for-byte unchanged.
//
// Resize first, then draw. The host animates the resize, so drawing the new
// state while the pane is still changing size shows it clipped or jumping.
// Instead, when an update changes the full-frame height away from the one
// last reported, the wrapper:
//
//  1. keeps returning the frame that was on screen before that update (the
//     "held" frame) from View;
//  2. runs the hook synchronously in a tea.Cmd (bubbletea's own goroutine,
//     never the UI one) with %h = the new height — the host's command only
//     returns once its resize has settled;
//  3. releases the hold when the hook returns, fails, or resizeHoldTimeout
//     elapses, whichever comes first, and View shows the current state.
//
// There is no debounce: state-driven changes (a submitted key) are
// discrete, so each one fires at once.
//
// Messages during a hold — keys included — are applied to the dialog model
// as usual (nothing is queued, so nothing can be lost or reordered); only
// the drawing is held. When the hook returns, the height is re-checked: if
// those messages moved it again, the hook fires again with the newest height
// while the SAME held frame stays up, so the user never sees a state drawn
// in a pane of the wrong size. WindowSizeMsgs are applied normally too.
//
// Startup: until the first WindowSizeMsg the model renders at its built-in
// width, not the pane's, so the wrapper draws nothing. On that message the
// baseline is what --measure prints at the pane width; if the first frame
// matches it is drawn straight away, otherwise the hook fires and the pane
// stays blank until the fit returns — the first frame appears once, already
// at its final size, instead of appearing and then jumping.
//
// Once the dialog is submitted or cancelled the hook never fires again and a
// running hold is released.
//
// Frameless dialogs (--no-frame) are not held: with no border there are no
// box edges to show clipped, so each state is drawn at once while the host
// animates. The hook still runs one at a time — a change made while one is
// in flight is reported, with the newest height, when it returns — and the
// startup frame is drawn at once too.

// resizeHookTarget is what a dialog model exposes so the wrapper can watch
// its frame. All three are pure reads of the model's current state.
type resizeHookTarget interface {
	// hookFrame is the current full-frame render (height, width) — the
	// numbers %h/%w carry.
	hookFrame() (height, width int)
	// hookMeasure is what --measure prints for these options at the
	// model's current width: the height the host was launched at, used as
	// the hook's baseline.
	hookMeasure() int
	// hookDone reports that the dialog has been submitted or cancelled;
	// the hook never fires after that.
	hookDone() bool
	// hookHolds reports whether the previous frame is held while the hook
	// runs: true for a bordered frame, false for --no-frame.
	hookHolds() bool
}

// resizeHoldTimeout bounds how long a hold waits for the hook: a hung or
// slow host command must not freeze the dialog's drawing. A var so tests
// can shrink it.
var resizeHoldTimeout = 3 * time.Second

// runDialogResizeHook is the seam the wrapper calls to run the hook (blocking
// until it exits); tests replace it with a fake instead of spawning `sh -c`.
var runDialogResizeHook = resizehook.Run

// resizeDoneMsg ends hold number seq: the hook returned (or failed), or the
// hold timed out. A stale one (an earlier hold's late hook or timer) is
// ignored.
type resizeDoneMsg struct{ seq int }

// resizeHookModel wraps a dialog model, runs the hook on every change of its
// full-frame height and holds the previous frame until the hook returns (see
// the file comment).
type resizeHookModel struct {
	inner tea.Model
	tmpl  string
	// sized: the first WindowSizeMsg has landed (nothing is drawn before).
	sized bool
	// last is the height last reported to (or launched by) the host.
	last int
	// holding: a hook is in flight; View returns held when the target
	// holds (hookHolds), else the current frame.
	holding bool
	held    tea.View
	// seq numbers holds so a stale resizeDoneMsg can't end a newer one.
	seq int
}

// withResizeHook wraps m when tmpl is non-empty and m can report its frame;
// otherwise it returns m untouched.
func withResizeHook(m tea.Model, tmpl string) tea.Model {
	if tmpl == "" {
		return m
	}
	if _, ok := m.(resizeHookTarget); !ok {
		return m
	}
	return resizeHookModel{inner: m, tmpl: tmpl}
}

// unwrapResizeHook returns the dialog model inside a (possibly) wrapped
// final model, so callers keep type-asserting their own model.
func unwrapResizeHook(m tea.Model) tea.Model {
	if r, ok := m.(resizeHookModel); ok {
		return r.inner
	}
	return m
}

func (r resizeHookModel) Init() tea.Cmd { return r.inner.Init() }

func (r resizeHookModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if d, ok := msg.(resizeDoneMsg); ok {
		if !r.holding || d.seq != r.seq {
			return r, nil
		}
		// Re-check before showing: messages applied during the hold may
		// have moved the height again — keep the same frame up and re-fit.
		r.holding = false
		return r, r.fit(r.held)
	}

	// The frame on screen right now: what a change in this update holds.
	var before tea.View
	if !r.holding {
		before = r.View()
	}
	inner, cmd := r.inner.Update(msg)
	r.inner = inner
	if _, ok := msg.(tea.WindowSizeMsg); ok && !r.sized {
		r.sized = true
		r.last = r.inner.(resizeHookTarget).hookMeasure()
	}
	if r.holding {
		if r.inner.(resizeHookTarget).hookDone() {
			r.holding = false
		}
		return r, cmd
	}
	return r, tea.Batch(cmd, r.fit(before))
}

func (r resizeHookModel) View() tea.View {
	switch {
	case !r.sized:
		return blankView(r.inner.View())
	case r.holding && r.inner.(resizeHookTarget).hookHolds():
		return r.held
	}
	return r.inner.View()
}

// blankView is v with nothing drawn (and no cursor), keeping its terminal
// modes so the pre-size blank doesn't toggle them.
func blankView(v tea.View) tea.View {
	v.Content = ""
	v.Cursor = nil
	return v
}

// fit starts a hold showing frame and returns the hook command when the
// current height differs from the last reported one; otherwise nil.
func (r *resizeHookModel) fit(frame tea.View) tea.Cmd {
	t := r.inner.(resizeHookTarget)
	if !r.sized || t.hookDone() {
		return nil
	}
	h, w := t.hookFrame()
	if h == r.last {
		return nil
	}
	r.last = h
	r.seq++
	r.holding = true
	r.held = frame
	seq, tmpl := r.seq, r.tmpl
	return tea.Batch(
		func() tea.Msg {
			_ = runDialogResizeHook(tmpl, h, w) // an error just ends the hold
			return resizeDoneMsg{seq}
		},
		tea.Tick(resizeHoldTimeout, func(time.Time) tea.Msg { return resizeDoneMsg{seq} }),
	)
}

// --- resizeHookTarget implementations ---------------------------------------

func (m model) hookFrame() (int, int) { return measureHeight(m.render()), m.width }

// hookMeasure: the single-field dialogs' --measure renders the initial
// state at --width, which is exactly the current state when the wrapper
// seeds its baseline (the first WindowSizeMsg).
func (m model) hookMeasure() int { return measureHeight(m.render()) }

func (m model) hookDone() bool { return m.submitted || m.quitting || m.thinking }

func (m model) hookHolds() bool { return !m.frameless }

func (m formModel) hookFrame() (int, int) { return measureHeight(m.render()), m.width }

// hookMeasure: a form's --measure is its tallest focus state.
func (m formModel) hookMeasure() int { return m.maxHeight(m.width) }

func (m formModel) hookDone() bool { return m.submitted || m.cancelled }

func (m formModel) hookHolds() bool { return !m.frameless }

// rootModel (the --out-fifo/--in-fifo input) delegates to its input model;
// once it has handed off to the processing state the dialog is submitted.
func (r rootModel) hookFrame() (int, int) {
	if m, ok := r.current.(model); ok {
		return m.hookFrame()
	}
	return 0, r.width
}

func (r rootModel) hookMeasure() int {
	if m, ok := r.current.(model); ok {
		return m.hookMeasure()
	}
	return 0
}

// hookHolds: the processing state is always framed.
func (r rootModel) hookHolds() bool {
	if m, ok := r.current.(model); ok {
		return m.hookHolds()
	}
	return true
}

func (r rootModel) hookDone() bool {
	m, ok := r.current.(model)
	return !ok || m.hookDone()
}
