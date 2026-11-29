package dialog

import (
	"os"

	tea "charm.land/bubbletea/v2"
)

// TROUPE_CANCEL_ON_BLUR: when set (non-empty), a dialog that loses focus
// ends unanswered, as if Esc had been pressed. For a host that floats the
// dialog over something the user can click (a Rex layer): a click outside
// closes it instead of leaving it open behind. Like TROUPE_RESIZE_CMD it is
// a transparent wrapper; unset, nothing is wrapped.
//
// The wrapper turns the terminal's focus reporting on (View.ReportFocus).
// On a blur it hands the dialog an Esc; when that alone does not end it —
// Esc in a text field or a choose list's "other" entry first leaves the
// field — it quits, and every runner reads a dialog that was never
// submitted as cancelled. A fifo-driven input reports its cancel through
// the fifo on that same Esc.

func cancelOnBlur() bool { return os.Getenv("TROUPE_CANCEL_ON_BLUR") != "" }

type blurCancelModel struct{ inner tea.Model }

func withBlurCancel(m tea.Model, on bool) tea.Model {
	if !on {
		return m
	}
	return blurCancelModel{inner: m}
}

func unwrapBlurCancel(m tea.Model) tea.Model {
	if b, ok := m.(blurCancelModel); ok {
		return b.inner
	}
	return m
}

func (b blurCancelModel) Init() tea.Cmd { return b.inner.Init() }

func (b blurCancelModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.BlurMsg); !ok {
		inner, cmd := b.inner.Update(msg)
		b.inner = inner
		return b, cmd
	}
	inner, cmd := b.inner.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	b.inner = inner
	if t, ok := unwrapResizeHook(inner).(resizeHookTarget); ok && t.hookDone() {
		return b, cmd
	}
	return b, tea.Batch(cmd, tea.Quit)
}

func (b blurCancelModel) View() tea.View {
	v := b.inner.View()
	v.ReportFocus = true
	return v
}
