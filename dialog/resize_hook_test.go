package dialog

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

type hookCall struct{ height, width int }

// fakeHook replaces the hook runner. Every call is recorded; a call blocks
// while the gate is closed (see block/release), like a host command waiting
// for its resize animation to settle.
type fakeHook struct {
	mu    sync.Mutex
	calls []hookCall
	gate  chan struct{} // nil: return at once
	err   error
}

func stubResizeHook(t *testing.T) *fakeHook {
	t.Helper()
	f := &fakeHook{}
	orig, origTimeout := runDialogResizeHook, resizeHoldTimeout
	runDialogResizeHook = func(_ string, h, w int) error {
		f.mu.Lock()
		f.calls = append(f.calls, hookCall{h, w})
		gate, err := f.gate, f.err
		f.mu.Unlock()
		if gate != nil {
			<-gate
		}
		return err
	}
	resizeHoldTimeout = time.Minute // tests opt into the timeout path
	t.Cleanup(func() { runDialogResizeHook, resizeHoldTimeout = orig, origTimeout })
	return f
}

func (f *fakeHook) block() {
	f.mu.Lock()
	f.gate = make(chan struct{})
	f.mu.Unlock()
}

func (f *fakeHook) release() {
	f.mu.Lock()
	close(f.gate)
	f.gate = nil
	f.mu.Unlock()
}

func (f *fakeHook) got() []hookCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]hookCall(nil), f.calls...)
}

// harness drives a (wrapped) model the way bubbletea does: Update, then run
// every returned command in its own goroutine. Only resizeDoneMsgs are fed
// back (and only by settle); other command output (cursor blinks…) is
// dropped.
type harness struct {
	t    *testing.T
	m    tea.Model
	done chan tea.Msg
}

func newHarness(t *testing.T, m tea.Model) *harness {
	return &harness{t: t, m: m, done: make(chan tea.Msg, 64)}
}

func (h *harness) send(msgs ...tea.Msg) {
	h.t.Helper()
	for _, msg := range msgs {
		var cmd tea.Cmd
		h.m, cmd = h.m.Update(msg)
		h.run(cmd)
	}
}

func (h *harness) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	ctx := h.t.Context()
	go func() {
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				h.run(c)
			}
		case resizeDoneMsg:
			select {
			case h.done <- msg:
			case <-ctx.Done():
			}
		}
	}()
}

// settle feeds the next resizeDoneMsg back (waiting up to 2 s for it).
func (h *harness) settle() {
	h.t.Helper()
	select {
	case msg := <-h.done:
		h.send(msg)
	case <-time.After(2 * time.Second):
		h.t.Fatal("no resizeDoneMsg arrived")
	}
}

// settleAll feeds back resize completions until none arrives for 50 ms.
func (h *harness) settleAll() {
	h.t.Helper()
	for {
		select {
		case msg := <-h.done:
			h.send(msg)
		case <-time.After(50 * time.Millisecond):
			return
		}
	}
}

func (h *harness) view() string { return h.m.View().Content }

func (h *harness) form() formModel { return unwrapResizeHook(h.m).(formModel) }

func hookFormOptions(fields ...FormFieldSpec) FormOptions {
	return FormOptions{Theme: defaultTheme(), Title: "New agent", Fields: fields, Padding: 1, Inset: 1, Width: 64}
}

// shortTall is a form whose first field is shorter than its second (and so
// than --measure, before the form pads it).
func shortTall() FormOptions {
	return hookFormOptions(
		FormFieldSpec{Key: "folder", Type: "line", Prompt: "Folder"},
		FormFieldSpec{Key: "prompt", Type: "text", Prompt: "Prompt", Height: 6},
	)
}

// growModel is a stand-in dialog whose frame height the test drives: '+'
// adds a row, '-' removes one, Enter submits, other text is typed. A form
// keeps one height whichever field has focus, so the hook's hold, re-fit and
// startup paths are exercised through this instead.
type growModel struct {
	h, measure, width int
	typed             string
	frameless, done   bool
}

func newGrow(h, measure int) growModel { return growModel{h: h, measure: measure} }

func (g growModel) Init() tea.Cmd { return nil }

func (g growModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		g.width = msg.Width
	case tea.KeyPressMsg:
		switch {
		case msg.Code == '+':
			g.h++
		case msg.Code == '-':
			g.h--
		case msg.Code == tea.KeyEnter:
			g.done = true
		default:
			g.typed += msg.Text
		}
	}
	return g, nil
}

func (g growModel) render() string {
	rows := make([]string, g.h)
	rows[0] = fmt.Sprintf("h=%d typed=%q", g.h, g.typed)
	return strings.Join(rows, "\n")
}

func (g growModel) View() tea.View        { return tea.NewView(g.render()) }
func (g growModel) hookFrame() (int, int) { return g.h, g.width }
func (g growModel) hookMeasure() int      { return g.measure }
func (g growModel) hookDone() bool        { return g.done }
func (g growModel) hookHolds() bool       { return !g.frameless }
func (h *harness) grow() growModel        { return unwrapResizeHook(h.m).(growModel) }
func keyMsg(r rune) tea.KeyPressMsg       { return tea.KeyPressMsg{Code: r, Text: string(r)} }

var _ resizeHookTarget = growModel{}

// TestResizeHookFormFocusNeverFires: a form is drawn at its --measure height
// whichever field has focus, so opening it and moving between fields of
// different heights never asks the host to resize.
func TestResizeHookFormFocusNeverFires(t *testing.T) {
	f := stubResizeHook(t)
	o := shortTall()
	h := newHarness(t, withResizeHook(buildFormModelFromSpecs(o), "rex resize %h %w"))
	h.send(tea.WindowSizeMsg{Width: 64, Height: MeasureForm(o)})
	if h.view() == "" {
		t.Fatal("first frame == measure must be drawn at once")
	}
	h.send(tea.KeyPressMsg{Code: tea.KeyTab}, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	h.settleAll()
	assertCalls(t, f.got(), nil, "focus moves in a form")
}

// TestResizeHookReportsHeightChanges: each change of the frame height is
// reported once, at once (no debounce), with the pane width as %w; a key
// that leaves the height alone never fires.
func TestResizeHookReportsHeightChanges(t *testing.T) {
	f := stubResizeHook(t)
	h := newHarness(t, withResizeHook(newGrow(10, 10), "rex resize %h %w"))
	h.send(tea.WindowSizeMsg{Width: 64, Height: 10})
	h.settleAll()
	assertCalls(t, f.got(), nil, "startup at the measured height")

	h.send(keyMsg('+'))
	h.settle()
	want := []hookCall{{11, 64}}
	assertCalls(t, f.got(), want, "taller")

	h.send(keyMsg('-'))
	h.settle()
	want = append(want, hookCall{10, 64})
	assertCalls(t, f.got(), want, "back")

	h.send(keyMsg('x'))
	h.settleAll()
	assertCalls(t, f.got(), want, "stable height")
}

// TestResizeHookHoldsFrameUntilHookReturns: on a height change View keeps
// returning the previous frame while the hook blocks, and the new one once
// it returns.
func TestResizeHookHoldsFrameUntilHookReturns(t *testing.T) {
	f := stubResizeHook(t)
	h := newHarness(t, withResizeHook(newGrow(10, 10), "x"))
	h.send(tea.WindowSizeMsg{Width: 64, Height: 10})
	oldFrame := h.view()
	if oldFrame == "" {
		t.Fatal("first frame must be drawn once the pane is sized")
	}

	f.block()
	h.send(keyMsg('+'))
	if h.grow().h != 11 {
		t.Fatal("the key must reach the model at once (only drawing is held)")
	}
	if got := h.view(); got != oldFrame {
		t.Fatalf("while the hook blocks View must hold the old frame, got:\n%s", got)
	}
	select {
	case <-h.done:
		t.Fatal("hold ended while the hook was still blocked")
	case <-time.After(50 * time.Millisecond):
	}
	if got := h.view(); got != oldFrame {
		t.Fatal("still blocked: View must still hold the old frame")
	}

	f.release()
	h.settle()
	if got, want := h.view(), h.grow().render(); got != want {
		t.Fatalf("after the hook returned View must show the new frame:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

// TestResizeHookHoldTimeout: a hook that never returns releases the hold
// after resizeHoldTimeout.
func TestResizeHookHoldTimeout(t *testing.T) {
	f := stubResizeHook(t)
	h := newHarness(t, withResizeHook(newGrow(10, 10), "x"))
	h.send(tea.WindowSizeMsg{Width: 64, Height: 10})
	oldFrame := h.view()
	resizeHoldTimeout = 30 * time.Millisecond // only this hold times out

	f.block()
	t.Cleanup(f.release)
	h.send(keyMsg('+'))
	if h.view() != oldFrame {
		t.Fatal("hold must start on the height change")
	}
	h.settle() // the timer's message: the hook is still blocked
	if h.view() != h.grow().render() {
		t.Fatal("after the timeout View must show the new frame")
	}
}

// TestResizeHookHookErrorReleases: a failing hook ends the hold too.
func TestResizeHookHookErrorReleases(t *testing.T) {
	f := stubResizeHook(t)
	f.err = errors.New("boom")
	h := newHarness(t, withResizeHook(newGrow(10, 10), "x"))
	h.send(tea.WindowSizeMsg{Width: 64, Height: 10})
	h.send(keyMsg('+'))
	h.settle()
	if h.view() != h.grow().render() {
		t.Fatal("a failed hook must still release the hold")
	}
}

// TestResizeHookKeysDuringHoldNotLost: keys typed while a hold is pending
// are applied to the model; when they move the height again the hook
// re-fires with the newest height before the frame is released, and the
// typed text is shown afterwards.
func TestResizeHookKeysDuringHoldNotLost(t *testing.T) {
	f := stubResizeHook(t)
	h := newHarness(t, withResizeHook(newGrow(10, 10), "x"))
	h.send(tea.WindowSizeMsg{Width: 64, Height: 10})
	oldFrame := h.view()

	f.block()
	h.send(keyMsg('+')) // hold #1: taller
	h.send(keyMsg('h'), keyMsg('i'))
	if got := h.grow().typed; got != "hi" {
		t.Fatalf("keys during the hold reached the model as %q, want %q", got, "hi")
	}
	h.send(keyMsg('-')) // back: height moves again
	h.send(keyMsg('z'))
	if h.view() != oldFrame {
		t.Fatal("still held: View must show the frame from before the hold")
	}

	f.release()
	h.settleAll()
	assertCalls(t, f.got(), []hookCall{{11, 64}, {10, 64}}, "re-fit after keys moved the height")
	g := h.grow()
	if g.typed != "hiz" {
		t.Fatalf("typed text lost: %q", g.typed)
	}
	if h.view() != g.render() {
		t.Fatal("after the hold View must show the current state")
	}
}

// TestResizeHookStartupBlankUntilFit: nothing is drawn before the first
// WindowSizeMsg, nor while the startup fit runs (a first frame off the
// --measure height); the first frame appears once the fit returns.
func TestResizeHookStartupBlankUntilFit(t *testing.T) {
	f := stubResizeHook(t)
	h := newHarness(t, withResizeHook(newGrow(8, 10), "x"))
	if h.view() != "" {
		t.Fatal("before the first WindowSizeMsg nothing must be drawn")
	}
	f.block()
	h.send(tea.WindowSizeMsg{Width: 64, Height: 10})
	if h.view() != "" {
		t.Fatal("while the startup fit runs nothing must be drawn")
	}
	f.release()
	h.settle()
	if h.view() != h.grow().render() {
		t.Fatal("after the startup fit the first frame must be drawn")
	}
	assertCalls(t, f.got(), []hookCall{{8, 64}}, "startup fit")
}

// TestResizeHookNoFireWhenFirstFrameMatchesMeasure: a first frame already
// at the --measure height (the tallest field is first) reports nothing and
// is drawn as soon as the pane is sized.
func TestResizeHookNoFireWhenFirstFrameMatchesMeasure(t *testing.T) {
	f := stubResizeHook(t)
	o := hookFormOptions(
		FormFieldSpec{Key: "prompt", Type: "text", Height: 6},
		FormFieldSpec{Key: "folder", Type: "line"},
	)
	h := newHarness(t, withResizeHook(buildFormModelFromSpecs(o), "x"))
	h.send(tea.WindowSizeMsg{Width: 64, Height: 30})
	if h.view() != h.form().render() {
		t.Fatal("first frame == measure must be drawn at once")
	}
	h.settleAll()
	assertCalls(t, f.got(), nil, "first frame == measure")
}

// TestResizeHookNoEnvNeverWraps: an empty template (TROUPE_RESIZE_CMD
// unset/empty) leaves the model untouched: nothing fires, nothing is held.
func TestResizeHookNoEnvNeverWraps(t *testing.T) {
	f := stubResizeHook(t)
	f.block()
	t.Cleanup(f.release)
	o := shortTall()
	m := withResizeHook(buildFormModelFromSpecs(o), "")
	if _, ok := m.(formModel); !ok {
		t.Fatalf("empty template wrapped the model: %T", m)
	}
	h := newHarness(t, m)
	h.send(tea.WindowSizeMsg{Width: 64, Height: 30}, tea.KeyPressMsg{Code: tea.KeyTab})
	if h.view() != h.form().render() {
		t.Fatal("no env: View must show the current state at once")
	}
	assertCalls(t, f.got(), nil, "no env")
}

// TestResizeHookNotAfterSubmit: submitting during a hold releases it, and
// no hook fires afterwards.
func TestResizeHookNotAfterSubmit(t *testing.T) {
	f := stubResizeHook(t)
	h := newHarness(t, withResizeHook(newGrow(10, 10), "x"))
	h.send(tea.WindowSizeMsg{Width: 64, Height: 10})
	f.block()
	t.Cleanup(f.release)
	h.send(keyMsg('+')) // holds
	h.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	g := h.grow()
	if !g.done {
		t.Fatal("fixture: Enter must submit")
	}
	if h.view() != g.render() {
		t.Fatal("submit must release the hold")
	}
	h.send(tea.WindowSizeMsg{Width: 20, Height: 30}, keyMsg('+'))
	// The held hook runs in its own goroutine: wait for its call to land.
	for end := time.Now().Add(time.Second); len(f.got()) == 0 && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // and give a stray second call time to show
	assertCalls(t, f.got(), []hookCall{{11, 64}}, "after submit")
}

// TestResizeHookNotAfterCancel: same for a cancelled single-field dialog.
func TestResizeHookNotAfterCancel(t *testing.T) {
	f := stubResizeHook(t)
	h := newHarness(t, withResizeHook(newInputModel(defaultTheme(), "default", "T", "p", "", "", 1, 1, 1, true, ""), "x"))
	h.send(tea.WindowSizeMsg{Width: 64, Height: 30})
	h.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	h.send(tea.WindowSizeMsg{Width: 20, Height: 30}) // would re-wrap: taller
	h.settleAll()
	assertCalls(t, f.got(), nil, "after cancel")
}

func assertCalls(t *testing.T, got, want []hookCall, when string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: hook calls = %+v, want %+v", when, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s: hook calls = %+v, want %+v", when, got, want)
		}
	}
}

// TestResizeHookFramelessDrawsAtOnce: with --no-frame nothing is held — the
// startup frame and a new height are drawn while the hook still blocks —
// but the hook still runs one at a time: a change made while one is in
// flight is reported, at the newest height, once it returns.
func TestResizeHookFramelessDrawsAtOnce(t *testing.T) {
	f := stubResizeHook(t)
	g := newGrow(8, 10)
	g.frameless = true
	h := newHarness(t, withResizeHook(g, "x"))

	f.block()
	h.send(tea.WindowSizeMsg{Width: 64, Height: 10})
	if h.view() != h.grow().render() {
		t.Fatal("frameless: the first frame must be drawn while the startup fit runs")
	}
	h.send(keyMsg('+'))
	if h.view() != h.grow().render() {
		t.Fatal("frameless: the new height must be drawn while the hook blocks")
	}
	f.release()
	h.settleAll()
	assertCalls(t, f.got(), []hookCall{{8, 64}, {9, 64}}, "frameless: serialised, newest height after the in-flight one")
}
