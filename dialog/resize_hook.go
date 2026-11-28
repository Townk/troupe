package dialog

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Townk/troupe/internal/resizehook"
)

// This file wires the TROUPE_RESIZE_CMD live re-fit hook (the same contract
// `troupe jobs --follow` honours, see internal/resizehook) into the dialog
// widgets. A dialog's frame height can change while it runs — a form's
// fields each have their own height, and the host float is sized once from
// --measure (the tallest field) — so a host that can resize its pane live
// passes a hook template and the dialog reports every confirmed height
// change through it. The hook is a transparent wrapper model: an empty
// template (the default) never wraps anything, so behaviour without the env
// var is byte-for-byte unchanged.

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
}

// resizeDebounce is how long a first divergent observation waits for its
// confirming one (resizehook.Tracker's two-observation debounce; jobs gets
// its second observation from its own poll tick, dialogs schedule one). A
// var so tests can shrink it.
var resizeDebounce = 100 * time.Millisecond

// runDialogResizeHook is the seam the wrapper calls to build the hook
// command; tests replace it with a recorder instead of spawning `sh -c`.
var runDialogResizeHook = resizehook.Cmd

// resizeDebounceMsg is the confirming observation's tick.
type resizeDebounceMsg struct{}

// resizeHookModel wraps a dialog model and fires the hook on every
// debounce-confirmed change of its full-frame height. It only starts
// observing once the first WindowSizeMsg has landed (until then the model
// renders at its built-in width, not the pane's), seeding the baseline
// from hookMeasure at that width — so a first frame that already matches
// what --measure printed never fires, and one that differs (a form whose
// first field is shorter than its tallest) fires once at startup.
type resizeHookModel struct {
	inner   tea.Model
	tmpl    string
	tracker resizehook.Tracker
	sized   bool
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
	switch msg.(type) {
	case resizeDebounceMsg:
		return r, r.observe()
	case resizehook.RanMsg:
		return r, nil
	}
	inner, cmd := r.inner.Update(msg)
	r.inner = inner
	if _, ok := msg.(tea.WindowSizeMsg); ok && !r.sized {
		r.sized = true
		r.tracker = resizehook.NewTracker(r.inner.(resizeHookTarget).hookMeasure())
	}
	return r, tea.Batch(cmd, r.observe())
}

func (r resizeHookModel) View() tea.View { return r.inner.View() }

// observe feeds the current height to the debounce: a confirmed change
// returns the hook command (never blocking — bubbletea runs it in its own
// goroutine), a pending one schedules the confirming tick.
func (r *resizeHookModel) observe() tea.Cmd {
	t := r.inner.(resizeHookTarget)
	if !r.sized || t.hookDone() {
		return nil
	}
	h, w := t.hookFrame()
	if r.tracker.Observe(h) {
		return runDialogResizeHook(r.tmpl, h, w)
	}
	if r.tracker.Pending() {
		return tea.Tick(resizeDebounce, func(time.Time) tea.Msg { return resizeDebounceMsg{} })
	}
	return nil
}

// --- resizeHookTarget implementations ---------------------------------------

func (m model) hookFrame() (int, int) { return measureHeight(m.render()), m.width }

// hookMeasure: the single-field dialogs' --measure renders the initial
// state at --width, which is exactly the current state when the wrapper
// seeds its baseline (the first WindowSizeMsg).
func (m model) hookMeasure() int { return measureHeight(m.render()) }

func (m model) hookDone() bool { return m.submitted || m.quitting || m.thinking }

func (m formModel) hookFrame() (int, int) { return measureHeight(m.render()), m.width }

// hookMeasure: a form's --measure is its tallest focus state.
func (m formModel) hookMeasure() int { return m.maxHeight(m.width) }

func (m formModel) hookDone() bool { return m.submitted || m.cancelled }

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

func (r rootModel) hookDone() bool {
	m, ok := r.current.(model)
	return !ok || m.hookDone()
}
